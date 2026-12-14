//go:build windows

// tCamView 2.0.1: Win32 GUI + DirectShow only, CGO-free.
package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	wsOverlappedWindow           = 0x00CF0000
	wsPopup                      = 0x80000000
	wsVisible                    = 0x10000000
	wsExLayered                  = 0x00080000
	gwlStyle               int32 = -16
	gwlExStyle             int32 = -20
	swShow                       = 5
	swMinimize                   = 6
	swpNoSize                    = 0x0001
	swpNoMove                    = 0x0002
	swpNoZOrder                  = 0x0004
	swpNoActivate                = 0x0010
	swpFrameChanged              = 0x0020
	swpShowWindow                = 0x0040
	lwaAlpha                     = 0x0002
	wmDestroy                    = 0x0002
	wmSize                       = 0x0005
	wmClose                      = 0x0010
	wmPaint                      = 0x000F
	wmEraseBkgnd                 = 0x0014
	wmPowerBroadcast             = 0x0218
	wmDeviceChange               = 0x0219
	pbtAPMSuspend                = 0x0004
	pbtAPMResumeCritical         = 0x0006
	pbtAPMResumeSuspend          = 0x0007
	pbtAPMResumeAutomatic        = 0x0012
	dbtDevnodesChanged           = 0x0007
	wmKeyDown                    = 0x0100
	wmCommand                    = 0x0111
	wmContextMenu                = 0x007B
	wmNCHitTest                  = 0x0084
	wmNCRButtonUp                = 0x00A5
	wmAppFrame                   = 0x8001
	wmAppStatus                  = 0x8002
	wmAppCameraWarning           = 0x8008
	wmAppCameraNotice            = 0x8009
	wmAppDevices                 = 0x8003
	wmAppSelected                = 0x8004
	wmAppFormats                 = 0x8005
	wmAppActiveResolution        = 0x8007
	wmTimer                      = 0x0113
	countdownTimerID             = 3001
	captureFlashTimerID          = 3002
	screenCaptureTimerID         = 3004
	startupTimerID               = 3003
	wakeRecoveryTimerID          = 3005
	deviceRecoveryTimerID        = 3006
	cameraWarningTimerID         = 3007
	shutdownSaveTimerID          = 3008
	fullRestoreTimerID           = 3009
	htCaption                    = 2
	htClient                     = 1
	mfString                     = 0x0000
	mfSeparator                  = 0x0800
	mfChecked                    = 0x0008
	mfPopup                      = 0x0010
	mfGrayed                     = 0x0001
	tpmRightButton               = 0x0002
	tpmReturnCmd                 = 0x0100
	cmdRefresh                   = 10
	cmdTopmost                   = 11
	cmdExit                      = 12
	cmdMinimize                  = 13
	cmdFlipH                     = 14
	cmdFlipV                     = 15
	cmdCopyCamera                = 16
	cmdPaste                     = 17
	cmdCopyDelayed               = 18
	cmdCopyScreen                = 19
	cmdResumeCamera              = 20
	cmdZoomIn                    = 21
	cmdZoomOut                   = 22
	cmdGrow                      = 23
	cmdShrink                    = 24
	cmdAbout                     = 25
	cmdDelay3                    = 80
	cmdDelay5                    = 81
	cmdDelay10                   = 82
	cmdMinOpacity1               = 84
	cmdMinOpacity10              = 85
	cmdMinOpacity20              = 86
	cmdMinOpacity30              = 87
	cmdZoomLimit3                = 90
	cmdZoomLimit5                = 91
	cmdZoomLimit10               = 92
	cmdResetDefaults             = 93
	cmdRefreshVideoFormats       = 94
	cmdReconnectCamera           = 95
	cmdResetCameraDevice         = 96
	cmdSaveOnExit                = 97
	cmdDelayedImage              = 98
	cmdDelayedScreen             = 99
	cmdScalingFast               = 100
	cmdScalingModerate           = 101
	cmdScalingHigh               = 102
	cmdSizeZoom                  = 30
	cmdSizeStretch               = 31
	cmdSizeCenter                = 32
	cmdSizeAlt                   = 33
	cmdStyleNormal               = 40
	cmdStyleEllipse              = 41
	cmdStyleRectangle            = 42
	cmdStyleRounded              = 43
	cmdStyleFull                 = 44
	cmdOpacityBase               = 60 // +0..6 for 1/10/20/40/60/80/100%
	cmdCameraBase                = 1000
	cmdFormatBase                = 2000
	styleNormal                  = 0
	styleEllipse                 = 1
	styleRectangle               = 2
	styleRounded                 = 3
	styleFullscreen              = 4
)

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }
type winMsg struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             point
	LPrivate       uint32
}
type wndClassEx struct {
	Size, Style                                                        uint32
	WndProc                                                            uintptr
	ClassExtra, WindowExtra                                            int32
	Instance, Icon, Cursor, Background, MenuName, ClassName, IconSmall uintptr
}
type paintStruct struct {
	DC                 uintptr
	Erase              int32
	Paint              rect
	Restore, IncUpdate int32
	Reserved           [32]byte
}

