package term

import (
	"testing"

	"github.com/ccebelenski/scramble/internal/gfx"
)

// BenchmarkFullFrame measures a worst-case full-change frame: every cell repainted
// (as when the camera scrolls one pixel). Reports bytes/frame alongside ns/frame.
// Design-session baseline to beat: Python batched full frames were 180 KB / 2.9 ms
// (DESIGN.md §4.3, §12).
func BenchmarkFullFrame(b *testing.B) {
	r := NewRenderer()
	f := gfx.NewFrame()
	// A non-trivial pattern so runs and SGR changes are exercised.
	for y := 0; y < gfx.PlayH; y++ {
		for x := 0; x < gfx.PlayW; x++ {
			f.Set(x, y, uint8((x/4+y/4)%gfx.PaletteSize))
		}
	}

	var bytesOut int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.Invalidate() // force full redraw every iteration
		bytesOut = len(r.Render(f))
	}
	b.StopTimer()
	b.ReportMetric(float64(bytesOut), "B/frame")
}

// BenchmarkSparseFrame measures a typical sprite-only diff: ~300 changed cells
// against an otherwise-stable frame (DESIGN.md §4.3 scroll-between-steps case).
func BenchmarkSparseFrame(b *testing.B) {
	const changed = 300
	r := NewRenderer()
	f := gfx.NewFrame()
	r.Invalidate()
	r.Render(f) // prime the previous grid (full redraw, untimed)

	var bytesOut int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c := uint8(1 + i%(gfx.PaletteSize-1)) // vary colour so cells actually change
		for k := 0; k < changed; k++ {
			x := (k * 7) % gfx.PlayW
			y := (k * 5) % gfx.PlayH
			f.Set(x, y, c)
		}
		bytesOut = len(r.Render(f))
	}
	b.StopTimer()
	b.ReportMetric(float64(bytesOut), "B/frame")
}
