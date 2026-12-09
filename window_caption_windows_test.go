//go:build windows

package main

import "testing"

func TestWindowCaption(t *testing.T) {
	for mode, name := range []string{"zoom", "stretch", "center", "alt.stretch"} {
		cameraKey, camera := windowCaption(mode, false)
		clipKey, clip := windowCaption(mode, true)
		if camera != "tCamView ("+name+")" || clip != "tCamView (clipboard, "+name+")" {
			t.Fatalf("mode %d: camera=%q, clipboard=%q", mode, camera, clip)
		}
		if cameraKey != mode || clipKey != mode+4 {
			t.Fatalf("mode %d: incorrect caption cache keys %d, %d", mode, cameraKey, clipKey)
		}
	}
	for _, clip := range []bool{false, true} {
		key, title := windowCaption(-1, clip)
		wantKey, wantTitle := windowCaption(pictureAltStretch, clip)
		if key != wantKey || title != wantTitle {
			t.Fatal("invalid mode must fall back to alt.stretch")
		}
	}
}
