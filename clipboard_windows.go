//go:build windows

package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"runtime"
	"unsafe"
)

const (
	cfBitmap     = 2
	cfDIB        = 8
	cfDIBV5      = 17
	gmemMoveable = 0x0002
	gmemZeroInit = 0x0040
	captureBlt   = 0x40000000
)

var (
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procEmptyClipboard             = user32.NewProc("EmptyClipboard")
	procSetClipboardData           = user32.NewProc("SetClipboardData")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procIsClipboardFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")
	procGlobalAlloc                = kernel32.NewProc("GlobalAlloc")
	procGlobalLock                 = kernel32.NewProc("GlobalLock")
	procGlobalUnlock               = kernel32.NewProc("GlobalUnlock")
	procGlobalSize                 = kernel32.NewProc("GlobalSize")
	procGlobalFree                 = kernel32.NewProc("GlobalFree")
	procGetDC                      = user32.NewProc("GetDC")
	procReleaseDC                  = user32.NewProc("ReleaseDC")
	procGetDIBits                  = gdi32.NewProc("GetDIBits")
	procGetObject                  = gdi32.NewProc("GetObjectW")
)

type gdiBitmap struct {
	Type, Width, Height, WidthBytes int32
	Planes, BitsPixel               uint16
	Bits                            uintptr
}

// imageData always holds top-down 32-bit BGRA pixel data.
type imageData struct {
	Pixels        []byte
	Width, Height int
}

func copyCameraToClipboard() error {
	img, err := imageForClipboardCopy()
	if err != nil {
		return err
	}
	return setClipboardImage(img)
}

// Snapshot the displayed source and apply only its permitted flips.
// During resume, the retained clipboard frame is still a clipboard image.
func imageForClipboardCopy() (imageData, error) {
	app.frameMu.Lock()
	if app.width < 1 || app.height < 1 || len(app.frame) < app.width*app.height*4 {
		app.frameMu.Unlock()
		return imageData{}, errors.New("No camera image to copy")
	}
	frame := imageData{Width: app.width, Height: app.height, Pixels: append([]byte(nil), app.frame...)}
	topDown := app.topDown
	_, _, flipX, flipY := displayPolicy(app.pictureMode, app.crop, app.horizontalFlip, app.verticalFlip, app.frameIsClipboard)
	app.frameMu.Unlock()
	// Create the transformed clipboard image only on demand, not each frame.
	output := make([]byte, len(frame.Pixels))
	row := frame.Width * 4
	for y := 0; y < frame.Height; y++ {
		sy := y
		if flipY {
			sy = frame.Height - 1 - sy
		}
		if !topDown {
			sy = frame.Height - 1 - sy
		}
		for x := 0; x < frame.Width; x++ {
			sx := x
			if flipX {
				sx = frame.Width - 1 - sx
			}
			src := sy*row + sx*4
			dst := y*row + x*4
			copy(output[dst:dst+4], frame.Pixels[src:src+4])
		}
	}
	return imageData{Pixels: output, Width: frame.Width, Height: frame.Height}, nil
}

func setClipboardImage(img imageData) error {
	dib, err := buildClipboardDIB(img.Pixels, img.Width, img.Height)
	if err != nil {
		return err
	}
	bytes := len(dib)
	handle, _, _ := procGlobalAlloc.Call(gmemMoveable|gmemZeroInit, uintptr(bytes))
	if handle == 0 {
		return errors.New("GlobalAlloc failed")
	}
	ptr, _, _ := procGlobalLock.Call(handle)
	if ptr == 0 {
		procGlobalFree.Call(handle)
		return errors.New("GlobalLock failed")
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(ptr)), bytes), dib)
	procGlobalUnlock.Call(handle)
	ok, _, _ := procOpenClipboard.Call(app.hwnd)
	if ok == 0 {
		procGlobalFree.Call(handle)
		return errors.New("Clipboard is in use")
	}
	defer procCloseClipboard.Call()
	if r, _, _ := procEmptyClipboard.Call(); r == 0 {
		procGlobalFree.Call(handle)
		return errors.New("EmptyClipboard failed")
	}
	if r, _, _ := procSetClipboardData.Call(cfDIB, handle); r == 0 {
		procGlobalFree.Call(handle)
		return errors.New("SetClipboardData failed")
	}
	if debugEnabled {
		log.Printf("CLIPBOARD: CF_DIB BI_RGB 24bpp %dx%d stride=%d bytes=%d", img.Width, img.Height, (img.Width*3+3)&^3, bytes)
	}
	return nil // Clipboard now owns handle; never GlobalFree it here.
}

