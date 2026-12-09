package main

import "testing"

func TestScalingQuality(t *testing.T) {
	for _, tc := range []struct {
		name           string
		sw, sh, dw, dh int
		moderate, high bool
	}{
		{"down", 1920, 1080, 640, 360, true, true},
		{"up", 320, 240, 640, 480, false, true},
		{"native", 640, 480, 640, 480, false, false},
		{"mixed", 640, 480, 320, 960, true, true},
		{"one axis up", 640, 480, 640, 960, false, true},
		{"one axis down", 640, 480, 640, 240, true, true},
		{"invalid", 0, 480, 640, 240, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := frameGeometry{Src: frameRect{W: tc.sw, H: tc.sh}, Dst: frameRect{W: tc.dw, H: tc.dh}}
			for _, q := range []struct {
				quality scalingQuality
				want    bool
			}{
				{scalingFast, false}, {scalingModerate, tc.moderate}, {scalingHigh, tc.high}, {"", tc.moderate}, {"invalid", tc.moderate},
			} {
				if got := useHalftone(q.quality, g); got != q.want {
					t.Fatalf("%s: got %v want %v", q.quality, got, q.want)
				}
			}
		})
	}
}

func TestScalingUsesActualGeometry(t *testing.T) {
	// Center crops a large image without resampling it.
	center := renderGeometry(1920, 1080, 320, 240, pictureCenter, 0)
	if useHalftone(scalingHigh, center) {
		t.Fatal("native-size crop is not scaling")
	}
	// Crop zoom in Center mode does require resampling.
	cropped := renderGeometry(640, 480, 640, 480, pictureCenter, 60)
	if !useHalftone(scalingHigh, cropped) || useHalftone(scalingModerate, cropped) {
		t.Fatal("crop enlargement must use High only")
	}
}
