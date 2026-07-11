package gfx

// A tiny 3x5 pixel font for debug overlays and the eventual HUD (DESIGN.md §8:
// "a tiny built-in 3x5 or 4x6 pixel font for debug text is acceptable and will
// be needed for the HUD"). Glyphs cover uppercase A-Z, digits, and the handful
// of punctuation the HUD needs. Lowercase folds to uppercase. Unknown runes draw
// as blank. Advance is FontW+1 pixels per glyph.

const (
	FontW = 3 // glyph width in pixels
	FontH = 5 // glyph height in pixels
)

// glyphs holds each glyph as FontH rows; each row's low FontW bits are the pixel
// columns, MSB = leftmost. Built at init from the readable source below.
var glyphs = map[rune][FontH]uint8{}

// glyphSrc is the human-editable source: 5 rows of 3 chars, '#'/'X' = on.
var glyphSrc = map[rune][FontH]string{
	' ': {"...", "...", "...", "...", "..."},
	'0': {"###", "#.#", "#.#", "#.#", "###"},
	'1': {".#.", "##.", ".#.", ".#.", "###"},
	'2': {"###", "..#", "###", "#..", "###"},
	'3': {"###", "..#", "###", "..#", "###"},
	'4': {"#.#", "#.#", "###", "..#", "..#"},
	'5': {"###", "#..", "###", "..#", "###"},
	'6': {"###", "#..", "###", "#.#", "###"},
	'7': {"###", "..#", ".#.", "#..", "#.."},
	'8': {"###", "#.#", "###", "#.#", "###"},
	'9': {"###", "#.#", "###", "..#", "###"},
	'A': {"###", "#.#", "###", "#.#", "#.#"},
	'B': {"##.", "#.#", "##.", "#.#", "##."},
	'C': {"###", "#..", "#..", "#..", "###"},
	'D': {"##.", "#.#", "#.#", "#.#", "##."},
	'E': {"###", "#..", "###", "#..", "###"},
	'F': {"###", "#..", "###", "#..", "#.."},
	'G': {"###", "#..", "#.#", "#.#", "###"},
	'H': {"#.#", "#.#", "###", "#.#", "#.#"},
	'I': {"###", ".#.", ".#.", ".#.", "###"},
	'J': {"..#", "..#", "..#", "#.#", "###"},
	'K': {"#.#", "#.#", "##.", "#.#", "#.#"},
	'L': {"#..", "#..", "#..", "#..", "###"},
	'M': {"#.#", "###", "###", "#.#", "#.#"},
	'N': {"#.#", "###", "###", "###", "#.#"},
	'O': {"###", "#.#", "#.#", "#.#", "###"},
	'P': {"###", "#.#", "###", "#..", "#.."},
	'Q': {"###", "#.#", "#.#", "###", "..#"},
	'R': {"##.", "#.#", "##.", "#.#", "#.#"},
	'S': {"###", "#..", "###", "..#", "###"},
	'T': {"###", ".#.", ".#.", ".#.", ".#."},
	'U': {"#.#", "#.#", "#.#", "#.#", "###"},
	'V': {"#.#", "#.#", "#.#", "#.#", ".#."},
	'W': {"#.#", "#.#", "###", "###", "#.#"},
	'X': {"#.#", "#.#", ".#.", "#.#", "#.#"},
	'Y': {"#.#", "#.#", ".#.", ".#.", ".#."},
	'Z': {"###", "..#", ".#.", "#..", "###"},
	':': {"...", ".#.", "...", ".#.", "..."},
	'-': {"...", "...", "###", "...", "..."},
	'.': {"...", "...", "...", "...", ".#."},
	'/': {"..#", "..#", ".#.", "#..", "#.."},
	'%': {"#.#", "..#", ".#.", "#..", "#.#"},
	'(': {".#.", "#..", "#..", "#..", ".#."},
	')': {".#.", "..#", "..#", "..#", ".#."},
	'+': {"...", ".#.", "###", ".#.", "..."},
	'#': {"#.#", "###", "#.#", "###", "#.#"},
	'!': {".#.", ".#.", ".#.", "...", ".#."},
}

func init() {
	for r, src := range glyphSrc {
		var g [FontH]uint8
		for y := 0; y < FontH; y++ {
			var bits uint8
			row := src[y]
			for x := 0; x < FontW && x < len(row); x++ {
				if c := row[x]; c == '#' || c == 'X' {
					bits |= 1 << (FontW - 1 - x)
				}
			}
			g[y] = bits
		}
		glyphs[r] = g
	}
}

// DrawText draws s at (x, y) (top-left of the first glyph) in palette colour idx,
// left to right, advancing FontW+1 px per character. Lowercase letters fold to
// uppercase; unknown runes advance as blanks. Pixels are clipped to the frame.
// Returns the x just past the last glyph. Zero allocations.
func DrawText(f *Frame, x, y int, s string, idx uint8) int {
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
						f.Set(cx+gx, py, idx)
					}
				}
			}
		}
		cx += FontW + 1
	}
	return cx
}

// TextWidth returns the pixel width DrawText would use for s.
func TextWidth(s string) int {
	n := 0
	for range s {
		n++
	}
	if n == 0 {
		return 0
	}
	return n*(FontW+1) - 1
}
