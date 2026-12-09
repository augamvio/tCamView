package main

import (
	"fmt"
	"math"
	"sort"
)

type resolutionMenuGroup struct {
	Width, Height int
	Modes         []videoFormat
}

func modeRateLabel(fps float64) string {
	if fps <= 0 || math.IsNaN(fps) || math.IsInf(fps, 0) {
		return "Unspecified fps"
	}
	if math.Abs(fps-math.Round(fps)) < 0.005 {
		return fmt.Sprintf("%.0f fps", fps)
	}
	return fmt.Sprintf("%.2f fps", fps)
}
func modeLeafLabel(f videoFormat) string {
	subtype := f.Subtype
	if subtype == "" {
		subtype = "Default format"
	}
	return modeRateLabel(f.FPS) + " - " + subtype
}
func modeSubtypeOrder(s string) int {
	switch s {
	case "MJPG":
		return 0
	case "NV12":
		return 1
	case "I420":
		return 2
	case "YUY2":
		return 3
	case "RGB24":
		return 4
	case "RGB32":
		return 5
	default:
		return 6
	}
}

// Preserve every distinct advertised UI combination, not just 100 modes or
// 15/30 fps representatives. Duplicate labels retain the active native index.
func groupVideoModes(modes []videoFormat, active int) []resolutionMenuGroup {
	type dim struct{ w, h int }
	groups := map[dim]map[string]videoFormat{}
	for _, m := range modes {
		if m.Width <= 0 || m.Height <= 0 || m.NativeIndex < 0 {
			continue
		}
		k := dim{m.Width, m.Height}
		if groups[k] == nil {
			groups[k] = map[string]videoFormat{}
		}
		label := modeRateLabel(m.FPS) + " - " + m.Subtype
		old, ok := groups[k][label]
		if !ok || m.NativeIndex == active || (old.NativeIndex != active && ((!m.RequestedRate && old.RequestedRate) || (m.RequestedRate == old.RequestedRate && m.NativeIndex < old.NativeIndex))) {
			groups[k][label] = m
		}
	}
	out := make([]resolutionMenuGroup, 0, len(groups))
	for k, items := range groups {
		g := resolutionMenuGroup{Width: k.w, Height: k.h}
		for _, m := range items {
			g.Modes = append(g.Modes, m)
		}
		sort.Slice(g.Modes, func(i, j int) bool {
			a, b := g.Modes[i], g.Modes[j]
			if a.FPS != b.FPS {
				return a.FPS > b.FPS
			}
			if modeSubtypeOrder(a.Subtype) != modeSubtypeOrder(b.Subtype) {
				return modeSubtypeOrder(a.Subtype) < modeSubtypeOrder(b.Subtype)
			}
			if a.Subtype != b.Subtype {
				return a.Subtype < b.Subtype
			}
			return a.NativeIndex < b.NativeIndex
		})
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		aa, bb := int64(a.Width)*int64(a.Height), int64(b.Width)*int64(b.Height)
		if aa != bb {
			return aa > bb
		}
		if a.Width != b.Width {
			return a.Width > b.Width
		}
		return a.Height > b.Height
	})
	return out
}
