//go:build windows

package main

import (
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	dibRGBColors = 0
	srccopy      = 0x00CC0020
	colorOnColor = 3 // fast scaling for unchanged size or enlargement
	halftone     = 4 // higher-quality downsampling
	transparent  = 1
	white        = 0x00FFFFFF
	blackBrush   = 4
)

type bitmapInfoHeader struct {
	Size                         uint32
	Width, Height                int32
	Planes, BitCount             uint16
	Compression, SizeImage       uint32
	XPelsPerMeter, YPelsPerMeter int32
	ClrUsed, ClrImportant        uint32
}
type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [1]uint32
}

var (
	procBeginPaint             = user32.NewProc("BeginPaint")
	procEndPaint               = user32.NewProc("EndPaint")
	procFillRect               = user32.NewProc("FillRect")
	procGetStockObject         = gdi32.NewProc("GetStockObject")
	procStretchDIBits          = gdi32.NewProc("StretchDIBits")
	procSetStretchBltMode      = gdi32.NewProc("SetStretchBltMode")
	procSetBrushOrgEx          = gdi32.NewProc("SetBrushOrgEx")
	procTextOut                = gdi32.NewProc("TextOutW")
	procSetBkMode              = gdi32.NewProc("SetBkMode")
	procSetTextColor           = gdi32.NewProc("SetTextColor")
	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procCreateFont             = gdi32.NewProc("CreateFontW")
	procCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	procCreateDIBSection       = gdi32.NewProc("CreateDIBSection")
	procStretchBlt             = gdi32.NewProc("StretchBlt")
	procCreatePen              = gdi32.NewProc("CreatePen")
	procRectangle              = gdi32.NewProc("Rectangle")
	procRoundRect              = gdi32.NewProc("RoundRect")
	procEllipse                = gdi32.NewProc("Ellipse")
)

// UI-thread-only, reused across frames and recreated only when the window size changes.
type backingSurface struct {
	dc, bitmap, original uintptr
	width, height        int
}

var backBuffer backingSurface
var countdownFont uintptr

// Still/clipboard image is converted to a GDI bitmap only once. It remains
// unchanged during resizing and is displayed with StretchBlt, separately from
// the live camera's per-frame StretchDIBits rendering.
type stillSurface struct {
	dc, bitmap, original uintptr
	width, height        int
	revision             uint64
}

var stillBuffer stillSurface

func releaseStillBuffer() {
	if stillBuffer.dc != 0 {
		if stillBuffer.original != 0 {
			procSelectObject.Call(stillBuffer.dc, stillBuffer.original)
		}
		if stillBuffer.bitmap != 0 {
			procDeleteObject.Call(stillBuffer.bitmap)
		}
		procDeleteDC.Call(stillBuffer.dc)
	}
	stillBuffer = stillSurface{}
}

// Only called by the GUI thread while holding app.frameMu.
func prepareStillBuffer(screenDC uintptr, pixels []byte, width, height int, revision uint64) bool {
	if stillBuffer.dc != 0 && stillBuffer.revision == revision &&
		stillBuffer.width == width && stillBuffer.height == height {
		return true
	}
	releaseStillBuffer()
	if width <= 0 || height <= 0 || width > 8192 || height > 8192 ||
		len(pixels) < width*height*4 {
		return false
	}
	info := bitmapInfo{Header: bitmapInfoHeader{
		Size:  uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		Width: int32(width), Height: -int32(height),
		Planes: 1, BitCount: 32, Compression: 0,
	}}
	var bits uintptr
	bitmap, _, _ := procCreateDIBSection.Call(screenDC, uintptr(unsafe.Pointer(&info)),
		dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 || bits == 0 {
		if bitmap != 0 {
			procDeleteObject.Call(bitmap)
		}
		return false
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(bits)), width*height*4), pixels[:width*height*4])
	dc, _, _ := procCreateCompatibleDC.Call(screenDC)
	if dc == 0 {
		procDeleteObject.Call(bitmap)
		return false
	}
	original, _, _ := procSelectObject.Call(dc, bitmap)
	if original == 0 || original == ^uintptr(0) {
		procDeleteObject.Call(bitmap)
		procDeleteDC.Call(dc)
		return false
	}
	stillBuffer = stillSurface{dc: dc, bitmap: bitmap, original: original,
		width: width, height: height, revision: revision}
	runtime.KeepAlive(info)
	return true
}

