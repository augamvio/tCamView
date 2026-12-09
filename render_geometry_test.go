package main

import "testing"

func TestAltStretchCrop(t *testing.T) {
	g := renderGeometry(1280, 720, 600, 600, pictureAltStretch, 0)
	if g.Src.W != 720 || g.Src.H != 720 || g.Src.X != 280 || g.Dst.W != 600 {
		t.Fatalf("got %+v", g)
	}
}
func TestEllipseGeometryIndependent(t *testing.T) {
	g := renderGeometry(640, 480, 720, 540, pictureAltStretch, 0)
	if g.Src.W != 640 || g.Src.H != 480 || g.Dst.W != 720 || g.Dst.H != 540 {
		t.Fatalf("got %+v", g)
	}
}
func TestZoomLetterbox(t *testing.T) {
	g := renderGeometry(640, 480, 800, 800, pictureZoom, 0)
	if g.Dst.H != 600 || g.Dst.Y != 100 {
		t.Fatalf("got %+v", g)
	}
}
func TestCenter(t *testing.T) {
	g := renderGeometry(640, 480, 320, 240, pictureCenter, 0)
	if g.Src.X != 160 || g.Src.Y != 120 || g.Src.W != 320 || g.Src.H != 240 {
		t.Fatalf("got %+v", g)
	}
}

func TestCropPixelsPreservesRatio(t *testing.T) {
	g := renderGeometry(640, 480, 320, 240, pictureAltStretch, 5)
	if g.Src.X != 5 || g.Src.Y != 4 || g.Src.W != 630 || g.Src.H != 472 {
		t.Fatalf("got %+v", g)
	}
}
