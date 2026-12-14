//go:build windows

package main

import (
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var initialSettings = defaultSettings()
var procCreateMutexW = kernel32.NewProc("CreateMutexW")
var procReleaseMutex = kernel32.NewProc("ReleaseMutex")
var procCloseHandle = kernel32.NewProc("CloseHandle")

// A process-level, per-user-session ownership rule avoids concurrent writes
// to settings.json. Secondary viewers can use fallback cameras, but never
// overwrite the primary viewer's preferred camera or window state.
func acquireSettingsOwnership() (release func(), owner bool) {
	name := strPtr(`Local\tCamView_Settings_Primary`)
	handle, _, lastErr := procCreateMutexW.Call(0, 1, uintptr(unsafe.Pointer(name)))
	runtime.KeepAlive(name)
	if handle == 0 {
		return func() {}, false
	}
	if lastErr == syscall.Errno(183) { // ERROR_ALREADY_EXISTS
		procCloseHandle.Call(handle)
		return func() {}, false
	}
	return func() { procReleaseMutex.Call(handle); procCloseHandle.Call(handle) }, true
}

// acquireWindowSlot assigns a stable, process-exclusive offset to additional
// tCamView windows. It is intentionally independent of the settings-owner
// mutex: only the first settings owner writes shared preferences, while each
// live viewer receives a different placement slot.
// Call only from a thread that stays locked until the returned release runs.
func acquireWindowSlot() (release func(), slot int) {
	for i := 0; i < 16; i++ {
		name := strPtr(fmt.Sprintf(`Local\tCamView_Window_Slot_%02d`, i))
		h, _, lastErr := procCreateMutexW.Call(0, 1, uintptr(unsafe.Pointer(name)))
		runtime.KeepAlive(name)
		if h == 0 {
			continue
		}
		if lastErr == syscall.Errno(183) { // ERROR_ALREADY_EXISTS
			procCloseHandle.Call(h)
			continue
		}
		return func() { procReleaseMutex.Call(h); procCloseHandle.Call(h) }, i
	}
	// Extreme case: still allow the program to open without a slot lock.
	return func() {}, 1
}

// These helpers run on the UI thread. Use frameMu to select the mode for
// the actual displayed source, including the pending-resume interval.
func currentPictureMode() int {
	app.frameMu.Lock()
	defer app.frameMu.Unlock()
	return pictureModeForFrame(app.pictureMode, app.clipboardPictureMode, app.frameIsClipboard)
}

func setCurrentPictureMode(mode int) {
	app.frameMu.Lock()
	defer app.frameMu.Unlock()
	if app.frameIsClipboard {
		app.clipboardPictureMode = mode
	} else {
		app.pictureMode = mode
	}
}

// Cache both the picture mode and the displayed source, so a source change
// updates the caption even when the two picture modes are identical.
func windowCaption(mode int, clipboard bool) (int, string) {
	captions := [...]string{
		"tCamView (zoom)",
		"tCamView (stretch)",
		"tCamView (center)",
		"tCamView (alt.stretch)",
		"tCamView (clipboard, zoom)",
		"tCamView (clipboard, stretch)",
		"tCamView (clipboard, center)",
		"tCamView (clipboard, alt.stretch)",
	}
	if mode < pictureZoom || mode > pictureAltStretch {
		mode = pictureAltStretch
	}
	if clipboard {
		mode += 4
	}
	return mode, captions[mode]
}

func updateWindowTitle() {
	if app.hwnd == 0 {
		return
	}
	app.frameMu.Lock()
	clipboard := app.frameIsClipboard
	mode := pictureModeForFrame(app.pictureMode, app.clipboardPictureMode, clipboard)
	app.frameMu.Unlock()
	key, title := windowCaption(mode, clipboard)
	if app.captionMode == key {
		return // no SetWindowText on ordinary video frames
	}
	caption := strPtr(title)
	if ok, _, _ := procSetWindowText.Call(app.hwnd, uintptr(unsafe.Pointer(caption))); ok != 0 {
		app.captionMode = key
	}
	runtime.KeepAlive(caption)
}
func revealWindow() {
	if app.firstWindowShown {
		return
	}
	app.firstWindowShown = true
	procKillTimer.Call(app.hwnd, startupTimerID)
	procShowWindow.Call(app.hwnd, swShow)
	procUpdateWindow.Call(app.hwnd)
}
func rectVisibleOnMonitor(r rect) bool {
	m, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), 2)
	if m == 0 {
		return false
	}
	info := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if ok, _, _ := procGetMonitorInfo.Call(m, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return false
	}
	work := info.Work
	left := r.Left
	if left < work.Left {
		left = work.Left
	}
	right := r.Right
	if right > work.Right {
		right = work.Right
	}
	top := r.Top
	if top < work.Top {
		top = work.Top
	}
	bottom := r.Bottom
	if bottom > work.Bottom {
		bottom = work.Bottom
	}
	return right-left >= 80 && bottom-top >= 60
}
func applyLoadedSettingsBeforeShow() {
	s := sanitizeSettings(initialSettings)
	app.pictureMode = s.PictureMode
	app.scalingQuality = s.ScalingQuality
	app.horizontalFlip, app.verticalFlip = s.FlipH, s.FlipV
	app.minOpacityPct = s.MinOpacity
	app.captureDelaySec = s.CaptureDelay
	app.delayedCaptureSource = s.DelayedCaptureSource
	app.zoomLimit = s.ZoomLimit
	app.crop = s.Crop
	app.preferredCamera = s.Camera
	if s.Opacity < 255 {
		setOpacity(s.Opacity)
	}
	if !s.AlwaysOnTop {
		app.topmost = false
	} else {
		app.topmost = true
		procSetWindowPos.Call(app.hwnd, ^uintptr(0), 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	}
	client := rect{Left: 0, Top: 0, Right: s.ClientWidth, Bottom: s.ClientHeight}
	// Currently a normal border window, so convert client geometry to HWND geometry.
	style := uintptr(wsOverlappedWindow | wsVisible)
	ex, _, _ := procGetWindowLongPtr.Call(app.hwnd, signedIndex(gwlExStyle))
	if ok, _, _ := procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&client)), style, 0, ex); ok == 0 {
		return
	}
	candidate := rect{Left: s.ClientX + client.Left, Top: s.ClientY + client.Top,
		Right: s.ClientX + client.Right, Bottom: s.ClientY + client.Bottom}
	if !rectVisibleOnMonitor(candidate) {
		// Do not reuse stale off-monitor coordinates. The default window is
		// already visible, and secondary instances still need a cascade.
		candidate = rect{Left: 170, Top: 120,
			Right:  170 + (candidate.Right - candidate.Left),
			Bottom: 120 + (candidate.Bottom - candidate.Top)}
	}
	if app.instanceIndex > 0 {
		// Preserve the saved layout for the first instance only. Secondary
		// instances are shifted diagonally and never save the temporary offset.
		monitor, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&candidate)), 2)
		if monitor != 0 {
			info := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
			if ok, _, _ := procGetMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); ok != 0 {
				width, height := candidate.Right-candidate.Left, candidate.Bottom-candidate.Top
				candidate.Left, candidate.Top = cascadeWindowLocation(
					candidate.Left, candidate.Top, width, height,
					info.Work.Left, info.Work.Top, info.Work.Right, info.Work.Bottom,
					app.instanceIndex)
				candidate.Right, candidate.Bottom = candidate.Left+width, candidate.Top+height
			}
		}
	}
	procSetWindowPos.Call(app.hwnd, 0, uintptr(candidate.Left), uintptr(candidate.Top), uintptr(candidate.Right-candidate.Left), uintptr(candidate.Bottom-candidate.Top), swpNoZOrder|swpNoActivate)
	if s.WindowStyle != styleNormal {
		changeWindowMode(s.WindowStyle)
	}
}

