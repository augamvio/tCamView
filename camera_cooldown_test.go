package main

import (
	"testing"
	"time"
)

func TestCameraCooldownStableIdentity(t *testing.T) {
	first := cameraSource{name: "LifeCam", id: "USB#A", legacyIndex: 0}
	second := cameraSource{name: "LifeCam", id: "USB#B", legacyIndex: 1}
	reordered := cameraSource{name: "LifeCam", id: "usb#a", legacyIndex: 7}
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	var c cameraCooldowns
	c.mark(first, now, 30*time.Second)
	if !c.blocked(reordered, now.Add(time.Second)) {
		t.Fatal("same ID must remain blocked after menu reordering")
	}
	if c.blocked(second, now) {
		t.Fatal("same-name second device must not be blocked")
	}
	if c.blocked(first, now.Add(30*time.Second)) {
		t.Fatal("cooldown must expire")
	}
}

func TestCameraCooldownAllBlockedUntil(t *testing.T) {
	devices := []cameraSource{{name: "one", id: "1"}, {name: "two", id: "2"}}
	now := time.Now()
	var c cameraCooldowns
	c.mark(devices[0], now, 30*time.Second)
	if _, all := c.allBlockedUntil(devices, now); all {
		t.Fatal("one camera remains eligible")
	}
	c.mark(devices[1], now, 45*time.Second)
	deadline, all := c.allBlockedUntil(devices, now)
	if !all || !deadline.Equal(now.Add(30*time.Second)) {
		t.Fatalf("wrong retry deadline: %v %v", deadline, all)
	}
	c.clear(devices[0])
	if _, all := c.allBlockedUntil(devices, now); all {
		t.Fatal("manual override should clear only chosen camera")
	}
	c.mark(devices[0], now, 30*time.Second)
	c.clearAll()
	if c.blocked(devices[1], now) {
		t.Fatal("clear all must release cooldown")
	}
}

func TestCameraCooldownNoIDDoesNotMergeDuplicateNames(t *testing.T) {
	a := cameraSource{name: "Virtual Camera", legacyIndex: 0}
	b := cameraSource{name: "Virtual Camera", legacyIndex: 1}
	if cameraCooldownKey(a) == cameraCooldownKey(b) {
		t.Fatal("duplicate names merged")
	}
}

func TestBandwidthBackoffIsPerCameraAndBounded(t *testing.T) {
	now := time.Date(2026, 11, 23, 21, 0, 0, 0, time.UTC)
	a := cameraSource{name: "LifeCam", id: "A", directShow: true}
	aReordered := cameraSource{name: "LifeCam", id: "a", directShow: true, dshowIndex: 7}
	b := cameraSource{name: "LifeCam", id: "B", directShow: true}
	var c cameraCooldowns
	delays := []time.Duration{25 * time.Second, 50 * time.Second, 100 * time.Second, 120 * time.Second, 120 * time.Second}
	for i, want := range delays {
		got := c.markFailure(a, now, true)
		if !got.Equal(now.Add(want)) {
			t.Fatalf("failure %d: delay = %v, want %v", i+1, got.Sub(now), want)
		}
		if !c.blocked(aReordered, now.Add(time.Second)) {
			t.Fatal("device ID was not stable across camera enumeration")
		}
		if c.blocked(b, now) {
			t.Fatal("a failure incorrectly blocks another physical camera")
		}
	}
	c.clear(a)
	if got := c.markFailure(a, now, true); !got.Equal(now.Add(25 * time.Second)) {
		t.Fatalf("recovery did not reset backoff: %v", got.Sub(now))
	}
}

func TestOtherErrorUsesShorterBackoff(t *testing.T) {
	var c cameraCooldowns
	now := time.Now()
	dev := cameraSource{id: "error", directShow: true}
	if got := c.markFailure(dev, now, false); !got.Equal(now.Add(5 * time.Second)) {
		t.Fatal("generic error backoff should initially be 5 seconds")
	}
	for i := 0; i < 10; i++ {
		got := c.markFailure(dev, now, false)
		if got.After(now.Add(45 * time.Second)) {
			t.Fatal("generic backoff exceeded limit")
		}
	}
}

func TestRetrySkipsReservedAndRespectsCooldown(t *testing.T) {
	now := time.Now()
	reserved := cameraSource{id: "reserved", directShow: true}
	cooling := cameraSource{id: "cool", directShow: true}
	other := cameraSource{id: "other", directShow: true}
	devs := []cameraSource{reserved, cooling}
	var c cameraCooldowns
	deadline := c.markFailure(cooling, now, true)
	onlyReserved := func(d cameraSource) bool { return d.id == "reserved" }
	next, eligible := c.nextEligibleUnreserved(devs, now, onlyReserved)
	if !eligible || !next.Equal(deadline) {
		t.Fatalf("wrong retry target: %v eligible=%v want=%v", next, eligible, deadline)
	}
	if _, eligible := c.nextEligibleUnreserved(devs, now, func(cameraSource) bool { return true }); eligible {
		t.Fatal("reserved cameras should not be automatic retry candidates")
	}
	devs = append(devs, other)
	next, eligible = c.nextEligibleUnreserved(devs, now, onlyReserved)
	if !eligible || !next.Equal(now) {
		t.Fatal("a different available camera should be attempted immediately")
	}
}
