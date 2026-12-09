package main

import "testing"

func TestBorderlessEdges(t *testing.T) {
	for _, v := range []struct {
		s, x, y int
		want    resizeEdge
	}{
		{shapeRectangle, 0, 0, edgeLeft | edgeTop}, {shapeRectangle, 319, 0, edgeTop}, {shapeRectangle, 0, 239, edgeLeft}, {shapeRectangle, 320, 240, 0},
		{shapeEllipse, 0, 239, edgeLeft}, {shapeEllipse, 319, 0, edgeTop}, {shapeEllipse, 320, 240, 0}, {shapeEllipse, 0, 0, 0}, {shapeEllipse, 100, 65, edgeLeft | edgeTop},
		{shapeRounded, 0, 0, 0}, {shapeRounded, 18, 18, edgeLeft | edgeTop}, {shapeRounded, 320, 240, 0},
	} {
		if got := borderlessEdge(v.s, v.x, v.y, 640, 480, 8); got != v.want {
			t.Errorf("shape %d at %d,%d got %d want %d", v.s, v.x, v.y, got, v.want)
		}
	}
}
func TestBorderlessDrag(t *testing.T) {
	a := resizeBounds{100, 200, 640, 480}
	for _, v := range []struct {
		e      resizeEdge
		dx, dy int
		shift  bool
		want   resizeBounds
	}{
		{edgeRight, 160, 0, false, resizeBounds{100, 200, 800, 480}},
		{edgeLeft, 160, 0, false, resizeBounds{260, 200, 480, 480}},
		{edgeTop, 0, 80, false, resizeBounds{100, 280, 640, 400}},
		{edgeLeft | edgeTop, -160, -120, true, resizeBounds{-60, 80, 800, 600}},
		{edgeRight, 160, 0, true, resizeBounds{100, 140, 800, 600}},
		{edgeBottom, 0, 120, true, resizeBounds{20, 200, 800, 600}},
		{edgeLeft, 10000, 0, false, resizeBounds{580, 200, 160, 480}},
	} {
		if got := resizeDragged(a, v.e, v.dx, v.dy, v.shift); got != v.want {
			t.Errorf("%+v got %+v want %+v", v, got, v.want)
		}
	}
}
func TestDelayedCaptureSource(t *testing.T) {
	for _, s := range []string{"", "unknown", "image"} {
		if normalizeCaptureSource(s) != captureSourceImage {
			t.Fatal(s)
		}
	}
	if normalizeCaptureSource("screen") != captureSourceScreen {
		t.Fatal("screen")
	}
}
