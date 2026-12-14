package main

import (
	"testing"
	"time"
)

func TestScreenCaptureReady(t *testing.T) {
	start := time.Unix(100, 0)
	due := start.Add(menuCaptureDelay)
	for _, tc := range []struct {
		name              string
		now, due, settled time.Time
		active, want      bool
	}{
		{"no pending capture", due, time.Time{}, time.Time{}, false, false},
		{"early timer", start, due, due, false, false},
		{"menu still open", due, due, due, true, false},
		{"menu reopened and fading", due, due, due.Add(menuCaptureDelay), false, false},
		{"menu settled", due, due, due, false, true},
		{"delayed screen settled", start.Add(delayedScreenCaptureDelay), start.Add(delayedScreenCaptureDelay), time.Time{}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := screenCaptureReady(tc.now, tc.due, tc.settled, tc.active); got != tc.want {
				t.Fatalf("got %t want %t", got, tc.want)
			}
		})
	}
}
