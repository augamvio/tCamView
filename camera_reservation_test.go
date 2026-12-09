package main

import "testing"

func TestCameraReservationIDs(t *testing.T) {
	a := cameraSource{name: "USB Camera", id: `\\?\USB#CAM_A`}
	b := cameraSource{name: "USB Camera", id: `\\?\usb#cam_a`}
	c := cameraSource{name: "USB Camera", id: `\\?\usb#cam_b`}
	d := cameraSource{name: "USB Camera", id: `\\?\usb#cam_a`, directShow: true}
	if cameraReservationName(a) != cameraReservationName(b) {
		t.Fatal("ID matching must be case-insensitive")
	}
	if cameraReservationName(a) == cameraReservationName(c) {
		t.Fatal("different devices conflated")
	}
	if cameraReservationName(a) == cameraReservationName(d) {
		t.Fatal("capture backends conflated")
	}
}

func TestAutoSelectionPrefersFreeEvenIfSavedOBSIsBusy(t *testing.T) {
	devices := []cameraSource{
		{name: "LGE Camera", id: "lge"},
		{name: "Mirametrix Virtual Camera", id: "mira"},
		{name: "OBS Virtual Camera", id: "obs", directShow: true},
	}
	preferred := cameraPreference{Name: "OBS Virtual Camera", ID: "obs", Backend: "directshow"}
	ordered := orderCameraCandidates(devices, preferred)
	busy := map[string]bool{"obs": true}
	ranked := orderCamerasByReservation(ordered, devices, func(d cameraSource) bool { return busy[d.id] })
	if len(ranked) != 2 || ranked[0] != 0 || ranked[1] != 1 {
		t.Fatalf("OBS is busy: only free physical cameras should be offered, got %v", ranked)
	}
	busy["lge"] = true
	ranked = orderCamerasByReservation(ordered, devices, func(d cameraSource) bool { return busy[d.id] })
	if len(ranked) != 1 || ranked[0] != 1 {
		t.Fatalf("only unreserved Mirametrix should be offered, got %v", ranked)
	}
	busy["mira"] = true
	ranked = orderCamerasByReservation(ordered, devices, func(d cameraSource) bool { return busy[d.id] })
	if len(ranked) != 0 {
		t.Fatalf("all cameras reserved: do not automatically reuse OBS, got %v", ranked)
	}
}

func TestAutoSelectionWithSavedLGEAndMultipleBusyCameras(t *testing.T) {
	devices := []cameraSource{{name: "LGE", id: "lge"}, {name: "Mirametrix", id: "mira"}, {name: "OBS", id: "obs", directShow: true}}
	order := orderCameraCandidates(devices, cameraPreference{Name: "LGE", Backend: "mediafoundation", ID: "lge"})
	busy := map[string]bool{"lge": true, "mira": true}
	got := orderCamerasByReservation(order, devices, func(d cameraSource) bool { return busy[d.id] })
	if len(got) != 1 || got[0] != 2 {
		t.Fatalf("only free OBS must be selected, got %v", got)
	}
}

func TestSelectionNeverReusesReservedDirectShow(t *testing.T) {
	devs := []cameraSource{
		{name: "USB1", id: "usb1"}, {name: "USB2", id: "usb2"},
		{name: "OBS Virtual Camera", id: "obs", directShow: true},
	}
	order := orderCameraCandidates(devs, cameraPreference{ID: "obs", Backend: "directshow"})
	got := orderCamerasByReservation(order, devs, func(cameraSource) bool { return true })
	if len(got) != 0 {
		t.Fatalf("all reserved but still got %v", got)
	}
}
