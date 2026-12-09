package main

// cascadeWindowLocation offsets secondary instances without modifying the
// primary instance's saved geometry. It keeps the entire window on-screen
// when it fits within the monitor work area (taskbar excluded).
func cascadeWindowLocation(x, y, width, height, workLeft, workTop, workRight, workBottom int32, slot int) (int32, int32) {
	if slot <= 0 {
		return x, y
	}
	shift := int32(slot) * 40
	nx, ny := x+shift, y+shift
	if nx+width > workRight {
		nx = x - shift
	}
	if ny+height > workBottom {
		ny = y - shift
	}
	maxX, maxY := workRight-width, workBottom-height
	if maxX < workLeft {
		maxX = workLeft
	}
	if maxY < workTop {
		maxY = workTop
	}
	if nx < workLeft {
		nx = workLeft
	} else if nx > maxX {
		nx = maxX
	}
	if ny < workTop {
		ny = workTop
	} else if ny > maxY {
		ny = maxY
	}
	return nx, ny
}