func pasteClipboard() error {
	ok, _, _ := procOpenClipboard.Call(app.hwnd)
	if ok == 0 {
		return errors.New("Clipboard is in use")
	}
	var img imageData
	var err error
	func() {
		defer procCloseClipboard.Call()
		for _, format := range []uintptr{cfDIB, cfDIBV5} {
			if available, _, _ := procIsClipboardFormatAvailable.Call(format); available == 0 {
				continue
			}
			handle, _, _ := procGetClipboardData.Call(format)
			if handle == 0 {
				continue
			}
			n, _, _ := procGlobalSize.Call(handle)
			if n < 40 || n > 512*1024*1024 {
				continue
			}
			ptr, _, _ := procGlobalLock.Call(handle)
			if ptr == 0 {
				continue
			}
			// The memory returned by GetClipboardData remains owned by clipboard.
			copyOfDIB := append([]byte(nil), unsafe.Slice((*byte)(unsafe.Pointer(ptr)), int(n))...)
			procGlobalUnlock.Call(handle)
			img, err = parseDIB(copyOfDIB)
			if err == nil {
				return
			}
		}
		available, _, _ := procIsClipboardFormatAvailable.Call(cfBitmap)
		if available != 0 {
			handle, _, _ := procGetClipboardData.Call(cfBitmap)
			if handle != 0 {
				img, err = readBitmapHandle(handle)
				return
			}
		}
		if err == nil {
			err = errors.New("Clipboard contains no compatible bitmap (DIB/Bitmap)")
		}
	}()
	if err != nil {
		return err
	}
	setStillFrame(img.Pixels, img.Width, img.Height, true)
	submit(cameraCmd{kind: cmdPause})
	return nil
}
func parseDIB(data []byte) (imageData, error) {
	if len(data) < 40 {
		return imageData{}, errors.New("DIB header missing")
	}
	header := int(binary.LittleEndian.Uint32(data[0:4]))
	if header < 40 || header > len(data) {
		return imageData{}, errors.New("Unsupported DIB header")
	}
	w := int(int32(binary.LittleEndian.Uint32(data[4:8])))
	signedH := int32(binary.LittleEndian.Uint32(data[8:12]))
	h := int(signedH)
	if h < 0 {
		h = -h
	}
	depth := int(binary.LittleEndian.Uint16(data[14:16]))
	compression := binary.LittleEndian.Uint32(data[16:20])
	if w <= 0 || h <= 0 || w > 8192 || h > 8192 || w*h > 8192*8192 {
		return imageData{}, errors.New("Unsupported image dimensions")
	}
	if depth != 24 && depth != 32 {
		return imageData{}, fmt.Errorf("Clipboard DIB uses unsupported %d bpp", depth)
	}
	if compression != 0 {
		return imageData{}, errors.New("Compressed clipboard bitmap not supported")
	}
	rowBytes := ((w*depth + 31) / 32) * 4
	offset := header
	if len(data)-offset < rowBytes*h {
		return imageData{}, errors.New("Clipboard bitmap is truncated")
	}
	out := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		srcY := y
		if signedH > 0 {
			srcY = h - 1 - y
		}
		src := data[offset+srcY*rowBytes : offset+(srcY+1)*rowBytes]
		dst := out[y*w*4 : (y+1)*w*4]
		for x := 0; x < w; x++ {
			copy(dst[x*4:x*4+3], src[x*depth/8:x*depth/8+3])
			dst[x*4+3] = 255
		}
	}
	return imageData{Pixels: out, Width: w, Height: h}, nil
}
func readBitmapHandle(bitmap uintptr) (imageData, error) {
	var bm gdiBitmap
	n, _, _ := procGetObject.Call(bitmap, uintptr(unsafe.Sizeof(bm)), uintptr(unsafe.Pointer(&bm)))
	if n == 0 || bm.Width < 1 || bm.Height < 1 || bm.Width > 8192 || bm.Height > 8192 {
		return imageData{}, errors.New("Unsupported clipboard HBITMAP")
	}
	w, h := int(bm.Width), int(bm.Height)
	pixels := make([]byte, w*h*4)
	info := bitmapInfo{Header: bitmapInfoHeader{Size: 40, Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32, Compression: 0}}
	dc, _, _ := procGetDC.Call(0)
	if dc == 0 {
		return imageData{}, errors.New("GetDC failed")
	}
	defer procReleaseDC.Call(0, dc)
	count, _, _ := procGetDIBits.Call(dc, bitmap, 0, uintptr(h), uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&info)), 0)
	runtime.KeepAlive(info)
	if count != uintptr(h) {
		return imageData{}, errors.New("GetDIBits failed")
	}
	return imageData{Pixels: pixels, Width: w, Height: h}, nil
}

