package term

import (
	"io"

	"github.com/ccebelenski/scramble/internal/gfx"
)

// Renderer is the diff renderer (DESIGN.md §4.3). It converts a gfx.Frame into a
// cell grid (one cell = 1x2 pixels via U+2580 UPPER HALF BLOCK: SGR foreground =
// top pixel, background = bottom pixel), diffs it against the previously rendered
// grid, and emits only the escapes needed to reconcile the terminal:
//
//   - contiguous changed cells in a row share a single CUP (cursor move);
//   - fg/bg SGR is emitted only when the colour actually changes from the last
//     emitted cell (state persists across CUP moves), using escape byte-slices
//     precomputed for every (fg,bg) pair at startup — no fmt, no per-cell allocs;
//   - the whole frame is wrapped in synchronized-output guards (ESC[?2026h/l);
//   - one reusable output buffer, a single Write per frame.
//
// The per-frame path (Render) performs zero heap allocations after warmup; this
// is guarded by an AllocsPerRun test. The renderer is fixed to the native
// PlayW x PlayH/2 cell grid; it knows nothing about the game (DESIGN.md §4.2).
type Renderer struct {
	cols int // = gfx.PlayW
	rows int // = gfx.PlayH / 2

	prev []cell // previously rendered cell grid, len cols*rows
	buf  []byte // reusable output buffer (single Write per frame)
	full bool   // force a full redraw on the next Render

	// Precomputed SGR escape byte-slices (DESIGN.md §4.3).
	pairEsc [][]byte // [fg*PaletteSize+bg] -> set both fg and bg
	fgEsc   [][]byte // [fg] -> set foreground only
	bgEsc   [][]byte // [bg] -> set background only
}

type cell struct {
	fg, bg uint8
}

// Half-block glyph and control sequences.
const (
	glyphUpperHalf = "\xe2\x96\x80" // U+2580 UPPER HALF BLOCK, UTF-8
	syncOn         = "\x1b[?2026h"  // begin synchronized update
	syncOff        = "\x1b[?2026l"  // end synchronized update
	csi            = "\x1b["
)

// NewRenderer builds a renderer for the native playfield and precomputes the full
// palette escape tables.
func NewRenderer() *Renderer {
	cols := gfx.PlayW
	rows := gfx.PlayH / 2
	r := &Renderer{
		cols: cols,
		rows: rows,
		prev: make([]cell, cols*rows),
		// Sized so even a pathological full-change frame never regrows the buffer
		// (which would show up as an allocation): CUP+SGR+glyph per cell upper
		// bound is well under 48 bytes, plus the sync guards.
		buf:  make([]byte, 0, cols*rows*48+64),
		full: true, // first frame is a full redraw
	}
	r.buildEscapes()
	return r
}

func (r *Renderer) buildEscapes() {
	n := gfx.PaletteSize
	r.fgEsc = make([][]byte, n)
	r.bgEsc = make([][]byte, n)
	r.pairEsc = make([][]byte, n*n)
	for i := 0; i < n; i++ {
		c := gfx.Palette[i]
		r.fgEsc[i] = fgSGR(nil, c)
		r.bgEsc[i] = bgSGR(nil, c)
	}
	for fg := 0; fg < n; fg++ {
		cf := gfx.Palette[fg]
		for bg := 0; bg < n; bg++ {
			cb := gfx.Palette[bg]
			b := make([]byte, 0, 40)
			// "ESC[38;2;r;g;b;48;2;r;g;bm" — one SGR sets both.
			b = append(b, csi...)
			b = append(b, "38;2;"...)
			b = appendUint(b, int(cf.R))
			b = append(b, ';')
			b = appendUint(b, int(cf.G))
			b = append(b, ';')
			b = appendUint(b, int(cf.B))
			b = append(b, ';')
			b = append(b, "48;2;"...)
			b = appendUint(b, int(cb.R))
			b = append(b, ';')
			b = appendUint(b, int(cb.G))
			b = append(b, ';')
			b = appendUint(b, int(cb.B))
			b = append(b, 'm')
			r.pairEsc[fg*n+bg] = b
		}
	}
}

