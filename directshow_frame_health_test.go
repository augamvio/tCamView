package main

import (
	"testing"
	"time"
)

func TestDirectShowFrameStalled(t *testing.T) {
	start := time.Unix(1700000000, 0)
	if directShowFrameStalled(start, time.Time{}, start.Add(time.Second), 3*time.Second) {
		t.Fatal("normal startup flagged as stalled")
	}
	if !directShowFrameStalled(start, time.Time{}, start.Add(4*time.Second), 3*time.Second) {
		t.Fatal("missing startup frames not reported")
	}
	last := start.Add(5 * time.Second)
	if directShowFrameStalled(start, last, start.Add(6*time.Second), 3*time.Second) {
		t.Fatal("short gap flagged")
	}
	if !directShowFrameStalled(start, last, start.Add(9*time.Second), 3*time.Second) {
		t.Fatal("sustained stall missed")
	}
	if directShowFrameStalled(start, last, start.Add(4*time.Second), 3*time.Second) {
		t.Fatal("clock reversal flagged")
	}
}
