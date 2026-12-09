package main

import "testing"

func TestManualCameraBlocked(t *testing.T) {
	for _, tc := range []struct {
		device  cameraSource
		blocked bool
	}{
		{cameraSource{name: "Microsoft LifeCam"}, true},
		{cameraSource{name: "Microsoft® LifeCam Studio(TM)", directShow: true, id: `\\?\usb#vid_045e&pid_0811`}, true},
		{cameraSource{name: "C922", directShow: true}, true},
		{cameraSource{name: "OBS Virtual Camera", directShow: true, id: "@device:sw:{OBS}"}, false},
		{cameraSource{name: "OBS Virtual Camera", directShow: true, id: `\\?\usb#physical`}, true},
		{cameraSource{name: "Other Virtual Camera", directShow: true, id: "@device:sw:{OTHER}"}, true},
	} {
		if got := manualCameraBlocked(tc.device, true); got != tc.blocked {
			t.Errorf("%+v blocked=%v want %v", tc.device, got, tc.blocked)
		}
		if manualCameraBlocked(tc.device, false) {
			t.Errorf("free device blocked: %+v", tc.device)
		}
	}
}
