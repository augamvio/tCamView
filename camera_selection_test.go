package main

import "testing"

func TestSameNamedCameraRestoredByID(t *testing.T) {
	cams := []cameraSource{
		{name: "USB Camera", id: "\\\\?\\usb#camera_a"},
		{name: "USB Camera", id: "\\\\?\\usb#camera_b"},
		{name: "OBS Virtual Camera", directShow: true, id: "@device:sw:{obs}"},
	}
	order := orderCameraCandidates(cams, cameraPreference{Name: "USB Camera", Backend: "mediafoundation", ID: "\\\\?\\USB#CAMERA_B"})
	if len(order) != 3 || order[0] != 1 || order[1] != 0 {
		t.Fatalf("unexpected order: %v", order)
	}
	labels := cameraMenuNames(cams)
	if labels[0] == labels[1] {
		t.Fatalf("ambiguous menu names: %#v", labels)
	}
}

func TestLegacyCameraFallback(t *testing.T) {
	cams := []cameraSource{{name: "OBS Virtual Camera", directShow: true}, {name: "Webcam"}}
	order := orderCameraCandidates(cams, cameraPreference{Name: "OBS Virtual Camera"})
	if order[0] != 0 {
		t.Fatal(order)
	}
}

func TestFallbackFollowsDisplayedCameraOrder(t *testing.T) {
	devices := []cameraSource{
		{name: "USB Camera", id: "a"},
		{name: "Integrated Camera", id: "b"},
		{name: "OBS Virtual Camera", id: "obs", directShow: true},
	}
	pref := cameraPreference{Name: "USB Camera", Backend: "mediafoundation", ID: "a"}
	got := orderCameraCandidates(devices, pref)
	if len(got) != 3 || got[0] != 0 || got[1] != 1 || got[2] != 2 {
		t.Fatalf("expected saved device, other physical camera, then OBS: %v", got)
	}
	got = orderCameraCandidates(devices, cameraPreference{})
	if got[0] != 0 || got[1] != 1 {
		t.Fatalf("fresh defaults should be MF-first: %v", got)
	}
}

func TestSecondInstanceFallbackTriesMirametrixBeforeOBS(t *testing.T) {
	cameras := []cameraSource{
		{name: "LGE Camera", id: "lge", legacyIndex: 0},
		{name: "Mirametrix Virtual Camera", id: "mira", legacyIndex: 1},
		{name: "OBS Virtual Camera", id: "obs", directShow: true},
	}
	pref := cameraPreference{Name: "LGE Camera", Backend: "mediafoundation", ID: "lge"}
	got := orderCameraCandidates(cameras, pref)
	for i, index := range []int{0, 1, 2} {
		if got[i] != index {
			t.Fatalf("candidate order: got %v, want [0 1 2]", got)
		}
	}
}

func TestQuarantineSkipsAllUnstreamingCamerasUntilOBS(t *testing.T) {
	cameras := []cameraSource{
		{name: "LGE Camera", id: "lge"},
		{name: "Mirametrix Virtual Camera", id: "mira"},
		{name: "OBS Virtual Camera", directShow: true, id: "obs"},
	}
	preferred := cameraPreference{Name: "LGE Camera", Backend: "mediafoundation", ID: "lge"}
	rejected := map[int]bool{}
	ordered := orderCameraCandidates(cameras, preferred)
	if got := filterCameraCandidates(ordered, rejected, -1); len(got) != 3 || got[0] != 0 {
		t.Fatalf("initial order unexpected: %v", got)
	}
	// Opening LGE may succeed although reading its first frame fails.
	rejected[0] = true
	if got := filterCameraCandidates(ordered, rejected, -1); len(got) != 2 || got[0] != 1 {
		t.Fatalf("after busy LGE, expected Mirametrix then OBS: %v", got)
	}
	// The second virtual MF camera also activates but never streams.
	rejected[1] = true
	if got := filterCameraCandidates(ordered, rejected, -1); len(got) != 1 || got[0] != 2 {
		t.Fatalf("must reach OBS rather than bouncing back to LGE: %v", got)
	}
	// Manual selection/re-scan resets the temporary quarantine.
	clear(rejected)
	if got := filterCameraCandidates(ordered, rejected, -1); len(got) != 3 {
		t.Fatalf("fresh scan should try all cameras: %v", got)
	}
}

func TestQuarantineAlsoExcludesFailedOpenCandidates(t *testing.T) {
	ordered := []int{0, 1, 2}
	rejected := map[int]bool{0: true, 1: true}
	if got := filterCameraCandidates(ordered, rejected, -1); len(got) != 1 || got[0] != 2 {
		t.Fatalf("unexpected fallback: %v", got)
	}
	if got := filterCameraCandidates(ordered, rejected, 2); len(got) != 0 {
		t.Fatalf("all candidates exhausted, expected empty: %v", got)
	}
}
