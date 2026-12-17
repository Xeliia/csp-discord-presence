package document

// captionBand finds a contiguous strip of draggable title bar near the top.
// An unavailable title bar (e.g. full screen) must not fall back to a fixed crop.
func captionBand(left, top, right int, hit func(x, y int) bool) (x, y, width, height int, ok bool) {
	center := (left + right) / 2
	y = top
	for y < top+24 && !hit(center, y) {
		y++
	}
	if y == top+24 {
		return
	}
	for height < 48 && hit(center, y+height) {
		height++
	}
	if height < 12 || height >= 48 {
		return
	}
	// Stay inside the edges and avoid window buttons.
	y++
	height -= 2
	start, end := max(left+40, center-950), min(right-140, center+950)
	if end-start < 160 {
		return
	}
	for px := start; px <= end; px += 32 {
		if !hit(px, y) || !hit(px, y+height-1) || !hit(px, y+height/2) {
			return
		}
	}
	if !hit(end-1, y) || !hit(end-1, y+height-1) {
		return
	}
	return start, y, end - start, height, true
}
