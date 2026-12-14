//go:build windows

package main

import (
	"fmt"
	"log"
	"runtime"
	"time"
	"unsafe"
)

var (
	procMonitorFromWindow   = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfo      = user32.NewProc("GetMonitorInfoW")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procIsIconic            = user32.NewProc("IsIconic")
	procIsWindowVisible     = user32.NewProc("IsWindowVisible")
)

type monitorInfo struct {
	Size          uint32
	Monitor, Work rect
	Flags         uint32
}

func windowBounds() (r rect) { procGetWindowRect.Call(app.hwnd, uintptr(unsafe.Pointer(&r))); return }
func resizeWindow(delta int) {
	if app.windowMode == styleFullscreen {
		return
	}
	r := windowBounds()
	w, h := int(r.Right-r.Left), int(r.Bottom-r.Top)
	if w < 1 || h < 1 {
		return
	}
	nw := w + delta
	if nw < 120 {
		nw = 120
	}
	if nw > 4000 {
		nw = 4000
	}
	nh := h * nw / w
	if nh < 90 {
		nh = 90
	}
	if nh > 3000 {
		nh = 3000
	}
	procSetWindowPos.Call(app.hwnd, 0, 0, 0, uintptr(nw), uintptr(nh), swpNoMove|swpNoZOrder|swpNoActivate)
	applyRegion()
	requestPaint()
}

// Change window styles while preserving the visible video area, not the outer frame.
// Remove any existing shaped window region before fullscreen transitions,
// then repaint the expanded or restored area.
func changeWindowMode(mode int) {
	if mode == app.windowMode {
		// F works as a toggle. Other style shortcuts remain idempotent.
		if mode != styleFullscreen {
			return
		}
		mode = app.oldMode
		if mode == styleFullscreen {
			mode = styleNormal
		}
	}
	cancelFullscreenTopmostRestore()
	endMouseResize()
	previous := app.windowMode
	if mode == styleFullscreen || previous == styleFullscreen {
		log.Printf("window mode: %d -> %d", previous, mode)
	}
	wasFullscreen := previous == styleFullscreen
	enteringFullscreen := mode == styleFullscreen

	var client rect
	procGetClientRect.Call(app.hwnd, uintptr(unsafe.Pointer(&client)))
	topLeft := point{X: client.Left, Y: client.Top}
	procClientToScreen.Call(app.hwnd, uintptr(unsafe.Pointer(&topLeft)))
	cw, ch := client.Right-client.Left, client.Bottom-client.Top

	// Query the target monitor BEFORE changing the style. If an API call
	// fails, preserve the current window rather than silently doing nothing.
	var target rect
	if enteringFullscreen {
		monitor, _, err := procMonitorFromWindow.Call(app.hwnd, 2) // MONITOR_DEFAULTTONEAREST
		if monitor == 0 {
			setStatus(fmt.Sprintf("Fullscreen: MonitorFromWindow failed: %v", err))
			return
		}
		info := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
		ok, _, err := procGetMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info)))
		if ok == 0 || info.Monitor.Right <= info.Monitor.Left || info.Monitor.Bottom <= info.Monitor.Top {
			setStatus(fmt.Sprintf("Fullscreen: GetMonitorInfo failed: %v", err))
			return
		}
		target = info.Monitor
		app.oldRect = windowBounds()
		app.oldMode = previous
	}

	// An old ellipse/rounded region must never clip the fullscreen surface.
	// Removing it first also fixes some Windows 11 monitor/DPI transitions.
	if enteringFullscreen || wasFullscreen {
		if hasWindowRegion {
			procSetWindowRgn.Call(app.hwnd, 0, 1)
			hasWindowRegion = false
		}
	}
	app.windowMode = mode
	style := uintptr(wsPopup)
	if mode == styleNormal {
		style = wsOverlappedWindow
	}
	if app.firstWindowShown {
		style |= wsVisible
	}
	procSetWindowLongPtr.Call(app.hwnd, signedIndex(gwlStyle), style)

	var x, y, w, h int32
	flags := uintptr(swpNoZOrder | swpFrameChanged)
	if enteringFullscreen {
		x, y = target.Left, target.Top
		w, h = target.Right-target.Left, target.Bottom-target.Top
		flags |= swpShowWindow
	} else if wasFullscreen && app.oldRect.Right > app.oldRect.Left && app.oldRect.Bottom > app.oldRect.Top {
		x, y = app.oldRect.Left, app.oldRect.Top
		w, h = app.oldRect.Right-app.oldRect.Left, app.oldRect.Bottom-app.oldRect.Top
	} else if cw > 0 && ch > 0 {
		desired := rect{Left: 0, Top: 0, Right: cw, Bottom: ch}
		exStyle, _, _ := procGetWindowLongPtr.Call(app.hwnd, signedIndex(gwlExStyle))
		if ok, _, _ := procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&desired)), style, 0, exStyle); ok != 0 {
			x, y = topLeft.X+desired.Left, topLeft.Y+desired.Top
			w, h = desired.Right-desired.Left, desired.Bottom-desired.Top
		}
	}
	if w > 0 && h > 0 {
		ok, _, err := procSetWindowPos.Call(app.hwnd, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(h), flags)
		if ok == 0 {
			setStatus(fmt.Sprintf("Window mode change failed: SetWindowPos: %v", err))
			// Do not leave the logical mode out of sync with the actual HWND.
			app.windowMode = previous
			oldStyle := uintptr(wsPopup | wsVisible)
			if previous == styleNormal {
				oldStyle = wsOverlappedWindow | wsVisible
			}
			procSetWindowLongPtr.Call(app.hwnd, signedIndex(gwlStyle), oldStyle)
			procSetWindowPos.Call(app.hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpFrameChanged)
		}
	} else {
		procSetWindowPos.Call(app.hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpFrameChanged)
	}
	applyRegion()
	// Restore the requested Z-order now, then allow the shell to finish
	// its asynchronous fullscreen/taskbar transition before reasserting it.
	if wasFullscreen && app.windowMode != styleFullscreen && app.topmost {
		restoreFullscreenTopmost(false)
		startFullscreenTopmostRestore()
	}
	procInvalidateRect.Call(app.hwnd, 0, 0)
	procUpdateWindow.Call(app.hwnd)
	if enteringFullscreen || wasFullscreen {
		actual := windowBounds()
		log.Printf("window mode applied: mode=%d requested=%d,%d %dx%d actual=%d,%d %dx%d", app.windowMode,
			x, y, w, h, actual.Left, actual.Top, actual.Right-actual.Left, actual.Bottom-actual.Top)
	}
	requestPaint()
}

