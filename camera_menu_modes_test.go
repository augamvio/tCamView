package main

import "testing"

func TestGroupedModes(t *testing.T) {
	modes := []videoFormat{{1, 640, 480, 30, "YUY2", false}, {2, 640, 480, 30, "MJPG", false}, {3, 640, 480, 30, "NV12", false}, {4, 640, 480, 15, "MJPG", false}, {5, 160, 120, 5, "YUY2", false}, {6, 640, 480, 30, "NV12", false}, {7, 1280, 720, 29.97, "MJPG", false}}
	g := groupVideoModes(modes, 6)
	if len(g) != 3 || g[0].Width != 1280 || g[2].Width != 160 {
		t.Fatalf("groups=%+v", g)
	}
	m := g[1].Modes
	if len(m) != 4 || m[0].NativeIndex != 2 || m[1].NativeIndex != 6 || m[2].NativeIndex != 1 || m[3].NativeIndex != 4 {
		t.Fatalf("modes=%+v", m)
	}
	if modeLeafLabel(g[0].Modes[0]) != "29.97 fps - MJPG" {
		t.Fatal("fractional fps lost")
	}
}
func TestGroupedModesNoGlobalLimit(t *testing.T) {
	var modes []videoFormat
	for i := 0; i < 150; i++ {
		modes = append(modes, videoFormat{i, 320 + i*2, 240, 15, "NV12", false})
	}
	if len(groupVideoModes(modes, -1)) != 150 {
		t.Fatal("truncated")
	}
}
