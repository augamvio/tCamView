package main

import (
	"encoding/binary"
	"math"
	"sort"
)

// IAMStreamConfig advertises at most 4096 native entries in this application.
// A derived FPS request has a distinct session selection ID; never pass that
// ID directly to GetStreamCaps. The underlying capability index is unchanged.
const dsCapStride = 4096

const dsMaxListedRates = 256

type dsStreamMode struct {
	Index         int
	Width, Height int
	FPS           float64
	Subtype       string
	Interval      int64 // 100 ns units, as returned by VIDEOINFOHEADER
	RequestedRate bool
}

func dsFrameInterval(fps float64) int64 {
	if fps <= 0 || math.IsNaN(fps) || math.IsInf(fps, 0) {
		return 0
	}
	return int64(math.Round(1e7 / fps))
}
func dsRateMatches(a, b float64) bool { return a > 0 && b > 0 && math.Abs(a-b) <= 0.02 }
func dsNativeCap(index int) int       { return index % dsCapStride }

// VIDEO_STREAM_CONFIG_CAPS layout in the Windows SDK, 128 bytes, including
// 4 bytes of padding before the two aligned LONGLONG frame durations.
// Do not interpret a differently sized / audio capability buffer.
func dsFrameRange(buf []byte) (min, max int64, ok bool) {
	if len(buf) != 128 {
		return 0, 0, false
	}
	min = int64(binary.LittleEndian.Uint64(buf[104:112]))
	max = int64(binary.LittleEndian.Uint64(buf[112:120]))
	return min, max, min > 0 && max >= min
}
func dsIntervalAllowed(interval, min, max int64) bool {
	// Driver intervals use integer 100 ns units; no extrapolation outside range.
	return interval > 0 && min > 0 && max >= min && interval >= min && interval <= max
}