// GUI thread only. Reassert topmost once after the fullscreen-exit transition;
// never run a permanent topmost watchdog or modify the taskbar itself.
var fullscreenTopmostRestore struct {
	bounds       rect
	due, expires time.Time
}

func restoreFullscreenTopmost(reset bool) {
	flags := uintptr(swpNoMove | swpNoSize | swpNoActivate)
	if reset {
		// Re-enter the topmost group even if Windows retained WS_EX_TOPMOST
		// but reordered the shell window above us. Always attempt promotion.
		if ok, _, err := procSetWindowPos.Call(app.hwnd, ^uintptr(1), 0, 0, 0, 0, flags); ok == 0 {
			log.Printf("fullscreen restore: clear topmost failed: %v", err)
		}
	}
	if ok, _, err := procSetWindowPos.Call(app.hwnd, ^uintptr(0), 0, 0, 0, 0, flags); ok == 0 {
		log.Printf("fullscreen restore: set topmost failed: %v", err)
	} else if debugEnabled {
		ex, _, _ := procGetWindowLongPtr.Call(app.hwnd, signedIndex(gwlExStyle))
		log.Printf("fullscreen restore: topmost reapplied reset=%t exstyle=%#x", reset, ex)
	}
}

func cancelFullscreenTopmostRestore() {
	if !fullscreenTopmostRestore.due.IsZero() && app.hwnd != 0 {
		procKillTimer.Call(app.hwnd, fullRestoreTimerID)
	}
	fullscreenTopmostRestore.due = time.Time{}
}

func scheduleFullscreenTopmostRestore(delayMS uintptr) {
	fullscreenTopmostRestore.due = time.Now().Add(time.Duration(delayMS) * time.Millisecond)
	if ok, _, err := procSetTimer.Call(app.hwnd, fullRestoreTimerID, delayMS, 0); ok == 0 {
		log.Printf("fullscreen restore: SetTimer failed: %v", err)
		cancelFullscreenTopmostRestore()
	}
}

func startFullscreenTopmostRestore() {
	fullscreenTopmostRestore.bounds = windowBounds()
	fullscreenTopmostRestore.expires = time.Now().Add(1600 * time.Millisecond)
	// USER_TIMER_MINIMUM is 10 ms; defer until the GUI message loop resumes.
	scheduleFullscreenTopmostRestore(10)
}

