//go:build windows

package main

import (
	"bytes"
	"testing"
)

func TestClipboardCopySourceAndFlips(t *testing.T) {
	oldFrame, oldW, oldH := app.frame, app.width, app.height
	oldTopDown, oldSource := app.topDown, app.frameIsClipboard
	oldView := app.clipboardView.Load()
	oldHFlip, oldVFlip := app.horizontalFlip, app.verticalFlip
	t.Cleanup(func() {
		app.frame, app.width, app.height = oldFrame, oldW, oldH
		app.topDown, app.frameIsClipboard = oldTopDown, oldSource
		app.clipboardView.Store(oldView)
		app.horizontalFlip, app.verticalFlip = oldHFlip, oldVFlip
	})
	pixels := func(ids ...byte) []byte {
		var out []byte
		for _, id := range ids {
			out = append(out, id, 0, 0, 255)
		}
		return out
	}
	for _, tc := range []struct {
		name                                     string
		clipboard, paused, topDown, flipH, flipV bool
		want                                     []byte
	}{
		{"camera unchanged", false, false, true, false, false, pixels(1, 2, 3, 4)},
		{"camera horizontal", false, false, true, true, false, pixels(2, 1, 4, 3)},
		{"camera vertical", false, false, true, false, true, pixels(3, 4, 1, 2)},
		{"camera both", false, false, true, true, true, pixels(4, 3, 2, 1)},
		{"camera bottom-up", false, false, false, false, false, pixels(3, 4, 1, 2)},
		{"camera bottom-up both", false, false, false, true, true, pixels(2, 1, 4, 3)},
		{"clipboard no flips", true, true, true, false, false, pixels(1, 2, 3, 4)},
		{"clipboard horizontal ignored", true, true, true, true, false, pixels(1, 2, 3, 4)},
		{"clipboard vertical ignored", true, true, true, false, true, pixels(1, 2, 3, 4)},
		{"clipboard both ignored", true, true, true, true, true, pixels(1, 2, 3, 4)},
		{"resume retained clipboard", true, false, true, true, true, pixels(1, 2, 3, 4)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app.frame, app.width, app.height = pixels(1, 2, 3, 4), 2, 2
			app.topDown, app.frameIsClipboard = tc.topDown, tc.clipboard
			app.clipboardView.Store(tc.paused)
			app.horizontalFlip, app.verticalFlip = tc.flipH, tc.flipV
			img, err := imageForClipboardCopy()
			if err != nil || img.Width != 2 || img.Height != 2 || !bytes.Equal(img.Pixels, tc.want) {
				t.Fatalf("got %+v, err=%v; want 2x2 pixels %v", img, err, tc.want)
			}
			if !bytes.Equal(app.frame, pixels(1, 2, 3, 4)) {
				t.Fatal("copy modified the source frame")
			}
		})
	}
}
