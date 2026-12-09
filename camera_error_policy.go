package main

import (
	"fmt"
	"strings"
)

func cameraErrorExplanation(err error) string {
	if err == nil {
		return ""
	}
	s := strings.ToUpper(err.Error())
	switch {
	case strings.Contains(s, "0X800718CF"):
		return "USB bandwidth allocation failed (0x800718CF).\nThe driver could not reserve streaming resources for this mode. Try another supported format, resolution or frame rate, or a different USB controller. A smaller resolution or MJPG is not always sufficient."
	case strings.Contains(s, "0X8007041D"):
		return "Windows camera service did not respond (0x8007041D).\nThe driver may need time to recover; this is not a USB bandwidth diagnosis."
	case isModeEvidenceError(err):
		return "The driver no longer lists or confirms the requested video mode. Refresh Video Formats and choose another mode."
	case strings.Contains(s, "0XC00D3704"):
		return "Camera could not start streaming (0xC00D3704).\nCheck whether another application is using the camera, or try another supported mode."
	default:
		return "Camera connection or format change failed."
	}
}
func cameraFailureNotice(action string, err error) string {
	if !debugEnabled {
		switch {
		case isDShowBandwidthError(err):
			return action + "\n\nUSB bandwidth error. Try another video mode or USB controller."
		case isDShowServiceTimeout(err):
			return action + "\n\nCamera driver did not respond. Try reconnecting the camera."
		case isModeEvidenceError(err):
			return action + "\n\nThe driver did not confirm this video mode. Refresh Video Formats or choose another mode."
		default:
			return action + "\n\nCamera connection or format change failed."
		}
	}
	details := err.Error()
	// Full graph topology remains in the debug log; avoid oversized dialogs.
	if i := strings.Index(details, "; graph="); i >= 0 {
		details = details[:i] + " (full graph in debug log)"
	}
	return fmt.Sprintf("%s\n\n%s\n\nDetails: %s", action, cameraErrorExplanation(err), details)
}

func isDShowServiceTimeout(err error) bool {
	return err != nil && strings.Contains(strings.ToUpper(err.Error()), "0X8007041D")
}

func isDShowBandwidthError(err error) bool {
	return err != nil && strings.Contains(strings.ToUpper(err.Error()), "0X800718CF")
}

func isModeEvidenceError(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "no compatible native video capture mode") || strings.Contains(s, "driver did not confirm requested mode") || strings.Contains(s, "native capability changed") || strings.Contains(s, "native frame interval changed") || (strings.Contains(s, "requested mode") && strings.Contains(s, "but connected source is"))
}
