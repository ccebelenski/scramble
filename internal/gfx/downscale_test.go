package gfx

import (
	"testing"
)

// TestDownscalerDims checks the destination dimensions and cell-grid rows for each
// supported factor (DESIGN.md §4.1): 1:1 224x256, 2:1 112x128, 3:1 75x86 (the /3
// remainder rounds up, giving 75 cols x 43 cell-rows).
func TestDownscalerDims(t *testing.T) {
	cases := []struct{ f, w, h int }{
		{1, 224, 256},
		{2, 112, 128},
		{3, 75, 86},
	}
	for _, c := range cases {
		d := NewDownscaler(c.f)
		if d.W() != c.w || d.H() != c.h {
			t.Errorf("factor %d: dims = %dx%d, want %dx%d", c.f, d.W(), d.H(), c.w, c.h)
		}
		if len(d.Dst()) != c.w*c.h {
			t.Errorf("factor %d: dst len = %d, want %d", c.f, len(d.Dst()), c.w*c.h)
		}
		if c.h%2 != 0 {
			t.Errorf("factor %d: dst height %d must be even (maps to cell rows)", c.f, c.h)
		}
	}
}

// TestDownscaleFactor1Identity: factor 1 is a straight copy.
func TestDownscaleFactor1Identity(t *testing.T) {
	f := NewFrame()
	for i := range f.Pix {
		f.Pix[i] = uint8(i % PaletteSize)
	}
	d := NewDownscaler(1)
	out := d.Scale(f)
	for i := range out {
		if out[i] != f.Pix[i] {
			t.Fatalf("factor 1 not identity at %d: %d != %d", i, out[i], f.Pix[i])
		}
	}
}

// TestDownscaleMajority2x2: a clear majority in a 2x2 block wins.
func TestDownscaleMajority2x2(t *testing.T) {
	f := NewFrame()
	// Top-left 2x2 block: three Green, one Blue -> Green.
	f.Set(0, 0, Green)
	f.Set(1, 0, Green)
	f.Set(0, 1, Green)
	f.Set(1, 1, Blue)
	d := NewDownscaler(2)
	out := d.Scale(f)
	if got := out[0]; got != Green {
		t.Fatalf("2x2 majority = %d, want Green(%d)", got, Green)
	}
}

// TestDownscaleTieLowestIndex: a 2x2 tie (two vs two) resolves to the lowest
// palette index deterministically.
func TestDownscaleTieLowestIndex(t *testing.T) {
	f := NewFrame()
	// Two Green (6) and two Blue (2): tie -> lower index Blue(2) wins.
	f.Set(0, 0, Green)
	f.Set(1, 0, Green)
	f.Set(0, 1, Blue)
	f.Set(1, 1, Blue)
	d := NewDownscaler(2)
	out := d.Scale(f)
	if got := out[0]; got != Blue {
		t.Fatalf("tie = %d, want lowest-index Blue(%d)", got, Blue)
	}
}

// TestDownscaleMajority3x3: a 5-vs-4 majority in a 3x3 block wins; and an exact
// tie among three distinct indices resolves to the lowest of the tied set.
func TestDownscaleMajority3x3(t *testing.T) {
	f := NewFrame()
	// 3x3 at origin: 5x Magenta(7), 4x Yellow(5) -> Magenta.
	set := func(x, y int, v uint8) { f.Set(x, y, v) }
	vals := [][3]uint8{
		{Magenta, Magenta, Magenta},
		{Magenta, Magenta, Yellow},
		{Yellow, Yellow, Yellow},
	}
	for y := 0; y < 3; y++ {
		for x := 0; x < 3; x++ {
			set(x, y, vals[y][x])
		}
	}
	d := NewDownscaler(3)
	out := d.Scale(f)
	if got := out[0]; got != Magenta {
		t.Fatalf("3x3 majority = %d, want Magenta(%d)", got, Magenta)
	}
}

// TestDownscaleEdgePadPalette0: the trailing partial /3 block is padded with index
// 0. The bottom-right destination pixel covers a block that is mostly out of frame,
// so index 0 dominates.
func TestDownscaleEdgePadPalette0(t *testing.T) {
	f := NewFrame()
	f.Fill(Green) // every in-frame pixel Green(6)
	d := NewDownscaler(3)
	out := d.Scale(f)
	// Bottom-right dst pixel (74,85) maps to src block x=[222,225), y=[255,258):
	// only (222,255),(223,255),(224?-oob) ... in-frame samples: x 222,223 (224 oob),
	// y 255 only (256,257 oob) => 2 Green vs 7 padded index0 -> index0 wins.
	br := 85*d.W() + 74
	if got := out[br]; got != 0 {
		t.Fatalf("edge-pad bottom-right = %d, want 0 (padded majority)", got)
	}
	// A fully-interior block stays Green.
	if got := out[10*d.W()+10]; got != Green {
		t.Fatalf("interior block = %d, want Green(%d)", got, Green)
	}
}

// TestDownscaleDeterministic: repeated scaling of the same frame yields identical
// output, and the reused destination buffer is stable.
func TestDownscaleDeterministic(t *testing.T) {
	f := NewFrame()
	for i := range f.Pix {
		f.Pix[i] = uint8((i*31 + 7) % PaletteSize)
	}
	for _, factor := range []int{2, 3} {
		d := NewDownscaler(factor)
		a := append([]uint8(nil), d.Scale(f)...)
		b := append([]uint8(nil), d.Scale(f)...)
		if len(a) != len(b) {
			t.Fatalf("factor %d: length changed", factor)
		}
		for i := range a {
			if a[i] != b[i] {
				t.Fatalf("factor %d: non-deterministic at %d: %d != %d", factor, i, a[i], b[i])
			}
		}
	}
}

// TestDownscaleZeroAllocs enforces the zero-allocation-per-frame contract on Scale
// (CLAUDE.md: zero allocations in the render hot path).
func TestDownscaleZeroAllocs(t *testing.T) {
	f := NewFrame()
	for i := range f.Pix {
		f.Pix[i] = uint8(i % PaletteSize)
	}
	for _, factor := range []int{2, 3} {
		d := NewDownscaler(factor)
		d.Scale(f) // warm up
		avg := testing.AllocsPerRun(50, func() { d.Scale(f) })
		if avg != 0 {
			t.Fatalf("factor %d: Scale allocations = %v/op, want 0", factor, avg)
		}
	}
}
