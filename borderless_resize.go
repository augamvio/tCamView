package main

import "math"

// Edge flags deliberately match neither Win32 hit codes nor window styles.
type resizeEdge uint8

const (
	edgeLeft resizeEdge = 1 << iota
	edgeRight
	edgeTop
	edgeBottom
)
const (
	shapeRectangle = iota
	shapeEllipse
	shapeRounded
)

type resizeBounds struct{ X, Y, W, H int }

// Coordinates are in the visible client's bounding rectangle. Ellipse and
// rounded corners use a distance-to-boundary approximation in screen pixels.
func borderlessEdge(shape, x, y, w, h, band int) resizeEdge {
	if w <= 0 || h <= 0 || x < 0 || y < 0 || x >= w || y >= h || band <= 0 {
		return 0
	}
	b := float64(band)
	px, py := float64(x)+.5, float64(y)+.5
	hw, hh := float64(w)/2, float64(h)/2
	dx, dy := px-hw, py-hh
	ax, ay := math.Abs(dx), math.Abs(dy)
	var nx, ny float64
	switch shape {
	case shapeEllipse:
		q := math.Hypot(dx/hw, dy/hh)
		if q == 0 {
			return 0
		}
		nx, ny = dx/(hw*hw), dy/(hh*hh)
		dist := (1 - q*q) / (2 * math.Hypot(nx, ny))
		if dist > b || dist < -1.5 {
			return 0
		}
	case shapeRounded:
		// CreateRoundRectRgn uses ellipse DIAMETERS equal to min(w,h)/4.
		r := float64(min(w, h)/4) / 2
		cx, cy := math.Max(ax-(hw-r), 0), math.Max(ay-(hh-r), 0)
		if cx > 0 && cy > 0 && r > 0 {
			d := math.Hypot(cx, cy)
			if r-d > b || r-d < -1.5 {
				return 0
			}
			nx, ny = math.Copysign(cx, dx), math.Copysign(cy, dy)
		} else {
			return rectEdge(x, y, w, h, band)
		}
	default:
		return rectEdge(x, y, w, h, band)
	}
	// Classify the outward normal into eight cursor/drag directions.
	var e resizeEdge
	if math.Abs(nx) >= .41421356*math.Abs(ny) {
		if nx < 0 {
			e |= edgeLeft
		} else if nx > 0 {
			e |= edgeRight
		}
	}
	if math.Abs(ny) >= .41421356*math.Abs(nx) {
		if ny < 0 {
			e |= edgeTop
		} else if ny > 0 {
			e |= edgeBottom
		}
	}
	return e
}
func rectEdge(x, y, w, h, b int) resizeEdge {
	var e resizeEdge
	// Slightly larger corner handles, but only along the edge itself.
	nearX := x < b || x >= w-b
	nearY := y < b || y >= h-b
	if !nearX && !nearY {
		return 0
	}
	if x < b || (nearY && x < 2*b) {
		e |= edgeLeft
	} else if x >= w-b || (nearY && x >= w-2*b) {
		e |= edgeRight
	}
	if y < b || (nearX && y < 2*b) {
		e |= edgeTop
	} else if y >= h-b || (nearX && y >= h-2*b) {
		e |= edgeBottom
	}
	return e
}
func clampResize(v, lo, hi int) int { return max(lo, min(hi, v)) }

// Preserve opposite edge(s); Shift uses the initial aspect ratio. An edge
// drag centers the orthogonal dimension; a corner keeps the opposite corner.
func resizeDragged(a resizeBounds, e resizeEdge, dx, dy int, proportional bool) resizeBounds {
	if e == 0 || a.W <= 0 || a.H <= 0 {
		return a
	}
	w, h := a.W, a.H
	horiz := e&(edgeLeft|edgeRight) != 0
	vert := e&(edgeTop|edgeBottom) != 0
	if e&edgeLeft != 0 {
		w -= dx
	} else if e&edgeRight != 0 {
		w += dx
	}
	if e&edgeTop != 0 {
		h -= dy
	} else if e&edgeBottom != 0 {
		h += dy
	}
	// Same limits as the persisted geometry, without resizing a different axis
	// on a free edge drag (small legacy P/M windows remain usable).
	minW, minH := min(a.W, 160), min(a.H, 100)
	maxW, maxH := max(a.W, 8000), max(a.H, 6000)
	if proportional {
		sx, sy := float64(w)/float64(a.W), float64(h)/float64(a.H)
		scale := sx
		if !horiz || (vert && math.Abs(sy-1) > math.Abs(sx-1)) {
			scale = sy
		}
		lo := math.Max(float64(minW)/float64(a.W), float64(minH)/float64(a.H))
		hi := math.Min(float64(maxW)/float64(a.W), float64(maxH)/float64(a.H))
		scale = math.Max(lo, math.Min(hi, scale))
		w, h = int(math.Round(float64(a.W)*scale)), int(math.Round(float64(a.H)*scale))
	} else {
		w, h = clampResize(w, minW, maxW), clampResize(h, minH, maxH)
	}
	r := resizeBounds{a.X, a.Y, w, h}
	if e&edgeLeft != 0 {
		r.X += a.W - w
	} else if !horiz {
		r.X += (a.W - w) / 2
	}
	if e&edgeTop != 0 {
		r.Y += a.H - h
	} else if !vert {
		r.Y += (a.H - h) / 2
	}
	return r
}