func releaseCountdownFont() {
	if countdownFont != 0 {
		procDeleteObject.Call(countdownFont)
		countdownFont = 0
	}
}

func releaseBackBuffer() {
	if backBuffer.dc != 0 {
		if backBuffer.original != 0 {
			procSelectObject.Call(backBuffer.dc, backBuffer.original)
		}
		if backBuffer.bitmap != 0 {
			procDeleteObject.Call(backBuffer.bitmap)
		}
		procDeleteDC.Call(backBuffer.dc)
	}
	backBuffer = backingSurface{}
}

func prepareBackBuffer(screenDC uintptr, w, h int) uintptr {
	if backBuffer.dc != 0 && backBuffer.width == w && backBuffer.height == h {
		return backBuffer.dc
	}
	releaseBackBuffer()
	dc, _, _ := procCreateCompatibleDC.Call(screenDC)
	if dc == 0 {
		return 0
	}
	bitmap, _, _ := procCreateCompatibleBitmap.Call(screenDC, uintptr(w), uintptr(h))
	if bitmap == 0 {
		procDeleteDC.Call(dc)
		return 0
	}
	original, _, _ := procSelectObject.Call(dc, bitmap)
	if original == 0 || original == ^uintptr(0) {
		procDeleteObject.Call(bitmap)
		procDeleteDC.Call(dc)
		return 0
	}
	backBuffer = backingSurface{dc: dc, bitmap: bitmap, original: original, width: w, height: h}
	return dc
}

