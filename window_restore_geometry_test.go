package main

import "testing"

func TestRestoredClientGeometryNormalWindow(t *testing.T) {
	// Typical Win32 non-client margins: 8px side, 31px top, 8px bottom.
	x, y, w, h, ok := restoredClientGeometry(192, 119, 816, 639, -8, -31, 8, 8)
	if !ok || x != 200 || y != 150 || w != 800 || h != 600 {
		t.Fatalf("restored normal window = (%d,%d) %dx%d valid=%v", x, y, w, h, ok)
	}
}
func TestRestoredClientGeometryBorderless(t *testing.T) {
	x, y, w, h, ok := restoredClientGeometry(-450, 200, 640, 480, 0, 0, 0, 0)
	if !ok || x != -450 || y != 200 || w != 640 || h != 480 {
		t.Fatalf("restored borderless window = (%d,%d) %dx%d valid=%v", x, y, w, h, ok)
	}
}
func TestRestoredClientGeometryRejectsInvalid(t *testing.T) {
	_, _, _, _, ok := restoredClientGeometry(170, 120, 24, 24, -8, -31, 8, 8)
	if ok {
		t.Fatal("invalid prior window should not replace saved geometry")
	}
}
