package main

// The 1% preset uses the smallest nonzero Windows alpha value.
func opacityAlpha(pct int) int {
	if pct == 1 {
		return 1
	}
	return (pct*255 + 50) / 100
}

func validMinimumOpacity(pct int) bool {
	return pct == 1 || pct == 10 || pct == 20 || pct == 30
}

// minPct is a validated minimum opacity preference.
func clampOpacity(alpha, minPct int) int {
	if minimum := opacityAlpha(minPct); alpha < minimum {
		return minimum
	}
	if alpha > 255 {
		return 255
	}
	return alpha
}
