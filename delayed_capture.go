package main

import "time"

const (
	menuCaptureDelay          = 500 * time.Millisecond
	delayedScreenCaptureDelay = 250 * time.Millisecond
)

func screenCaptureReady(now, due, menuSettledAt time.Time, menuActive bool) bool {
	return !due.IsZero() && !menuActive && !now.Before(due) && !now.Before(menuSettledAt)
}

const (
	captureSourceImage  = "image"
	captureSourceScreen = "screen"
)

func normalizeCaptureSource(s string) string {
	if s == captureSourceScreen {
		return s
	}
	return captureSourceImage
}