type appState struct {
	hwnd                                        uintptr
	windowMode                                  int // UI thread
	oldMode                                     int
	oldRect                                     rect
	pictureMode                                 int            // camera mode, UI thread
	clipboardPictureMode                        int            // temporary, guarded by frameMu
	captionMode                                 int            // last title mode, UI thread
	scalingQuality                              scalingQuality // UI thread
	topmost                                     bool
	alpha                                       uint8
	horizontalFlip, verticalFlip                bool
	crop                                        int
	camNames                                    []string
	pendingNames                                []string
	camDevices, pendingDevices                  []cameraSource
	formats                                     []videoFormat
	menuFormatDeviceKey                         string
	menuFormats                                 []videoFormat // stable compact menu snapshot
	pendingFormats                              []videoFormat
	selectedFormat                              int
	activeResolution, pendingActiveResolution   resolutionPreference
	activePixelFormat, pendingActivePixelFormat string
	pendingFormatSelected                       int
	selected                                    int
	status                                      string
	cameraOperation                             string    // guarded by frameMu
	awaitingCameraFrame                         bool      // guarded by frameMu
	cameraOperationID                           uint64    // guarded by frameMu
	cameraNotices                               []string  // guarded by frameMu
	bandwidthWarningUntil                       time.Time // guarded by frameMu
	commands                                    chan cameraCmd
	stopped                                     chan struct{}
	workerDone                                  chan struct{}
	exitRequested                               chan struct{}
	profileCommitDone                           chan struct{}
	closing                                     atomic.Bool
	modeNeedsVerification                       atomic.Bool
	profileCommitChanged                        atomic.Bool
	saveEpoch                                   int64
	closeDeadline                               time.Time // GUI thread
	closeHardDeadline                           time.Time // GUI thread
	closeNoticeUntil                            time.Time // GUI thread

	closeOnce            sync.Once
	frameMu              sync.Mutex
	frame                []byte
	width, height        int
	topDown              bool
	paintPending         atomic.Bool
	clipboardView        atomic.Bool // capture pause/resume state
	frameIsClipboard     bool        // source of the displayed frame; guarded by frameMu
	clipboardRevision    uint64      // guarded by frameMu
	preferredCamera      cameraPreference
	pendingUserCamera    int
	settingsWritable     bool
	instanceIndex        int       // 0 = first viewer; subsequent instances are cascaded
	countdownUntil       time.Time // UI thread: no cross-thread timer
	countdownNumber      int
	countdownSource      string
	delayedScreenPending bool
	screenCaptureDue     time.Time // UI thread; zero means no scheduled capture
	popupMenuActive      bool
	popupMenuSettledAt   time.Time
	captureFlashUntil    time.Time // GUI thread: edge flash does not enter the captured image
	minOpacityPct        int
	captureDelaySec      int
	delayedCaptureSource string
	zoomLimit            int
	firstWindowShown     bool
	settingsSaved        bool
	resetPending         bool // skip saving live state after Reset to Defaults
	connectionLost       atomic.Bool
	wakeRecoveryPending  bool // GUI thread only
}

