package main

import (
	"regexp"
	"strings"
)

// Only a concrete USB video capture interface is eligible. Do not reset a
// hub, a VID/PID group, virtual cameras, or any guessed same-name device.
var usbCapturePath = regexp.MustCompile(`(?i)^\\\\\?\\(usb)\#(vid_[0-9a-f]{4}&pid_[0-9a-f]{4}(?:&mi_[0-9a-f]{2})?)\#([a-z0-9&._-]+)\#\{65e8773d-8f56-11d0-a3b9-00a0c9223196\}\\global$`)

func usbCaptureInstanceID(path string) (string, bool) {
	m := usbCapturePath.FindStringSubmatch(path)
	if len(m) != 4 {
		return "", false
	}
	return strings.ToUpper(m[1] + `\` + m[2] + `\` + m[3]), true
}
