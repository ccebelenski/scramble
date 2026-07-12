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
// is guarded by an AllocsPerRun test. The renderer targets a cell grid derived
// from an arbitrary pixel-buffer size (native, or a downscaled buffer from
// gfx.Downscaler) and letterboxes it at a centered origin inside the terminal
// (DESIGN.md §4.1). It knows nothing about the game (DESIGN.md §4.2). NewRenderer
// starts native at origin 0,0; Configure re-targets it on scale/resize changes.
type Renderer struct {
	cols int // cell-grid width  = pixel width
	rows int // cell-grid height = pixel height / 2

	originX  int // letterbox left offset in cells (0-based)
	originY  int // letterbox top offset in cells (0-based)
	termCols int // full terminal width  (for margin awareness)
	termRows int // full terminal height

	prev         []cell // previously rendered cell grid, len cols*rows
	buf          []byte // reusable output buffer (single Write per frame)
	full         bool   // force a full redraw on the next Render
	clearMargins bool    // one-shot full-screen clear (scale change/resize)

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
		cols:     cols,
		rows:     rows,
		termCols: cols,
		termRows: rows,
		prev:     make([]cell, cols*rows),
		// Sized so even a pathological full-change frame at the native (largest)
		// grid never regrows the buffer (which would show up as an allocation):
		// CUP+SGR+glyph per cell upper bound is well under 48 bytes, plus guards.
		buf:  make([]byte, 0, cols*rows*48+64),
		full: true, // first frame is a full redraw
	}
	r.buildEscapes()
	return r
}

// Configure re-targets the renderer at a pixel buffer of the given dimensions,
// letterboxed centered inside a terminal of termCols x termRows cells. It is called
// on startup and whenever the auto-fit scale or terminal size changes (DESIGN.md
// §4.1). It forces a full redraw and a one-shot clear of the whole screen so stale
// letterbox margins from the previous layout are wiped once (not per frame). This
// is NOT the per-frame hot path; it may allocate (prev/buf regrow only when the
// grid grows, which never happens past the native size established at construction).
func (r *Renderer) Configure(pixW, pixH, termCols, termRows int) {
	cols := pixW
	rows := pixH / 2
	if cols*rows != r.cols*r.rows {
		r.prev = make([]cell, cols*rows)
	}
	if need := cols*rows*48 + 64; cap(r.buf) < need {
		r.buf = make([]byte, 0, need)
	}
	r.cols, r.rows = cols, rows
	r.termCols, r.termRows = termCols, termRows
	if r.originX = (termCols - cols) / 2; r.originX < 0 {
		r.originX = 0
	}
	if r.originY = (termRows - rows) / 2; r.originY < 0 {
		r.originY = 0
	}
	r.full = true
	r.clearMargins = true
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
func (r *Renderer) Render(f *gfx.Frame) []byte { return r.renderPix(f.Pix) }

// renderPix is the core diff+emit over a raw indexed pixel buffer of r.cols wide by
// 2*r.rows tall (native Frame.Pix, or a gfx.Downscaler destination buffer).
func (r *Renderer) renderPix(pix []uint8) []byte {
	cols, rows := r.cols, r.rows
	ox, oy := r.originX, r.originY
	prev := r.prev
	full := r.full

	buf := r.buf[:0]
	buf = append(buf, syncOn...)
	if r.clearMargins {
		// One-shot: wipe the whole screen so stale letterbox margins from the
		// previous scale/size are cleared, then repaint the playfield fully.
		buf = append(buf, escClear...)
		r.clearMargins = false
		full = true
	}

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
			// Start of a changed run: one CUP for the whole run (1-based), offset
			// by the letterbox origin.
			buf = append(buf, csi...)
			buf = appendUint(buf, oy+cy+1)
			buf = append(buf, ';')
			buf = appendUint(buf, ox+cx+1)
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

// RenderToBuf renders a raw indexed pixel buffer (a gfx.Downscaler destination, of
// r.cols x 2*r.rows) and writes the result in a single Write. Used by the auto-fit
// presenter at scale > 1, where the frame is downscaled before rendering.
func (r *Renderer) RenderToBuf(w io.Writer, pix []uint8) (int, error) {
	return w.Write(r.renderPix(pix))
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
