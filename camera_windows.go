//go:build windows

package main

// Shared COM interop and DirectShow capture coordination.
// Actual capture calls run in the isolated worker process.

import (
	"errors"
	"fmt"
	"log"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type guid struct {
	A    uint32
	B, C uint16
	D    [8]byte
}

var guidMediaVideo = guid{0x73646976, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}

var (
	ole32              = newSystemDLL("ole32.dll")
	procCoInitializeEx = ole32.NewProc("CoInitializeEx")
	procCoUninitialize = ole32.NewProc("CoUninitialize")
	procCoTaskMemFree  = ole32.NewProc("CoTaskMemFree")
)

type cameraCmd struct {
	kind, index int
	formatIndex int    // -1: automatic mode
	deviceKey   string // format-menu snapshot identity
	mode        videoFormat
}

const (
	cmdOpen           = 1
	cmdRescan         = 2
	cmdFormat         = 4
	cmdPause          = 5
	cmdResume         = 6
	cmdSuspendCapture = 7
	cmdWakeRescan     = 8
	cmdRefreshFormats = 9
	cmdReconnect      = 10
	cmdDeviceReset    = 11
)

type capture struct {
	fps            float64
	dshow          *dsCapture
	width, height  int
	formats        []videoFormat
	selectedFormat int
}

func hresult(r uintptr) error {
	if uint32(r)&0x80000000 != 0 {
		return fmt.Errorf("HRESULT 0x%08X", uint32(r))
	}
	return nil
}

// Keep pointer arguments converted at the call site alive and off the movable
// goroutine stack for the entire synchronous foreign call. Do not pass a
// previously converted pointer or a prebuilt []uintptr of Go addresses.
// COM interface addresses themselves are foreign memory.
//
//go:uintptrescapes
//go:noinline
func comCall(obj uintptr, index int, args ...uintptr) uintptr {
	if obj == 0 {
		return 0x80004003
	} // E_POINTER
	vtable := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vtable + uintptr(index)*unsafe.Sizeof(uintptr(0))))
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, obj)
	all = append(all, args...)
	result, _, _ := syscall.SyscallN(fn, all...)
	runtime.KeepAlive(args)
	return uintptr(uint32(result)) // COM HRESULT / ULONG is a 32-bit value.
}
func comRelease(ptr uintptr) {
	if ptr != 0 {
		comCall(ptr, 2)
	}
}

func (c *capture) close() {
	if c.dshow != nil {
		setAwaitingCameraFrame(false)
		c.dshow.close()
	}
	*c = capture{}
}
func (c *capture) readFrame() error {
	if c.dshow == nil {
		return fmt.Errorf("no capture worker")
	}
	return c.dshow.readFrame()
}