func drawFrame(hwnd uintptr) {
	var ps paintStruct
	screenDC, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if screenDC == 0 {
		return
	}
	defer procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))

	var client rect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&client)))
	availW, availH := int(client.Right-client.Left), int(client.Bottom-client.Top)
	if availW <= 0 || availH <= 0 || availW > 16384 || availH > 16384 {
		return
	}

	// Draw entirely into the memory surface, then update the visible window
	// with a single BitBlt. No intermediate black frame reaches the display.
	dc := prepareBackBuffer(screenDC, availW, availH)
	if dc == 0 {
		// Never clear directly to black in this fallback: flicker is worse.
		return
	}
	brush, _, _ := procGetStockObject.Call(blackBrush)
	procFillRect.Call(dc, uintptr(unsafe.Pointer(&client)), brush)

	app.frameMu.Lock()
	// Resume can be requested before the first camera frame arrives. Render
	// retained clipboard pixels with clipboard policy until replaced.
	frameIsClipboard := app.frameIsClipboard
	if len(app.frame) == 0 || app.width <= 0 || app.height <= 0 {
		// No initial black "Starting..." screen. On a genuine camera failure,
		// display a neutral placeholder rather than a terminal-like status page.
		gray, _, _ := procGetStockObject.Call(3) // DKGRAY_BRUSH
		procFillRect.Call(dc, uintptr(unsafe.Pointer(&client)), gray)
		if stillBuffer.dc != 0 {
			releaseStillBuffer()
		}
		procSetBkMode.Call(dc, transparent)
		procSetTextColor.Call(dc, white)
		label := "No camera connected — right-click to choose a camera"
		if strings.Contains(strings.ToUpper(app.status), "0X800718CF") || strings.Contains(strings.ToLower(app.status), "bandwidth") {
			label = "USB bandwidth error - try another mode or port"
		} else if strings.Contains(strings.ToLower(app.status), "failed") {
			label = "Camera unavailable — right-click to select a camera"
		}
		printUTF16(dc, 16, 20, label)
	} else {
		sw, sh := app.width, app.height
		mode := pictureModeForFrame(app.pictureMode, app.clipboardPictureMode, frameIsClipboard)
		mode, crop, flipH, flipV := displayPolicy(mode, app.crop, app.horizontalFlip, app.verticalFlip, frameIsClipboard)
		if maxCrop := maxCropForZoom(sw, app.zoomLimit); crop > maxCrop {
			crop = maxCrop
		}
		g := renderGeometry(sw, sh, availW, availH, mode, crop)
		if g.Src.W > 0 && g.Src.H > 0 && g.Dst.W > 0 && g.Dst.H > 0 {
			info := bitmapInfo{Header: bitmapInfoHeader{
				Size:  uint32(unsafe.Sizeof(bitmapInfoHeader{})),
				Width: int32(sw), Height: bitmapHeight(sh, app.topDown),
				Planes: 1, BitCount: 32, Compression: 0,
			}}
			// Compare the actual cropped source and destination before flipping.
			if useHalftone(app.scalingQuality, g) {
				previous, _, _ := procSetStretchBltMode.Call(dc, halftone)
				if previous != 0 {
					ok, _, _ := procSetBrushOrgEx.Call(dc, 0, 0, 0)
					if ok == 0 {
						procSetStretchBltMode.Call(dc, colorOnColor)
					}
				} else {
					procSetStretchBltMode.Call(dc, colorOnColor)
				}
			} else {
				procSetStretchBltMode.Call(dc, colorOnColor)
			}
			if frameIsClipboard {
				// Frozen image: cached DIBSection (one upload per clipboard paste).
				// Its source dimensions remain fixed across WM_SIZE events.
				if prepareStillBuffer(screenDC, app.frame, sw, sh, app.clipboardRevision) {
					procStretchBlt.Call(dc, uintptr(g.Dst.X), uintptr(g.Dst.Y), uintptr(g.Dst.W), uintptr(g.Dst.H),
						stillBuffer.dc, uintptr(g.Src.X), uintptr(g.Src.Y), uintptr(g.Src.W), uintptr(g.Src.H), srccopy)
				} else {
					procSetBkMode.Call(dc, transparent)
					procSetTextColor.Call(dc, white)
					printUTF16(dc, 16, 20, "Clipboard bitmap allocation failed")
				}
			} else {
				if stillBuffer.dc != 0 {
					releaseStillBuffer()
				}
				// Mirror the destination to avoid source-edge artifacts.
				// The -1 offsets correct black edge lines with negative destination
				// dimensions in StretchDIBits.
				dx, dy, dstW, dstH := g.Dst.X, g.Dst.Y, g.Dst.W, g.Dst.H
				if flipH {
					dx += dstW - 1
					dstW = -dstW
				}
				if flipV {
					dy += dstH - 1
					dstH = -dstH
				}
				procStretchDIBits.Call(dc, uintptr(dx), uintptr(dy), uintptr(dstW), uintptr(dstH),
					uintptr(g.Src.X), uintptr(g.Src.Y), uintptr(g.Src.W), uintptr(g.Src.H),
					uintptr(unsafe.Pointer(&app.frame[0])), uintptr(unsafe.Pointer(&info)), dibRGBColors, srccopy)
				runtime.KeepAlive(info)
			}
		}
		// If opening a different camera failed, retain the old frame but give
		// a small, nonmodal indication that it is a frozen previous image.
		// Never show a black no-camera placeholder during a normal switch.
		if !app.clipboardView.Load() && cameraOpenFailure(app.status) {
			// The preserved image may be frozen; make the failure visible while
			// keeping the entire video surface available for rescan or selection.
			w := availW
			if w > 480 {
				w = 480
			}
			bar := rect{Left: 0, Top: 0, Right: int32(w), Bottom: 34}
			brush, _, _ := procGetStockObject.Call(blackBrush)
			procFillRect.Call(dc, uintptr(unsafe.Pointer(&bar)), brush)
			procSetBkMode.Call(dc, transparent)
			procSetTextColor.Call(dc, white)
			printUTF16(dc, 12, 10, "Camera unavailable - select or rescan a camera")
		}
	}
	operation := app.cameraOperation
	if operation == "" && app.awaitingCameraFrame {
		operation = "Waiting for camera frames..."
	}
	if app.clipboardView.Load() {
		operation = ""
	}
	if debugEnabled && app.closing.Load() && app.modeNeedsVerification.Load() {
		operation = "Saving camera settings..."
	}
	if debugEnabled && app.closing.Load() && time.Now().Before(app.closeNoticeUntil) {
		operation = "Camera settings saved."
	}
	if !debugEnabled && operation != "Camera driver responding slowly..." && !strings.Contains(operation, "UAC") {
		operation = ""
	}
	warnBandwidth := debugEnabled && !app.bandwidthWarningUntil.IsZero() && time.Now().Before(app.bandwidthWarningUntil) && !app.clipboardView.Load()
	app.frameMu.Unlock()
	if operation != "" {
		bar := rect{Left: 0, Top: 0, Right: int32(availW), Bottom: 32}
		brush, _, _ := procGetStockObject.Call(blackBrush)
		procFillRect.Call(dc, uintptr(unsafe.Pointer(&bar)), brush)
		procSetBkMode.Call(dc, transparent)
		procSetTextColor.Call(dc, white)
		printUTF16(dc, 8, 8, operation)
	}
	if warnBandwidth {
		drawBandwidthWarning(dc, availW, availH)
	}
	drawCountdown(dc)
	drawCaptureFlash(dc, availW, availH)
	procBitBlt.Call(screenDC, 0, 0, uintptr(availW), uintptr(availH), dc, 0, 0, srccopy)
}