var app = appState{
	topmost: true, alpha: 255, selected: -1, selectedFormat: -1, pendingUserCamera: -1,
	pictureMode: pictureAltStretch, clipboardPictureMode: pictureStretch, captionMode: -1, scalingQuality: scalingModerate,
	status:        "",
	minOpacityPct: 20, captureDelaySec: 5, delayedCaptureSource: captureSourceImage, zoomLimit: 10,
	commands: make(chan cameraCmd, 16), stopped: make(chan struct{}), workerDone: make(chan struct{}), exitRequested: make(chan struct{}), profileCommitDone: make(chan struct{}),
}
var (
	user32                         = newSystemDLL("user32.dll")
	kernel32                       = newSystemDLL("kernel32.dll")
	gdi32                          = newSystemDLL("gdi32.dll")
	procRegisterClass              = user32.NewProc("RegisterClassExW")
	procLoadIcon                   = user32.NewProc("LoadIconW")
	procLoadImage                  = user32.NewProc("LoadImageW")
	procCreateWindow               = user32.NewProc("CreateWindowExW")
	procDefWindowProc              = user32.NewProc("DefWindowProcW")
	procShowWindow                 = user32.NewProc("ShowWindow")
	procUpdateWindow               = user32.NewProc("UpdateWindow")
	procGetMessage                 = user32.NewProc("GetMessageW")
	procTranslateMessage           = user32.NewProc("TranslateMessage")
	procDispatchMessage            = user32.NewProc("DispatchMessageW")
	procPostQuitMessage            = user32.NewProc("PostQuitMessage")
	procPostMessage                = user32.NewProc("PostMessageW")
	procDestroyWindow              = user32.NewProc("DestroyWindow")
	procSetWindowText              = user32.NewProc("SetWindowTextW")
	procGetWindowRect              = user32.NewProc("GetWindowRect")
	procGetClientRect              = user32.NewProc("GetClientRect")
	procClientToScreen             = user32.NewProc("ClientToScreen")
	procAdjustWindowRectEx         = user32.NewProc("AdjustWindowRectEx")
	procSetWindowLongPtr           = user32.NewProc("SetWindowLongPtrW")
	procGetWindowLongPtr           = user32.NewProc("GetWindowLongPtrW")
	procSetWindowPos               = user32.NewProc("SetWindowPos")
	procSetWindowRgn               = user32.NewProc("SetWindowRgn")
	procSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	procCreateEllipticRgn          = gdi32.NewProc("CreateEllipticRgn")
	procCreateRoundRectRgn         = gdi32.NewProc("CreateRoundRectRgn")
	procDeleteObject               = gdi32.NewProc("DeleteObject")
	procCreatePopupMenu            = user32.NewProc("CreatePopupMenu")
	procAppendMenu                 = user32.NewProc("AppendMenuW")
	procTrackPopupMenu             = user32.NewProc("TrackPopupMenu")
	procDestroyMenu                = user32.NewProc("DestroyMenu")
	procGetCursorPos               = user32.NewProc("GetCursorPos")
	procSetForegroundWindow        = user32.NewProc("SetForegroundWindow")
	procInvalidateRect             = user32.NewProc("InvalidateRect")
	procGetModuleHandle            = kernel32.NewProc("GetModuleHandleW")
	procSetProcessDPIAware         = user32.NewProc("SetProcessDPIAware")
	procMessageBox                 = user32.NewProc("MessageBoxW")
	procGetKeyState                = user32.NewProc("GetKeyState")
	procSetTimer                   = user32.NewProc("SetTimer")
	procKillTimer                  = user32.NewProc("KillTimer")
	procMonitorFromRect            = user32.NewProc("MonitorFromRect")
)

func strPtr(s string) *uint16     { return syscall.StringToUTF16Ptr(s) }
func signedIndex(n int32) uintptr { return uintptr(int64(n)) }
func submit(cmd cameraCmd) {
	if app.closing.Load() {
		return
	}
	select {
	case app.commands <- cmd:
	default:
		setStatus("Camera busy; retry selection")
	}
}
func setStatus(msg string) {
	// Diagnostics go to the optional log, never the GUI title or IPC stdout.
	if debugEnabled {
		log.Printf("camera status: %s", msg)
	}
	app.frameMu.Lock()
	app.status = msg
	app.frameMu.Unlock()
	if app.hwnd != 0 {
		procPostMessage.Call(app.hwnd, wmAppStatus, 0, 0)
	}
}

