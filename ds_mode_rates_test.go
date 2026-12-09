package main

import (
	"encoding/binary"
	"testing"
)

func TestFrameRangeAndEvidence(t *testing.T) {
	b := make([]byte, 128)
	binary.LittleEndian.PutUint64(b[104:], 333333)
	binary.LittleEndian.PutUint64(b[112:], 2000000)
	min, max, ok := dsFrameRange(b)
	if !ok || min != 333333 || max != 2000000 {
		t.Fatal(min, max, ok)
	}
	base := dsStreamMode{Index: 38, Width: 640, Height: 480, FPS: 1e7 / 333333.0, Subtype: "MJPG", Interval: 333333}
	modes := dsEvidenceModes(base, []int64{333333, 666667, 1333333, 666667, 0, -1}, min, max, nil)
	if len(modes) != 3 {
		t.Fatal(modes)
	}
	for _, m := range modes {
		if dsNativeCap(m.Index) != 38 {
			t.Fatal(m)
		}
	}
	if len(dsEvidenceModes(base, nil, min, max, nil)) != 1 {
		t.Fatal("range invented rates")
	}
	if _, _, ok := dsFrameRange(b[:120]); ok {
		t.Fatal("invalid ABI accepted")
	}
	m, ok := dsChooseMode(modes, -1, resolutionPreference{}, false)
	if !ok || m.Index != base.Index {
		t.Fatal(m, ok)
	}
	m, ok = dsChooseMode(modes, -1, resolutionPreference{Width: 640, Height: 480, FPS: 15, Subtype: "MJPG"}, false)
	if !ok || !m.RequestedRate || m.Interval != 666667 {
		t.Fatal(m, ok)
	}
	for _, fps := range []float64{24, 25, 29.97} {
		if _, ok := dsFindRemembered(modes, resolutionPreference{Width: 640, Height: 480, FPS: fps, Subtype: "MJPG"}, false); ok {
			t.Fatal("invented", fps)
		}
	}
}
func TestEvidenceFallbackScopedAndListedRates(t *testing.T) {
	base := dsStreamMode{Index: 2, Width: 640, Height: 480, FPS: 30, Subtype: "YUY2", Interval: 333333}
	history := []resolutionPreference{{Width: 640, Height: 480, FPS: 15, Subtype: "YUY2"}, {Width: 640, Height: 480, FPS: 25, Subtype: "MJPG"}, {Width: 320, Height: 240, FPS: 24, Subtype: "YUY2"}, {Width: 640, Height: 480, FPS: 60, Subtype: "YUY2"}}
	fallback := dsEvidenceModes(base, nil, 333333, 1333333, history)
	if len(fallback) != 2 || !dsRateMatches(fallback[1].FPS, 15) {
		t.Fatal(fallback)
	}
	listed := dsEvidenceModes(base, []int64{333667, 400000, 416667}, 333333, 1333333, history)
	if len(listed) != 4 {
		t.Fatal(listed)
	}
	for _, fps := range []float64{24, 25, 29.97} {
		if _, ok := dsFindRemembered(listed, resolutionPreference{Width: 640, Height: 480, FPS: fps, Subtype: "YUY2"}, false); !ok {
			t.Fatal("missing", fps)
		}
	}
	if _, ok := dsFindRemembered(listed, history[0], false); ok {
		t.Fatal("fallback history leaked into explicit list")
	}
	if len(dsRememberEvidence(history, history[0])) != len(history) {
		t.Fatal("duplicate history")
	}
}
func TestReenumeratedSelectionUsesExactMode(t *testing.T) {
	modes := []dsStreamMode{{Index: 1, Width: 640, Height: 480, FPS: 30, Subtype: "YUY2"}, {Index: 2, Width: 640, Height: 480, FPS: 15, Subtype: "YUY2"}}
	want := resolutionPreference{Width: 640, Height: 480, FPS: 15, Subtype: "YUY2"}
	got, ok := dsChooseMode(modes, 1, want, false)
	if !ok || got.Index != 2 {
		t.Fatal(got, ok)
	}
	want.FPS = 25
	if _, ok := dsChooseMode(modes, 1, want, false); ok {
		t.Fatal("wrong mode accepted")
	}
}
func TestMenuNativeAndRequested(t *testing.T) {
	modes := []videoFormat{{NativeIndex: 1, Width: 640, Height: 480, FPS: 15, Subtype: "YUY2"}, {NativeIndex: 4098, Width: 640, Height: 480, FPS: 15, Subtype: "YUY2", RequestedRate: true}}
	g := groupVideoModes(modes, -1)
	if len(g) != 1 || len(g[0].Modes) != 1 || g[0].Modes[0].NativeIndex != 1 {
		t.Fatal(g)
	}
	g = groupVideoModes(modes, 4098)
	if g[0].Modes[0].NativeIndex != 4098 || modeLeafLabel(g[0].Modes[0]) != "15 fps - YUY2" {
		t.Fatal(g)
	}
}