// Small non-modal notice shown also when an older frame is still on screen.
// Do not draw a fullscreen error panel or repeatedly cover the camera feed.
func drawBandwidthWarning(dc uintptr, width, height int) {
	if width < 100 || height < 70 {
		return
	}
	bannerW := width - 12
	if bannerW > 460 {
		bannerW = 460
	}
	if app.windowMode == styleEllipse {
		bannerW = width * 65 / 100
	}
	if bannerW < 100 {
		return
	}
	x := (width - bannerW) / 2
	y := height - 50
	if app.windowMode == styleEllipse {
		y = height * 70 / 100
	}
	if y < 4 {
		y = 4
	}
	area := rect{Left: int32(x), Top: int32(y), Right: int32(x + bannerW), Bottom: int32(y + 46)}
	bg, _, _ := procCreateSolidBrush.Call(0x00202020)
	if bg != 0 {
		procFillRect.Call(dc, uintptr(unsafe.Pointer(&area)), bg)
		procDeleteObject.Call(bg)
	}
	procSetBkMode.Call(dc, transparent)
	procSetTextColor.Call(dc, 0x0000DFFF) // yellow GDI COLORREF
	if bannerW >= 340 {
		printUTF16(dc, x+8, y+6, "USB bandwidth allocation failed")
		printUTF16(dc, x+8, y+25, "Try another mode / USB controller")
	} else {
		printUTF16(dc, x+6, y+6, "USB bandwidth error")
		printUTF16(dc, x+6, y+25, "Try other mode / USB port")
	}
}

func bitmapHeight(h int, topDown bool) int32 {
	if topDown {
		return -int32(h)
	}
	return int32(h)
}
func printUTF16(dc uintptr, x, y int, value string) {
	encoded, err := syscall.UTF16FromString(value)
	if err != nil || len(encoded) < 2 {
		return
	}
	procTextOut.Call(dc, uintptr(x), uintptr(y), uintptr(unsafe.Pointer(&encoded[0])), uintptr(len(encoded)-1))
	runtime.KeepAlive(encoded)
}