// The timer reports a blocked worker without touching COM or claiming that
// a Go timeout can cancel a synchronous driver call. The window stays responsive.
func beginCameraOperation(label string) func() {
	started := time.Now()
	app.frameMu.Lock()
	if app.cameraOperation != "" {
		app.frameMu.Unlock()
		return func() {}
	}
	app.cameraOperationID++
	id := app.cameraOperationID
	app.cameraOperation = label
	app.frameMu.Unlock()
	if app.hwnd != 0 {
		procPostMessage.Call(app.hwnd, wmAppStatus, 0, 0)
	}
	timer := time.AfterFunc(4*time.Second, func() {
		app.frameMu.Lock()
		active := app.cameraOperationID == id && app.cameraOperation != ""
		if active {
			app.cameraOperation = "Camera driver responding slowly..."
		}
		app.frameMu.Unlock()
		if active {
			if debugEnabled {
				log.Printf("DRIVER WAIT: %s still blocked after 4s", label)
			}
			if app.hwnd != 0 {
				procPostMessage.Call(app.hwnd, wmAppStatus, 0, 0)
			}
		}
	})
	return func() {
		timer.Stop()
		app.frameMu.Lock()
		if app.cameraOperationID == id {
			app.cameraOperation = ""
		}
		app.frameMu.Unlock()
		if debugEnabled && time.Since(started) >= 4*time.Second {
			log.Printf("DRIVER WAIT END: %s duration=%s", label, time.Since(started).Round(time.Millisecond))
		}
		if app.hwnd != 0 {
			procPostMessage.Call(app.hwnd, wmAppStatus, 0, 0)
		}
	}
}
func setAwaitingCameraFrame(waiting bool) {
	app.frameMu.Lock()
	app.awaitingCameraFrame = waiting
	app.frameMu.Unlock()
	if app.hwnd != 0 {
		procPostMessage.Call(app.hwnd, wmAppStatus, 0, 0)
	}
}

// A bandwidth warning is different from a camera-in-use notice. The worker
// records the warning without invoking a Win32 dialog from its COM thread.
// The UI thread displays a short nonmodal banner; only an explicit user
// selection failure requests one MessageBox. Automatic recovery NEVER pops up.
func postBandwidthWarning(manual bool) {
	if debugEnabled {
		log.Printf("BANDWIDTH WARNING: manual=%t error=0x800718CF", manual)
	}
	if !debugEnabled {
		return
	}
	app.frameMu.Lock()
	app.bandwidthWarningUntil = time.Now().Add(12 * time.Second)
	app.frameMu.Unlock()
	if app.hwnd != 0 {
		flag := uintptr(0)
		if manual {
			flag = 1
		}
		procPostMessage.Call(app.hwnd, wmAppCameraWarning, flag, 0)
	}
}

// Marshal manual notices to the UI thread. The capture worker never opens a dialog.
func postCameraNotice(message string) {
	if app.hwnd == 0 {
		return
	}
	app.frameMu.Lock()
	app.cameraNotices = append(app.cameraNotices, message)
	app.frameMu.Unlock()
	procPostMessage.Call(app.hwnd, wmAppCameraNotice, 0, 0)
}

func clearBandwidthWarning() {
	app.frameMu.Lock()
	app.bandwidthWarningUntil = time.Time{}
	app.frameMu.Unlock()
	if app.hwnd != 0 {
		procPostMessage.Call(app.hwnd, wmAppStatus, 0, 0)
	}
}

func setFrame(pixels []byte, w, h int, topDown bool) {
	if workerFrameSink != nil {
		workerFrameSink(pixels, w, h, topDown)
		return
	}
	if app.hwnd == 0 || app.clipboardView.Load() {
		return
	}
	app.frameMu.Lock()
	if app.clipboardView.Load() {
		app.frameMu.Unlock()
		return
	}
	if len(app.frame) != len(pixels) {
		app.frame = make([]byte, len(pixels))
	}
	copy(app.frame, pixels)
	app.width, app.height = w, h
	app.topDown = topDown
	app.frameIsClipboard = false
	app.frameMu.Unlock()
	requestPaint()
}

// publishOwnedFrame transfers ownership of an already converted DirectShow
// buffer to the display without copying a second 8 MB frame at 1080p.
// The previous display buffer is returned for reuse after the painter releases
// frameMu. Capture and clipboard modes never share writable storage.
func publishOwnedFrame(pixels *[]byte, w, h int, topDown bool) {
	if workerFrameSink != nil {
		workerFrameSink(*pixels, w, h, topDown)
		return
	}
	if app.hwnd == 0 || app.clipboardView.Load() {
		return
	}
	app.frameMu.Lock()
	if app.clipboardView.Load() {
		app.frameMu.Unlock()
		return
	}
	old := app.frame
	app.frame = *pixels
	app.width, app.height, app.topDown = w, h, topDown
	app.frameIsClipboard = false
	if len(old) == len(*pixels) {
		*pixels = old
	} else {
		*pixels = make([]byte, len(*pixels))
	}
	app.frameMu.Unlock()
	requestPaint()
}

