package main

import (
	"fmt"
	"sort"
)

// videoFormat retains the native video mode index. The menu is
// deliberately smaller than the full list: the native list is never discarded.
type videoFormat struct {
	NativeIndex   int
	Width, Height int
	FPS           float64
	Subtype       string // DirectShow source subtype
	RequestedRate bool   // interval differs from the native media type; list/verified evidence
}

func (f videoFormat) String() string {
	label := fmt.Sprintf("%d x %d", f.Width, f.Height)
	if f.FPS > 0 {
		label += fmt.Sprintf(" @ %.1f fps", f.FPS)
	}
	if f.Subtype != "" {
		label += " (" + f.Subtype + ")"
	}
	return label
}

// representativeFormats displays one native mode for each resolution. Favor
// the highest advertised rate not exceeding 30 fps, which is more practical
// when multiple USB cameras share a bus. If there is no such rate, use the
// fastest advertised mode. The returned NativeIndex is the original index.
func representativeFormats(input []videoFormat) []videoFormat {
	type dimensions struct{ w, h int }
	chosen := make(map[dimensions]videoFormat)
	hasPractical := false
	for _, f := range input {
		if f.Width <= 0 || f.Height <= 0 {
			continue
		}
		if f.Width >= 320 && f.Height >= 240 {
			hasPractical = true
		}
		key := dimensions{f.Width, f.Height}
		if old, ok := chosen[key]; !ok || preferredFrameRate(f.FPS, old.FPS) {
			chosen[key] = f
		}
	}
	out := make([]videoFormat, 0, len(chosen))
	for _, f := range chosen {
		if hasPractical && (f.Width < 320 || f.Height < 240) {
			continue
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool {
		ai, aj := int64(out[i].Width)*int64(out[i].Height), int64(out[j].Width)*int64(out[j].Height)
		if ai != aj {
			return ai > aj
		}
		if out[i].Width != out[j].Width {
			return out[i].Width > out[j].Width
		}
		return out[i].Height > out[j].Height
	})
	return out
}

func preferredFrameRate(candidate, existing float64) bool {
	// Unspecified FPS must not outrank a known mode.
	if candidate <= 0 {
		return false
	}
	if existing <= 0 {
		return true
	}
	cPractical := candidate <= 30.1
	ePractical := existing <= 30.1
	if cPractical != ePractical {
		return cPractical
	}
	return candidate > existing
}

// Native Media Foundation subtype GUIDs commonly encode a FOURCC in the
// first 32 bits (for example MJPG and YUY2). Debug output only; not used
// to choose or decode a frame.
func nativeSubtypeLabel(code uint32) string {
	bytes := [4]byte{byte(code), byte(code >> 8), byte(code >> 16), byte(code >> 24)}
	for _, b := range bytes {
		if b < 0x20 || b > 0x7e {
			return fmt.Sprintf("0x%08X", code)
		}
	}
	return string(bytes[:])
}
