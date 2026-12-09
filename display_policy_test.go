package main

import "testing"

func TestClipboardModesAreIndependent(t *testing.T) {
	cases := []struct{ mode, want int }{
		{pictureZoom, pictureZoom},
		{pictureStretch, pictureStretch},
		{pictureCenter, pictureCenter},
		{pictureAltStretch, pictureAltStretch},
	}
	for _, tc := range cases {
		m, c, h, v := displayPolicy(tc.mode, 25, true, true, true)
		if m != tc.want || c != 0 || h || v {
			t.Fatalf("clipboard mode %d became %d, want %d; crop=%d flipH=%v flipV=%v", tc.mode, m, tc.want, c, h, v)
		}
	}
}
func TestCameraModeIsNotChanged(t *testing.T) {
	m, c, h, v := displayPolicy(pictureAltStretch, 15, true, false, false)
	if m != pictureAltStretch || c != 15 || !h || v {
		t.Fatal("camera display settings unexpectedly changed")
	}
}
func TestFourRawGeometryModes(t *testing.T) {
	// Native image 800x600 inside 640x480, in a smaller window for a clear difference.
	z := renderGeometry(800, 600, 400, 320, pictureZoom, 0)
	c := renderGeometry(800, 600, 400, 320, pictureCenter, 0)
	s := renderGeometry(800, 600, 400, 320, pictureStretch, 0)
	a := renderGeometry(800, 600, 400, 320, pictureAltStretch, 0)
	if z.Dst.W != 400 || z.Dst.H != 300 || z.Dst.Y != 10 {
		t.Fatalf("Zoom image should be fitted: %+v", z)
	}
	if c.Src.W != 400 || c.Src.H != 320 || c.Dst.W != 400 || c.Dst.H != 320 {
		t.Fatalf("Center image should be shown unscaled and clipped: %+v", c)
	}
	if s.Dst.W != 400 || s.Dst.H != 320 || s.Src.W != 800 || s.Src.H != 600 {
		t.Fatalf("Stretch should use entire source and destination: %+v", s)
	}
	if a.Src.W != 750 || a.Src.H != 600 || a.Src.X != 25 || a.Dst.W != 400 || a.Dst.H != 320 {
		t.Fatalf("Alt.Stretch should crop center for aspect ratio: %+v", a)
	}
}

func TestClipboardAltStretchDiffersFromStretch(t *testing.T) {
	for _, dims := range [][4]int{{800, 600, 400, 320}, {1920, 1080, 500, 500}, {500, 800, 1200, 400}} {
		srcW, srcH, dstW, dstH := dims[0], dims[1], dims[2], dims[3]
		sm, _, _, _ := displayPolicy(pictureStretch, 10, false, false, true)
		am, _, _, _ := displayPolicy(pictureAltStretch, 10, false, false, true)
		a := renderGeometry(srcW, srcH, dstW, dstH, am, 0)
		b := renderGeometry(srcW, srcH, dstW, dstH, sm, 0)
		if a == b || a.Dst != b.Dst || (a.Src.W >= b.Src.W && a.Src.H >= b.Src.H) {
			t.Fatalf("clipboard Alt.Stretch must crop source and fill destination for %v: %#v vs %#v", dims, a, b)
		}
	}
}

func TestPictureModeFollowsFrameSource(t *testing.T) {
	for _, camera := range []int{pictureZoom, pictureStretch, pictureCenter, pictureAltStretch} {
		for _, clipboard := range []int{pictureZoom, pictureStretch, pictureCenter, pictureAltStretch} {
			if pictureModeForFrame(camera, clipboard, true) != clipboard ||
				pictureModeForFrame(camera, clipboard, false) != camera {
				t.Fatalf("incorrect mode for camera=%d clipboard=%d", camera, clipboard)
			}
		}
	}
}
