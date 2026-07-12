package gfx

// Raw indexed-buffer drawing primitives, parallel to the *Frame helpers but
// operating on an arbitrary w×h palette-index buffer. These let the presentation
// layer draw the HUD directly into the DOWNSCALED buffer (post-scale) so HUD text
// stays cell-sharp at 2:1/3:1 instead of being downsampled with the playfield
// (DESIGN.md §4.1 revised). Everything here is allocation-free and clips to w×h.

// SetBuf writes idx at (x,y) in a w×h buffer; out-of-bounds writes are ignored.
func SetBuf(pix []uint8, w, h, x, y int, idx uint8) {
	if x < 0 || y < 0 || x >= w || y >= h {
		return
	}
	pix[y*w+x] = idx
}

// FillRectBuf fills [x,x+rw)×[y,y+rh) with idx, clipped to the w×h buffer.
func FillRectBuf(pix []uint8, w, h, x, y, rw, rh int, idx uint8) {
	if rw <= 0 || rh <= 0 {
		return
	}
	x0, y0, x1, y1 := x, y, x+rw, y+rh
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > w {
		x1 = w
	}
	if y1 > h {
		y1 = h
	}
	for py := y0; py < y1; py++ {
		row := py * w
		for px := x0; px < x1; px++ {
			pix[row+px] = idx
		}
	}
}

// DrawTextBuf draws s at (x,y) in the 3x5 font into a w×h buffer (see DrawText).
// Lowercase folds to uppercase; unknown runes advance as blanks. Returns the x
// just past the last glyph. Zero allocations.
func DrawTextBuf(pix []uint8, w, h, x, y int, s string, idx uint8) int {
	cx := x
	for _, r := range s {
		if r >= 'a' && r <= 'z' {
			r -= 'a' - 'A'
		}
		if g, ok := glyphs[r]; ok {
			for gy := 0; gy < FontH; gy++ {
				bits := g[gy]
				if bits == 0 {
					continue
				}
				py := y + gy
				for gx := 0; gx < FontW; gx++ {
					if bits&(1<<(FontW-1-gx)) != 0 {
						SetBuf(pix, w, h, cx+gx, py, idx)
					}
				}
			}
		}
		cx += FontW + 1
	}
	return cx
}
