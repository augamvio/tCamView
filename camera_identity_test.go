package main

import "testing"

func TestSameCameraSourceAfterReorder(t *testing.T) {
	a := cameraSource{name: "LifeCam", id: "USB-A", legacyIndex: 0}
	b := cameraSource{name: "LifeCam", id: "usb-a", legacyIndex: 9}
	c := cameraSource{name: "LifeCam", id: "USB-B", legacyIndex: 0}
	d := cameraSource{name: "LifeCam", id: "USB-A", directShow: true}
	if !sameCameraSource(a, b) {
		t.Fatal("index changes should not drop an active camera")
	}
	if sameCameraSource(a, c) || sameCameraSource(a, d) {
		t.Fatal("distinct sources must not be confused")
	}
}
