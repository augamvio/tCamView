//go:build windows

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStartupResetSettings(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	cameraProfilesMu.Lock()
	old := cameraProfilesReset
	cameraProfilesReset = false
	cameraProfilesMu.Unlock()
	t.Cleanup(func() { cameraProfilesMu.Lock(); cameraProfilesReset = old; cameraProfilesMu.Unlock() })
	s := defaultSettings()
	s.ClientWidth = 900
	s.FlipH = true
	s.MinOpacity, s.Opacity = 1, 1
	if err := saveSettings(s); err != nil {
		t.Fatal(err)
	}
	path, err := policyPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := writeSavePolicy(path, savePolicy{Enabled: false, Epoch: 7}); err != nil {
		t.Fatal(err)
	}
	dir := cameraModeDirectory()
	d := cameraSource{name: "Test", id: "USB#1234", directShow: true}
	mode := resolutionPreference{Width: 640, Height: 480, FPS: 30, Subtype: "YUY2"}
	if err := saveCameraMode(dir, d, mode); err != nil {
		t.Fatal(err)
	}
	if err := markCameraModePending(dir, d); err != nil {
		t.Fatal(err)
	}
	unrelated := filepath.Join(root, "tCamView", "keep.log")
	if err := os.WriteFile(unrelated, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	// Test disk changes without taking the real application's named mutex.
	if err := resetStoredSettings(false); err != nil {
		t.Fatal(err)
	}
	if got := loadSettings(); !reflect.DeepEqual(got, defaultSettings()) {
		t.Fatalf("not defaults: %+v", got)
	}
	p, err := readSavePolicy(path)
	if err != nil || !p.Enabled || p.Epoch <= 7 || p.permits(7) {
		t.Fatalf("policy: %+v %v", p, err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("mode directory not cleared: %v", err)
	}
	if b, err := os.ReadFile(unrelated); err != nil || string(b) != "keep" {
		t.Fatalf("unrelated file affected: %s %v", b, err)
	}
	if err := saveCameraMode(dir, d, mode); err != nil {
		t.Fatal(err)
	}
	if got, ok := loadCameraMode(dir, d); !ok || got != mode {
		t.Fatal("fresh session cannot save mode")
	}
	if err := markCameraModePending(dir, d); err != nil || !cameraModePending(dir, d) {
		t.Fatalf("fresh session journal disabled: %v", err)
	}
	if err := resetStoredSettings(true); err != nil {
		t.Fatal(err)
	}
	if err := saveCameraMode(dir, d, mode); err != nil {
		t.Fatal(err)
	}
	if _, ok := loadCameraMode(dir, d); ok {
		t.Fatal("menu reset allowed old session to save")
	}
}
