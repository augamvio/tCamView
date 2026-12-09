package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSharedSavePolicy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "save-policy.json")
	settings := filepath.Join(dir, "settings.json")
	original := []byte(`{"schema":1,"client_x":170}`)
	if e := os.WriteFile(settings, original, 0600); e != nil {
		t.Fatal(e)
	}
	p, e := readSavePolicy(path)
	if e != nil || !p.permits(0) {
		t.Fatal(p, e)
	}
	if e = writeSavePolicy(path, savePolicy{Enabled: false}); e != nil {
		t.Fatal(e)
	}
	p, e = readSavePolicy(path)
	if e != nil || p.permits(0) {
		t.Fatal(p, e)
	}
	if b, e := os.ReadFile(settings); e != nil || string(b) != string(original) {
		t.Fatal("settings touched by policy", e)
	}
	if e = writeSavePolicy(path, savePolicy{Enabled: true, Epoch: 7}); e != nil {
		t.Fatal(e)
	}
	p, e = readSavePolicy(path)
	if e != nil || p.permits(0) || !p.permits(7) {
		t.Fatal(p, e)
	}
	if e = os.WriteFile(path, []byte(`{}`), 0600); e != nil {
		t.Fatal(e)
	}
	if p, e = readSavePolicy(path); e == nil || p.Enabled {
		t.Fatal("malformed policy accepted", p, e)
	}
}
func TestVerifiedCacheAndOutOfOrderExit(t *testing.T) {
	dir := t.TempDir()
	d := cameraSource{name: "LifeCam", id: "USB#0772", directShow: true}
	other := cameraSource{name: "LifeCam", id: "USB#0811", directShow: true}
	old := resolutionPreference{Width: 640, Height: 480, FPS: 30, Subtype: "YUY2"}
	next := resolutionPreference{Width: 1280, Height: 720, FPS: 15, Subtype: "YUY2"}
	at := time.Now()
	m := make(verifiedModes)
	if !m.record(d, old, at) || !m.record(other, next, at) {
		t.Fatal("record")
	}
	if m.record(d, resolutionPreference{}, at.Add(time.Second)) {
		t.Fatal("invalid mode accepted")
	}
	if _, ok := loadCameraMode(dir, d); ok {
		t.Fatal("verification wrote disk")
	}
	if got := m[cameraReservationName(d)].Mode; got != old {
		t.Fatal(got)
	}
	// A newer verification may be saved by a secondary that closes first.
	v := verifiedMode{Device: d, Mode: next, At: at.Add(time.Second)}
	if committed, changed, e := saveVerifiedCameraMode(dir, v); e != nil || !committed || !changed {
		t.Fatal(committed, changed, e)
	}
	if committed, changed, e := saveVerifiedCameraMode(dir, m[cameraReservationName(d)]); e != nil || committed || changed {
		t.Fatal(committed, changed, e)
	}
	if got, ok := loadCameraMode(dir, d); !ok || got != next {
		t.Fatal(got, ok)
	}
	if committed, changed, e := saveVerifiedCameraMode(dir, m[cameraReservationName(other)]); e != nil || !committed || !changed {
		t.Fatal(committed, changed, e)
	}
	if committed, changed, e := saveVerifiedCameraMode(dir, v); e != nil || !committed || changed {
		t.Fatal(committed, changed, e)
	}
}
func TestSafetyJournalIndependentOfPolicy(t *testing.T) {
	dir := t.TempDir()
	dev := cameraSource{name: "Camera", id: "USB#1234", directShow: true}
	path := filepath.Join(dir, "save-policy.json")
	if e := writeSavePolicy(path, savePolicy{Enabled: false}); e != nil {
		t.Fatal(e)
	}
	if e := markCameraModePending(dir, dev); e != nil {
		t.Fatal(e)
	}
	if !cameraModePending(dir, dev) || pendingStamp(dir, dev).IsZero() {
		t.Fatal("missing journal")
	}
	if e := clearCameraModePending(dir, dev); e != nil {
		t.Fatal(e)
	}
	if cameraModePending(dir, dev) {
		t.Fatal("journal remains")
	}
	p, e := readSavePolicy(path)
	if e != nil || p.Enabled {
		t.Fatal(p, e)
	}
}
