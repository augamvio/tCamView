package main

import "testing"

func TestUSBResetExactInterface(t *testing.T) {
	id := `\\?\usb#vid_045e&pid_0772&mi_00#8&31e33a60&1&0000#{65e8773d-8f56-11d0-a3b9-00a0c9223196}\global`
	got, ok := usbCaptureInstanceID(id)
	if !ok || got != `USB\VID_045E&PID_0772&MI_00\8&31E33A60&1&0000` {
		t.Fatalf("%q %t", got, ok)
	}
	for _, s := range []string{"USB\\ROOT_HUB30", `@device:sw:{foo}`, id + `"`, `\\?\usb#vid_045e&pid_0772#x#{00000000-0000-0000-0000-000000000000}\global`} {
		if _, ok := usbCaptureInstanceID(s); ok {
			t.Fatal(s)
		}
	}
}
