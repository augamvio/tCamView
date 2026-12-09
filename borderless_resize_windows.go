//go:build windows

package main

import "unsafe"

var (
	procSetCapture      = user32.NewProc("SetCapture")
	procGetCapture      = user32.NewProc("GetCapture")
	procReleaseCapture  = user32.NewProc("ReleaseCapture")
	procLoadCursor      = user32.NewProc("LoadCursorW")
	procSetCursor       = user32.NewProc("SetCursor")
	procGetDpiForWindow = user32.NewProc("GetDpiForWindow")
)
var dragResize struct {
	edge   resizeEdge
	start  point
	bounds resizeBounds
}

func isBorderlessResize() bool {
	return !app.closing.Load() && (app.windowMode == styleRectangle || app.windowMode == styleEllipse || app.windowMode == styleRounded)
}
func edgeAtScreen(p point) resizeEdge {
	if !isBorderlessResize() {
		return 0
	}
	r := windowBounds()
	w, h := int(r.Right-r.Left), int(r.Bottom-r.Top)
	band := 8
	if procGetDpiForWindow.Find() == nil {
		if dpi, _, _ := procGetDpiForWindow.Call(app.hwnd); dpi > 0 && dpi <= 768 {
			band = int((8*dpi + 48) / 96)
		}
	}
	band = min(band, max(1, min(w, h)/6))
	shape := shapeRectangle
	if app.windowMode == styleEllipse {
		shape = shapeEllipse
	} else if app.windowMode == styleRounded {
		shape = shapeRounded
	}
	return borderlessEdge(shape, int(p.X-r.Left), int(p.Y-r.Top), w, h, band)
}
func cursorPoint() (p point, ok bool) {
	r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p, r != 0
}
func setResizeCursor(e resizeEdge) bool {
	var id uintptr
	switch e {
	case edgeLeft, edgeRight:
		id = 32644 // IDC_SIZEWE
	case edgeTop, edgeBottom:
		id = 32645 // IDC_SIZENS
	case edgeLeft | edgeTop, edgeRight | edgeBottom:
		id = 32642 // IDC_SIZENWSE
	case edgeRight | edgeTop, edgeLeft | edgeBottom:
		id = 32643 // IDC_SIZENESW
	default:
		return false
	}
	c, _, _ := procLoadCursor.Call(0, id)
	if c == 0 {
		return false
	}
	procSetCursor.Call(c)
	return true
}
func beginMouseResize() bool {
	p, ok := cursorPoint()
	if !ok {
		return false
	}
	e := edgeAtScreen(p)
	if e == 0 {
		return false
	}
	r := windowBounds()
	dragResize.edge = e
	dragResize.start = p
	dragResize.bounds = resizeBounds{int(r.Left), int(r.Top), int(r.Right - r.Left), int(r.Bottom - r.Top)}
	procSetCapture.Call(app.hwnd)
	if c, _, _ := procGetCapture.Call(); c != app.hwnd {
		dragResize.edge = 0
		return false
	}
	setResizeCursor(e)
	return true
}
func moveMouseResize() bool {
	if dragResize.edge == 0 {
		return false
	}
	if !isBorderlessResize() {
		endMouseResize()
		return true
	}
	p, ok := cursorPoint()
	if !ok {
		return true
	}
	shift, _, _ := procGetKeyState.Call(0x10)
	r := resizeDragged(dragResize.bounds, dragResize.edge, int(p.X-dragResize.start.X), int(p.Y-dragResize.start.Y), shift&0x8000 != 0)
	cur := windowBounds()
	if int(cur.Left) != r.X || int(cur.Top) != r.Y || int(cur.Right-cur.Left) != r.W || int(cur.Bottom-cur.Top) != r.H {
		procSetWindowPos.Call(app.hwnd, 0, uintptr(int64(r.X)), uintptr(int64(r.Y)), uintptr(r.W), uintptr(r.H), swpNoZOrder|swpNoActivate)
	}
	setResizeCursor(dragResize.edge)
	return true
}
func endMouseResize() {
	if dragResize.edge == 0 {
		return
	}
	dragResize.edge = 0
	if c, _, _ := procGetCapture.Call(); c == app.hwnd {
		procReleaseCapture.Call()
	}
}
