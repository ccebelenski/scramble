package snd

import "github.com/ccebelenski/scramble/internal/ay"

// Scheduler drives an ay.Core, applying a time-ordered list of register writes at
// their timestamps during synthesis. It is deliberately independent of ayplay so
// the real S3 driver can reuse it: give it the merged writes of the active
// scripts and pull samples.
//
// Writes are applied at internal chip-tick resolution (~4.5 µs) — finer than the
// 48 kHz output grid — so a captured log's microsecond timings are honoured
// sample-accurately.
type Scheduler struct {
	core      *ay.Core
	writes    []Write
	idx       int
	chipTick  int64
	usPerTick float64
}

// NewScheduler returns a Scheduler that applies writes (which must be sorted by
// TimeUS; ParseAYL guarantees this) to core. It does not reset core.
func NewScheduler(core *ay.Core, writes []Write) *Scheduler {
	return &Scheduler{
		core:      core,
		writes:    writes,
		usPerTick: 1e6 / (ay.Clock / 8.0),
	}
}

// Next returns the next mono output sample (48 kHz, signed 16-bit), applying any
// register writes whose timestamp has been reached. Deterministic.
func (s *Scheduler) Next() int16 {
	for {
		nowUS := uint64(float64(s.chipTick) * s.usPerTick)
		for s.idx < len(s.writes) && s.writes[s.idx].TimeUS <= nowUS {
			w := s.writes[s.idx]
			s.core.WriteReg(int(w.Chip), int(w.Reg), w.Val)
			s.idx++
		}
		sample, ok := s.core.Tick()
		s.chipTick++
		if ok {
			return sample
		}
	}
}

// Done reports whether all scheduled writes have been applied.
func (s *Scheduler) Done() bool { return s.idx >= len(s.writes) }

// Render is a convenience that renders exactly n output samples of a script
// through a fresh scheduler over core.
func Render(core *ay.Core, writes []Write, n int) []int16 {
	sc := NewScheduler(core, writes)
	out := make([]int16, n)
	for i := range out {
		out[i] = sc.Next()
	}
	return out
}