func updateFullscreenTopmostRestore() {
	p := &fullscreenTopmostRestore
	if p.due.IsZero() || time.Now().Before(p.due) {
		return // stale WM_TIMER or an early timer message
	}
	procKillTimer.Call(app.hwnd, fullRestoreTimerID)
	if app.closing.Load() || !app.topmost || app.windowMode == styleFullscreen ||
		time.Now().After(p.expires) || windowBounds() != p.bounds {
		cancelFullscreenTopmostRestore()
		return
	}
	foreground, _, _ := procGetForegroundWindow.Call()
	minimized, _, _ := procIsIconic.Call(app.hwnd)
	visible, _, _ := procIsWindowVisible.Call(app.hwnd)
	if foreground != app.hwnd || minimized != 0 || visible == 0 {
		// Respect a user switching to another window or minimizing the viewer.
		if debugEnabled {
			log.Printf("fullscreen restore: deferred restore cancelled (inactive/hidden/minimized)")
		}
		cancelFullscreenTopmostRestore()
		return
	}
	restoreFullscreenTopmost(true)
	cancelFullscreenTopmostRestore()
}

var hasWindowRegion bool // GUI thread only

func applyRegion() {
	if app.hwnd == 0 {
		return
	}
	mode := app.windowMode
	if mode != styleEllipse && mode != styleRounded {
		// Avoid redundant window-region resets on every WM_SIZE of a normal
		// window. They can cause repaint artifacts during live resizing.
		if hasWindowRegion {
			procSetWindowRgn.Call(app.hwnd, 0, 1)
			hasWindowRegion = false
		}
		return
	}
	r := windowBounds()
	w, h := r.Right-r.Left, r.Bottom-r.Top
	if w <= 0 || h <= 0 {
		return
	}
	var region uintptr
	if mode == styleEllipse {
		// Preserve the current width and height: an ellipse, NOT a forced circle.
		region, _, _ = procCreateEllipticRgn.Call(0, 0, uintptr(w), uintptr(h))
	} else {
		radius := w
		if h < radius {
			radius = h
		}
		radius /= 4
		region, _, _ = procCreateRoundRectRgn.Call(0, 0, uintptr(w), uintptr(h), uintptr(radius), uintptr(radius))
	}
	if region != 0 {
		if ok, _, _ := procSetWindowRgn.Call(app.hwnd, region, 1); ok == 0 {
			procDeleteObject.Call(region)
		} else {
			hasWindowRegion = true // Windows now owns this HRGN
		}
	}
}
func toggleTopmost() {
	cancelFullscreenTopmostRestore()
	app.topmost = !app.topmost
	after := ^uintptr(1)
	if app.topmost {
		after = ^uintptr(0)
	}
	procSetWindowPos.Call(app.hwnd, after, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
}

var opacityMenuPercents = [...]int{1, 10, 20, 40, 60, 80, 100}

func setOpacity(n int) {
	n = clampOpacity(n, app.minOpacityPct)
	if int(app.alpha) == n {
		return
	}
	ex, _, _ := procGetWindowLongPtr.Call(app.hwnd, signedIndex(gwlExStyle))
	if n == 255 {
		ex &^= wsExLayered
		procSetWindowLongPtr.Call(app.hwnd, signedIndex(gwlExStyle), ex)
		procSetWindowPos.Call(app.hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)
	} else {
		if ex&wsExLayered == 0 {
			procSetWindowLongPtr.Call(app.hwnd, signedIndex(gwlExStyle), ex|wsExLayered)
			procSetWindowPos.Call(app.hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)
		}
		procSetLayeredWindowAttributes.Call(app.hwnd, 0, uintptr(n), lwaAlpha)
	}
	app.alpha = uint8(n)
}
func onMenu(id int) {
	if app.closing.Load() {
		return
	}
	switch {
	case id >= cmdCameraBase && id < cmdCameraBase+len(app.camNames):
		index := id - cmdCameraBase
		// Do not close the currently streaming camera if the requested
		// physical device is already reserved by another tCamView window.
		// Explicit OBS software-camera sharing remains available.
		if index >= 0 && index < len(app.camDevices) {
			device := app.camDevices[index]
			if index != app.selected && manualCameraBlocked(device, isCameraReservedByOther(device, nil)) {
				log.Printf("CAMERA IN USE: menu=%d device=%q (UI preflight)", index+1, device.name)
				notifyError(fmt.Errorf("%s is already used by another tCamView window.\n\nThe current camera has not been changed.", device.name))
				return
			}
			if index == app.selected && !app.connectionLost.Load() {
				return // selecting the current working camera is a no-op
			}
		}
		app.clipboardView.Store(false)
		app.pendingUserCamera = index
		submit(cameraCmd{kind: cmdOpen, index: index, formatIndex: -1})
	case id >= cmdFormatBase && id < cmdFormatBase+len(app.menuFormats):
		format := app.menuFormats[id-cmdFormatBase]
		if app.menuFormatDeviceKey == "" || app.selected < 0 || app.selected >= len(app.camDevices) || cameraReservationName(app.camDevices[app.selected]) != app.menuFormatDeviceKey {
			notifyError(fmt.Errorf("Camera changed while the menu was open; open Video Resolutions again"))
			return
		}
		app.clipboardView.Store(false)
		submit(cameraCmd{kind: cmdFormat, formatIndex: format.NativeIndex, deviceKey: app.menuFormatDeviceKey, mode: format})
	case id >= cmdOpacityBase && id < cmdOpacityBase+len(opacityMenuPercents):
		setOpacity(opacityAlpha(opacityMenuPercents[id-cmdOpacityBase]))
	case id >= cmdSizeZoom && id <= cmdSizeAlt:
		setCurrentPictureMode(id - cmdSizeZoom)
		updateWindowTitle()
		requestPaint()
	case id >= cmdStyleNormal && id <= cmdStyleFull:
		changeWindowMode(id - cmdStyleNormal)
	case id == cmdReconnectCamera || id == cmdResetCameraDevice:
		if app.selected < 0 || app.selected >= len(app.camDevices) {
			return
		}
		dev := app.camDevices[app.selected]
		kind := cmdReconnect
		if id == cmdResetCameraDevice {
			kind = cmdDeviceReset
			if _, ok := usbCaptureInstanceID(dev.id); !ok {
				return
			}
			msg := strPtr("Restart only this USB camera? Other tCamView windows are not targeted. Windows may request administrator approval.")
			title := strPtr("Reset Camera Device")
			r, _, _ := procMessageBox.Call(app.hwnd, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 0x24)
			if r != 6 {
				return
			}
		}
		submit(cameraCmd{kind: kind, deviceKey: cameraReservationName(dev)})
	case id == cmdRefreshVideoFormats:
		submit(cameraCmd{kind: cmdRefreshFormats, deviceKey: app.menuFormatDeviceKey})
	case id == cmdRefresh:
		app.clipboardView.Store(false)
		submit(cameraCmd{kind: cmdRescan})
	case id == cmdTopmost:
		toggleTopmost()
	case id == cmdFlipH:
		app.horizontalFlip = !app.horizontalFlip
		requestPaint()
	case id == cmdFlipV:
		app.verticalFlip = !app.verticalFlip
		requestPaint()
	case id == cmdCopyCamera:
		if err := copyCameraToClipboard(); err != nil {
			notifyError(err)
		}
	case id == cmdPaste:
		if err := pasteClipboard(); err != nil {
			notifyError(err)
		}
	case id == cmdCopyScreen:
		if !app.screenCaptureDue.IsZero() || app.delayedScreenPending {
			return
		}
		scheduleScreenCapture(menuCaptureDelay, false)
	case id == cmdCopyDelayed:
		startCountdown()
	case id == cmdResumeCamera:
		if app.clipboardView.Load() {
			// If the machine slept during clipboard preview, Space should do
			// the recovery rescan itself, without another timer reopening it.
			procKillTimer.Call(app.hwnd, wakeRecoveryTimerID)
			procKillTimer.Call(app.hwnd, deviceRecoveryTimerID)
			app.wakeRecoveryPending = false
			app.clipboardView.Store(false)
			submit(cameraCmd{kind: cmdResume})
		}
	case id == cmdZoomIn:
		app.frameMu.Lock()
		width := app.width
		app.frameMu.Unlock()
		cap := 4000
		if width > 0 {
			cap = maxCropForZoom(width, app.zoomLimit)
		}
		if app.crop < cap {
			app.crop += 5
			if app.crop > cap {
				app.crop = cap
			}
			requestPaint()
		}
	case id == cmdZoomOut:
		if app.crop > 0 {
			app.crop -= 5
			requestPaint()
		}
	case id == cmdGrow:
		resizeWindow(5)
	case id == cmdShrink:
		resizeWindow(-5)
	case id == cmdMinimize:
		cancelFullscreenTopmostRestore()
		procShowWindow.Call(app.hwnd, swMinimize)
	case id == cmdAbout:
		msg := strPtr("tCamView " + appVersion + "\n\nCopyright © 2020–2026 Sung Deuk Kim\nLicensed under the GNU GPLv3.\n\nhttps://github.com/augamvio/tCamView")
		title := strPtr("About tCamView")
		procMessageBox.Call(app.hwnd, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 0x40)
		runtime.KeepAlive(msg)
		runtime.KeepAlive(title)
	case id >= cmdDelay3 && id <= cmdDelay10:
		app.captureDelaySec = map[int]int{cmdDelay3: 3, cmdDelay5: 5, cmdDelay10: 10}[id]
	case id == cmdDelayedImage:
		app.delayedCaptureSource = captureSourceImage
	case id == cmdDelayedScreen:
		app.delayedCaptureSource = captureSourceScreen
	case id >= cmdScalingFast && id <= cmdScalingHigh:
		app.scalingQuality = [...]scalingQuality{scalingFast, scalingModerate, scalingHigh}[id-cmdScalingFast]
		requestPaint()
	case id >= cmdMinOpacity1 && id <= cmdMinOpacity30:
		app.minOpacityPct = map[int]int{cmdMinOpacity1: 1, cmdMinOpacity10: 10, cmdMinOpacity20: 20, cmdMinOpacity30: 30}[id]
		setOpacity(int(app.alpha))
	case id >= cmdZoomLimit3 && id <= cmdZoomLimit10:
		app.zoomLimit = map[int]int{cmdZoomLimit3: 3, cmdZoomLimit5: 5, cmdZoomLimit10: 10}[id]
		app.frameMu.Lock()
		width := app.width
		app.frameMu.Unlock()
		if width > 0 {
			cap := maxCropForZoom(width, app.zoomLimit)
			if app.crop > cap {
				app.crop = cap
			}
		}
		requestPaint()
	case id == cmdSaveOnExit:
		if app.settingsWritable && !app.resetPending {
			if err := toggleSavePolicy(); err != nil {
				notifyError(err)
			}
		}
	case id == cmdResetDefaults:
		if !app.settingsWritable || app.resetPending {
			return
		}
		// MB_YESNO | MB_ICONWARNING | MB_DEFBUTTON2: No is the default.
		question := strPtr("Restore all saved settings to their defaults?\n\nThis includes the camera, resolution, window position and size, appearance, and preferences.\n\nThe current window will not change. Defaults take effect the next time tCamView starts.")
		caption := strPtr("Reset to Defaults - tCamView")
		choice, _, _ := procMessageBox.Call(app.hwnd, uintptr(unsafe.Pointer(question)), uintptr(unsafe.Pointer(caption)), 0x00000134)
		runtime.KeepAlive(question)
		runtime.KeepAlive(caption)
		if choice != 6 { // IDYES
			return
		}
		if err := resetSettingsForNextLaunch(); err != nil {
			notifyError(err)
		}
	case id == cmdExit:
		shutdownUI()
	}
}
func notifyError(err error) {
	msg := strPtr(err.Error())
	title := strPtr("tCamView")
	procMessageBox.Call(app.hwnd, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 0x30)
	runtime.KeepAlive(msg)
	runtime.KeepAlive(title)
}
func onKey(key uintptr) {
	switch key {
	case 'N', 0x1B:
		onMenu(cmdStyleNormal)
	case 'E':
		onMenu(cmdStyleEllipse)
	case 'R':
		onMenu(cmdStyleRectangle)
	case 'W':
		onMenu(cmdStyleRounded)
	case 'F':
		onMenu(cmdStyleFull)
	case 'Z':
		onMenu(cmdSizeZoom)
	case 'X':
		onMenu(cmdSizeStretch)
	case 'C':
		onMenu(cmdSizeCenter)
	case 'A':
		onMenu(cmdSizeAlt)
	case 'H':
		onMenu(cmdFlipH)
	case 'V':
		onMenu(cmdFlipV)
	case 'T':
		onMenu(cmdTopmost)
	case 'L':
		onMenu(cmdMinimize)
	case 'Q':
		onMenu(cmdExit)
	case 'I':
		onMenu(cmdCopyCamera)
	case 'G':
		onMenu(cmdPaste)
	case 'S':
		copyScreenFromKeyboard()
	case 'D':
		onMenu(cmdCopyDelayed)
	case 'P':
		onMenu(cmdGrow)
	case 'M':
		onMenu(cmdShrink)
	case ' ':
		onMenu(cmdResumeCamera)
	case 0x21:
		onMenu(cmdZoomIn) // PageUp
	case 0x22:
		onMenu(cmdZoomOut) // PageDown
	case 0x26:
		setOpacity(int(app.alpha) + 5)
	case 0x28:
		setOpacity(int(app.alpha) - 5)
	case 0x27:
		setOpacity(255)
	case 0x25:
		setOpacity(opacityAlpha(app.minOpacityPct))
	}
}
func showMenu() {
	if app.closing.Load() || app.popupMenuActive {
		return
	}
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	submenu := func(parent uintptr, label string) uintptr {
		child, _, _ := procCreatePopupMenu.Call()
		p := strPtr(label)
		procAppendMenu.Call(parent, mfPopup, child, uintptr(unsafe.Pointer(p)))
		runtime.KeepAlive(p)
		return child
	}
	add := func(parent uintptr, id int, label string, check bool) {
		flag := uintptr(mfString)
		if check {
			flag |= mfChecked
		}
		p := strPtr(label)
		procAppendMenu.Call(parent, flag, uintptr(id), uintptr(unsafe.Pointer(p)))
		runtime.KeepAlive(p)
	}
	info := func(parent uintptr, label string) {
		p := strPtr(label)
		procAppendMenu.Call(parent, mfString|mfGrayed, 0, uintptr(unsafe.Pointer(p)))
		runtime.KeepAlive(p)
	}
	sep := func(parent uintptr) { procAppendMenu.Call(parent, mfSeparator, 0, 0) }
	cam := submenu(menu, "Video Capture Devices")
	for i, name := range app.camNames {
		add(cam, cmdCameraBase+i, fmt.Sprintf("%d: %s", i+1, name), i == app.selected)
	}
	if len(app.camNames) == 0 {
		info(cam, "No cameras found")
	}
	sep(cam)
	add(cam, cmdRefresh, "Rescan cameras", false)
	if app.selected >= 0 && app.selected < len(app.camDevices) {
		troubleshooting := submenu(cam, "Troubleshooting")
		add(troubleshooting, cmdReconnectCamera, "Reconnect Camera", false)
		if _, ok := usbCaptureInstanceID(app.camDevices[app.selected].id); ok {
			add(troubleshooting, cmdResetCameraDevice, "Reset Camera Device...", false)
		}
	}
	fm := submenu(menu, "Video Resolutions")
	app.menuFormatDeviceKey = ""
	if app.selected >= 0 && app.selected < len(app.camDevices) {
		app.menuFormatDeviceKey = cameraReservationName(app.camDevices[app.selected])
	}
	selectedDShow := app.selected >= 0 && app.selected < len(app.camDevices) && app.camDevices[app.selected].directShow
	if selectedDShow {
		// Resolution -> advertised FPS / subtype combinations. Native indices
		// are bound to this popup snapshot, not to sorted display positions.
		app.menuFormats = nil
		for _, group := range groupVideoModes(app.formats, app.selectedFormat) {
			label := fmt.Sprintf("%d x %d", group.Width, group.Height)
			for _, f := range group.Modes {
				if f.NativeIndex == app.selectedFormat {
					label += " (current)"
					break
				}
			}
			child := submenu(fm, label)
			for _, f := range group.Modes {
				id := cmdFormatBase + len(app.menuFormats)
				app.menuFormats = append(app.menuFormats, f)
				add(child, id, modeLeafLabel(f), f.NativeIndex == app.selectedFormat)
			}
		}
		if len(app.menuFormats) == 0 {
			info(fm, "Video formats temporarily unavailable")
			r := app.activeResolution
			if r.Width > 0 {
				info(fm, fmt.Sprintf("Current: %d x %d @ %.1f fps", r.Width, r.Height, r.FPS))
			}
		}

		sep(fm)
		add(fm, cmdRefreshVideoFormats, "Refresh Video Formats", false)
	} else {
		// One representative native mode per resolution. Preserve the full
		// source list internally and bind commands to this menu snapshot.
		app.menuFormats = representativeFormats(app.formats)
		activeVisible := false
		for _, f := range app.menuFormats {
			if f.NativeIndex == app.selectedFormat {
				activeVisible = true
				break
			}
		}
		if !activeVisible {
			for _, f := range app.formats {
				if f.NativeIndex == app.selectedFormat {
					info(fm, "Current: "+f.String())
					sep(fm)
					break
				}
			}
		}
		for i, f := range app.menuFormats {
			add(fm, cmdFormatBase+i, f.String(), f.NativeIndex == app.selectedFormat)
		}
		if len(app.menuFormats) == 0 {
			info(fm, "No available resolution")
		}
	}
	sep(menu)
	pm := submenu(menu, "Picture Size Mode")
	mode := currentPictureMode()
	add(pm, cmdSizeZoom, "Zoom  [Z]", mode == pictureZoom)
	add(pm, cmdSizeStretch, "Stretch  [X]", mode == pictureStretch)
	add(pm, cmdSizeCenter, "Center  [C]", mode == pictureCenter)
	add(pm, cmdSizeAlt, "Alt.Stretch  [A]", mode == pictureAltStretch)
	wm := submenu(menu, "Window Styles")
	add(wm, cmdStyleNormal, "Normal border  [N / Esc]", app.windowMode == styleNormal)
	add(wm, cmdStyleEllipse, "Borderless ellipse  [E]", app.windowMode == styleEllipse)
	add(wm, cmdStyleRectangle, "Borderless rectangle  [R]", app.windowMode == styleRectangle)
	add(wm, cmdStyleRounded, "Rounded rectangle  [W]", app.windowMode == styleRounded)
	add(wm, cmdStyleFull, "Full screen  [F]", app.windowMode == styleFullscreen)
	flips := submenu(menu, "Image Flipping")
	add(flips, cmdFlipH, "Horizontal flip  [H]", app.horizontalFlip)
	add(flips, cmdFlipV, "Vertical flip  [V]", app.verticalFlip)
	opacity := submenu(menu, "Opacity Control")
	for i, pct := range opacityMenuPercents {
		if pct < app.minOpacityPct {
			continue
		}
		alpha := opacityAlpha(pct)
		add(opacity, cmdOpacityBase+i, fmt.Sprintf("%d%%", pct), int(app.alpha) == alpha)
	}
	add(menu, cmdTopmost, "Always on Top  [T]", app.topmost)
	sep(menu)
	clip := submenu(menu, "Clipboard")
	add(clip, cmdCopyCamera, "Copy current image  [I / Ctrl+C]", false)
	add(clip, cmdPaste, "Show clipboard image  [G / Ctrl+V]", false)
	add(clip, cmdCopyScreen, "Copy visible screen area  [S]", false)
	add(clip, cmdCopyDelayed, fmt.Sprintf("Delayed capture (%ds)  [D]", app.captureDelaySec), false)
	add(clip, cmdResumeCamera, "Resume camera  [Space]", false)
	zoom := submenu(menu, "Crop / Window Size")
	add(zoom, cmdZoomIn, "Crop / zoom in  [Page Up]", false)
	add(zoom, cmdZoomOut, "Crop / zoom out  [Page Down]", false)
	sep(zoom)
	add(zoom, cmdGrow, "Increase window size  [P]", false)
	add(zoom, cmdShrink, "Decrease window size  [M]", false)
	options := submenu(menu, "Preferences")
	policy, policyErr := currentSavePolicy()
	if app.settingsWritable && !app.resetPending && policyErr == nil {
		add(options, cmdSaveOnExit, "Save settings on exit", policy.Enabled)
	} else {
		flags := uintptr(mfString | mfGrayed)
		if policyErr == nil && policy.Enabled {
			flags |= mfChecked
		}
		label := strPtr("Save settings on exit (primary window only)")
		if policyErr != nil {
			label = strPtr("Save settings on exit (policy unavailable)")
		}
		procAppendMenu.Call(options, flags, uintptr(cmdSaveOnExit), uintptr(unsafe.Pointer(label)))
		runtime.KeepAlive(label)
	}
	sep(options)
	delay := submenu(options, "Capture delay")
	for _, v := range []struct{ value, id int }{{3, cmdDelay3}, {5, cmdDelay5}, {10, cmdDelay10}} {
		add(delay, v.id, fmt.Sprintf("%d seconds", v.value), app.captureDelaySec == v.value)
	}
	source := submenu(options, "Delayed capture source")
	add(source, cmdDelayedImage, "Camera image", app.delayedCaptureSource != captureSourceScreen)
	add(source, cmdDelayedScreen, "Screen", app.delayedCaptureSource == captureSourceScreen)
	quality := submenu(options, "Scaling quality")
	q := normalizeScalingQuality(app.scalingQuality)
	add(quality, cmdScalingFast, "Fast", q == scalingFast)
	add(quality, cmdScalingModerate, "Moderate", q == scalingModerate)
	add(quality, cmdScalingHigh, "High", q == scalingHigh)
	minimum := submenu(options, "Minimum opacity")
	for _, v := range []struct{ value, id int }{{1, cmdMinOpacity1}, {10, cmdMinOpacity10}, {20, cmdMinOpacity20}, {30, cmdMinOpacity30}} {
		add(minimum, v.id, fmt.Sprintf("%d%%", v.value), app.minOpacityPct == v.value)
	}
	limits := submenu(options, "Maximum crop zoom")
	for _, v := range []struct{ value, id int }{{3, cmdZoomLimit3}, {5, cmdZoomLimit5}, {10, cmdZoomLimit10}} {
		add(limits, v.id, fmt.Sprintf("%dx", v.value), app.zoomLimit == v.value)
	}
	sep(options)
	if app.resetPending {
		info(options, "Defaults will apply on next launch")
	} else if app.settingsWritable {
		add(options, cmdResetDefaults, "Reset to Defaults...", false)
	} else {
		// A secondary instance must not overwrite the primary viewer's defaults.
		label := strPtr("Reset to Defaults... (primary window only)")
		procAppendMenu.Call(options, mfString|mfGrayed, uintptr(cmdResetDefaults), uintptr(unsafe.Pointer(label)))
		runtime.KeepAlive(label)
	}
	sep(menu)
	add(menu, cmdMinimize, "Minimize  [L]", false)
	add(menu, cmdAbout, "About...", false)
	add(menu, cmdExit, "Quit  [Q]", false)
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(app.hwnd)
	app.popupMenuActive = true
	chosen, _, _ := procTrackPopupMenu.Call(menu, tpmReturnCmd|tpmRightButton, uintptr(pt.X), uintptr(pt.Y), 0, app.hwnd, 0)
	procDestroyMenu.Call(menu)
	app.popupMenuActive = false
	app.popupMenuSettledAt = time.Now().Add(menuCaptureDelay)
	if chosen != 0 {
		onMenu(int(chosen))
	}
}

// Screen capture must not run inside TrackPopupMenu's nested message loop.
// The deadline is checked again on WM_TIMER, including after a reopened menu.
func scheduleScreenCapture(delay time.Duration, delayed bool) {
	app.screenCaptureDue = time.Now().Add(delay)
	app.delayedScreenPending = delayed
	if ok, _, _ := procSetTimer.Call(app.hwnd, screenCaptureTimerID, uintptr(delay/time.Millisecond), 0); ok == 0 {
		app.screenCaptureDue = time.Time{}
		app.delayedScreenPending = false
		procKillTimer.Call(app.hwnd, screenCaptureTimerID)
		notifyError(fmt.Errorf("Screen capture timer failed"))
	}
}

func copyScreenFromKeyboard() {
	if app.closing.Load() || !app.screenCaptureDue.IsZero() || app.delayedScreenPending {
		return
	}
	if app.popupMenuActive || time.Now().Before(app.popupMenuSettledAt) {
		scheduleScreenCapture(menuCaptureDelay, false)
		return
	}
	if err := copyScreenToClipboard(); err != nil {
		notifyError(err)
	}
}

// Countdown runs on the GUI message loop so it cannot race window destruction.
// Show the configured seconds; image capture uses the frame buffer, while
// screen capture clears visual effects and waits for the compositor.
func startCountdown() {
	if !app.countdownUntil.IsZero() || !app.screenCaptureDue.IsZero() || app.delayedScreenPending || app.closing.Load() {
		return
	}
	app.countdownSource = normalizeCaptureSource(app.delayedCaptureSource)
	app.countdownUntil = time.Now().Add(time.Duration(app.captureDelaySec) * time.Second)
	app.countdownNumber = app.captureDelaySec
	if ok, _, _ := procSetTimer.Call(app.hwnd, countdownTimerID, 80, 0); ok == 0 {
		app.countdownUntil = time.Time{}
		app.countdownNumber = 0
		notifyError(fmt.Errorf("SetTimer failed"))
		return
	}
	requestPaint()
}

func updateCountdown() {
	if app.countdownUntil.IsZero() {
		return
	}
	remaining := time.Until(app.countdownUntil)
	if remaining <= 0 {
		procKillTimer.Call(app.hwnd, countdownTimerID)
		app.countdownUntil = time.Time{}
		app.countdownNumber = 0
		requestPaint()
		if app.countdownSource == captureSourceScreen {
			// Clear both visual effects before copying the composited screen.
			app.captureFlashUntil = time.Time{}
			procKillTimer.Call(app.hwnd, captureFlashTimerID)
			procInvalidateRect.Call(app.hwnd, 0, 0)
			procUpdateWindow.Call(app.hwnd)
			// Keep the existing delayed-screen settling interval.
			scheduleScreenCapture(delayedScreenCaptureDelay, true)
			return
		}
		if err := copyCameraToClipboard(); err != nil {
			notifyError(err)
		} else {
			startCaptureFlash() // UI-only feedback after clipboard copy succeeded
		}
		return
	}
	n := int((remaining + time.Second - 1) / time.Second)
	if n < 1 {
		n = 1
	}
	if n > app.captureDelaySec {
		n = app.captureDelaySec
	}
	if n != app.countdownNumber {
		app.countdownNumber = n
		requestPaint()
	}
}

// A brief capture acknowledgement: an unobtrusive 200 ms outline. It is
// rendered *after* the camera-to-clipboard operation, so no flash is copied.
func startCaptureFlash() {
	if app.delayedScreenPending {
		return
	}
	app.captureFlashUntil = time.Now().Add(200 * time.Millisecond)
	if ok, _, _ := procSetTimer.Call(app.hwnd, captureFlashTimerID, 40, 0); ok == 0 {
		app.captureFlashUntil = time.Time{}
		return
	}
	requestPaint()
}
func updateCaptureFlash() {
	if app.captureFlashUntil.IsZero() {
		return
	}
	if !time.Now().Before(app.captureFlashUntil) {
		procKillTimer.Call(app.hwnd, captureFlashTimerID)
		app.captureFlashUntil = time.Time{}
	}
	requestPaint()
}

// Do not leave a scheduled capture active during normal shutdown.
func cancelDelayedCapture() {
	procKillTimer.Call(app.hwnd, countdownTimerID)
	procKillTimer.Call(app.hwnd, screenCaptureTimerID)
	app.countdownUntil = time.Time{}
	app.countdownNumber = 0
	app.delayedScreenPending = false
	app.screenCaptureDue = time.Time{}
}
