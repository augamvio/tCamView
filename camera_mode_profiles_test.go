package main

import (
	"os"
	"testing"
)

func TestIndependentCameraProfiles(t *testing.T) {
	dir := t.TempDir()
	a := cameraSource{name: "LifeCam", id: "USB#0811", directShow: true}
	b := cameraSource{name: "LifeCam", id: "USB#0772", directShow: true}
	ma := resolutionPreference{Width: 640, Height: 480, FPS: 15, Subtype: "YUY2"}
	mb := resolutionPreference{Width: 320, Height: 240, FPS: 30, Subtype: "YUY2"}
	if err := saveCameraMode(dir, a, ma); err != nil {
		t.Fatal(err)
	}
	if err := saveCameraMode(dir, b, mb); err != nil {
		t.Fatal(err)
	}
	a.id = "usb#0811"
	a.dshowIndex = 7
	if got, ok := loadCameraMode(dir, a); !ok || got != ma {
		t.Fatal(got, ok)
	}
	if got, ok := loadCameraMode(dir, b); !ok || got != mb {
		t.Fatal(got, ok)
	}
	ma.FPS = 10
	if err := saveCameraMode(dir, a, ma); err != nil {
		t.Fatal(err)
	}
	if got, ok := loadCameraMode(dir, a); !ok || got != ma {
		t.Fatal(got, ok)
	}
	if err := saveCameraMode(dir, a, resolutionPreference{}); err == nil {
		t.Fatal("invalid mode saved")
	}
	if got, ok := loadCameraMode(dir, a); !ok || got != ma {
		t.Fatal("invalid mode destroyed saved one", got, ok)
	}
	p, _ := cameraProfilePath(dir, b)
	if err := os.WriteFile(p, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok := loadCameraMode(dir, b); ok {
		t.Fatal("corrupt profile accepted")
	}
}
