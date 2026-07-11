// Package gfx owns the software framebuffer, the palette, sprite loading and
// blitting, a tiny debug/HUD pixel font, and the headless PPM/hash helpers used
// by the golden-frame tests (DESIGN.md §4.2, §6.3, §9). It knows nothing about
// the terminal or the game; the diff renderer in internal/term consumes a Frame.
package gfx

// Playfield geometry (DESIGN.md §4.1). These are the single source of truth for
// the logical resolution; the terminal renderer derives its cell grid from them
// (one cell = 1 wide x 2 tall pixels via U+2580, so the cell grid is
// PlayW x PlayH/2). [TBV] exact visible area during capture week.
const (
	PlayW = 224 // playfield width in pixels
	PlayH = 256 // playfield height in pixels
)

// Frame is the software framebuffer: PlayH rows of PlayW palette indices, stored
// row-major in a single flat slice (Pix[y*PlayW+x]). Index 0 is black and is the
// transparent index for sprite blits. A flat slice keeps it cache-friendly and
// lets the renderer diff it without per-row indirection.
type Frame struct {
	Pix []uint8
}

// NewFrame allocates a cleared (all-black) framebuffer.
func NewFrame() *Frame {
	return &Frame{Pix: make([]uint8, PlayW*PlayH)}
}

// At returns the palette index at (x, y). Out-of-bounds reads return 0.
func (f *Frame) At(x, y int) uint8 {
	if x < 0 || y < 0 || x >= PlayW || y >= PlayH {
		return 0
	}
	return f.Pix[y*PlayW+x]
}

// Set writes a palette index at (x, y). Out-of-bounds writes are ignored (clip).
func (f *Frame) Set(x, y int, idx uint8) {
	if x < 0 || y < 0 || x >= PlayW || y >= PlayH {
		return
	}
	f.Pix[y*PlayW+x] = idx
}

// Clear resets every pixel to index 0 (black).
func (f *Frame) Clear() {
	for i := range f.Pix {
		f.Pix[i] = 0
	}
}

// Fill sets every pixel to idx.
func (f *Frame) Fill(idx uint8) {
	for i := range f.Pix {
		f.Pix[i] = idx
	}
}

// FillRect fills the axis-aligned rectangle [x,x+w) x [y,y+h) with idx, clipped
// to the frame. Useful for terrain strips and HUD backgrounds.
func (f *Frame) FillRect(x, y, w, h int, idx uint8) {
	if w <= 0 || h <= 0 {
		return
	}
	x0, y0 := x, y
	x1, y1 := x+w, y+h
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > PlayW {
		x1 = PlayW
	}
	if y1 > PlayH {
		y1 = PlayH
	}
	for py := y0; py < y1; py++ {
		row := py * PlayW
		for px := x0; px < x1; px++ {
			f.Pix[row+px] = idx
		}
	}
}
