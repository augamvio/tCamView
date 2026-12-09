//go:build windows

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// No elevation or actual device restart is performed by these tests.
func TestDeviceResetLifetimeGate(t *testing.T) {
	app.closing.Store(false)
	endDeviceResetLifetime()
	t.Cleanup(func() { app.closing.Store(false); endDeviceResetLifetime() })
	if !beginDeviceResetLifetime() {
		t.Fatal("initial restart refused")
	}
	if beginDeviceResetLifetime() {
		t.Fatal("overlapping restart accepted")
	}
	if started, pending := beginViewerShutdown(); started || !pending {
		t.Fatal("shutdown accepted while restart active")
	}
	if app.closing.Load() {
		t.Fatal("pending restart set closing")
	}
	endDeviceResetLifetime()
	if started, pending := beginViewerShutdown(); !started || pending {
		t.Fatal("shutdown refused after restart")
	}
	if beginDeviceResetLifetime() {
		t.Fatal("restart accepted after shutdown began")
	}
}

func TestSystemDLLPaths(t *testing.T) {
	dir, err := windowsSystemDirectory()
	if err != nil || !filepath.IsAbs(dir) {
		t.Fatalf("system directory: %q %v", dir, err)
	}
	for _, name := range []string{"kernel32.dll", "user32.dll", "gdi32.dll", "ole32.dll", "oleaut32.dll", "shell32.dll"} {
		d := newSystemDLL(name)
		if !strings.EqualFold(d.Name, filepath.Join(dir, name)) {
			t.Fatalf("unexpected DLL path: %s", d.Name)
		}
	}
}

func TestDeviceRestartCommand(t *testing.T) {
	const camera = `\\?\usb#vid_045e&pid_0772&mi_00#8&31e33a60&1&0000#{65e8773d-8f56-11d0-a3b9-00a0c9223196}\global`
	exe, params, dir, err := deviceRestartCommand(camera)
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(exe) || exe != filepath.Join(dir, "pnputil.exe") {
		t.Fatalf("unexpected executable: %q", exe)
	}
	if params != `/restart-device USB\VID_045E&PID_0772&MI_00\8&31E33A60&1&0000` {
		t.Fatalf("unexpected command arguments: %q", params)
	}
	for _, path := range []string{`USB\ROOT_HUB30`, camera + `"`, camera + " /force", `@device:sw:{foo}`} {
		if _, _, _, err := deviceRestartCommand(path); err == nil {
			t.Fatalf("invalid device accepted: %q", path)
		}
	}
}