// resetStoredSettings replaces only application settings and camera records.
// The caller holds the shared save-policy lock. A new launch must keep mode
// persistence enabled; an in-place menu reset suppresses it for that session.
func resetStoredSettings(suppressForSession bool) error {
	path, err := settingsPath()
	if err != nil {
		return err
	}
	if err = writeSavePolicy(filepath.Join(filepath.Dir(path), "save-policy.json"), savePolicy{Enabled: true, Epoch: time.Now().UnixNano()}); err != nil {
		return err
	}
	if err = saveSettings(defaultSettings()); err != nil {
		return fmt.Errorf("reset settings: %w", err)
	}
	if err = resetCameraModes(suppressForSession); err != nil {
		return fmt.Errorf("reset camera modes: %w", err)
	}
	return nil
}

// resetSettingsForNextLaunch writes defaults immediately while leaving the
// currently running camera and window completely unchanged. The on-exit save
// is suppressed only after the write has succeeded. Secondary instances may
// never reset the primary viewer's shared settings.
func resetSettingsForNextLaunch() error {
	if !app.settingsWritable {
		return errors.New("Reset to Defaults is only available in the primary tCamView window")
	}
	if app.resetPending {
		return nil
	}
	return withSavePolicyLock(func() error {
		if err := resetStoredSettings(true); err != nil {
			return err
		}
		app.resetPending = true
		return nil
	})
}