// A successful paste enters clipboard view. Replacing an image during the
// same session preserves its mode; a new session always starts in Stretch.
func setStillFrame(pixels []byte, w, h int, topDown bool) {
	app.frameMu.Lock()
	if !app.clipboardView.Swap(true) {
		app.clipboardPictureMode = pictureStretch
	}
	app.frame = append(app.frame[:0], pixels...)
	app.clipboardRevision++
	app.frameIsClipboard = true
	app.width, app.height = w, h
	app.topDown = topDown
	app.frameMu.Unlock()
	requestPaint()
}
func clearFrame() {
	app.frameMu.Lock()
	app.frame = nil
	app.frameIsClipboard = false
	app.width, app.height = 0, 0
	app.frameMu.Unlock()
	requestPaint()
}
func requestPaint() {
	if app.hwnd == 0 {
		return
	}
	if app.paintPending.CompareAndSwap(false, true) {
		if ok, _, _ := procPostMessage.Call(app.hwnd, wmAppFrame, 0, 0); ok == 0 {
			app.paintPending.Store(false)
		}
	}
}
func shutdownUI() {
	started, resetPending := beginViewerShutdown()
	if resetPending {
		notifyError(fmt.Errorf("A camera device restart is still pending. Close tCamView after it finishes."))
		return
	}
	if !started {
		return
	}
	app.closeDeadline = time.Now().Add(3200 * time.Millisecond)
	app.closeHardDeadline = app.closeDeadline.Add(1500 * time.Millisecond)
	endMouseResize()
	cancelFullscreenTopmostRestore()
	cancelDelayedCapture()
	close(app.exitRequested)
	if !savePermitted() || !app.modeNeedsVerification.Load() {
		app.closeOnce.Do(func() { close(app.stopped) })
		app.closeHardDeadline = time.Now().Add(1500 * time.Millisecond)
	}
	procSetTimer.Call(app.hwnd, shutdownSaveTimerID, 50, 0)
	requestPaint()
	finishShutdownIfReady()
}
func finishShutdownIfReady() {
	if !app.closing.Load() {
		return
	}
	ready := false
	select {
	case <-app.profileCommitDone:
		ready = true
	case <-app.workerDone:
		ready = true
	default:
	}
	if !time.Now().Before(app.closeDeadline) {
		app.closeOnce.Do(func() { close(app.stopped) })
	}
	if !ready && time.Now().Before(app.closeHardDeadline) {
		return
	}
	app.closeOnce.Do(func() { close(app.stopped) })
	persistCurrentSettings()
	if debugEnabled && ready && app.profileCommitChanged.Load() && app.closeNoticeUntil.IsZero() && app.firstWindowShown {
		app.closeNoticeUntil = time.Now().Add(400 * time.Millisecond)
		requestPaint()
		return
	}
	if time.Now().Before(app.closeNoticeUntil) {
		return
	}
	procKillTimer.Call(app.hwnd, shutdownSaveTimerID)
	if app.hwnd != 0 {
		procDestroyWindow.Call(app.hwnd)
	}
}
func wndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmPaint:
		drawFrame(hwnd)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmPowerBroadcast:
		switch wParam {
		case pbtAPMSuspend:
			// Schedule release on the camera's COM-owning worker thread.
			app.wakeRecoveryPending = true
			app.connectionLost.Store(true)
			procKillTimer.Call(hwnd, wakeRecoveryTimerID)
			submit(cameraCmd{kind: cmdSuspendCapture})
		case pbtAPMResumeAutomatic, pbtAPMResumeSuspend, pbtAPMResumeCritical:
			// USB camera drivers and OBS may not be ready at the instant the
			// Windows resume notification arrives. Debounce both resume events.
			app.wakeRecoveryPending = true
			if !app.clipboardView.Load() {
				procSetTimer.Call(hwnd, wakeRecoveryTimerID, 1800, 0)
			}
		}
		return 1
	case wmDeviceChange:
		// Only rescan on generic device changes if we already lost a device.
		// Unrelated USB/Bluetooth events must not disrupt a healthy stream.
		if wParam == dbtDevnodesChanged && app.connectionLost.Load() && !app.wakeRecoveryPending && !app.clipboardView.Load() {
			procSetTimer.Call(hwnd, deviceRecoveryTimerID, 1800, 0)
		}
		return 1
	case wmSize:
		if app.hwnd != 0 {
			applyRegion()
			// Force newly revealed areas to repaint while resizing a still image.
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmNCHitTest:
		r, _, _ := procDefWindowProc.Call(hwnd, uintptr(message), wParam, lParam)
		if r == htClient && app.windowMode != styleFullscreen {
			// Handle borderless sizing with client mouse capture: WS_POPUP has no native sizing frame.
			if p, ok := cursorPoint(); ok && edgeAtScreen(p) != 0 {
				return htClient
			}
			return htCaption
		}
		return r
	case 0x0020: // WM_SETCURSOR
		if dragResize.edge != 0 && setResizeCursor(dragResize.edge) {
			return 1
		}
		if lParam&0xffff == htClient {
			if p, ok := cursorPoint(); ok && setResizeCursor(edgeAtScreen(p)) {
				return 1
			}
		}
	case 0x0201: // WM_LBUTTONDOWN
		if beginMouseResize() {
			return 0
		}
	case 0x0200: // WM_MOUSEMOVE
		if moveMouseResize() {
			return 0
		}
	case 0x0202: // WM_LBUTTONUP
		if dragResize.edge != 0 {
			moveMouseResize()
			endMouseResize()
			return 0
		}
	case 0x0215: // WM_CAPTURECHANGED
		dragResize.edge = 0
	case 0x001F: // WM_CANCELMODE
		endMouseResize()
	case wmContextMenu, wmNCRButtonUp:
		showMenu()
		return 0
	case wmKeyDown:
		ctrl, _, _ := procGetKeyState.Call(0x11)
		if int16(ctrl)&int16(-32768) != 0 {
			if wParam == 'C' {
				onMenu(cmdCopyCamera)
				return 0
			}
			if wParam == 'V' {
				onMenu(cmdPaste)
				return 0
			}
		}
		onKey(wParam)
		return 0
	case wmCommand:
		onMenu(int(wParam & 0xffff))
		return 0
	case wmAppFrame:
		updateWindowTitle()
		if !app.firstWindowShown {
			app.frameMu.Lock()
			ready := len(app.frame) > 0 && app.width > 0 && app.height > 0
			app.frameMu.Unlock()
			if ready {
				revealWindow()
			}
		}
		procInvalidateRect.Call(hwnd, 0, 0)
		procUpdateWindow.Call(hwnd)
		app.paintPending.Store(false)
		return 0
	case wmAppDevices:
		app.frameMu.Lock()
		app.camNames = append([]string(nil), app.pendingNames...)
		app.camDevices = append([]cameraSource(nil), app.pendingDevices...)
		app.frameMu.Unlock()
		app.selected = -1
		return 0
	case wmAppSelected:
		index := int(wParam)
		app.selected = index
		if index >= 0 && index < len(app.camDevices) {
			if app.pendingUserCamera == index {
				app.preferredCamera = app.camDevices[index].preference()
			} else if app.preferredCamera.Name == "" ||
				(app.preferredCamera.ID == "" && cameraMatchesPreference(app.camDevices[index], app.preferredCamera)) {
				// Upgrade a legacy name-only camera preference to its stable ID.
				app.preferredCamera = app.camDevices[index].preference()
			}
		}
		app.pendingUserCamera = -1
		return 0
	case wmAppFormats:
		app.frameMu.Lock()
		app.formats = append([]videoFormat(nil), app.pendingFormats...)
		app.selectedFormat = app.pendingFormatSelected
		app.frameMu.Unlock()
		return 0
	case wmAppActiveResolution:
		app.frameMu.Lock()
		app.activeResolution = app.pendingActiveResolution
		app.activePixelFormat = app.pendingActivePixelFormat
		app.frameMu.Unlock()
		return 0
	case wmAppStatus:
		// Reveal a slow startup instead of leaving the user with a hidden window.
		app.frameMu.Lock()
		slow := app.cameraOperation == "Camera driver responding slowly..."
		noCamera := cameraOpenFailure(app.status) && len(app.frame) == 0 && app.cameraOperation == ""
		app.frameMu.Unlock()
		if (slow || noCamera) && !app.firstWindowShown {
			revealWindow()
		}
		// Diagnostic/status text never changes the window caption.
		requestPaint()
		return 0
	case wmAppCameraWarning:
		// Timer and dialogs belong to the GUI thread, never to the capture
		// thread. A failure during automatic scans only updates the banner.
		procSetTimer.Call(hwnd, cameraWarningTimerID, 12000, 0)
		requestPaint()
		return 0
	case wmAppCameraNotice:
		if app.closing.Load() {
			return 0
		}
		app.frameMu.Lock()
		var message string
		if len(app.cameraNotices) > 0 {
			message = app.cameraNotices[0]
			app.cameraNotices = app.cameraNotices[1:]
		}
		app.frameMu.Unlock()
		if message != "" {
			notifyError(fmt.Errorf("%s", message))
		}
		return 0
	case wmTimer:
		if wParam == fullRestoreTimerID {
			updateFullscreenTopmostRestore()
			return 0
		}
		if wParam == shutdownSaveTimerID {
			finishShutdownIfReady()
			return 0
		}
		if wParam == cameraWarningTimerID {
			app.frameMu.Lock()
			expired := !time.Now().Before(app.bandwidthWarningUntil)
			if expired {
				app.bandwidthWarningUntil = time.Time{}
			}
			app.frameMu.Unlock()
			if expired {
				procKillTimer.Call(hwnd, cameraWarningTimerID)
			} else {
				// A newer warning extended the banner lifetime.
				procSetTimer.Call(hwnd, cameraWarningTimerID, 1000, 0)
			}
			requestPaint()
			return 0
		}
		if wParam == wakeRecoveryTimerID {
			procKillTimer.Call(hwnd, wakeRecoveryTimerID)
			app.wakeRecoveryPending = false
			if !app.clipboardView.Load() {
				submit(cameraCmd{kind: cmdWakeRescan})
			}
			return 0
		}
		if wParam == deviceRecoveryTimerID {
			procKillTimer.Call(hwnd, deviceRecoveryTimerID)
			if app.connectionLost.Load() && !app.clipboardView.Load() {
				submit(cameraCmd{kind: cmdWakeRescan})
			}
			return 0
		}
		if wParam == countdownTimerID {
			updateCountdown()
			return 0
		}
		if wParam == startupTimerID {
			procKillTimer.Call(hwnd, startupTimerID)
			if !app.firstWindowShown {
				revealWindow()
			}
			return 0
		}
		if wParam == captureFlashTimerID {
			updateCaptureFlash()
			return 0
		}
		if wParam == screenCaptureTimerID {
			// WM_TIMER can be delivered by the nested popup message loop or
			// remain queued after cancellation. Only a live, settled request runs.
			if !screenCaptureReady(time.Now(), app.screenCaptureDue, app.popupMenuSettledAt, app.popupMenuActive) {
				if app.screenCaptureDue.IsZero() {
					procKillTimer.Call(hwnd, screenCaptureTimerID)
				}
				return 0
			}
			procKillTimer.Call(hwnd, screenCaptureTimerID)
			app.screenCaptureDue = time.Time{}
			delayed := app.delayedScreenPending
			app.delayedScreenPending = false
			if app.closing.Load() {
				return 0
			}
			if err := copyScreenToClipboard(); err != nil {
				notifyError(err)
			} else if delayed {
				startCaptureFlash()
			}
			return 0
		}
	case wmClose:
		shutdownUI()
		return 0
	case wmDestroy:
		cancelFullscreenTopmostRestore()
		if app.closing.Load() {
			persistCurrentSettings()
		}
		procKillTimer.Call(hwnd, shutdownSaveTimerID)
		procKillTimer.Call(hwnd, startupTimerID)
		procKillTimer.Call(hwnd, wakeRecoveryTimerID)
		procKillTimer.Call(hwnd, deviceRecoveryTimerID)
		procKillTimer.Call(hwnd, countdownTimerID)
		procKillTimer.Call(hwnd, captureFlashTimerID)
		procKillTimer.Call(hwnd, screenCaptureTimerID)
		releaseBackBuffer()
		releaseStillBuffer()
		releaseCountdownFont()
		app.closeOnce.Do(func() { close(app.stopped) })
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProc.Call(hwnd, uintptr(message), wParam, lParam)
	return r
}
func run(resetSettings bool) error {
	// The named Windows mutex is owned by a thread. Keep this OS thread
	// pinned from acquisition until ReleaseMutex, including the settings lock.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	releaseLock, canSave := acquireSettingsOwnership()
	defer releaseLock()
	releaseSlot, slot := acquireWindowSlot()
	defer releaseSlot()
	app.instanceIndex = slot
	app.settingsWritable = canSave
	if resetSettings && (!canSave || slot != 0) {
		return fmt.Errorf("Close all other tCamView windows before resetting settings")
	}
	// Serialize the startup snapshot with reset and policy commits. A normal
	// viewer starting concurrently must not load a half-reset configuration.
	if err := withSavePolicyLock(func() error {
		if resetSettings {
			if err := resetStoredSettings(false); err != nil {
				return fmt.Errorf("Startup reset failed: %w", err)
			}
		}
		initialSettings = loadSettings()
		if p, e := currentSavePolicy(); e == nil {
			app.saveEpoch = p.Epoch
		} else {
			app.saveEpoch = -1
			log.Printf("SAVE POLICY: %v", e)
			if resetSettings {
				return e
			}
		}
		return nil
	}); err != nil {
		return err
	}
	procSetProcessDPIAware.Call()
	instance, _, _ := procGetModuleHandle.Call(0)
	className := strPtr("TCamViewWin32Version2")
	callback := syscall.NewCallback(wndProc)
	// RT_GROUP_ICON #1 is included in icon_windows_amd64.syso at link time.
	// Use it both for the taskbar/titlebar and the executable file icon.
	largeIcon, _, _ := procLoadIcon.Call(instance, 1)
	smallIcon, _, _ := procLoadImage.Call(instance, 1, 1, 16, 16, 0)
	arrowCursor, _, _ := procLoadCursor.Call(0, 32512) // IDC_ARROW
	wc := wndClassEx{Cursor: arrowCursor, Size: uint32(unsafe.Sizeof(wndClassEx{})), WndProc: callback,
		Instance: instance, ClassName: uintptr(unsafe.Pointer(className)), Icon: largeIcon, IconSmall: smallIcon}
	if r, _, e := procRegisterClass.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassExW: %v", e)
	}
	title := strPtr("tCamView (alt.stretch)")
	hwnd, _, e := procCreateWindow.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)), wsOverlappedWindow, 170, 120, 660, 510, 0, 0, instance, 0)
	runtime.KeepAlive(className)
	runtime.KeepAlive(title)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW: %v", e)
	}
	app.hwnd = hwnd
	applyLoadedSettingsBeforeShow()
	updateWindowTitle()
	go cameraWorker()
	// Keep the window hidden until a real frame arrives. Trying a sequence of
	// occupied cameras and connecting OBS can take several seconds; do not
	// briefly display the misleading black "No camera connected" placeholder.
	// If nothing streams, the timer eventually reveals the manual-selection UI.
	procSetTimer.Call(hwnd, startupTimerID, 15000, 0)
	var message winMsg
	for {
		r, _, e := procGetMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(r) == -1 {
			return fmt.Errorf("GetMessageW: %v", e)
		}
		if r == 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&message)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&message)))
	}
	select {
	case <-app.workerDone:
	case <-time.After(3500 * time.Millisecond):
		if debugEnabled {
			log.Printf("SHUTDOWN: camera worker did not exit; unfinished mode journal retained")
		}
	}
	return nil
}

