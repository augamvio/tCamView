package main

// Picture Size Mode belongs to the displayed source, not to the capture
// pause/resume flag. A retained clipboard frame keeps its own mode until
// the first camera frame replaces it.
func pictureModeForFrame(cameraMode, clipboardMode int, clipboard bool) int {
	if clipboard {
		return clipboardMode
	}
	return cameraMode
}

// Clipboard images support all four modes, but not camera crop or flips.
func displayPolicy(mode, crop int, flipH, flipV, clipboard bool) (int, int, bool, bool) {
	if clipboard {
		return mode, 0, false, false
	}
	return mode, crop, flipH, flipV
}
