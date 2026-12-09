package main

import "time"

// directShowFrameStalled reports a sustained lack of new frames, not a
// harmless empty poll between two video callbacks. Used only for diagnostics.
func directShowFrameStalled(started, lastReceived, now time.Time, threshold time.Duration) bool {
	anchor := lastReceived
	if anchor.IsZero() {
		anchor = started
	}
	return !anchor.IsZero() && !now.Before(anchor) && now.Sub(anchor) >= threshold
}
