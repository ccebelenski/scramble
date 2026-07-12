package term

import "github.com/ccebelenski/scramble/internal/gfx"

// Auto-fit integer scaling (DESIGN.md §4.1, revised 2026-07-12). The game always
// renders into the native gfx.PlayW x gfx.PlayH indexed framebuffer. The presenter
// picks the largest cell grid — i.e. the smallest downscale factor, i.e. the best
// fidelity — that fits the current terminal, downscales the framebuffer by that
// factor (majority vote, gfx.Downscaler), and letterboxes it centered. On resize it
// re-picks; `-scale` pins a factor.
//
//	factor | cell grid | minimum terminal
//	  1:1  | 224 x 128 |   224 x 129   (full fidelity; +1 legacy safety row)
//	  2:1  | 112 x  64 |   112 x  64
//	  3:1  |  75 x  43 |    75 x  43   (floor; below this: resize prompt)
const (
	MinScaleFactor = 1
	MaxScaleFactor = 3
)

// ScaleCells returns the cell-grid dimensions (cols, rows) produced by rendering
// the native framebuffer downscaled by factor. A cell is 1x2 px, so rows is the
// downscaled pixel height / 2 (even for factors 1..3, so this divides cleanly).
func ScaleCells(factor int) (cols, rows int) {
	if factor < 1 {
		factor = 1
	}
	pw := ceilDivInt(gfx.PlayW, factor)
	ph := ceilDivInt(gfx.PlayH, factor)
	return pw, ph / 2
}

// ScaleMin returns the minimum terminal size (cols, rows) required to display a
// given factor. Factor 1 keeps the historical one-row bottom-right safety margin
// (224x129); the smaller factors need exactly their cell grid (DESIGN.md §4.1).
func ScaleMin(factor int) (cols, rows int) {
	c, r := ScaleCells(factor)
	if factor == 1 {
		r++
	}
	return c, r
}

// SelectScale returns the best (smallest) downscale factor whose letterboxed cell
// grid fits a terminal of the given size. ok=false is the too-small case: even 3:1
// (75x43) does not fit, so the caller shows the resize prompt (DESIGN.md §4.1).
func SelectScale(termCols, termRows int) (factor int, ok bool) {
	for f := MinScaleFactor; f <= MaxScaleFactor; f++ {
		mc, mr := ScaleMin(f)
		if termCols >= mc && termRows >= mr {
			return f, true
		}
	}
	return 0, false
}

// FitsScale reports whether a terminal of the given size can display the given
// pinned factor (used by the `-scale` path, which does not auto-downgrade).
func FitsScale(factor, termCols, termRows int) bool {
	mc, mr := ScaleMin(factor)
	return termCols >= mc && termRows >= mr
}

func ceilDivInt(a, b int) int { return (a + b - 1) / b }
