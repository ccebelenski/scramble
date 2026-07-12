package gfx

// Downscaler performs an integer NxN majority-vote downscale of the native indexed
// framebuffer (Frame, PlayW x PlayH) into a smaller reusable indexed buffer, for
// the auto-fit scaling presentation layer (DESIGN.md §4.1). The game always
// renders at native resolution; the presenter picks the largest integer downscale
// whose cell grid fits the terminal and runs the source Frame through a Downscaler
// of that factor before handing the reduced buffer to the diff renderer.
//
// Each destination pixel is the *majority* palette index over its factor x factor
// source block. Ties are broken deterministically by the lowest palette index. The
// destination buffer is allocated once (NewDownscaler) and reused by every Scale
// call — zero allocations per frame after setup.
//
// Edge policy for the trailing partial block (when PlayW/PlayH are not divisible by
// factor — e.g. 224/3): source samples beyond the frame edge are treated as palette
// index 0 (black), i.e. the last block is "padded with palette 0". This keeps the
// mapping total, deterministic, and allocation-free; at 3:1 it can slightly darken
// the extreme right column / bottom row, which are outside the arcade playfield's
// active area anyway.
type Downscaler struct {
	factor int
	w, h   int     // destination pixel dimensions
	dst    []uint8 // w*h indexed pixels, reused across Scale calls
}

// NewDownscaler builds a downscaler for the given integer factor (>=1). The
// destination is ceil(PlayW/factor) x ceil(PlayH/factor) pixels; for factors 1..3
// the destination height is even (256, 128, 86), so it maps cleanly to h/2 terminal
// cell rows.
func NewDownscaler(factor int) *Downscaler {
	if factor < 1 {
		factor = 1
	}
	w := ceilDiv(PlayW, factor)
	h := ceilDiv(PlayH, factor)
	return &Downscaler{factor: factor, w: w, h: h, dst: make([]uint8, w*h)}
}

// Factor returns the downscale factor.
func (d *Downscaler) Factor() int { return d.factor }

// W and H report the destination pixel dimensions.
func (d *Downscaler) W() int { return d.w }
func (d *Downscaler) H() int { return d.h }

// Dst returns the reusable destination buffer (valid after a Scale call).
func (d *Downscaler) Dst() []uint8 { return d.dst }

// Scale reduces src into the destination buffer and returns it. Majority vote per
// factor x factor block, ties to the lowest palette index, out-of-frame samples
// counted as index 0 (see the type doc for the edge policy). Zero allocations.
func (d *Downscaler) Scale(src *Frame) []uint8 {
	f := d.factor
	dst := d.dst
	if f == 1 {
		copy(dst, src.Pix)
		return dst
	}
	sp := src.Pix
	w, h := d.w, d.h
	for dy := 0; dy < h; dy++ {
		sy0 := dy * f
		for dx := 0; dx < w; dx++ {
			sx0 := dx * f
			var counts [PaletteSize]uint16
			for by := 0; by < f; by++ {
				sy := sy0 + by
				rowOff := sy * PlayW
				for bx := 0; bx < f; bx++ {
					sx := sx0 + bx
					if sx < PlayW && sy < PlayH {
						counts[sp[rowOff+sx]]++
					} else {
						counts[0]++ // pad the partial trailing block with index 0
					}
				}
			}
			// Majority; ascending scan with strict > makes the lowest index win ties.
			best := uint8(0)
			bestN := counts[0]
			for i := 1; i < PaletteSize; i++ {
				if counts[i] > bestN {
					bestN = counts[i]
					best = uint8(i)
				}
			}
			dst[dy*w+dx] = best
		}
	}
	return dst
}

// ceilDiv returns ceil(a/b) for positive b.
func ceilDiv(a, b int) int { return (a + b - 1) / b }
