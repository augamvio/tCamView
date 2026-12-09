//go:build windows

package main

import "testing"

// Capture state can change before the pixel buffer does. Check both camera
// publication paths, including a rejected frame while clipboard view is active.
func TestClipboardFrameSourceDuringResume(t *testing.T) {
	// Suppress Win32 painting: this test exercises the frame state only.
	oldHWND, oldPending := app.hwnd, app.paintPending.Load()
	oldView, oldSource := app.clipboardView.Load(), app.frameIsClipboard
	oldCameraMode, oldClipboardMode := app.pictureMode, app.clipboardPictureMode
	oldFrame, oldWidth, oldHeight := app.frame, app.width, app.height
	oldTopDown, oldRevision := app.topDown, app.clipboardRevision
	oldSink := workerFrameSink
	t.Cleanup(func() {
		app.hwnd = oldHWND
		app.paintPending.Store(oldPending)
		app.clipboardView.Store(oldView)
		app.frameIsClipboard = oldSource
		app.pictureMode, app.clipboardPictureMode = oldCameraMode, oldClipboardMode
		app.frame, app.width, app.height = oldFrame, oldWidth, oldHeight
		app.topDown, app.clipboardRevision = oldTopDown, oldRevision
		workerFrameSink = oldSink
	})
	app.hwnd = 1
	app.paintPending.Store(true)
	app.frame = nil
	workerFrameSink = nil
	app.clipboardView.Store(false)
	app.pictureMode = pictureAltStretch
	checkPolicy := func(wantClipboard bool, wantMode int) {
		t.Helper()
		app.frameMu.Lock()
		defer app.frameMu.Unlock()
		if app.frameIsClipboard != wantClipboard {
			t.Fatalf("frame source = %v, want clipboard=%v", app.frameIsClipboard, wantClipboard)
		}
		mode := pictureModeForFrame(app.pictureMode, app.clipboardPictureMode, app.frameIsClipboard)
		m, c, h, v := displayPolicy(mode, 25, true, true, app.frameIsClipboard)
		if wantClipboard {
			if m != wantMode || c != 0 || h || v {
				t.Fatal("retained clipboard frame must not use camera transforms")
			}
		} else if m != wantMode || c != 25 || !h || !v {
			t.Fatal("new camera frame must use camera transforms")
		}
	}
	for _, owned := range []bool{false, true} {
		setStillFrame([]byte{1, 2, 3, 4}, 1, 1, true)
		checkPolicy(true, pictureStretch)
		for _, mode := range []int{pictureZoom, pictureCenter, pictureAltStretch} {
			setCurrentPictureMode(mode)
			if currentPictureMode() != mode || app.pictureMode != pictureAltStretch {
				t.Fatal("clipboard selection changed camera mode or did not take effect")
			}
			checkPolicy(true, mode)
			setStillFrame([]byte{4, 3, 2, 1}, 1, 1, true)
			checkPolicy(true, mode)
		}
		pixels := []byte{5, 6, 7, 8}
		publish := func() {
			if owned {
				publishOwnedFrame(&pixels, 1, 1, true)
			} else {
				setFrame(pixels, 1, 1, true)
			}
		}
		publish() // ignored while paused
		checkPolicy(true, pictureAltStretch)
		app.clipboardView.Store(false) // Space, before any camera frame
		checkPolicy(true, pictureAltStretch)
		setCurrentPictureMode(pictureZoom) // still displaying clipboard pixels
		checkPolicy(true, pictureZoom)
		publish() // first camera frame
		checkPolicy(false, pictureAltStretch)
	}
	setCurrentPictureMode(pictureCenter)
	setStillFrame([]byte{1, 2, 3, 4}, 1, 1, true)
	checkPolicy(true, pictureStretch)
	setCurrentPictureMode(pictureAltStretch)
	app.clipboardView.Store(false) // start resume, paste again before camera frame
	setStillFrame([]byte{4, 3, 2, 1}, 1, 1, true)
	checkPolicy(true, pictureStretch)
	app.clipboardView.Store(false)
	setFrame([]byte{5, 6, 7, 8}, 1, 1, true)
	checkPolicy(false, pictureCenter)
	setStillFrame([]byte{1, 2, 3, 4}, 1, 1, true)
	clearFrame()
	if app.frameIsClipboard || len(app.frame) != 0 {
		t.Fatal("clearing the frame must also clear its source")
	}
}
