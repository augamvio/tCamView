package main

// nativeFormatScore favors 1280x720 with around 30 fps in normal operation.
// Avoid choosing a 4K stream and converting every pixel merely to draw a
// small webcam overlay. Lower score is better.
func nativeFormatScore(w, h int, fps float64, hd bool) int {
	targetW, targetH := 640, 480
	if hd {
		targetW, targetH = 1280, 720
	}
	dx, dy := w-targetW, h-targetH
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	score := dx*3 + dy*3
	if w < 320 || h < 240 {
		score += 100000
	}
	if fps > 0 {
		if fps < 15 {
			score += 5000 + int((15-fps)*200)
		} else if fps < 20 {
			score += int((20 - fps) * 180)
		}
		if fps > 31 {
			score += int((fps - 30) * 100)
		}
		d := fps - 30
		if d < 0 {
			d = -d
		}
		score += int(d * 6)
	}
	return score
}
