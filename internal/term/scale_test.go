package term

import (
	"strings"
	"testing"

	"github.com/ccebelenski/scramble/internal/gfx"
)

func TestScaleCells(t *testing.T) {
	cases := []struct{ f, c, r int }{
		{1, 224, 128},
		{2, 112, 64},
		{3, 75, 43},
	}
	for _, tc := range cases {
		c, r := ScaleCells(tc.f)
		if c != tc.c || r != tc.r {
			t.Errorf("ScaleCells(%d) = %dx%d, want %dx%d", tc.f, c, r, tc.c, tc.r)
		}
	}
}

func TestScaleMin(t *testing.T) {
	cases := []struct{ f, c, r int }{
		{1, 224, 129}, // +1 legacy safety row
		{2, 112, 64},
		{3, 75, 43},
	}
	for _, tc := range cases {
		c, r := ScaleMin(tc.f)
		if c != tc.c || r != tc.r {
			t.Errorf("ScaleMin(%d) = %dx%d, want %dx%d", tc.f, c, r, tc.c, tc.r)
		}
	}
}

func TestSelectScale(t *testing.T) {
	cases := []struct {
		cols, rows, want int
		ok               bool
	}{
		{300, 200, 1, true},  // roomy -> best fidelity 1:1
		{224, 129, 1, true},  // exactly the 1:1 minimum
		{224, 128, 2, true},  // one row short of 1:1 -> 2:1
		{112, 64, 2, true},   // exactly the 2:1 minimum
		{111, 64, 3, true},   // one col short of 2:1 -> 3:1
		{75, 43, 3, true},    // exactly the 3:1 floor
		{74, 43, 0, false},   // below floor width -> too small
		{75, 42, 0, false},   // below floor height -> too small
		{80, 24, 0, false},   // typical default terminal -> too small
	}
	for _, tc := range cases {
		f, ok := SelectScale(tc.cols, tc.rows)
		if f != tc.want || ok != tc.ok {
			t.Errorf("SelectScale(%d,%d) = (%d,%v), want (%d,%v)", tc.cols, tc.rows, f, ok, tc.want, tc.ok)
		}
	}
}

func TestFitsScale(t *testing.T) {
	if !FitsScale(3, 75, 43) {
		t.Error("3:1 should fit 75x43")
	}
	if FitsScale(1, 224, 128) {
		t.Error("1:1 should not fit 224x128 (needs 129)")
	}
}

// TestConfigureLetterbox verifies the centered origin and that a downscaled buffer
// renders CUPs offset by that origin.
func TestConfigureLetterbox(t *testing.T) {
	r := NewRenderer()
	// 3:1 grid is 75x43; center it in a 100x60 terminal: origin (12, 8).
	dw, dh := 75, 86 // downscaled pixel dims (43 cell rows)
	r.Configure(dw, dh, 100, 60)
	if r.cols != 75 || r.rows != 43 {
		t.Fatalf("grid = %dx%d, want 75x43", r.cols, r.rows)
	}
	if r.originX != 12 || r.originY != 8 {
		t.Fatalf("origin = (%d,%d), want (12,8)", r.originX, r.originY)
	}
	pix := make([]uint8, dw*dh)
	out := string(r.renderPix(pix))
	// First frame after Configure clears the screen once, then full-redraws with
	// the top-left cell at CUP row originY+1, col originX+1 = 9;13.
	if !strings.Contains(out, escClear) {
		t.Error("Configure must trigger a one-shot full-screen clear")
	}
	if !strings.Contains(out, "\x1b[9;13H") {
		t.Errorf("missing letterboxed CUP for top-left cell")
	}
	// A following identical frame does not re-clear.
	out2 := string(r.renderPix(pix))
	if strings.Contains(out2, escClear) {
		t.Error("margin clear must be one-shot, not per frame")
	}
}

// TestConfigureZeroAllocsAfter verifies the per-frame path stays zero-alloc after a
// Configure to a downscaled grid (the buffer/prev regrow only inside Configure).
func TestConfigureZeroAllocsAfter(t *testing.T) {
	r := NewRenderer()
	r.Configure(112, 128, 140, 80) // 2:1 grid, letterboxed
	pix := make([]uint8, 112*128)
	r.renderPix(pix) // warm (full redraw + clear)
	toggle := uint8(0)
	avg := testing.AllocsPerRun(100, func() {
		toggle ^= 1
		for i := 0; i < 200; i++ {
			pix[(i*7)%len(pix)] = toggle * gfx.HUDWhite
		}
		r.renderPix(pix)
	})
	if avg != 0 {
		t.Fatalf("post-Configure Render allocations = %v/op, want 0", avg)
	}
}
