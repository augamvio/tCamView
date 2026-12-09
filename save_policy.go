package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Separate from settings.json: disabling persistence must not overwrite the
// saved layout. Epoch invalidates sessions opened before Reset to Defaults.
type savePolicy struct {
	Enabled bool  `json:"save_settings_on_exit"`
	Epoch   int64 `json:"reset_epoch"`
}

func readSavePolicy(path string) (savePolicy, error) {
	b, e := readBoundedFile(path, 65536)
	if os.IsNotExist(e) {
		return savePolicy{Enabled: true}, nil
	}
	if e != nil {
		return savePolicy{}, e
	}
	var raw struct {
		Enabled *bool `json:"save_settings_on_exit"`
		Epoch   int64 `json:"reset_epoch"`
	}
	if e = json.Unmarshal(b, &raw); e != nil {
		return savePolicy{}, e
	}
	if raw.Enabled == nil || raw.Epoch < 0 {
		return savePolicy{}, fmt.Errorf("invalid save policy")
	}
	return savePolicy{*raw.Enabled, raw.Epoch}, nil
}
func writeSavePolicy(path string, p savePolicy) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	b, e := json.MarshalIndent(p, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".policy-*.tmp")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func (p savePolicy) permits(epoch int64) bool { return p.Enabled && p.Epoch == epoch }

type verifiedMode struct {
	Device       cameraSource
	Mode         resolutionPreference
	At           time.Time
	PendingStamp time.Time
}
type verifiedModes map[string]verifiedMode

func (m verifiedModes) record(d cameraSource, r resolutionPreference, at time.Time) bool {
	if _, e := cameraProfilePath("", d); e != nil || !validCameraMode(r) || at.IsZero() {
		return false
	}
	m[cameraReservationName(d)] = verifiedMode{Device: d, Mode: r, At: at}
	return true
}
