package main

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// All tCamView instances running in one Windows logon session use the same
// per-device reservation name. Names and DirectShow/MF indices are NOT reliable
// keys when the camera enumeration order changes between launches.
func cameraReservationName(device cameraSource) string {
	backend := device.preference().Backend
	identity := device.id
	if identity == "" {
		identity = "name:" + device.name
	}
	hash := sha256.Sum256([]byte(strings.ToLower(backend + ":" + identity)))
	return `Local\tCamView_Camera_` + hex.EncodeToString(hash[:16])
}

// Automatic selection only considers cameras that are not currently reserved
// by another tCamView. Sharing OBS is an explicit menu choice, never an
// automatic fallback when every physical/virtual source is occupied.
// Preserve saved-camera/menu order among the free devices.
func orderCamerasByReservation(ordered []int, devices []cameraSource, reserved func(cameraSource) bool) []int {
	free := make([]int, 0, len(ordered))
	for _, index := range ordered {
		if index >= 0 && index < len(devices) && !reserved(devices[index]) {
			free = append(free, index)
		}
	}
	return free
}
