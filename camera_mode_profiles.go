package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Separate files avoid the shared settings.json primary-window ownership rule.
// Never use a friendly name or enumeration index as a persistence identity.
type cameraModeProfile struct {
	Schema     int                  `json:"schema"`
	Camera     cameraPreference     `json:"camera"`
	Mode       resolutionPreference `json:"mode"`
	VerifiedAt time.Time            `json:"verified_at,omitempty"`
}

var cameraProfilesMu sync.Mutex
var cameraProfilesReset bool // guarded by cameraProfilesMu
func validCameraMode(m resolutionPreference) bool {
	if m.Width < 16 || m.Width > 8192 || m.Height < 16 || m.Height > 8192 || m.FPS <= 0 || m.FPS > 120 || math.IsNaN(m.FPS) || math.IsInf(m.FPS, 0) {
		return false
	}
	switch m.Subtype {
	case "MJPG", "YUY2", "NV12", "I420", "RGB24", "RGB32":
		return true
	}
	return false
}
func cameraProfilePath(dir string, device cameraSource) (string, error) {
	if !device.directShow || device.id == "" {
		return "", fmt.Errorf("missing DirectShow device identity")
	}
	key := strings.TrimPrefix(cameraReservationName(device), `Local\tCamView_Camera_`)
	return filepath.Join(dir, key+".json"), nil
}
func loadCameraModeProfile(dir string, device cameraSource) (cameraModeProfile, bool) {
	path, err := cameraProfilePath(dir, device)
	if err != nil {
		return cameraModeProfile{}, false
	}
	b, err := readBoundedFile(path, 16384)
	if err != nil || len(b) > 16384 {
		return cameraModeProfile{}, false
	}
	var p cameraModeProfile
	if json.Unmarshal(b, &p) != nil || p.Schema != 1 || !sameDeviceID(device.id, p.Camera.ID) || p.Camera.Backend != "directshow" || !validCameraMode(p.Mode) {
		return cameraModeProfile{}, false
	}
	return p, true
}
func loadCameraMode(dir string, device cameraSource) (resolutionPreference, bool) {
	p, ok := loadCameraModeProfile(dir, device)
	return p.Mode, ok
}
func saveCameraMode(dir string, device cameraSource, mode resolutionPreference) error {
	_, _, err := writeCameraMode(dir, device, mode, time.Time{})
	return err
}

// committed is false when a newer observation already won. changed reports
// an actual mode change, not merely updating its verification timestamp.
func saveVerifiedCameraMode(dir string, v verifiedMode) (committed, changed bool, err error) {
	return writeCameraMode(dir, v.Device, v.Mode, v.At)
}
func writeCameraMode(dir string, device cameraSource, mode resolutionPreference, at time.Time) (bool, bool, error) {
	cameraProfilesMu.Lock()
	defer cameraProfilesMu.Unlock()
	if cameraProfilesReset {
		return false, false, nil
	}
	path, err := cameraProfilePath(dir, device)
	if err != nil {
		return false, false, err
	}
	if !validCameraMode(mode) {
		return false, false, fmt.Errorf("invalid camera mode")
	}
	old, ok := loadCameraModeProfile(dir, device)
	if ok && !at.IsZero() && old.VerifiedAt.After(at) {
		return false, false, nil
	}
	changed := !ok || old.Mode != mode
	if !changed && (at.IsZero() || old.VerifiedAt.Equal(at)) {
		return true, false, nil
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return false, false, err
	}
	b, err := json.MarshalIndent(cameraModeProfile{Schema: 1, Camera: device.preference(), Mode: mode, VerifiedAt: at}, "", "  ")
	if err != nil {
		return false, false, err
	}
	f, err := os.CreateTemp(dir, ".mode-*.tmp")
	if err != nil {
		return false, false, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	ce := f.Close()
	if err == nil {
		err = ce
	}
	if err != nil {
		return false, false, err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return false, false, err
	}
	return true, changed, nil
}

// A pending marker can only be removed later if it is still the same attempt.
func pendingStamp(dir string, dev cameraSource) time.Time {
	p, e := modePendingPath(dir, dev)
	if e != nil {
		return time.Time{}
	}
	s, e := os.Stat(p)
	if e != nil {
		return time.Time{}
	}
	return s.ModTime()
}
func cameraModeDirectory() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "tCamView", "camera-modes")
}
func resetCameraModes(suppressForSession bool) error {
	cameraProfilesMu.Lock()
	defer cameraProfilesMu.Unlock()
	dir := cameraModeDirectory()
	if dir == "" {
		return fmt.Errorf("configuration directory unavailable")
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	cameraProfilesReset = suppressForSession
	return nil
}

// A durable per-physical-device journal is written BEFORE the first COM call
// of a new attempt. Only its reservation owner may modify it. A failed or
// interrupted attempt leaves the marker; a verified stream clears it.
func modePendingPath(dir string, device cameraSource) (string, error) {
	p, err := cameraProfilePath(dir, device)
	return p + ".pending", err
}
func cameraModePending(dir string, device cameraSource) bool {
	p, err := modePendingPath(dir, device)
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}
func markCameraModePending(dir string, device cameraSource) error {
	cameraProfilesMu.Lock()
	defer cameraProfilesMu.Unlock()
	if cameraProfilesReset {
		return nil
	}
	p, err := modePendingPath(dir, device)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	_, err = f.WriteString("camera open or verification pending\n")
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	return err
}
func clearCameraModePending(dir string, device cameraSource) error {
	cameraProfilesMu.Lock()
	defer cameraProfilesMu.Unlock()
	p, err := modePendingPath(dir, device)
	if err != nil {
		return err
	}
	err = os.Remove(p)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
