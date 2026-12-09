package main

import "testing"

func TestNativeModeRanking(t *testing.T) {
	candidates := []struct {
		w, h int
		fps  float64
	}{
		{1920, 1080, 30}, {1280, 720, 30}, {640, 480, 30}, {320, 240, 30},
	}
	bestBalanced, bestHD := 0, 0
	for i := 1; i < len(candidates); i++ {
		c, b, h := candidates[i], candidates[bestBalanced], candidates[bestHD]
		if nativeFormatScore(c.w, c.h, c.fps, false) < nativeFormatScore(b.w, b.h, b.fps, false) {
			bestBalanced = i
		}
		if nativeFormatScore(c.w, c.h, c.fps, true) < nativeFormatScore(h.w, h.h, h.fps, true) {
			bestHD = i
		}
	}
	if bestBalanced != 2 {
		t.Errorf("balanced picked %v", candidates[bestBalanced])
	}
	if bestHD != 1 {
		t.Errorf("HD picked %v", candidates[bestHD])
	}
}
func TestFPSPreference(t *testing.T) {
	at30 := nativeFormatScore(640, 480, 30, false)
	at60 := nativeFormatScore(640, 480, 60, false)
	at15 := nativeFormatScore(640, 480, 15, false)
	if !(at30 < at60 && at30 < at15) {
		t.Fatalf("FPS preference: 30=%d 60=%d 15=%d", at30, at60, at15)
	}
}

func TestAutomaticHDHasFrameRateFloor(t *testing.T) {
	if nativeFormatScore(1280, 720, 5, true) <= nativeFormatScore(640, 480, 30, true) {
		t.Fatal("should prefer 480p30 to 720p5")
	}
}
