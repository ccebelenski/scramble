package term

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ccebelenski/scramble/internal/gfx"
)

func TestRendererDims(t *testing.T) {
	r := NewRenderer()
	if r.cols != gfx.PlayW || r.rows != gfx.PlayH/2 {
		t.Fatalf("grid = %dx%d, want %dx%d", r.cols, r.rows, gfx.PlayW, gfx.PlayH/2)
	}
	if len(r.pairEsc) != gfx.PaletteSize*gfx.PaletteSize {
		t.Fatalf("pairEsc len = %d, want %d", len(r.pairEsc), gfx.PaletteSize*gfx.PaletteSize)
	}
}

func TestAppendUint(t *testing.T) {
	cases := map[int]string{0: "0", 5: "5", 10: "10", 99: "99", 100: "100", 224: "224", 255: "255"}
	for v, want := range cases {
		got := string(appendUint(nil, v))
		if got != want {
			t.Errorf("appendUint(%d) = %q, want %q", v, got, want)
		}
	}
}

// TestFullFrameWrapsInSyncGuards checks the frame envelope and that the first
// frame is a full redraw (every cell emitted).
func TestFullFrameWrapsInSyncGuards(t *testing.T) {
	r := NewRenderer()
	f := gfx.NewFrame()
	out := string(r.Render(f))
	if !strings.HasPrefix(out, syncOn) {
		t.Errorf("frame must begin with sync-on guard")
	}
	if !strings.HasSuffix(out, syncOff) {
		t.Errorf("frame must end with sync-off guard")
	}
	// A full all-black frame emits one glyph per cell.
	if n := strings.Count(out, glyphUpperHalf); n != r.cols*r.rows {
		t.Errorf("glyph count = %d, want %d (full redraw)", n, r.cols*r.rows)
	}
}

// TestDiffEmitsOnlyChangedCells is the core diff contract: after a full frame, a
// single changed pixel yields exactly one changed cell (one glyph) plus its CUP.
func TestDiffEmitsOnlyChangedCells(t *testing.T) {
	r := NewRenderer()
	f := gfx.NewFrame()
	r.Render(f) // full redraw, primes prev grid

	// Change one pixel: top pixel of cell (cx=10, cy=20) is at (10, 40).
	f.Set(10, 40, gfx.ShipRed)
	out := string(r.Render(f))

	if strings.Count(out, glyphUpperHalf) != 1 {
		t.Fatalf("expected exactly 1 glyph, got %d", strings.Count(out, glyphUpperHalf))
	}
	// CUP is 1-based: row cy+1=21, col cx+1=11.
	if !strings.Contains(out, "\x1b[21;11H") {
		t.Errorf("missing CUP for changed cell; out=%q", out)
	}
	// An identical follow-up frame produces no glyphs at all.
	out2 := string(r.Render(f))
	if strings.Count(out2, glyphUpperHalf) != 0 {
		t.Errorf("unchanged frame emitted %d glyphs, want 0", strings.Count(out2, glyphUpperHalf))
	}
}

// TestContiguousRunSharesOneCUP checks that a horizontal run of changed cells
// uses a single cursor move.
func TestContiguousRunSharesOneCUP(t *testing.T) {
	r := NewRenderer()
	f := gfx.NewFrame()
	r.Render(f)

	// Change a horizontal run of 5 cells on cell-row 0 (pixels y=0 and y=1).
	for x := 3; x < 8; x++ {
		f.Set(x, 0, gfx.FuelYellow)
		f.Set(x, 1, gfx.FuelYellow)
	}
	out := string(r.Render(f))
	// Exactly one CUP (to 1;4H) and 5 glyphs.
	if c := strings.Count(out, "\x1b["+"1;4H"); c != 1 {
		t.Errorf("run CUP count = %d, want 1", c)
	}
	if g := strings.Count(out, glyphUpperHalf); g != 5 {
		t.Errorf("run glyph count = %d, want 5", g)
	}
	// Single fg/bg pair across the run: exactly one SGR emission.
	if s := strings.Count(out, "\x1b[38;2;"); s != 1 {
		t.Errorf("SGR count in uniform run = %d, want 1", s)
	}
}

// TestSGROnlyOnColourChange verifies SGR is not re-emitted when colours are
// unchanged from the previous emitted cell, even across separate runs/rows.
func TestSGROnlyOnColourChange(t *testing.T) {
	r := NewRenderer()
	f := gfx.NewFrame()
	r.Render(f)

	// Two cells same colour on the same row but non-contiguous -> 2 CUPs, 1 SGR.
	f.Set(2, 0, gfx.HUDWhite)
	f.Set(2, 1, gfx.HUDWhite)
	f.Set(9, 0, gfx.HUDWhite)
	f.Set(9, 1, gfx.HUDWhite)
	out := string(r.Render(f))
	if s := strings.Count(out, "\x1b[38;2;"); s != 1 {
		t.Errorf("SGR emissions = %d, want 1 (colour unchanged between cells)", s)
	}
}

func TestInvalidateForcesFullRedraw(t *testing.T) {
	r := NewRenderer()
	f := gfx.NewFrame()
	r.Render(f)
	r.Render(f) // no changes -> no glyphs
	r.Invalidate()
	out := string(r.Render(f))
	if n := strings.Count(out, glyphUpperHalf); n != r.cols*r.rows {
		t.Errorf("post-Invalidate glyphs = %d, want full %d", n, r.cols*r.rows)
	}
}

func TestRenderToSingleWrite(t *testing.T) {
	r := NewRenderer()
	f := gfx.NewFrame()
	var buf bytes.Buffer
	n, err := r.RenderTo(&buf, f)
	if err != nil {
		t.Fatalf("RenderTo: %v", err)
	}
	if n != buf.Len() {
		t.Errorf("write count %d != buffer %d", n, buf.Len())
	}
}

// TestRenderZeroAllocs enforces the zero-allocation contract on the per-frame
// diff+emit path (DESIGN.md §4.3, CLAUDE.md). Warmup grows the buffer once; the
// measured sparse renders must allocate nothing.
func TestRenderZeroAllocs(t *testing.T) {
	r := NewRenderer()
	f := gfx.NewFrame()
	// Warm up: a full redraw grows the reusable buffer to its max.
	r.Invalidate()
	r.Render(f)

	toggle := uint8(0)
	avg := testing.AllocsPerRun(200, func() {
		// Mutate ~300 cells deterministically, then diff+emit.
		toggle ^= 1
		c := gfx.HUDWhite
		if toggle == 0 {
			c = gfx.Black
		}
		for i := 0; i < 300; i++ {
			x := (i * 7) % gfx.PlayW
			y := (i * 5) % gfx.PlayH
			f.Set(x, y, c)
		}
		r.Render(f)
	})
	if avg != 0 {
		t.Fatalf("Render allocations = %v/op, want 0", avg)
	}
}