func cameraWorker() {
	defer close(app.workerDone)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := procCoInitializeEx.Call(0, 0)
	if e := hresult(hr); e != nil {
		setStatus("COM initialization failed: " + e.Error())
		return
	}
	defer procCoUninitialize.Call()
	// Only COM (required for DirectShow) is initialized on the worker thread.
	if debugEnabled {
		log.Printf("DirectShow capture supervisor initialized")
	}

	var current capture
	selectedCamera := -1
	customFormat := -1
	var customMode resolutionPreference
	var rollbackMode resolutionPreference
	rateHistory := map[string][]resolutionPreference{}
	var allDevices []cameraSource
	// A device may be activated successfully yet produce no video. Remember all
	// such failures until the next scan rather than alternating between two
	// unavailable devices and never trying other candidates.
	rejectedAutomatic := make(map[int]bool)
	// Retain failures across automatic rescans by stable device ID, so a driver
	// that failed after its first video frame is not selected again immediately.
	var cooling cameraCooldowns
	// Use per-device bounded exponential backoff for repeated failures.
	// Only a real first frame clears failure history (not merely graph Run).
	startupRestore := true
	workerPreferredCamera := initialSettings.Camera
	profileDir := cameraModeDirectory()
	verified := make(verifiedModes)
	unsafeStored := make(map[string]bool) // saved mode bypassed after a failed attempt
	skipRemembered := map[string]bool{}   // a profile that failed before its first frame is bypassed on retry
	// Camera changes, initial auto-selection and wake-up recovery happen on
	// this COM-owning thread. A manual device selection may succeed shortly
	// after an automatic scan: let initial auto-selection retry asynchronously
	// instead of permanently giving up on the final DirectShow candidate.
	// If the driver is late after resume, retry without blocking the GUI.
	wakeRetryAt := time.Time{}
	wakeRetriesLeft := 0
	wakeVerifyAt := time.Time{} // require a real frame after sleep, not merely a successful Open
	rescanAfterWake := false
	// Track the selected source across tCamView processes; this does not
	// reserve cameras against non-tCamView applications.
	var ownedReservation cameraReservation
	manualAwaitingFrame := -1
	rollbackFormat := -1 // verified prior mode during a manual mode change
	lastAutoBandwidthNotice := time.Time{}
	warnBandwidth := func(manual bool) {
		// A manual failure is never suppressed. Automatic failure banners are
		// throttled and never launch modal dialogs.
		if manual || time.Since(lastAutoBandwidthNotice) >= 30*time.Second {
			postBandwidthWarning(manual)
			if !manual {
				lastAutoBandwidthNotice = time.Now()
			}
		}
	}
	if debugEnabled {
		log.Printf("camera backend: DirectShow / MJPEG-first")
	}

	reportCapture := func(index int, cap *capture) {
		postFormats(cap.formats, cap.selectedFormat)
		name := ""
		if cap.dshow != nil {
			name = cap.dshow.format.String() + " [USB " + cap.dshow.wireSubtype + "]"
		}
		postActiveResolution(resolutionPreference{Width: cap.width, Height: cap.height, FPS: cap.fps}, name)
		label := fmt.Sprintf("Camera %d (%d x %d)", index+1, cap.width, cap.height)
		if cap.dshow != nil {
			label += " [DS USB " + cap.dshow.wireSubtype + " -> " + cap.dshow.format.String() + "]"
		}
		setStatus(label)
	}
	defer func() {
		// Only a normal UI close commits user settings, including cached modes of
		// cameras visited earlier in this session. Do not write after a crash.
		if app.closing.Load() && profileDir != "" {
			commitVerifiedModes(profileDir, verified, &ownedReservation)
		}
		close(app.profileCommitDone)
		current.close()
		ownedReservation.release()
	}()

	errCameraInUse := errors.New("camera is already used by another tCamView window")

	// Attempt one camera. It is deliberately separate from the fallback loop:
	// a successful switch is not undone by a later failed candidate.
	open := func(index int, restoreSaved bool) error {
		if app.closing.Load() {
			return errWorkerStopped
		}
		select {
		case <-app.stopped:
			return errWorkerStopped
		default:
		}
		if index < 0 || index >= len(allDevices) {
			return fmt.Errorf("camera selection is no longer available; rescan")
		}
		device := allDevices[index]
		key := cameraReservationName(device)
		if captureStillExiting(key) || resetStillRunning(key) {
			return fmt.Errorf("previous capture/reset still pending for %s", device.name)
		}
		// Claim the requested source BEFORE releasing the working capture.
		// Otherwise a secondary window loses its video merely because a
		// physical camera in another window was selected from the menu.
		var nextReservation cameraReservation
		if ownedReservation.handle == 0 || ownedReservation.key != key {
			res, busy, reserveErr := claimCameraReservation(device)
			if reserveErr != nil {
				return fmt.Errorf("camera reservation: %w", reserveErr)
			}
			if manualCameraBlocked(device, busy) {
				return fmt.Errorf("%w: %s", errCameraInUse, device.name)
			}
			if !busy {
				nextReservation = res
			} else if debugEnabled {
				log.Printf("explicit shared OBS virtual camera: %s", device.name)
			}
		}
		if debugEnabled {
			log.Printf("SWITCH: oldMenu=%d newMenu=%d oldKey=%q newKey=%q", selectedCamera+1, index+1, ownedReservation.key, key)
		}
		// Read the old journal before creating the new attempt marker.
		journal := profileDir != "" && manualCameraBlocked(device, true)
		interrupted := journal && cameraModePending(profileDir, device)
		if v, ok := verified[key]; ok && !v.PendingStamp.IsZero() && pendingStamp(profileDir, device).Equal(v.PendingStamp) {
			interrupted = false
		}
		if interrupted {
			skipRemembered[key] = true
			if debugEnabled {
				log.Printf("PROFILE PENDING: device=%q; automatic restore bypassed", device.name)
			}
		}
		if journal {
			if e := markCameraModePending(profileDir, device); e != nil && debugEnabled {
				log.Printf("PROFILE JOURNAL FAILED: %v", e)
			}
		}
		finish := beginCameraOperation("Connecting camera...")
		defer finish()
		app.connectionLost.Store(true)
		app.modeNeedsVerification.Store(false)
		current.close()
		current = capture{}
		if ownedReservation.key != key || ownedReservation.handle == 0 {
			ownedReservation.release()
			ownedReservation = nextReservation
		}
		var next capture
		var err error
		if device.directShow {
			var ds *dsCapture
			wanted := resolutionPreference{}
			if customFormat >= 0 {
				wanted = customMode
			}
			history := append([]resolutionPreference(nil), rateHistory[key]...)
			if profileDir != "" && !skipRemembered[key] {
				if mode, ok := loadCameraMode(profileDir, device); ok {
					history = dsRememberEvidence(history, mode)
				}
			}
			restored := false
			if customFormat < 0 && profileDir != "" && !skipRemembered[key] {
				mode, ok := loadCameraMode(profileDir, device)
				if v, exists := verified[key]; exists {
					mode, ok = v.Mode, true
				}
				if ok {
					restored = true
					wanted = mode
					if debugEnabled {
						log.Printf("PROFILE RESTORE: device=%q %s %dx%d %.3ffps", device.name, mode.Subtype, mode.Width, mode.Height, mode.FPS)
					}
				}
			}
			if !restored && !skipRemembered[key] && restoreSaved && customFormat < 0 && cameraMatchesPreference(device, initialSettings.Camera) {
				wanted = initialSettings.Resolution
				wanted.Subtype = "" // legacy preference, not a verified per-device mode
			}
			// Only actual worker timeouts or explicit service timeouts may
			// trigger a device restart. Bandwidth errors never do.
			tryOpen := func(requested int, pref resolutionPreference) (*dsCapture, error) {
				ds, err := isolatedOpenCamera(device, requested, pref, history)
				if !isDShowBandwidthError(err) && (errors.Is(err, errWorkerTimeout) || isDShowServiceTimeout(err)) {
					// The old child must really exit before PnP restart. No reset
					// for USB bandwidth or ordinary format-negotiation failures.
					if e := resetCameraDevice(device, false); e == nil {
						restored = false
						skipRemembered[key] = true
						customFormat = -1
						ds, err = isolatedOpenCamera(device, -1, resolutionPreference{}, nil)
						if err != nil {
							err = fmt.Errorf("%w: default reopen after reset: %v", errWorkerTimeout, err)
						}
					} else {
						err = fmt.Errorf("%w: %v; reset skipped/failed: %v", errWorkerTimeout, err, e)
					}
				}
				return ds, err
			}
			ds, err = tryOpen(customFormat, wanted)
			if restored && err != nil && !errors.Is(err, errWorkerTimeout) && !errors.Is(err, errWorkerStopped) {
				if debugEnabled {
					log.Printf("PROFILE RESTORE FAILED: device=%q error=%v; trying default once", device.name, err)
				}
				skipRemembered[key] = true
				restored = false
				ds, err = tryOpen(-1, resolutionPreference{})
			}
			if err == nil {
				ds.restoredProfile = restored
				if journal {
					ds.journalDir = profileDir
					ds.journalDevice = device
				}
				next = capture{dshow: ds, width: ds.width, height: ds.height, fps: ds.fps, selectedFormat: ds.selectedFormat, formats: ds.formats}
			}
		} else {
			// The isolated enumerator supplies only DirectShow devices.
			// Never fall back to a same-name camera or an in-process open.
			err = fmt.Errorf("unsupported camera backend")
		}
		if err != nil {
			skipRemembered[key] = true
			if ownedReservation.key == key {
				ownedReservation.release()
			}
			if isDShowBandwidthError(err) {
				setStatus("USB bandwidth allocation failed (0x800718CF): try another supported mode or USB controller")
			}
			return err
		}
		// Preserve the exact tuple, not only a transient list index.
		customFormat = next.selectedFormat
		customMode = resolutionPreference{}
		if next.dshow != nil {
			customMode = next.dshow.sourceMode
		}

		current = next
		selectedCamera = index
		app.connectionLost.Store(false)
		postSelectedCamera(index)
		reportCapture(index, &current)
		setAwaitingCameraFrame(true)
		if debugEnabled {
			log.Printf("DS OPEN complete (awaiting first frame): menu=%d backend=DS", index+1)
		}
		return nil
	}

	tryCandidates := func(preferred cameraPreference, restoreSaved bool, excluded int) bool {
		ordered := orderCameraCandidates(allDevices, preferred)
		candidates := filterCameraCandidates(
			orderCamerasByReservation(ordered, allDevices, func(d cameraSource) bool {
				return isCameraReservedByOther(d, &ownedReservation)
			}), rejectedAutomatic, excluded)
		// Never quarantine by menu index alone: USB rescans may reorder it.
		ready := candidates[:0]
		for _, idx := range candidates {
			if cooling.blocked(allDevices[idx], time.Now()) {
				if debugEnabled {
					log.Printf("camera cooldown skip: menu=%d name=%q ID=%q", idx+1, allDevices[idx].name, allDevices[idx].id)
				}
				continue
			}
			ready = append(ready, idx)
		}
		candidates = ready
		var failures []string
		if debugEnabled {
			log.Printf("automatic camera candidates: remaining=%v, rejected=%v, excluded=%d", candidates, rejectedAutomatic, excluded)
		}
		for i, idx := range candidates {
			select {
			case <-app.stopped:
				return false
			default:
			}
			if debugEnabled {
				log.Printf("camera candidate attempting: menu=%d, name=%q, backend=%s", idx+1, allDevices[idx].name, allDevices[idx].preference().Backend)
			}
			// Every automatic candidate must negotiate its own native mode.
			// The previous source may have opened successfully and set a
			// numeric format index even though it never delivered a frame.
			// A filtered candidate list can start at i=0 for a DIFFERENT
			// device, so i>0 is not a safe test for resetting that index.
			customFormat = -1
			// A failed previous capture is always released before trying next.
			if err := open(idx, restoreSaved && i == 0 && cameraMatchesPreference(allDevices[idx], preferred)); err == nil {
				if len(failures) > 0 && debugEnabled {
					log.Printf("camera fallback: %d unavailable device(s), using %s", len(failures), allDevices[idx].name)
				}
				return true
			} else {
				// Failed activation is a failed candidate for this entire cycle.
				// Never try it again until a later scan refreshes all devices.
				rejectedAutomatic[idx] = true
				until := cooling.markFailure(allDevices[idx], time.Now(), isDShowBandwidthError(err))
				if isDShowBandwidthError(err) {
					warnBandwidth(false)
				}
				if debugEnabled {
					log.Printf("BACKOFF: menu=%d retryAfter=%s bandwidth=%t", idx+1, until.Format(time.RFC3339Nano), isDShowBandwidthError(err))
				}
				failures = append(failures, fmt.Sprintf("%s: %v", allDevices[idx].name, err))
				if debugEnabled {
					log.Printf("camera candidate failed: %s", failures[len(failures)-1])
				}
			}
		}
		// If every candidate was unavailable before opening (for example,
		// another process owns them), leave any still-running video intact.
		if current.dshow != nil {
			setStatus("No alternative free camera; keeping current video")
			return true
		}
		ownedReservation.release()
		app.connectionLost.Store(true)
		postFormats(nil, -1)
		postActiveResolution(resolutionPreference{}, "")
		selectedCamera = -1
		postSelectedCamera(-1)
		if len(failures) == 0 {
			if len(allDevices) > 0 && len(candidates) == 0 {
				setStatus("No currently connectable camera (reserved, failed, or cooling down)")
			} else {
				setStatus("No camera available (some devices temporarily skipped)")
			}
		} else {
			setStatus("Open camera failed: " + strings.Join(failures, "; "))
		}
		return false
	}
	scan := func() bool {
		// Enumerate first. Never tear down a healthy stream just to update the
		// camera menu: that creates unnecessary cross-process driver races.
		clear(rejectedAutomatic)
		preferred := workerPreferredCamera
		devices, err := isolatedListCameras()
		if err != nil {
			if current.dshow != nil {
				setStatus("Camera rescan failed; keeping current video: " + err.Error())
				return true
			}
			ownedReservation.release()
			app.connectionLost.Store(true)
			selectedCamera = -1
			postSelectedCamera(-1)
			postDevices(nil)
			postFormats(nil, -1)
			postActiveResolution(resolutionPreference{}, "")
			setStatus("Camera scan failed: " + err.Error())
			return false
		}
		var active cameraSource
		activeValid := selectedCamera >= 0 && selectedCamera < len(allDevices) &&
			(current.dshow != nil) && !app.connectionLost.Load()
		if activeValid {
			active = allDevices[selectedCamera]
		}
		allDevices = devices
		if debugEnabled {
			for i, dev := range allDevices {
				log.Printf("camera discovered: menu=%d name=%q backend=%s id=%q", i+1, dev.name, dev.preference().Backend, dev.id)
			}
		}
		postDevices(devices)
		if activeValid {
			for idx, dev := range devices {
				if sameCameraSource(dev, active) {
					selectedCamera = idx
					postSelectedCamera(idx)
					if debugEnabled {
						log.Printf("rescan preserved streaming camera: menu=%d name=%q", idx+1, dev.name)
					}
					return true
				}
			}
		}
		// Only an unavailable/failed camera should be closed before fallback.
		current.close()
		ownedReservation.release()
		selectedCamera = -1
		customFormat = -1
		if len(devices) == 0 {
			app.connectionLost.Store(true)
			postSelectedCamera(-1)
			postFormats(nil, -1)
			postActiveResolution(resolutionPreference{}, "")
			setStatus("No camera found (check privacy permissions)")
			return false
		}
		ok := tryCandidates(preferred, startupRestore, -1)
		if ok && workerPreferredCamera.Name == "" && selectedCamera >= 0 && selectedCamera < len(allDevices) {
			workerPreferredCamera = allDevices[selectedCamera].preference()
		}
		startupRestore = false
		return ok
	}
	// Do not accept a successful COM Open as proof that an automatic choice
	// actually streams frames. After startup, verify the first sample as we
	// already do after wake. If all devices fail, rescan several times: OBS
	// may become usable shortly after other devices fail.
	// Keep candidate order untouched (saved camera, then displayed order).
	const autoFrameVerifyDelay = 6 * time.Second
	const autoInitialRetryDelay = 750 * time.Millisecond
	const autoRetries = 4
	// Skip repeated USB enumeration while every FREE candidate is cooling.
	// A camera reserved by another instance is not a reason to spin at 2s.
	nextRetry := func(delay time.Duration) time.Time {
		now := time.Now()
		when := now.Add(delay)
		if earliest, available := cooling.nextEligibleUnreserved(allDevices, now, func(d cameraSource) bool {
			return isCameraReservedByOther(d, &ownedReservation)
		}); !available {
			if when.Before(now.Add(10 * time.Second)) {
				when = now.Add(10 * time.Second)
			}
		} else if earliest.After(when) {
			when = earliest.Add(100 * time.Millisecond)
		}
		if debugEnabled && when.Sub(now) > 4*time.Second {
			log.Printf("RECOVERY: next automatic scan in %s", when.Sub(now).Round(time.Second))
		}
		return when
	}
	armAutomaticRecovery := func(connected bool) {
		wakeRetriesLeft = autoRetries
		wakeRetryAt = time.Time{}
		wakeVerifyAt = time.Time{}
		if connected {
			wakeVerifyAt = time.Now().Add(autoFrameVerifyDelay)
		} else {
			wakeRetryAt = nextRetry(8 * time.Second)
		}
	}
	refreshFormats := func(manual bool, deviceKey string) {
		if current.dshow == nil || selectedCamera < 0 || selectedCamera >= len(allDevices) {
			if manual {
				postCameraNotice("No active camera. Select a camera before refreshing video formats.")
			}
			return
		}
		dev := allDevices[selectedCamera]
		if manual && deviceKey != cameraReservationName(dev) {
			postCameraNotice("Camera changed; open Video Resolutions again.")
			return
		}
		ds := current.dshow
		history := append([]resolutionPreference(nil), rateHistory[cameraReservationName(dev)]...)
		if profileDir != "" && !skipRemembered[cameraReservationName(dev)] {
			if mode, ok := loadCameraMode(profileDir, dev); ok {
				history = dsRememberEvidence(history, mode)
			}
		}
		formats, selected, err := ds.refreshVideoFormats(dev, history)
		if err != nil {
			if errors.Is(err, errWorkerTimeout) {
				ds.remoteFailure = err
			}
			if debugEnabled {
				log.Printf("FORMATS REFRESH FAILED: device=%q manual=%t error=%v", dev.name, manual, err)
			}
			if manual {
				postCameraNotice("Video formats are temporarily unavailable. The current stream has not been changed.\n\n" + err.Error())
			}
			return
		}
		ds.formats, ds.selectedFormat = formats, selected
		current.formats, current.selectedFormat = formats, selected
		customFormat = selected
		customMode = ds.sourceMode
		postFormats(formats, selected)
		if debugEnabled {
			log.Printf("FORMATS REFRESH OK: device=%q manual=%t modes=%d selection=%d", dev.name, manual, len(formats), selected)
		}
	}
	armAutomaticRecovery(scan())
	handle := func(command cameraCmd) {
		if app.closing.Load() {
			return
		}
		if command.kind == cmdPause || command.kind == cmdSuspendCapture || command.kind == cmdResume || command.kind == cmdWakeRescan {
			rollbackFormat = -1
		}
		switch command.kind {
		case cmdRefreshFormats:
			refreshFormats(true, command.deviceKey)
		case cmdReconnect, cmdDeviceReset:
			if selectedCamera < 0 || selectedCamera >= len(allDevices) || command.deviceKey != cameraReservationName(allDevices[selectedCamera]) {
				postCameraNotice("No matching active camera. Select a camera first.")
				break
			}
			idx := selectedCamera
			dev := allDevices[idx]
			key := cameraReservationName(dev)
			if ownedReservation.handle == 0 || ownedReservation.key != key {
				postCameraNotice("Camera reservation not owned by this window.")
				break
			}
			if command.kind == cmdDeviceReset {
				if _, ok := usbCaptureInstanceID(dev.id); !ok {
					postCameraNotice("Device restart is available only for exact USB camera interfaces.")
					break
				}
				current.close()
				current = capture{}
				app.connectionLost.Store(true)
				if err := resetCameraDevice(dev, true); err != nil {
					postCameraNotice("Camera device reset failed: " + err.Error())
					rejectedAutomatic[idx] = true
					cooling.markFailure(dev, time.Now(), false)
					armAutomaticRecovery(tryCandidates(workerPreferredCamera, false, -1))
					break
				}
			}
			rollbackFormat = -1
			manualAwaitingFrame = -1
			customFormat = -1
			skipRemembered[key] = true
			if err := open(idx, false); err != nil {
				postCameraNotice("Camera reconnect failed: " + err.Error())
				rejectedAutomatic[idx] = true
				cooling.markFailure(dev, time.Now(), false)
				armAutomaticRecovery(tryCandidates(workerPreferredCamera, false, -1))
			} else {
				wakeVerifyAt = time.Now().Add(autoFrameVerifyDelay)
			}
		case cmdRescan:
			manualAwaitingFrame = -1
			// Explicit user rescan overrides temporary automatic cooldowns.
			cooling.clearAll()
			armAutomaticRecovery(scan())
		case cmdSuspendCapture:
			manualAwaitingFrame = -1
			rescanAfterWake = true
			wakeVerifyAt = time.Time{}
			wakeRetryAt = time.Time{}
			wakeRetriesLeft = 0
			current.close()
			current = capture{}
			ownedReservation.release() // stopped camera is available to other instances
			app.connectionLost.Store(true)
			// Keep last displayed frame rather than showing a black placeholder.
		case cmdWakeRescan:
			if !app.clipboardView.Load() {
				// Power cycle can restore devices that previously failed.
				cooling.clearAll()
				rescanAfterWake = false
				wakeRetriesLeft = 8
				if scan() {
					wakeRetryAt = time.Time{}
					wakeVerifyAt = time.Now().Add(6 * time.Second)
				} else {
					wakeVerifyAt = time.Time{}
					wakeRetryAt = nextRetry(8 * time.Second)
				}
			}
		case cmdOpen:
			manualAwaitingFrame = -1
			// The UI checks reservations before queuing, but a second viewer
			// can reserve a camera before this worker handles the command.
			// Do the preflight BEFORE resetting any current-capture state.
			if command.index >= 0 && command.index < len(allDevices) &&
				command.index != selectedCamera &&
				manualCameraBlocked(allDevices[command.index],
					isCameraReservedByOther(allDevices[command.index], &ownedReservation)) {
				if debugEnabled {
					log.Printf("manual camera blocked without closing current: menu=%d", command.index+1)
				}
				postSelectedCamera(selectedCamera)
				setStatus("Requested camera is used by another tCamView")
				postCameraNotice(fmt.Sprintf("%s is already used by another tCamView window.\n\nThe current camera has not been changed.", allDevices[command.index].name))
				break
			}
			// A manual selection is always allowed even if a prior automatic
			// attempt failed during an earlier scan.
			rollbackFormat = -1
			clear(rejectedAutomatic)
			wakeRetriesLeft = 0
			wakeRetryAt = time.Time{}
			wakeVerifyAt = time.Time{}
			previousFormat := customFormat
			customFormat = -1
			if command.index >= 0 && command.index < len(allDevices) {
				cooling.clear(allDevices[command.index]) // manual override
			}
			if err := open(command.index, false); err != nil {
				if debugEnabled {
					log.Printf("manual camera open failed: menu=%d, error=%v", command.index+1, err)
				}
				if errors.Is(err, errCameraInUse) {
					// Another viewer claimed it between the UI preflight and
					// this worker command. Keep our current camera running.
					customFormat = previousFormat
					postSelectedCamera(selectedCamera) // also clears pending menu request
					setStatus("Requested camera is in use by another tCamView")
					postCameraNotice(fmt.Sprintf("%s is already used by another tCamView window.\n\nThe current camera has not been changed.", allDevices[command.index].name))
					break
				}
				// Never leave a stale selected device on screen after a failed
				// switch. Try the other available devices, then schedule recovery.
				if command.index >= 0 && command.index < len(allDevices) {
					rejectedAutomatic[command.index] = true
					cooling.markFailure(allDevices[command.index], time.Now(), isDShowBandwidthError(err))
				}
				if isDShowBandwidthError(err) {
					warnBandwidth(true)
				}
				postCameraNotice(cameraFailureNotice("Requested camera could not be opened.", err))
				if tryCandidates(workerPreferredCamera, false, -1) {
					wakeVerifyAt = time.Now().Add(autoFrameVerifyDelay)
				} else {
					wakeRetriesLeft = autoRetries
					wakeRetryAt = nextRetry(autoInitialRetryDelay)
				}
			} else if command.index >= 0 && command.index < len(allDevices) {
				manualAwaitingFrame = command.index
				workerPreferredCamera = allDevices[command.index].preference()
				wakeVerifyAt = time.Now().Add(autoFrameVerifyDelay)
			}
		case cmdFormat:
			if selectedCamera < 0 || selectedCamera >= len(allDevices) || command.deviceKey != cameraReservationName(allDevices[selectedCamera]) {
				postCameraNotice("Camera changed while the menu was open; open Video Resolutions again.")
				break
			}
			validMode := false
			for _, f := range current.formats {
				if f == command.mode {
					validMode = true
					break
				}
			}
			if !validMode {
				postCameraNotice("The selected mode is no longer available; open Video Resolutions again.")
				break
			}
			if current.selectedFormat == command.formatIndex && captureHasRecentFrame(&current, time.Now()) {
				break
			}
			manualAwaitingFrame = -1
			wakeRetriesLeft = 0
			wakeRetryAt = time.Time{}
			wakeVerifyAt = time.Time{}
			rollbackFormat = -1
			oldFormat := customFormat
			oldMode := customMode
			oldVerified := current.dshow != nil && current.dshow.firstFrame && captureHasRecentFrame(&current, time.Now())
			customFormat = command.formatIndex
			customMode = dsModePreference(command.mode)
			if selectedCamera >= 0 {
				if err := open(selectedCamera, false); err != nil {
					if debugEnabled {
						log.Printf("format switch failed, restoring previous mode: %v", err)
					}
					if isDShowBandwidthError(err) {
						warnBandwidth(true)
					}
					postCameraNotice(cameraFailureNotice("Requested mode: "+command.mode.String(), err))
					customFormat = oldFormat
					customMode = oldMode
					if restoreErr := open(selectedCamera, false); restoreErr == nil {
						wakeVerifyAt = time.Now().Add(autoFrameVerifyDelay)
						setStatus("Requested resolution unavailable; restored previous mode")
						break
					}
					customFormat = -1
					armAutomaticRecovery(scan())
				} else {
					if oldVerified {
						rollbackFormat = oldFormat
						rollbackMode = oldMode
					}
					manualAwaitingFrame = selectedCamera
					wakeVerifyAt = time.Now().Add(autoFrameVerifyDelay)
				}
			}
		case cmdPause:
			app.modeNeedsVerification.Store(false)
			manualAwaitingFrame = -1
			wakeRetriesLeft = 0
			wakeRetryAt = time.Time{}
			wakeVerifyAt = time.Time{}
			current.close()
			current = capture{}
			ownedReservation.release() // a clipboard preview does not own a physical camera
			setStatus("Clipboard preview (Space: resume camera)")
		case cmdResume:
			// The GUI owns the pause/resume flag. A newer paste may have
			// arrived while this resume command was queued.
			if app.clipboardView.Load() {
				return
			}
			clear(rejectedAutomatic)
			if rescanAfterWake {
				rescanAfterWake = false
				wakeRetriesLeft = 8
				if scan() {
					wakeVerifyAt = time.Now().Add(6 * time.Second)
				} else {
					wakeRetryAt = nextRetry(8 * time.Second)
				}
				return
			}
			if selectedCamera < 0 {
				armAutomaticRecovery(scan())
			} else if err := open(selectedCamera, false); err != nil {
				if debugEnabled {
					log.Printf("resume of preferred camera failed: %v", err)
				}
				rejectedAutomatic[selectedCamera] = true
				if tryCandidates(allDevices[selectedCamera].preference(), false, selectedCamera) {
					wakeVerifyAt = time.Now().Add(autoFrameVerifyDelay)
				} else {
					wakeRetriesLeft = autoRetries
					wakeRetryAt = nextRetry(8 * time.Second)
				}
			} else {
				wakeVerifyAt = time.Now().Add(autoFrameVerifyDelay)
			}
		}
	}
	// SetFormat/Run can succeed without a first frame. Try prior mode once.
	rollbackBeforeFrame := func(index int, reason error) bool {
		if rollbackFormat < 0 || index < 0 || index != selectedCamera {
			return false
		}
		previous := rollbackFormat
		rollbackFormat = -1
		manualAwaitingFrame = -1
		if isDShowBandwidthError(reason) {
			warnBandwidth(true)
		}
		postCameraNotice(cameraFailureNotice("Requested mode failed during verification; trying previous mode.", reason))
		customFormat = previous
		customMode = rollbackMode
		if err := open(index, false); err != nil {
			if debugEnabled {
				log.Printf("MODE ROLLBACK FAILED: %v", err)
			}
			return false
		}
		wakeVerifyAt = time.Now().Add(autoFrameVerifyDelay)
		setStatus("Requested mode failed; previous mode reopened, awaiting frame")
		if debugEnabled {
			log.Printf("MODE ROLLBACK: previous selection=%d awaiting first frame", previous)
		}
		return true
	}

	// A stored mode that fails during the verification window gets one
	// default-mode attempt on the same camera before normal candidate recovery.
	restoreDefault := func(index int, reason error) bool {
		if index < 0 || index >= len(allDevices) || current.dshow == nil || !current.dshow.restoredProfile || current.dshow.profileSaved {
			return false
		}
		dev := allDevices[index]
		skipRemembered[cameraReservationName(dev)] = true
		if debugEnabled {
			log.Printf("PROFILE verification failed: %q %v; trying default once", dev.name, reason)
		}
		customFormat = -1
		manualAwaitingFrame = -1
		if err := open(index, false); err != nil {
			if debugEnabled {
				log.Printf("PROFILE default failed: %v", err)
			}
			return false
		}
		wakeVerifyAt = time.Now().Add(autoFrameVerifyDelay)
		return true
	}
	markFailedMode := func(index int) {
		if index < 0 || index >= len(allDevices) {
			return
		}
		dev := allDevices[index]
		skipRemembered[cameraReservationName(dev)] = true
		if profileDir != "" && manualCameraBlocked(dev, true) && ownedReservation.key == cameraReservationName(dev) && ownedReservation.handle != 0 {
			if e := markCameraModePending(profileDir, dev); e != nil && debugEnabled {
				log.Printf("PROFILE JOURNAL FAILED: %v", e)
			}
		}
	}

	// Verification and disk persistence are deliberately separate. Record only
	// actual stable frames, then clear the safety journal while owning the device.
	verifyCurrent := func(frameErr error) {
		ds := current.dshow
		if frameErr != nil || ds == nil || !ds.firstFrame || selectedCamera < 0 || selectedCamera >= len(allDevices) {
			app.modeNeedsVerification.Store(false)
			return
		}
		if ds.profileSaved {
			app.modeNeedsVerification.Store(false)
			return
		}
		app.modeNeedsVerification.Store(time.Since(ds.lastFrameAt) < 1500*time.Millisecond)
		if !ds.health.observe(ds.lastFrameAt) {
			return
		}
		dev := allDevices[selectedCamera]
		if !verified.record(dev, ds.sourceMode, ds.lastFrameAt) {
			return
		}
		rateHistory[cameraReservationName(dev)] = dsRememberEvidence(rateHistory[cameraReservationName(dev)], ds.sourceMode)
		ds.profileSaved = true // stream verified in RAM, not a disk-save flag
		ds.restoredProfile = false
		rollbackFormat = -1
		app.modeNeedsVerification.Store(false)
		if profileDir != "" && manualCameraBlocked(dev, true) && ownedReservation.key == cameraReservationName(dev) && ownedReservation.handle != 0 {
			// A recovered stream is safe, but the old on-disk mode may not be.
			// Keep the old marker until the new verified mode has been committed.
			old, ok := loadCameraMode(profileDir, dev)
			key := cameraReservationName(dev)
			if skipRemembered[key] {
				unsafeStored[key] = true
			}
			if unsafeStored[key] && (!ok || old != ds.sourceMode) {
				v := verified[key]
				v.PendingStamp = pendingStamp(profileDir, dev)
				verified[key] = v
			} else {
				delete(unsafeStored, key)
				if e := clearCameraModePending(profileDir, dev); e != nil && debugEnabled {
					log.Printf("PROFILE JOURNAL CLEAR FAILED: %v", e)
				}
			}
		}
		delete(skipRemembered, cameraReservationName(dev))
		if debugEnabled {
			log.Printf("PROFILE VERIFIED: device=%q id=%q %s %dx%d %.3ffps (in memory; save on exit)", dev.name, dev.id, ds.sourceMode.Subtype, ds.sourceMode.Width, ds.sourceMode.Height, ds.sourceMode.FPS)
		}
	}
	finishVerification := func() {
		if !savePermitted() || app.clipboardView.Load() {
			return
		}
		ds := current.dshow
		if ds == nil || ds.profileSaved || !ds.firstFrame || time.Since(ds.lastFrameAt) >= 1500*time.Millisecond {
			return
		}
		// GUI deadline independently closes stopped to abort a blocked IPC read.
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) && !ds.profileSaved && time.Since(ds.lastFrameAt) < 1500*time.Millisecond {
			select {
			case <-app.stopped:
				return
			default:
			}
			err := current.readFrame()
			verifyCurrent(err)
			if err != nil {
				return
			}
		}
	}
	for {
		if app.closing.Load() {
			finishVerification()
			return
		}
		select {
		case <-app.stopped:
			return
		default:
		}
		select {
		case <-app.stopped:
			return
		case <-app.exitRequested:
			finishVerification()
			return
		case command := <-app.commands:
			handle(command)
		default:
			if current.dshow != nil {
				frameErr := current.readFrame()
				if app.closing.Load() {
					verifyCurrent(frameErr)
					finishVerification()
					return
				}
				select {
				case <-app.stopped:
					return
				default:
				}
				verifyCurrent(frameErr)
				if app.closing.Load() {
					finishVerification()
					return
				}

				// If the initial capability query failed, retry only after live
				// frames arrive. Two automatic read-only probes per connection.
				if frameErr == nil && current.dshow != nil && current.dshow.firstFrame && len(current.formats) == 0 && current.dshow.formatsRefreshAttempts < 2 && captureHasRecentFrame(&current, time.Now()) {
					ds := current.dshow
					if ds.nextFormatsRefresh.IsZero() {
						ds.nextFormatsRefresh = time.Now().Add(time.Second)
					}
					if !time.Now().Before(ds.nextFormatsRefresh) {
						ds.formatsRefreshAttempts++
						ds.nextFormatsRefresh = time.Now().Add(3 * time.Second)
						refreshFormats(false, "")
					}
				}
				if err := frameErr; err != nil {
					wakeVerifyAt = time.Time{}
					app.connectionLost.Store(true)
					// Some drivers only report an exclusive-use error on the
					// first ReadSample, not during device activation.
					noFrameYet := current.dshow == nil || !current.dshow.firstFrame
					failedIndex := selectedCamera
					markFailedMode(failedIndex)
					if errors.Is(err, errWorkerTimeout) && failedIndex >= 0 && failedIndex < len(allDevices) {
						dev := allDevices[failedIndex]
						current.close()
						current = capture{}
						rollbackFormat = -1
						manualAwaitingFrame = -1
						customFormat = -1
						if e := resetCameraDevice(dev, false); e == nil {
							if e = open(failedIndex, false); e == nil {
								wakeVerifyAt = time.Now().Add(autoFrameVerifyDelay)
								continue
							}
						} else if debugEnabled {
							log.Printf("READ RECOVERY RESET: %v", e)
						}
					}
					if rollbackBeforeFrame(failedIndex, err) {
						continue
					}
					if restoreDefault(failedIndex, err) {
						continue
					}
					if noFrameYet && current.dshow != nil && current.dshow.restoredProfile && failedIndex >= 0 && failedIndex < len(allDevices) {
						skipRemembered[cameraReservationName(allDevices[failedIndex])] = true
						if debugEnabled {
							log.Printf("PROFILE first-frame failure: menu=%d; bypass saved mode on next attempt", failedIndex+1)
						}
					}
					// Read errors AFTER a valid first frame are real failures too.
					// Record the stable ID BEFORE closing the source. Otherwise the
					// next scan reselects a broken preferred device indefinitely.
					if failedIndex >= 0 && failedIndex < len(allDevices) {
						rejectedAutomatic[failedIndex] = true
						until := cooling.markFailure(allDevices[failedIndex], time.Now(), isDShowBandwidthError(err))
						if debugEnabled {
							log.Printf("camera quarantined: menu=%d name=%q firstFrameMissing=%t error=%v retryAfter=%s", failedIndex+1, allDevices[failedIndex].name, noFrameYet, err, until.Format(time.RFC3339Nano))
						}
					}
					if isDShowBandwidthError(err) {
						warnBandwidth(failedIndex == manualAwaitingFrame && failedIndex >= 0)
					}
					if failedIndex == manualAwaitingFrame && failedIndex >= 0 {
						postCameraNotice(cameraFailureNotice("Requested camera or video mode failed before a verified frame.", err))
					}
					manualAwaitingFrame = -1
					current.close()
					current = capture{}
					// Try other candidates immediately, even if this camera previously
					// delivered frames; automatic retries must honor quarantine.
					if failedIndex >= 0 && tryCandidates(workerPreferredCamera, false, -1) {
						wakeVerifyAt = time.Now().Add(autoFrameVerifyDelay)
						continue
					}
					// A device may become unavailable during sleep or USB reset.
					// Keep the last good picture while bounded recovery is attempted.
					wakeRetriesLeft = 8
					wakeRetryAt = nextRetry(8 * time.Second)
					if isDShowBandwidthError(err) {
						setStatus("USB bandwidth allocation failed; try another supported mode or USB controller")
					} else {
						setStatus("Camera read failed; reconnecting: " + err.Error())
					}
				} else if manualAwaitingFrame >= 0 && manualAwaitingFrame == selectedCamera &&
					captureHasRecentFrame(&current, time.Now()) && (current.dshow == nil || current.dshow.profileSaved) {
					// A manual request succeeded once a real frame arrived. It is no
					// longer a manual initial-connection failure if frames stop later.
					manualAwaitingFrame = -1
					clearBandwidthWarning()
				} else if !wakeVerifyAt.IsZero() && time.Now().After(wakeVerifyAt) {
					wakeVerifyAt = time.Time{}
					if captureHasRecentFrame(&current, time.Now()) {
						if selectedCamera >= 0 && selectedCamera < len(allDevices) {
							cooling.clear(allDevices[selectedCamera])
						}
						manualAwaitingFrame = -1
						clearBandwidthWarning()
						clear(rejectedAutomatic)
						wakeRetriesLeft = 0
						app.connectionLost.Store(false)
					} else {
						// COM activation can succeed while the device delivers no
						// samples (a common Windows post-suspend driver state).
						failedIndex := selectedCamera
						reason := errors.New("Camera opened but no frames were received before the verification timeout")
						markFailedMode(failedIndex)
						if rollbackBeforeFrame(failedIndex, reason) {
							continue
						}
						if restoreDefault(failedIndex, reason) {
							continue
						}
						if current.dshow != nil && current.dshow.restoredProfile && !current.dshow.firstFrame && failedIndex >= 0 && failedIndex < len(allDevices) {
							skipRemembered[cameraReservationName(allDevices[failedIndex])] = true
						}
						if failedIndex == manualAwaitingFrame && failedIndex >= 0 {
							postCameraNotice("Camera opened but no frames were received before the verification timeout.")
						}
						manualAwaitingFrame = -1
						current.close()
						current = capture{}
						app.connectionLost.Store(true)
						if failedIndex >= 0 && failedIndex < len(allDevices) {
							rejectedAutomatic[failedIndex] = true
							cooling.markFailure(allDevices[failedIndex], time.Now(), false)
							if debugEnabled {
								log.Printf("camera rejected (no video by verification timeout): menu=%d", failedIndex+1)
							}
						}
						if wakeRetriesLeft > 0 {
							// Try OBS or another physical camera before reopening
							// the same driver that produced no frames.
							wakeRetriesLeft--
							if failedIndex >= 0 && failedIndex < len(allDevices) &&
								tryCandidates(workerPreferredCamera, false, -1) {
								wakeVerifyAt = time.Now().Add(6 * time.Second)
							} else {
								wakeRetryAt = nextRetry(8 * time.Second)
							}
						} else {
							wakeRetryAt = nextRetry(8 * time.Second)
							setStatus("Camera stopped; automatically retrying")
						}
					}
				}
			} else {
				// No active source: sleep until a user command, or the next
				// scheduled initial/after-wake retry. No busy polling at idle.
				var retry <-chan time.Time
				if !wakeRetryAt.IsZero() {
					delay := time.Until(wakeRetryAt)
					if delay < 0 {
						delay = 0
					}
					retry = time.After(delay)
				}
				select {
				case <-app.stopped:
					return
				case <-app.exitRequested:
					return
				case command := <-app.commands:
					handle(command)
				case <-retry:
					if !app.clipboardView.Load() {
						if scan() {
							wakeRetryAt = time.Time{}
							wakeVerifyAt = time.Now().Add(6 * time.Second)
						} else if wakeRetriesLeft > 1 {
							wakeRetriesLeft--
							wakeRetryAt = nextRetry(8 * time.Second)
						} else {
							wakeRetriesLeft = 0
							// Another process may release its camera at any time.
							// Keep low-frequency recovery alive without user intervention.
							wakeRetryAt = nextRetry(8 * time.Second)
							wakeVerifyAt = time.Time{}
							setStatus("No currently connectable camera; automatically retrying")
						}
					}
				}
			}
		}
	}
}

