package main

import "time"

// A profile is verified only by distinct successfully converted frames over
// a continuous observation window, not by polling the same last frame.
type modeHealth struct {
	first, last time.Time
	frames      int
}

func (h *modeHealth) observe(now time.Time) bool {
	if now.IsZero() || !now.After(h.last) {
		return false
	}
	if h.last.IsZero() || now.Sub(h.last) > 1500*time.Millisecond {
		h.first = now
		h.frames = 0
	}
	h.last = now
	h.frames++
	return h.frames >= 4 && now.Sub(h.first) >= 3*time.Second
}
