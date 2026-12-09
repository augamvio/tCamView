//go:build windows

package main

import (
	"testing"
	"unsafe"
)

func TestDirectShowRGB32IsNotMediaFoundationRGB32(t *testing.T) {
	mfRGB32 := guid{0x00000016, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	if guidDSRGB32 == mfRGB32 {
		t.Fatal("DirectShow and Media Foundation RGB32 GUIDs must not be confused")
	}
	if guidDSRGB32.A != 0xe436eb7e || guidDSRGB32.B != 0x524f {
		t.Fatalf("unexpected DirectShow MEDIASUBTYPE_RGB32: %+v", guidDSRGB32)
	}
}

func TestDirectShowMediaTypeLayoutX64(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) == 8 && unsafe.Sizeof(dsMediaType{}) != 88 {
		t.Fatalf("AM_MEDIA_TYPE size: got %d, expected 88", unsafe.Sizeof(dsMediaType{}))
	}
}

func TestDirectShowRGB24Guid(t *testing.T) {
	if guidDSRGB24.A != 0xe436eb7d || guidDSRGB24.B != 0x524f {
		t.Fatalf("unexpected RGB24 subtype: %+v", guidDSRGB24)
	}
}
func TestRGB24ConversionBottomUpAndPadding(t *testing.T) {
	// Width=2 RGB24 rows use 8-byte aligned scanlines. Bottom row comes first.
	bottom := []byte{10, 20, 30, 40, 50, 60, 0, 0}
	top := []byte{70, 80, 90, 100, 110, 120, 0, 0}
	pixels := append(bottom, top...)
	got := make([]byte, 2*2*4)
	if !expandDShowRGB24(got, pixels, 2, 2, false) {
		t.Fatal("conversion failed")
	}
	want := []byte{70, 80, 90, 255, 100, 110, 120, 255, 10, 20, 30, 255, 40, 50, 60, 255}
	for i, b := range want {
		if got[i] != b {
			t.Fatalf("byte %d: got %d, want %d", i, got[i], b)
		}
	}
}

func TestResolveDShowMonikerByStableID(t *testing.T) {
	monikers := []dshowMoniker{
		{name: "OBS Virtual Camera", id: "obs-id"},
		{name: "Mirametrix Virtual Camera", id: "mira-id"},
	}
	// Enumeration order can change between the initial menu scan and Open.
	pref := cameraPreference{Name: "OBS Virtual Camera", Backend: "directshow", ID: "OBS-ID"}
	if got := resolveDShowMoniker(monikers, 1, pref); got != 0 {
		t.Fatalf("expected OBS by stable ID, got index %d", got)
	}
	if got := resolveDShowMoniker(monikers, 1, cameraPreference{Name: "OBS Virtual Camera", Backend: "directshow"}); got != 0 {
		t.Fatalf("expected OBS by name, got index %d", got)
	}
	if got := resolveDShowMoniker(monikers, 1, cameraPreference{Name: "Missing Camera", Backend: "directshow"}); got != -1 {
		t.Fatalf("must not accidentally open the device at an obsolete index; got %d", got)
	}
}

func TestDShowIdentityReorderWithDuplicateNames(t *testing.T) {
	ds := []dshowMoniker{{name: "LifeCam", id: "USB-B"}, {name: "LifeCam", id: "usb-a"}}
	if got := resolveDShowMoniker(ds, 0, cameraPreference{Name: "LifeCam", ID: "USB-A", Backend: "directshow"}); got != 1 {
		t.Fatalf("wrong physical camera: %d", got)
	}
}
func TestDShowIdentityDoesNotGuessByNameOrVIDPID(t *testing.T) {
	ds := []dshowMoniker{{name: "LifeCam", id: `USB#VID_045E&PID_0772#B`}, {name: "LifeCam", id: `USB#VID_045E&PID_0772#C`}}
	for _, devices := range [][]dshowMoniker{ds, ds[:1]} {
		if got := resolveDShowMoniker(devices, 0, cameraPreference{Name: "LifeCam", ID: `USB#VID_045E&PID_0772#A`, Backend: "directshow"}); got != -1 {
			t.Fatalf("unexpected fallback: %d", got)
		}
	}
}