func persistCurrentSettings() {
	if !shouldPersistSettings(app.settingsWritable, app.resetPending, app.settingsSaved, app.clipboardView.Load()) || app.hwnd == 0 {
		return
	}
	err := withSavePolicyLock(func() error {
		p, e := currentSavePolicy()
		if e != nil {
			return e
		}
		if !p.permits(app.saveEpoch) {
			return nil
		}
		s := defaultSettings()
		s.Camera = app.preferredCamera
		// Mirror only committed, verified modes. Never persist a trial resolution.
		for _, d := range app.camDevices {
			if cameraMatchesPreference(d, s.Camera) {
				if m, ok := loadCameraMode(cameraModeDirectory(), d); ok {
					s.Resolution = m
				}
				break
			}
		}
		if s.Resolution.Width == 0 && s.Camera == initialSettings.Camera {
			s.Resolution = initialSettings.Resolution
		}
		var client rect
		procGetClientRect.Call(app.hwnd, uintptr(unsafe.Pointer(&client)))
		pt := point{}
		procClientToScreen.Call(app.hwnd, uintptr(unsafe.Pointer(&pt)))
		s.ClientX, s.ClientY = pt.X, pt.Y
		s.ClientWidth = client.Right - client.Left
		s.ClientHeight = client.Bottom - client.Top
		s.WindowStyle = app.windowMode
		if app.windowMode == styleFullscreen { // never launch into recursive fullscreen OBS feedback
			// oldRect contains the PRE-fullscreen outer HWND, but settings.json
			// stores client-area geometry. Convert with the original window style.
			s.WindowStyle = app.oldMode
			if s.WindowStyle < styleNormal || s.WindowStyle >= styleFullscreen {
				s.WindowStyle = styleNormal
			}
			// Fall back to the previously saved layout only if the old rect is
			// unavailable. A temporary fullscreen session must not reset the layout.
			s.ClientX, s.ClientY = initialSettings.ClientX, initialSettings.ClientY
			s.ClientWidth, s.ClientHeight = initialSettings.ClientWidth, initialSettings.ClientHeight
			old := app.oldRect
			if old.Right > old.Left && old.Bottom > old.Top {
				oldStyle := uintptr(wsPopup)
				if s.WindowStyle == styleNormal {
					oldStyle = wsOverlappedWindow
				}
				exStyle, _, _ := procGetWindowLongPtr.Call(app.hwnd, signedIndex(gwlExStyle))
				frame := rect{} // non-client margins around a zero-sized client rect
				if ok, _, _ := procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&frame)), oldStyle, 0, exStyle); ok != 0 {
					x, y, w, h, valid := restoredClientGeometry(
						old.Left, old.Top, old.Right-old.Left, old.Bottom-old.Top,
						frame.Left, frame.Top, frame.Right, frame.Bottom)
					if valid {
						s.ClientX, s.ClientY = x, y
						s.ClientWidth, s.ClientHeight = w, h
					}
				}
			}
		}
		s.PictureMode = app.pictureMode
		s.ScalingQuality = app.scalingQuality
		s.AlwaysOnTop = app.topmost
		s.Opacity = int(app.alpha)
		s.MinOpacity = app.minOpacityPct
		s.CaptureDelay = app.captureDelaySec
		s.DelayedCaptureSource = app.delayedCaptureSource
		s.ZoomLimit = app.zoomLimit
		s.Crop = app.crop
		s.FlipH, s.FlipV = app.horizontalFlip, app.verticalFlip
		if err := saveSettings(s); err != nil {
			return err
		}
		app.settingsSaved = true
		return nil
	})
	if err != nil {
		log.Printf("SAVE SETTINGS FAILED: %v", err)
	}
}
