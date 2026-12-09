package main

import "strings"

// Only the known software OBS device can be explicitly shared. DirectShow
// is a backend, not an indication that a physical device can be shared.
func manualCameraBlocked(device cameraSource, reservedByOther bool) bool {
	shareable := device.directShow && strings.EqualFold(device.name, "OBS Virtual Camera") && strings.HasPrefix(strings.ToLower(device.id), "@device:sw:")
	return reservedByOther && !shareable
}