// Build only evidence-backed modes. Native entries are always retained.
// The list is in 100 ns units, not rounded FPS. Fallback history is scoped
// to the exact device by the caller and to the size/subtype here.
func dsEvidenceModes(base dsStreamMode, listed []int64, min, max int64, history []resolutionPreference) []dsStreamMode {
	out := []dsStreamMode{base}
	if base.Index < 0 || base.Index >= dsCapStride {
		return out
	}
	intervals := make([]int64, 0, len(listed))
	for _, interval := range listed {
		if interval >= dsFrameInterval(120) && interval <= dsFrameInterval(1) {
			intervals = append(intervals, interval)
		}
	}
	if len(intervals) == 0 {
		for _, h := range history {
			if !validCameraMode(h) || h.Width != base.Width || h.Height != base.Height || h.Subtype != base.Subtype {
				continue
			}
			interval := dsFrameInterval(h.FPS)
			// A known current range can exclude stale evidence; never use the range to invent rates.
			if min > 0 && max >= min && !dsIntervalAllowed(interval, min, max) {
				continue
			}
			if interval >= dsFrameInterval(120) && interval <= dsFrameInterval(1) {
				intervals = append(intervals, interval)
			}
		}
	}
	sort.Slice(intervals, func(i, j int) bool { return intervals[i] < intervals[j] })
	for _, interval := range intervals {
		fps := 1e7 / float64(interval)
		duplicate := false
		for _, m := range out {
			if dsRateMatches(m.FPS, fps) {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		m := base
		m.Index = base.Index + len(out)*dsCapStride
		m.Interval, m.FPS, m.RequestedRate = interval, fps, true
		out = append(out, m)
		if len(out) >= dsMaxListedRates+1 {
			break
		}
	}
	return out
}
func dsRememberEvidence(history []resolutionPreference, mode resolutionPreference) []resolutionPreference {
	if !validCameraMode(mode) {
		return history
	}
	for _, h := range history {
		if h.Width == mode.Width && h.Height == mode.Height && h.Subtype == mode.Subtype && dsRateMatches(h.FPS, mode.FPS) {
			return history
		}
	}
	return append(history, mode)
}
func dsModePreference(f videoFormat) resolutionPreference {
	return resolutionPreference{Width: f.Width, Height: f.Height, FPS: f.FPS, Subtype: f.Subtype}
}

func dsFindRemembered(modes []dsStreamMode, saved resolutionPreference, uncompressed bool) (dsStreamMode, bool) {
	if saved.Subtype == "" {
		return dsStreamMode{}, false
	}
	var candidate dsStreamMode
	found := false
	for _, m := range modes {
		if m.Width != saved.Width || m.Height != saved.Height || m.Subtype != saved.Subtype || !dsRateMatches(m.FPS, saved.FPS) || (uncompressed && m.Subtype == "MJPG") {
			continue
		}
		if !found || (candidate.RequestedRate && !m.RequestedRate) {
			candidate, found = m, true
		}
	}
	return candidate, found
}
func dsToVideoFormat(m dsStreamMode) videoFormat {
	return videoFormat{NativeIndex: m.Index, Width: m.Width, Height: m.Height, FPS: m.FPS, Subtype: m.Subtype, RequestedRate: m.RequestedRate}
}

func dsChooseMode(modes []dsStreamMode, requested int, saved resolutionPreference, uncompressed bool) (dsStreamMode, bool) {
	// Return a real native capability index, not an enumeration/display ordinal.
	if saved.Subtype != "" {
		// Selection IDs are local to one enumeration. Never open a different mode
		// if a driver changes its rate list between menu creation and reopen.
		if requested >= 0 {
			for _, m := range modes {
				if m.Index == requested && m.Width == saved.Width && m.Height == saved.Height && m.Subtype == saved.Subtype && dsRateMatches(m.FPS, saved.FPS) && !(uncompressed && m.Subtype == "MJPG") {
					return m, true
				}
			}
		}
		return dsFindRemembered(modes, saved, uncompressed)
	}
	if requested >= 0 && !uncompressed {
		for _, m := range modes {
			if m.Index == requested {
				return m, true
			}
		}
		return dsStreamMode{}, false
	}
	reqW, reqH, reqFPS := saved.Width, saved.Height, saved.FPS
	if requested >= 0 {
		for _, m := range modes {
			if m.Index == requested {
				reqW, reqH, reqFPS = m.Width, m.Height, m.FPS
				break
			}
		}
	}
	// No previous preference: start low-bandwidth at 640x480, 15 fps.
	if reqW == 0 || reqH == 0 {
		reqW, reqH, reqFPS = 640, 480, 15
	}
	bestScore := math.Inf(1)
	var best dsStreamMode
	found := false
	for _, m := range modes {
		if uncompressed && m.Subtype == "MJPG" {
			continue
		}
		if m.RequestedRate || m.FPS < 1 || m.FPS > 120 {
			continue
		}
		// MJPG compresses USB payload. Among raw YUV formats prefer NV12 to YUY2 when both are exposed.
		typePenalty := 1000000.0
		switch m.Subtype {
		case "MJPG":
			typePenalty = 0
		case "YUY2":
			typePenalty = 9000000
		case "NV12":
			typePenalty = 8000000
		case "I420":
			typePenalty = 8500000
		case "RGB24":
			typePenalty = 9500000
		case "RGB32":
			typePenalty = 10000000
		default:
			continue
		}
		// Exact requested resolution and FPS outrank format when manually
		// selecting a different output size; MJPG wins among equal modes.
		sizePenalty := math.Abs(float64(m.Width-reqW))*20 + math.Abs(float64(m.Height-reqH))*20
		fpsPenalty := math.Abs(m.FPS-reqFPS) * 110
		if m.FPS > 30.5 {
			fpsPenalty += 2000
		}
		// Use type priority on auto only after strong preference for size.
		score := sizePenalty + fpsPenalty + typePenalty/100.0
		if !found || score < bestScore {
			bestScore, best, found = score, m, true
		}
	}
	return best, found
}
