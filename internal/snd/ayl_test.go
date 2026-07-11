package snd

import (
	"strings"
	"testing"

	"github.com/ccebelenski/scramble/internal/ay"
)

func TestParseAYL(t *testing.T) {
	src := `# scramble cmd=0x04 name=bomb-drop captured=2026-07-11 harness=soundlog
# columns: time_us chip reg value
0        0 7 0x38
1667     0 0 0xA0
1667     0 1 0x02
3000     1 13 14

# trailing comment
`
	s, err := ParseAYL(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if s.Header["cmd"] != "0x04" || s.Header["name"] != "bomb-drop" {
		t.Errorf("header parse wrong: %v", s.Header)
	}
	if len(s.Writes) != 4 {
		t.Fatalf("got %d writes, want 4", len(s.Writes))
	}
	// Hex and decimal both parse; order preserved within a timestamp.
	w := s.Writes
	if w[0].Reg != 7 || w[0].Val != 0x38 {
		t.Errorf("write0 = %+v", w[0])
	}
	if w[1].TimeUS != 1667 || w[1].Reg != 0 || w[1].Val != 0xA0 {
		t.Errorf("write1 = %+v", w[1])
	}
	if w[2].TimeUS != 1667 || w[2].Reg != 1 {
		t.Errorf("write2 (intra-timestamp order) = %+v", w[2])
	}
	if w[3].Chip != 1 || w[3].Reg != 13 || w[3].Val != 14 {
		t.Errorf("write3 (decimal) = %+v", w[3])
	}
	if s.EndUS() != 3000 {
		t.Errorf("EndUS = %d, want 3000", s.EndUS())
	}
}

func TestParseAYLErrors(t *testing.T) {
	cases := []string{
		"0 0 7",       // too few fields
		"0 2 7 0x10",  // chip out of range
		"0 0 16 0x10", // reg out of range
		"0 0 7 256",   // value out of range
		"x 0 7 0x10",  // bad time
	}
	for _, c := range cases {
		if _, err := ParseAYL(strings.NewReader(c)); err == nil {
			t.Errorf("expected error for %q", c)
		}
	}
}

// TestSchedulerAppliesWrites checks a write scheduled mid-render actually takes
// effect: silence before, a tone after.
func TestSchedulerAppliesWrites(t *testing.T) {
	// At t=0 configure a tone but keep volume 0 (silent); at t=100ms raise volume.
	src := `# test
0 0 0 0xC8
0 0 1 0x00
0 0 7 0x3e
0 0 8 0x00
100000 0 8 0x0f
`
	s, err := ParseAYL(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	core := ay.NewCore()
	sc := NewScheduler(core, s.Writes)
	out := make([]int16, ay.OutRate/5) // 200 ms
	for i := range out {
		out[i] = sc.Next()
	}
	peak := func(seg []int16) int16 {
		var p int16
		for _, v := range seg {
			if v > p {
				p = v
			}
			if -v > p {
				p = -v
			}
		}
		return p
	}
	// First 80 ms (before the volume write, minus DC settle) should be quiet;
	// last 80 ms should have real signal.
	before := peak(out[ay.OutRate/50 : ay.OutRate/20]) // 20..50 ms
	after := peak(out[ay.OutRate/8:])                  // 125 ms..end
	if before > 200 {
		t.Errorf("expected silence before volume write, peak=%d", before)
	}
	if after < 2000 {
		t.Errorf("expected tone after volume write, peak=%d", after)
	}
}

func TestSchedulerDeterministic(t *testing.T) {
	src := `0 0 0 0x64
0 0 7 0x38
0 0 8 0x10
0 0 11 0x00
0 0 12 0x08
0 0 13 0x0a
`
	s, _ := ParseAYL(strings.NewReader(src))
	a := Render(ay.NewCore(), s.Writes, 4000)
	b := Render(ay.NewCore(), s.Writes, 4000)
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("scheduler nondeterministic at %d: %d != %d", i, a[i], b[i])
		}
	}
}
