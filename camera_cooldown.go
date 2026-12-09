package main

import (
	"fmt"
	"strings"
	"time"
)

// cameraCooldowns records failures by stable device identity, not by the
// transient index shown in the menu. Automatic recovery skips these devices;
// an explicit manual selection can still try them immediately.
type cameraCooldowns struct {
	until    map[string]time.Time
	failures map[string]int
}

func cameraCooldownKey(device cameraSource) string {
	backend := device.preference().Backend
	if device.id != "" {
		return backend + "|id:" + strings.ToLower(device.id)
	}
	// Rare virtual sources have no device path. Include the backend-local
	// index to avoid confusing two devices sharing the same friendly name.
	index := device.legacyIndex
	if device.directShow {
		index = device.dshowIndex
	}
	return fmt.Sprintf("%s|name:%s|index:%d", backend, strings.ToLower(device.name), index)
}

func (c *cameraCooldowns) mark(device cameraSource, now time.Time, duration time.Duration) time.Time {
	if c.until == nil {
		c.until = make(map[string]time.Time)
	}
	deadline := now.Add(duration)
	c.until[cameraCooldownKey(device)] = deadline
	return deadline
}

// markFailure increases the retry interval only for the device that failed.
// Bandwidth failures need a longer rest because reopening the same USB
// isochronous stream immediately cannot create bandwidth. A successful first
// frame resets this history via clear().
func (c *cameraCooldowns) markFailure(device cameraSource, now time.Time, bandwidth bool) time.Time {
	if c.failures == nil {
		c.failures = make(map[string]int)
	}
	key := cameraCooldownKey(device)
	c.failures[key]++
	attempt := c.failures[key]
	if attempt > 4 { // bounded exponential backoff, even during hours of failure
		attempt = 4
	}
	base, maxWait := 5*time.Second, 45*time.Second
	if bandwidth {
		base, maxWait = 25*time.Second, 120*time.Second
	}
	wait := base * time.Duration(1<<(attempt-1))
	if wait > maxWait {
		wait = maxWait
	}
	return c.mark(device, now, wait)
}

// nextEligibleUnreserved returns the earliest retry time among devices not
// owned by another instance. Reserved cameras do not force a scan every 2s.
// If every unreserved device is cooling down, the caller can sleep until the
// earliest deadline rather than enumerate USB filters in a tight loop.
func (c *cameraCooldowns) nextEligibleUnreserved(devices []cameraSource, now time.Time, reserved func(cameraSource) bool) (time.Time, bool) {
	var earliest time.Time
	anyFree := false
	for _, d := range devices {
		if reserved(d) {
			continue
		}
		anyFree = true
		if !c.blocked(d, now) {
			return now, true
		}
		deadline := c.until[cameraCooldownKey(d)]
		if earliest.IsZero() || deadline.Before(earliest) {
			earliest = deadline
		}
	}
	return earliest, anyFree
}

func (c *cameraCooldowns) blocked(device cameraSource, now time.Time) bool {
	deadline, exists := c.until[cameraCooldownKey(device)]
	if !exists {
		return false
	}
	if !now.Before(deadline) {
		delete(c.until, cameraCooldownKey(device))
		return false
	}
	return true
}

func (c *cameraCooldowns) clear(device cameraSource) {
	key := cameraCooldownKey(device)
	delete(c.until, key)
	delete(c.failures, key)
}
func (c *cameraCooldowns) clearAll() {
	clear(c.until)
	clear(c.failures)
}

// allBlockedUntil returns the first moment at which one enumerated source may
// be retried, but only if every available source is in cooldown. It prevents
// exhausting short retry budgets while all cameras are deliberately skipped.
func (c *cameraCooldowns) allBlockedUntil(devices []cameraSource, now time.Time) (time.Time, bool) {
	if len(devices) == 0 {
		return time.Time{}, false
	}
	var first time.Time
	for _, d := range devices {
		if !c.blocked(d, now) {
			return time.Time{}, false
		}
		deadline := c.until[cameraCooldownKey(d)]
		if first.IsZero() || deadline.Before(first) {
			first = deadline
		}
	}
	return first, true
}
