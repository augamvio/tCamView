package main

import (
	"strconv"
	"strings"
)

// cameraPreference is persisted independently of any enumeration index. A
// friendly name alone is not sufficient when identical USB cameras are used.
type cameraPreference struct {
	Name    string `json:"name"`
	Backend string `json:"backend"`
	ID      string `json:"id,omitempty"`
}

type resolutionPreference struct {
	Width   int     `json:"width,omitempty"`
	Height  int     `json:"height,omitempty"`
	FPS     float64 `json:"fps,omitempty"`
	Subtype string  `json:"subtype,omitempty"`
}

type cameraSource struct {
	name        string // Raw friendly name (never includes backend suffix)
	id          string // Legacy symbolic link / DirectShow DevicePath
	directShow  bool
	dshowIndex  int
	legacyIndex int
}

func (s cameraSource) preference() cameraPreference {
	backend := "mediafoundation"
	if s.directShow {
		backend = "directshow"
	}
	return cameraPreference{Name: s.name, Backend: backend, ID: s.id}
}

func sameDeviceID(a, b string) bool {
	return a != "" && b != "" && strings.EqualFold(a, b)
}

// Candidate selection is intentionally deterministic: exact ID+backend first,
// legacy name+backend second, then every remaining device in enumeration order.
// OBS is a normal candidate, not a special fallback. A missing ID does not
// merge same-name cameras.
func orderCameraCandidates(devices []cameraSource, preferred cameraPreference) []int {
	ordered := make([]int, 0, len(devices))
	used := make([]bool, len(devices))
	appendMatching := func(match func(cameraSource) bool) {
		for i, d := range devices {
			if !used[i] && match(d) {
				ordered = append(ordered, i)
				used[i] = true
			}
		}
	}
	if preferred.ID != "" {
		appendMatching(func(d cameraSource) bool {
			return d.preference().Backend == preferred.Backend && sameDeviceID(d.id, preferred.ID)
		})
	}
	if preferred.Name != "" {
		appendMatching(func(d cameraSource) bool {
			return d.preference().Backend == preferred.Backend && strings.EqualFold(d.name, preferred.Name)
		})
		// A legacy setting contains just a name, not the capture backend.
		if preferred.Backend == "" {
			appendMatching(func(d cameraSource) bool { return strings.EqualFold(d.name, preferred.Name) })
		}
	}
	// If the saved camera is busy, try all remaining devices in the order
	// shown in the Video Capture Device menu.
	// This gives a user a predictable second / third tCamView instance.
	appendMatching(func(cameraSource) bool { return true })
	return ordered
}

// filterCameraCandidates prevents fallback loops while an attempted camera
// reports Open success but does not deliver a usable first frame. An index is
// quarantined only for the current discovery/recovery cycle, never permanently.
// When all candidates are exhausted, the scheduled rescan starts a new cycle.
func filterCameraCandidates(ordered []int, rejected map[int]bool, excluded int) []int {
	remaining := make([]int, 0, len(ordered))
	for _, idx := range ordered {
		if idx == excluded || rejected[idx] {
			continue
		}
		remaining = append(remaining, idx)
	}
	return remaining
}

func isOBSDevice(name string) bool {
	return strings.Contains(strings.ToLower(name), "obs virtual camera")
}

func cameraMenuNames(devices []cameraSource) []string {
	counts := make(map[string]int)
	for _, d := range devices {
		counts[strings.ToLower(d.name)]++
	}
	seen := make(map[string]int)
	labels := make([]string, len(devices))
	for i, d := range devices {
		key := strings.ToLower(d.name)
		seen[key]++
		labels[i] = d.name
		if counts[key] > 1 {
			labels[i] += " (" + itoaCameraNumber(seen[key]) + ")"
		}
	}
	return labels
}

// Avoid fmt in the hot-path-independent device-name utility.
func itoaCameraNumber(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return strconv.Itoa(n)
}

func cameraMatchesPreference(device cameraSource, pref cameraPreference) bool {
	if pref.Backend != "" && device.preference().Backend != pref.Backend {
		return false
	}
	if pref.ID != "" {
		return sameDeviceID(device.id, pref.ID)
	}
	return pref.Name != "" && strings.EqualFold(device.name, pref.Name)
}
