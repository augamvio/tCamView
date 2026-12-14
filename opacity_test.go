package main

import "testing"

func TestOpacityAlpha(t *testing.T) {
	for _, tc := range []struct{ pct, want int }{{1, 1}, {10, 26}, {20, 51}, {30, 77}, {40, 102}, {60, 153}, {80, 204}, {100, 255}} {
		if got := opacityAlpha(tc.pct); got != tc.want {
			t.Errorf("opacity %d%%: alpha=%d, want %d", tc.pct, got, tc.want)
		}
	}
}
func TestMinimumOpacity(t *testing.T) {
	for _, pct := range []int{1, 10, 20, 30} {
		if !validMinimumOpacity(pct) {
			t.Errorf("valid minimum rejected: %d", pct)
		}
	}
	for _, pct := range []int{-1, 0, 2, 5, 100} {
		if validMinimumOpacity(pct) {
			t.Errorf("invalid minimum accepted: %d", pct)
		}
	}
}
func TestClampOpacity(t *testing.T) {
	for _, tc := range []struct{ alpha, minPct, want int }{{-4, 1, 1}, {0, 1, 1}, {1, 1, 1}, {6, 1, 6}, {250, 1, 250}, {260, 1, 255}, {1, 10, 26}, {1, 20, 51}, {1, 30, 77}, {100, 20, 100}, {255, 30, 255}} {
		if got := clampOpacity(tc.alpha, tc.minPct); got != tc.want {
			t.Errorf("clampOpacity(%d, %d)=%d, want %d", tc.alpha, tc.minPct, got, tc.want)
		}
	}
}
