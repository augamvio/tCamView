package main

// String values keep settings.json readable and allow old files with no
// scaling_quality field to fall back to Moderate without a schema change.
type scalingQuality string

const (
	scalingFast     scalingQuality = "fast"
	scalingModerate scalingQuality = "moderate"
	scalingHigh     scalingQuality = "high"
)

func normalizeScalingQuality(q scalingQuality) scalingQuality {
	switch q {
	case scalingFast, scalingModerate, scalingHigh:
		return q
	default:
		return scalingModerate
	}
}

// Geometry dimensions are positive and compared before camera flips.
// Moderate uses HALFTONE whenever either axis is reduced, including mixed
// shrink/enlarge operations. High additionally covers pure enlargement.
func useHalftone(q scalingQuality, g frameGeometry) bool {
	if g.Src.W <= 0 || g.Src.H <= 0 || g.Dst.W <= 0 || g.Dst.H <= 0 {
		return false
	}
	switch normalizeScalingQuality(q) {
	case scalingFast:
		return false
	case scalingHigh:
		return g.Dst.W != g.Src.W || g.Dst.H != g.Src.H
	default:
		return g.Dst.W < g.Src.W || g.Dst.H < g.Src.H
	}
}