// A successful COM Open alone is not proof of recovery. Verify that a
// post-wake camera actually produced a recent frame before ending retries.
func captureHasRecentFrame(c *capture, now time.Time) bool {
	if c == nil {
		return false
	}
	if c.dshow == nil {
		return false
	}
	last := c.dshow.lastFrameAt
	return !last.IsZero() && now.Sub(last) < 3*time.Second
}

func postFormats(formats []videoFormat, selected int) {
	app.frameMu.Lock()
	app.pendingFormats = append([]videoFormat(nil), formats...)
	app.pendingFormatSelected = selected
	app.frameMu.Unlock()
	if app.hwnd != 0 {
		procPostMessage.Call(app.hwnd, wmAppFormats, 0, 0)
	}
}

// Device updates are transferred to the window-owning thread via WM_APP.
// Device updates preserve backend and stable identity beside display names.
func postDevices(devices []cameraSource) {
	app.frameMu.Lock()
	app.pendingDevices = append([]cameraSource(nil), devices...)
	app.pendingNames = cameraMenuNames(devices)
	app.frameMu.Unlock()
	if app.hwnd != 0 {
		procPostMessage.Call(app.hwnd, wmAppDevices, 0, 0)
	}
}
func postActiveResolution(r resolutionPreference, format string) {
	app.frameMu.Lock()
	app.pendingActiveResolution = r
	app.pendingActivePixelFormat = format
	app.frameMu.Unlock()
	if app.hwnd != 0 {
		procPostMessage.Call(app.hwnd, wmAppActiveResolution, 0, 0)
	}
}
func postSelectedCamera(index int) {
	if app.hwnd != 0 {
		procPostMessage.Call(app.hwnd, wmAppSelected, uintptr(index), 0)
	}
}
