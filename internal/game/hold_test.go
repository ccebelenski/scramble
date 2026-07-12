package game

import (
	"testing"
	"time"

	"github.com/ccebelenski/scramble/internal/term"
)

// runHold drives a machine over ticks [0, n): it calls Press for every (tick,dir)
// in presses, then Tick(tick), and records Held(dir) after each tick. It returns
// the boolean held-timeline for the queried direction.
func runHold(m *HoldMachine, n int, dir Dir, presses map[int][]Dir) []bool {
	out := make([]bool, n)
	for tk := 0; tk < n; tk++ {
		for _, d := range presses[tk] {
			m.Press(d, int64(tk))
		}
		m.Tick(int64(tk))
		out[tk] = m.Held(dir)
	}
	return out
}

// heldRange asserts that got[i] is true exactly for i in [lo, hi).
func heldRange(t *testing.T, name string, got []bool, lo, hi int) {
	t.Helper()
	for i, v := range got {
		want := i >= lo && i < hi
		if v != want {
			t.Errorf("%s: held[%d] = %v, want %v (expected held [%d,%d))", name, i, v, want, lo, hi)
		}
	}
}

func TestHoldTapHoldsForInitialWindow(t *testing.T) {
	// A single press (a tap) holds for exactly InitialTicks with no repeat — this is
	// the autorepeat-bridging behaviour (DESIGN.md §5).
	m := NewHoldMachine(5, 2)
	got := runHold(m, 10, DirLeft, map[int][]Dir{0: {DirLeft}})
	heldRange(t, "tap", got, 0, 5) // held ticks 0..4, released at 5
}

func TestHoldBridgesAutorepeatGap(t *testing.T) {
	// First event at tick 0, then the OS autorepeat's initial delay means the next
	// event doesn't arrive until tick 3 — within the InitialTicks=5 window, so the
	// direction stays held across the gap (ticks 1,2). After the 2nd event it enters
	// the shorter RepeatTicks=2 phase.
	m := NewHoldMachine(5, 2)
	presses := map[int][]Dir{0: {DirRight}, 3: {DirRight}, 5: {DirRight}, 7: {DirRight}}
	got := runHold(m, 12, DirRight, presses)
	// Last event at tick 7, repeat window 2 => held 7,8, released at 9. The gap
	// 1,2 must remain held (no drop before the autorepeat kicks in).
	heldRange(t, "gap", got, 0, 9)
}

func TestHoldSustainedRepeatsThenRelease(t *testing.T) {
	// A key held down: an event every tick 0..20. Held throughout; after the last
	// event (tick 20, repeat phase) it releases RepeatTicks=2 later, at tick 22.
	m := NewHoldMachine(5, 2)
	presses := map[int][]Dir{}
	for i := 0; i <= 20; i++ {
		presses[i] = []Dir{DirUp}
	}
	got := runHold(m, 26, DirUp, presses)
	heldRange(t, "sustained", got, 0, 22)
}

func TestHoldRepeatPhaseShorterThanInitial(t *testing.T) {
	// Two events close together shift to the repeat window; verify the release
	// latency is RepeatTicks (2), not InitialTicks (5).
	m := NewHoldMachine(5, 2)
	presses := map[int][]Dir{0: {DirDown}, 1: {DirDown}}
	got := runHold(m, 8, DirDown, presses)
	// press0 active (window 5), press1 -> repeated (window 2), last=1 => held 1,2,
	// released at 3. Also held at 0. So held [0,3).
	heldRange(t, "repeat-latency", got, 0, 3)
}

func TestHoldPerDirectionIndependence(t *testing.T) {
	// Left tapped once (initial window 5); Right pressed twice (repeat window 2).
	// They must expire independently.
	m := NewHoldMachine(5, 2)
	presses := map[int][]Dir{0: {DirLeft, DirRight}, 1: {DirRight}}
	left := runHold(m, 8, DirLeft, presses)
	// re-run fresh for Right so the timelines are independent measurements.
	m2 := NewHoldMachine(5, 2)
	right := runHold(m2, 8, DirRight, presses)
	heldRange(t, "left", left, 0, 5)   // tap
	heldRange(t, "right", right, 0, 3) // repeat phase
}

func TestHoldResetClears(t *testing.T) {
	m := NewHoldMachine(5, 2)
	m.Press(DirLeft, 0)
	m.Tick(0)
	if !m.Held(DirLeft) {
		t.Fatal("expected Left held before reset")
	}
	m.Reset()
	if m.Held(DirLeft) {
		t.Error("expected Left cleared after Reset")
	}
	if m.String() != "-" {
		t.Errorf("String after reset = %q, want -", m.String())
	}
}

func TestHoldStringOrder(t *testing.T) {
	m := NewHoldMachine(5, 2)
	m.Press(DirRight, 0)
	m.Press(DirUp, 0)
	m.Tick(0)
	if got := m.String(); got != "UR" {
		t.Errorf("String = %q, want UR (U/D/L/R order)", got)
	}
}

func TestTicksForDefaults(t *testing.T) {
	// The retuned defaults (HoldInitial 550ms -> 150ms after owner QA, 2026-07-12)
	// convert to whole ticks at 60 Hz: 150ms * 60 / 1000 = 9.
	if got := TicksFor(term.HoldInitial, TickHz); got != 9 {
		t.Errorf("TicksFor(HoldInitial=150ms) = %d, want 9", got)
	}
	if got := TicksFor(term.HoldRepeat, TickHz); got != 9 {
		t.Errorf("TicksFor(HoldRepeat=150ms) = %d, want 9", got)
	}
	// Sanity: the retuned fallback durations.
	if term.HoldInitial != 150*time.Millisecond || term.HoldRepeat != 150*time.Millisecond {
		t.Errorf("unexpected fallback hold durations: %v / %v", term.HoldInitial, term.HoldRepeat)
	}
}
