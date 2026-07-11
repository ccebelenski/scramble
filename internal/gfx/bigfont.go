package gfx

// Large-text helpers for the title/attract screens (DESIGN.md §8 M5). Two
// mechanisms live here, both additive to the existing 3x5 debug/HUD font:
//
//   - DrawTextScaled: integer NxN block-scaling of the built-in 3x5 font, so any
//     string (prompts, headings, "PAUSED") can be drawn large without new art.
//   - bigFont / DrawBig: a hand-authored bold 8x8 font covering the eight letters
//     of the SCRAMBLE wordmark, so the title's marquee reads as intentional
//     arcade lettering rather than a scaled debug glyph. Unknown runes draw blank.
//
// Everything here is allocation-free and clips to the frame, matching font.go.

// BigW / BigH are the bold wordmark glyph dimensions; advance is BigW+1 px.
const (
	BigW = 8
	BigH = 8
)

// bigGlyphSrc is the human-editable source for the bold wordmark font: 8 rows of
// 8 chars, '#' = on. Only the letters used by "SCRAMBLE" are authored (DESIGN.md
// §8: "author a simple large font or letter sprites yourself").
var bigGlyphSrc = map[rune][BigH]string{
	'S': {
		"..####..",
		".#....#.",
		".#......",
		"..####..",
		"......#.",
		"......#.",
		".#....#.",
		"..####..",
	},
	'C': {
		"..####..",
		".#....#.",
		".#......",
		".#......",
		".#......",
		".#......",
		".#....#.",
		"..####..",
	},
	'R': {
		".#####..",
		".#....#.",
		".#....#.",
		".#####..",
		".#..#...",
		".#...#..",
		".#....#.",
		".#....#.",
	},
	'A': {
		"...##...",
		"..#..#..",
		".#....#.",
		".#....#.",
		".######.",
		".#....#.",
		".#....#.",
		".#....#.",
	},
	'M': {
		".#....#.",
		".##..##.",
		".#.##.#.",
		".#.##.#.",
		".#....#.",
		".#....#.",
		".#....#.",
		".#....#.",
	},
	'B': {
		".#####..",
		".#....#.",
		".#....#.",
		".#####..",
		".#....#.",
		".#....#.",
		".#....#.",
		".#####..",
	},
	'L': {
		".#......",
		".#......",
		".#......",
		".#......",
		".#......",
		".#......",
		".#......",
		".######.",
	},
	'E': {
		".######.",
		".#......",
		".#......",
		".#####..",
		".#......",
		".#......",
		".#......",
		".######.",
	},
}

// bigGlyphs is the compiled form of bigGlyphSrc: each row's low BigW bits are the
// pixel columns, MSB = leftmost.
var bigGlyphs = map[rune][BigH]uint8{}

func init() {
	for r, src := range bigGlyphSrc {
		var g [BigH]uint8
		for y := 0; y < BigH; y++ {
			var bits uint8
			row := src[y]
			for x := 0; x < BigW && x < len(row); x++ {
				if c := row[x]; c == '#' || c == 'X' {
					bits |= 1 << (BigW - 1 - x)
				}
			}
			g[y] = bits
		}
		bigGlyphs[r] = g
	}
}

// DrawBig draws s at (x, y) using the bold 8x8 wordmark font in palette colour
// idx. Lowercase folds to uppercase; runes without a bold glyph advance as blanks
// (only the SCRAMBLE letters are authored). Returns the x just past the last
// glyph. Zero allocations.
func DrawBig(f *Frame, x, y int, s string, idx uint8) int {
	cx := x
	for _, r := range s {
		if r >= 'a' && r <= 'z' {
			r -= 'a' - 'A'
		}
		if g, ok := bigGlyphs[r]; ok {
			for gy := 0; gy < BigH; gy++ {
				bits := g[gy]
				if bits == 0 {
					continue
				}
				py := y + gy
				for gx := 0; gx < BigW; gx++ {
					if bits&(1<<(BigW-1-gx)) != 0 {
						f.Set(cx+gx, py, idx)
					}
				}
			}
		}
		cx += BigW + 1
	}
	return cx
}

// BigTextWidth returns the pixel width DrawBig would use for s.
func BigTextWidth(s string) int {
	n := 0
	for range s {
		n++
	}
	if n == 0 {
		return 0
	}
	return n*(BigW+1) - 1
}

// DrawTextScaled draws s at (x, y) in palette colour idx using the built-in 3x5
// font, with every glyph pixel expanded to a scale x scale block. scale <= 1
// falls back to DrawText. Advance is (FontW+1)*scale px per character. Pixels are
// clipped to the frame. Returns the x just past the last glyph. Zero allocations.
func DrawTextScaled(f *Frame, x, y int, s string, idx uint8, scale int) int {
	if scale <= 1 {
		return DrawText(f, x, y, s, idx)
	}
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
				for gx := 0; gx < FontW; gx++ {
					if bits&(1<<(FontW-1-gx)) == 0 {
						continue
					}
					bx := cx + gx*scale
					by := y + gy*scale
					for dy := 0; dy < scale; dy++ {
						for dx := 0; dx < scale; dx++ {
							f.Set(bx+dx, by+dy, idx)
						}
					}
				}
			}
		}
		cx += (FontW + 1) * scale
	}
	return cx
}

// ScaledTextWidth returns the pixel width DrawTextScaled would use for s.
func ScaledTextWidth(s string, scale int) int {
	if scale <= 1 {
		return TextWidth(s)
	}
	n := 0
	for range s {
		n++
	}
	if n == 0 {
		return 0
	}
	return n*(FontW+1)*scale - scale
}