func drawCountdown(dc uintptr) {
	n := app.countdownNumber // GUI thread only
	if n <= 0 || n > app.captureDelaySec {
		return
	}
	if countdownFont == 0 {
		face := strPtr("Segoe UI")
		fontHeight := int32(-46)
		countdownFont, _, _ = procCreateFont.Call(uintptr(int64(fontHeight)), 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(face)))
		runtime.KeepAlive(face)
	}
	x, y := int32(12), int32(12)
	if app.windowMode == styleEllipse {
		// At the literal top-left corner an elliptical HWND has no pixels.
		// Move the overlay inward while keeping it in the upper-left quadrant.
		x, y = int32(backBuffer.width*22/100), int32(backBuffer.height*17/100)
	} else if app.windowMode == styleRounded {
		x, y = 22, 22
	}
	area := rect{Left: x, Top: y, Right: x + 70, Bottom: y + 69}
	bg, _, _ := procCreateSolidBrush.Call(0x00202020)
	if bg != 0 {
		procFillRect.Call(dc, uintptr(unsafe.Pointer(&area)), bg)
		procDeleteObject.Call(bg)
	}
	oldFont := uintptr(0)
	if countdownFont != 0 {
		oldFont, _, _ = procSelectObject.Call(dc, countdownFont)
	}
	procSetBkMode.Call(dc, transparent)
	procSetTextColor.Call(dc, 0x0000FFFF) // yellow (GDI COLORREF)
	offset := 19
	if n >= 10 {
		offset = 7
	}
	printUTF16(dc, int(x+int32(offset)), int(y+8), fmt.Sprintf("%d", n))
	if oldFont != 0 && oldFont != ^uintptr(0) {
		procSelectObject.Call(dc, oldFont)
	}
}

// Draw an outline into the off-screen surface, never into the camera frame.
// GDI COLORREF 0x00F5D9A2: a light blue highlight. PS_SOLID = 0.
func drawCaptureFlash(dc uintptr, width, height int) {
	if app.captureFlashUntil.IsZero() || width < 12 || height < 12 {
		return
	}
	pen, _, _ := procCreatePen.Call(0, 4, 0x00F5D9A2)
	if pen == 0 {
		return
	}
	defer procDeleteObject.Call(pen)
	prevPen, _, _ := procSelectObject.Call(dc, pen)
	noBrush, _, _ := procGetStockObject.Call(5) // NULL_BRUSH
	prevBrush, _, _ := procSelectObject.Call(dc, noBrush)
	left, top, right, bottom := uintptr(3), uintptr(3), uintptr(width-3), uintptr(height-3)
	switch app.windowMode {
	case styleEllipse:
		procEllipse.Call(dc, left, top, right, bottom)
	case styleRounded:
		radius := width
		if height < radius {
			radius = height
		}
		radius /= 4
		procRoundRect.Call(dc, left, top, right, bottom, uintptr(radius), uintptr(radius))
	default:
		procRectangle.Call(dc, left, top, right, bottom)
	}
	if prevPen != 0 && prevPen != ^uintptr(0) {
		procSelectObject.Call(dc, prevPen)
	}
	if prevBrush != 0 && prevBrush != ^uintptr(0) {
		procSelectObject.Call(dc, prevBrush)
	}
}

// cameraOpenFailure intentionally ignores verbose DirectShow diagnostics
// during normal playback. Only actual selection/open/read failures are shown.
func cameraOpenFailure(status string) bool {
	for _, prefix := range []string{"Open camera failed:", "Camera read failed:", "Camera scan failed:", "Camera selection is no longer available", "No camera found", "No camera available", "COM initialization failed:", "Camera stopped;", "No currently connectable camera", "USB bandwidth allocation failed;"} {
		if strings.HasPrefix(status, prefix) {
			return true
		}
	}
	return false
}