// copyScreenToClipboard reproduces the on-screen camera *client area*,
// excluding the title bar, outer border and drop shadow. In ellipse and
// rounded-window modes, pixels outside the window shape are whatever is
// actually visible behind the window (as in the original tCamView).
// This intentionally creates an opaque CF_DIB screen capture rather than
// an alpha-masked camera image; use Copy camera image for raw video pixels.
func copyScreenToClipboard() error {
	var client rect
	if ok, _, err := procGetClientRect.Call(app.hwnd, uintptr(unsafe.Pointer(&client))); ok == 0 {
		return fmt.Errorf("GetClientRect failed: %v", err)
	}
	pt := point{X: client.Left, Y: client.Top}
	if ok, _, err := procClientToScreen.Call(app.hwnd, uintptr(unsafe.Pointer(&pt))); ok == 0 {
		return fmt.Errorf("ClientToScreen failed: %v", err)
	}
	w, h := int(client.Right-client.Left), int(client.Bottom-client.Top)
	if w <= 0 || h <= 0 || w > 8192 || h > 8192 {
		return errors.New("Invalid camera display area")
	}
	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return errors.New("Desktop DC unavailable")
	}
	defer procReleaseDC.Call(0, screenDC)
	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return errors.New("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(memDC)
	bitmap, _, _ := procCreateCompatibleBitmap.Call(screenDC, uintptr(w), uintptr(h))
	if bitmap == 0 {
		return errors.New("CreateCompatibleBitmap failed")
	}
	defer procDeleteObject.Call(bitmap)
	prev, _, _ := procSelectObject.Call(memDC, bitmap)
	if ok, _, err := procBitBlt.Call(memDC, 0, 0, uintptr(w), uintptr(h), screenDC, uintptr(pt.X), uintptr(pt.Y), srccopy|captureBlt); ok == 0 {
		procSelectObject.Call(memDC, prev)
		return fmt.Errorf("Screen capture BitBlt failed: %v", err)
	}
	procSelectObject.Call(memDC, prev) // bitmap must not be selected during GetDIBits
	pixels := make([]byte, w*h*4)
	info := bitmapInfo{Header: bitmapInfoHeader{Size: 40, Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32, Compression: 0}}
	count, _, _ := procGetDIBits.Call(screenDC, bitmap, 0, uintptr(h), uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&info)), 0)
	runtime.KeepAlive(info)
	if count != uintptr(h) {
		return errors.New("Screen capture GetDIBits failed")
	}
	return setClipboardImage(imageData{Pixels: pixels, Width: w, Height: h})
}
