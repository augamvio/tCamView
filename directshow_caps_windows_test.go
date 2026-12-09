//go:build windows

package main

import "testing"

func TestPrioritizesMJPG(t *testing.T) {
	m := []dsStreamMode{{Index: 1, Width: 640, Height: 480, FPS: 15, Subtype: "YUY2"}, {Index: 2, Width: 640, Height: 480, FPS: 30, Subtype: "MJPG"}, {Index: 3, Width: 1280, Height: 720, FPS: 30, Subtype: "MJPG"}}
	got, ok := dsChooseMode(m, -1, resolutionPreference{}, false)
	if !ok || got.Index != 2 {
		t.Fatalf("MJPG auto choice = %+v, ok=%t", got, ok)
	}
	got, ok = dsChooseMode(m, -1, resolutionPreference{}, true)
	if !ok || got.Index != 1 {
		t.Fatalf("uncompressed fallback = %+v, ok=%t", got, ok)
	}
	got, ok = dsChooseMode(m, 3, resolutionPreference{}, false)
	if !ok || got.Index != 3 {
		t.Fatalf("explicit mode choice = %+v, ok=%t", got, ok)
	}
}
func TestMenuIncludesUsefulResolutions(t *testing.T) {
	var modes []videoFormat
	for n := 0; n < 25; n++ {
		for _, fps := range []float64{15, 30, 24, 20, 10} {
			modes = append(modes, videoFormat{NativeIndex: len(modes), Width: 320 + n*64, Height: 240 + n*32, FPS: fps, Subtype: "MJPG"})
		}
	}
	modes = append(modes, videoFormat{NativeIndex: 999, Width: 640, Height: 480, FPS: 15, Subtype: "MJPG"})
	displayed := dshowMenuFormats(modes, 30)
	found := false
	for _, m := range displayed {
		if m.NativeIndex == 999 {
			found = true
		}
	}
	if !found {
		t.Fatalf("640x480 is absent: %+v", displayed)
	}
}

func TestNV12PreferredOverYUY2WhenAdvertised(t *testing.T) {
	modes := []dsStreamMode{
		{Index: 4, Width: 640, Height: 480, FPS: 30, Subtype: "YUY2"},
		{Index: 5, Width: 640, Height: 480, FPS: 30, Subtype: "NV12"},
	}
	preferred := resolutionPreference{Width: 640, Height: 480, FPS: 30}
	for _, fallback := range []bool{false, true} {
		m, ok := dsChooseMode(modes, -1, preferred, fallback)
		if !ok || m.Subtype != "NV12" || m.Index != 5 {
			t.Fatalf("NV12 selection: got %+v ok=%v fallback=%v", m, ok, fallback)
		}
	}
	m, ok := dsChooseMode(modes, 4, preferred, false)
	if !ok || m.Index != 4 {
		t.Fatalf("explicit YUY2 selection failed: %+v", m)
	}
}

func TestNoFabricatedNV12(t *testing.T) {
	modes := []dsStreamMode{{Index: 0, Width: 640, Height: 480, FPS: 30, Subtype: "YUY2"}}
	m, ok := dsChooseMode(modes, -1, resolutionPreference{}, false)
	if !ok || m.Subtype != "YUY2" {
		t.Fatalf("expected YUY2 for device without NV12: %+v ok=%v", m, ok)
	}
}

func TestMJPGStillWinsOverNV12(t *testing.T) {
	modes := []dsStreamMode{
		{Index: 1, Width: 640, Height: 480, FPS: 15, Subtype: "NV12"},
		{Index: 2, Width: 640, Height: 480, FPS: 15, Subtype: "MJPG"},
		{Index: 3, Width: 640, Height: 480, FPS: 15, Subtype: "YUY2"},
	}
	m, ok := dsChooseMode(modes, -1, resolutionPreference{}, false)
	if !ok || m.Index != 2 {
		t.Fatalf("MJPG precedence broken: %+v", m)
	}
	m, ok = dsChooseMode(modes, -1, resolutionPreference{}, true)
	if !ok || m.Index != 1 {
		t.Fatalf("NV12 raw fallback broken: %+v", m)
	}
}

func TestMenuShowsNativeNV12(t *testing.T) {
	modes := []videoFormat{
		{NativeIndex: 1, Width: 640, Height: 480, FPS: 30, Subtype: "YUY2"},
		{NativeIndex: 2, Width: 640, Height: 480, FPS: 30, Subtype: "NV12"},
	}
	for _, mode := range dshowMenuFormats(modes, 100) {
		if mode.NativeIndex == 2 {
			return
		}
	}
	t.Fatal("advertised NV12 capability missing from format menu")
}

func TestMissingExplicitIndex(t *testing.T) {
	modes := []dsStreamMode{{Index: 1, Width: 640, Height: 480, FPS: 30, Subtype: "MJPG"}}
	if _, ok := dsChooseMode(modes, 42, resolutionPreference{}, false); ok {
		t.Fatal("unknown explicit mode was silently substituted")
	}
}
