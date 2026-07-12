package game

import (
	"testing"

	"github.com/ccebelenski/scramble/internal/term"
)

// TestHoldMachineRealReleases: with RealReleases set, a single Press latches the
// direction on with NO timeout expiry (Tick is a no-op for held-state), and only
// an explicit Release clears it — the true held-state path (kitty protocol).
func TestHoldMachineRealReleases(t *testing.T) {
	m := NewHoldMachine(5, 2) // small windows: in legacy mode these would expire fast
	m.RealReleases = true

	m.Press(DirRight, 0)
	// Advance far past both windows; without real releases this would have expired
	// at tick 5. It must stay held.
	for tk := int64(1); tk <= 100; tk++ {
		m.Tick(tk)
		if !m.Held(DirRight) {
			t.Fatalf("tick %d: Right released, want still held (no timeout tail)", tk)
		}
	}
	m.Release(DirRight)
	if m.Held(DirRight) {
		t.Fatal("after Release: Right still held, want cleared")
	}
}

// TestGameHeldStateViaRelease drives a RealReleases game: one Right press keeps the
// ship moving right across many idle ticks (no 550ms/timeout tail), and a Right
// release stops it immediately.
func TestGameHeldStateViaRelease(t *testing.T) {
	g := New(Config{Terrain: openTerrain(), Ship: testSprite(8, 4), RealReleases: true})

	press := []term.Event{{Key: term.KeyRight, Type: term.EventPress}}
	release := []term.Event{{Key: term.KeyRight, Type: term.EventRelease}}

	g.Update(press)
	x0, _ := g.ShipPx()

	// 60 idle ticks (1s at 60Hz, well past any legacy hold window). The ship must
	// keep moving right the whole time and Right must stay held — proving there is
	// no synthesized timeout expiry.
	prev := x0
	for i := 0; i < 60; i++ {
		g.Update(nil)
		if !g.Held(DirRight) {
			t.Fatalf("idle tick %d: Right released, want still held", i)
		}
		x, _ := g.ShipPx()
		if x < prev {
			t.Fatalf("idle tick %d: ship moved left (%d < %d)", i, x, prev)
		}
		prev = x
	}
	if prev <= x0 {
		t.Fatalf("ship did not advance while held: x=%d start=%d", prev, x0)
	}

	// Release stops the ship: held clears and x holds steady.
	g.Update(release)
	if g.Held(DirRight) {
		t.Fatal("after release event: Right still held")
	}
	xr, _ := g.ShipPx()
	g.Update(nil)
	g.Update(nil)
	if x, _ := g.ShipPx(); x != xr {
		t.Errorf("ship moved after release: %d -> %d", xr, x)
	}
}

// TestGameFireNotOnRelease: a fire key's release must not spawn a shot (discrete
// fire is press/repeat only).
func TestGameFireNotOnRelease(t *testing.T) {
	g := New(Config{Terrain: openTerrain(), Ship: testSprite(8, 4), RealReleases: true,
		Laser: testSprite(4, 1)})

	g.Update([]term.Event{{Key: term.KeyLaser, Type: term.EventPress}})
	nl, _, _, _, _ := g.Counts()
	if nl != 1 {
		t.Fatalf("after laser press: %d lasers, want 1", nl)
	}
	g.Update([]term.Event{{Key: term.KeyLaser, Type: term.EventRelease}})
	nl2, _, _, _, _ := g.Counts()
	if nl2 != 1 {
		t.Fatalf("after laser release: %d lasers, want still 1 (release must not fire)", nl2)
	}
}
