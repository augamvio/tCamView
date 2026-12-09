package main

// restoredClientGeometry converts a pre-fullscreen outer window rectangle
// back into client coordinates using the non-client margins calculated for
// the original window style. Those are the values persisted in settings.json.
func restoredClientGeometry(left, top, outerWidth, outerHeight,
	frameLeft, frameTop, frameRight, frameBottom int32) (x, y, width, height int32, ok bool) {
	width = outerWidth - (frameRight - frameLeft)
	height = outerHeight - (frameBottom - frameTop)
	if width < 160 || height < 100 {
		return 0, 0, 0, 0, false
	}
	return left - frameLeft, top - frameTop, width, height, true
}