const appVersion = "2.0.1"

func main() {
	release, first := holdApplicationPresence()
	defer release()
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--capture-worker":
			debugEnabled = len(os.Args) == 3 && os.Args[2] == "--debug"
			if err := captureChild(); err != nil {
				if debugEnabled {
					log.Printf("CHILD: %v", err)
				}
				os.Exit(1)
			}
			return
		}
	}
	options, err := parseLaunchOptions(os.Args[1:])
	if err != nil {
		startupNotice(err.Error())
		return
	}
	if options.resetSettings && !first {
		startupNotice("Close all other tCamView windows and capture workers before resetting settings.")
		return
	}
	debugEnabled = options.debug
	if !debugEnabled {
		log.SetOutput(io.Discard)
	}
	if debugEnabled {
		file, path, err := openDebugLog(options.logPath)
		if err != nil {
			startupNotice("Could not create debug log: " + err.Error() + "\nContinuing without file logging.")
			log.SetOutput(io.Discard)
		} else {
			defer file.Close()
			log.SetOutput(&boundedLog{dst: file, remaining: debugLogLimit})
			log.Printf("tCamView %s | DirectShow | Isolated capture process | log=%s", appVersion, path)
		}
	}
	if err := run(options.resetSettings); err != nil {
		s := strPtr(err.Error())
		title := strPtr("tCamView")
		procMessageBox.Call(0, uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(title)), 0x10)
	}
}
