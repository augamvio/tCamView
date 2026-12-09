package main

import "testing"

// Clipboard pixels never change size when the window changes size; the
// destination rectangle fills the currently available client dimensions.
func TestClipboardGeometryDuringResize(t *testing.T) {
	for _, c := range []struct{ w, h int }{
		{320, 240}, {641, 479}, {1440, 810}, {200, 900}, {1600, 300},
	} {
		mode, crop, flipH, flipV := displayPolicy(pictureStretch, 60, true, true, true)
		if mode != pictureStretch || crop != 0 || flipH || flipV {
			t.Fatal("still-image policy must ignore live-camera transforms")
		}
		g := renderGeometry(1920, 1080, c.w, c.h, mode, crop)
		if g.Src != (frameRect{0, 0, 1920, 1080}) {
			t.Fatalf("clipboard image cropped at %dx%d: %+v", c.w, c.h, g.Src)
		}
		if g.Dst != (frameRect{0, 0, c.w, c.h}) {
			t.Fatalf("clipboard image did not fill %dx%d: %+v", c.w, c.h, g.Dst)
		}
	}
}