func fgSGR(b []byte, c gfx.RGB) []byte {
	b = append(b, csi...)
	b = append(b, "38;2;"...)
	b = appendUint(b, int(c.R))
	b = append(b, ';')
	b = appendUint(b, int(c.G))
	b = append(b, ';')
	b = appendUint(b, int(c.B))
	b = append(b, 'm')
	return b
}

func bgSGR(b []byte, c gfx.RGB) []byte {
	b = append(b, csi...)
	b = append(b, "48;2;"...)
	b = appendUint(b, int(c.R))
	b = append(b, ';')
	b = appendUint(b, int(c.G))
	b = append(b, ';')
	b = appendUint(b, int(c.B))
	b = append(b, 'm')
	return b
}

// Invalidate forces the next Render to repaint every cell (first frame, post
// resize, post pause/unpause — DESIGN.md §4.3).
func (r *Renderer) Invalidate() { r.full = true }

// Render diffs f against the previous frame and returns the escape byte stream to
// reconcile the terminal. The returned slice aliases the renderer's reusable
// buffer and is valid only until the next Render; write it (once) before calling
// again. Zero heap allocations in steady state.
func (r *Renderer) Render(f *gfx.Frame) []byte {
	cols, rows := r.cols, r.rows
	pix := f.Pix
	prev := r.prev
	full := r.full

	buf := r.buf[:0]
	buf = append(buf, syncOn...)

	// Last emitted colours; persist across CUP moves within the frame. Sentinel
	// -1 forces the first emitted cell to set both fg and bg.
	lastFg, lastBg := -1, -1

	for cy := 0; cy < rows; cy++ {
		topRow := (2 * cy) * cols
		botRow := (2*cy + 1) * cols
		gridRow := cy * cols
		cx := 0
		for cx < cols {
			fg := pix[topRow+cx]
			bg := pix[botRow+cx]
			idx := gridRow + cx
			if !full && (cell{fg, bg}) == prev[idx] {
				cx++
				continue
			}
			// Start of a changed run: one CUP for the whole run (1-based).
			buf = append(buf, csi...)
			buf = appendUint(buf, cy+1)
			buf = append(buf, ';')
			buf = appendUint(buf, cx+1)
			buf = append(buf, 'H')

			for cx < cols {
				fg = pix[topRow+cx]
				bg = pix[botRow+cx]
				idx = gridRow + cx
				c := cell{fg, bg}
				if !full && c == prev[idx] {
					break
				}
				prev[idx] = c

				ifg, ibg := int(fg), int(bg)
				switch {
				case ifg != lastFg && ibg != lastBg:
					buf = append(buf, r.pairEsc[ifg*gfx.PaletteSize+ibg]...)
				case ifg != lastFg:
					buf = append(buf, r.fgEsc[ifg]...)
				case ibg != lastBg:
					buf = append(buf, r.bgEsc[ibg]...)
				}
				lastFg, lastBg = ifg, ibg

				buf = append(buf, glyphUpperHalf...)
				cx++
			}
		}
	}

	buf = append(buf, syncOff...)
	r.buf = buf
	r.full = false
	return buf
}

// RenderTo renders f and writes the result to w in a single Write (DESIGN.md
// §4.3: one Write per frame). It is a convenience wrapper over Render.
func (r *Renderer) RenderTo(w io.Writer, f *gfx.Frame) (int, error) {
	return w.Write(r.Render(f))
}

// appendUint appends the base-10 digits of v (0..999, as CUP coords and 0..255
// colour channels are) to b without allocating. Values are small and bounded, so
// the three explicit branches avoid any temporary buffer.
func appendUint(b []byte, v int) []byte {
	switch {
	case v >= 100:
		b = append(b, byte('0'+v/100), byte('0'+(v/10)%10), byte('0'+v%10))
	case v >= 10:
		b = append(b, byte('0'+v/10), byte('0'+v%10))
	default:
		b = append(b, byte('0'+v))
	}
	return b
}
