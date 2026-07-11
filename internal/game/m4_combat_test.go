package game

import (
	"testing"

	"github.com/ccebelenski/scramble/internal/snd"
)

// --- UFO ------------------------------------------------------------------

// TestUFOWeaveDeterminism: a UFO's vertical weave is an exact integer sinusoid, so
// two identical runs trace the same y sequence, and the excursion stays within the
// configured amplitude of its centre.
func TestUFOWeaveDeterminism(t *testing.T) {
	trace := func() []int {
		g := New(combatCfg(skyTerrain(), nil, nil))
		g.ufos = append(g.ufos, ufo{worldX: g.cameraX + 300, baseY: 100, w: 16, h: 10, alive: true})
		var ys []int
		for i := 0; i < 200; i++ {
			ys = append(ys, g.ufos[0].screenY())
			g.Update(nil)
			if len(g.ufos) == 0 {
				break
			}
		}
		return ys
	}
	a, b := trace(), trace()
	if len(a) != len(b) || len(a) < 100 {
		t.Fatalf("weave trace mismatch/short: %d vs %d", len(a), len(b))
	}
	moved := false
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("non-deterministic UFO weave at %d: %d vs %d", i, a[i], b[i])
		}
		if a[i] < 100-UFOAmplitude-1 || a[i] > 100+UFOAmplitude+1 {
			t.Errorf("weave y=%d exceeds amplitude %d around centre 100", a[i], UFOAmplitude)
		}
		if a[i] != a[0] {
			moved = true
		}
	}
	if !moved {
		t.Error("UFO never weaved vertically")
	}
}

func TestLaserKillsUFOScores100(t *testing.T) {
	sink := snd.NewStub(64)
	g := New(combatCfg(skyTerrain(), nil, sink))
	g.shipY = toFx(100) // laser line ~ y=104
	// A tall test UFO whose vertical span always covers the laser line, so the hit
	// depends only on the laser reaching its column (the weave is exercised for real
	// in TestUFOWeaveDeterminism). Positioned to the right of the ship, not on it.
	g.ufos = append(g.ufos, ufo{worldX: g.cameraX + 120, baseY: 70, w: 16, h: 80, alive: true})
	killed := false
	for i := 0; i < 60 && !killed; i++ {
		g.Update(laserEv())
		if nu, _, _ := g.EnemyCounts(); nu == 0 {
			killed = true
		}
	}
	if !killed {
		t.Fatal("laser never destroyed the UFO")
	}
	if g.Score() != TargetUFO.Points() {
		t.Errorf("score = %d, want %d (UFO)", g.Score(), TargetUFO.Points())
	}
	if countCmd(sink, snd.CmdUFODestroyed) == 0 {
		t.Error("no CmdUFODestroyed posted for a UFO kill")
	}
}

func TestShipDiesOnUFOContact(t *testing.T) {
	g := New(combatCfg(skyTerrain(), nil, nil))
	px, py := g.ShipPx()
	g.ufos = append(g.ufos, ufo{worldX: g.cameraX + px, baseY: py, w: 16, h: 10, alive: true})
	g.Update(nil)
	if g.State() != StateDying {
		t.Errorf("state = %s, want DYING after UFO contact", g.State())
	}
}

// --- Fireball -------------------------------------------------------------

// TestFireballMotionAndIndestructible: a fireball streams left at fireballSpeed(),
// leaves the field, and cannot be shot.
func TestFireballMotionAndIndestructible(t *testing.T) {
	g := New(combatCfg(skyTerrain(), nil, nil))
	g.shipY = toFx(100)
	g.fireballs = append(g.fireballs, fireball{x: 200, y: 100, w: 10, h: 9, alive: true})
	x0 := g.fireballs[0].x
	g.Update(nil)
	if got := g.fireballs[0].x; got != x0-g.fireballSpeed() {
		t.Errorf("fireball x = %d, want %d (moved left by %d)", got, x0-g.fireballSpeed(), g.fireballSpeed())
	}
	// Fire lasers straight at it: it must survive (indestructible).
	for i := 0; i < 8; i++ {
		g.Update(laserEv())
	}
	if _, nfb, _ := g.EnemyCounts(); nfb != 1 {
		t.Errorf("fireballs = %d after laser fire, want 1 (indestructible)", nfb)
	}
	// It streams off the left edge and retires.
	gone := false
	for i := 0; i < 300; i++ {
		g.Update(nil)
		if _, nfb, _ := g.EnemyCounts(); nfb == 0 {
			gone = true
			break
		}
	}
	if !gone {
		t.Error("fireball never left the field")
	}
}

func TestShipDiesOnFireballContact(t *testing.T) {
	g := New(combatCfg(skyTerrain(), nil, nil))
	px, py := g.ShipPx()
	g.fireballs = append(g.fireballs, fireball{x: px + 2, y: py + 2, w: 10, h: 9, alive: true})
	g.Update(nil)
	if g.State() != StateDying {
		t.Errorf("state = %s, want DYING after fireball contact", g.State())
	}
}

// --- Base -----------------------------------------------------------------

// TestBombKillsBaseMissionCompleteAndLoop is the base-kill flow: bombing the Main
// Base awards 800, posts the base + mission-complete sounds, shows the banner, then
// loops to section 1 at the next difficulty (loop++), preserving score and lives.
func TestBombKillsBaseMissionCompleteAndLoop(t *testing.T) {
	sink := snd.NewStub(64)
	g := New(combatCfg(flatTerrain{floor: 240, ceil: 0}, nil, sink))
	loop0 := g.Loop()
	lives0 := g.Lives()
	// A generous base box in the bomb's forward-and-down path.
	g.bases = append(g.bases, base{worldX: g.cameraX + 70, y: 100, w: 60, h: 80, alive: true})
	for i := 0; i < 200; i++ {
		g.Update(bombEv())
		if g.State() == StateMissionComplete {
			break
		}
	}
	if g.State() != StateMissionComplete {
		t.Fatalf("state = %s, want MISSIONDONE after bombing the base", g.State())
	}
	if g.Score() < TargetBase.Points() {
		t.Errorf("score = %d, want >= %d (base)", g.Score(), TargetBase.Points())
	}
	if countCmd(sink, snd.CmdBaseDestroyed) == 0 || countCmd(sink, snd.CmdMissionComplete) == 0 {
		t.Error("missing CmdBaseDestroyed / CmdMissionComplete on base kill")
	}
	// Banner lingers, then loops to section 1 at the next difficulty.
	stepN(g, MissionCompleteTicks)
	if g.State() != StatePlaying {
		t.Fatalf("state = %s after banner, want PLAYING (looped)", g.State())
	}
	if g.Loop() != loop0+1 {
		t.Errorf("loop = %d, want %d after mission complete", g.Loop(), loop0+1)
	}
	if g.Lives() != lives0 {
		t.Errorf("lives = %d, want %d preserved across the loop", g.Lives(), lives0)
	}
	if g.CameraX() != 0 || g.Section() != 0 {
		t.Errorf("loop did not reset to section 1: cam=%d sec=%d", g.CameraX(), g.Section())
	}
	// Difficulty actually ramped: fireballs move faster on the next loop.
	if g.fireballSpeed() != FireballSpeed+FireballSpeedRamp {
		t.Errorf("fireballSpeed = %d after loop, want %d", g.fireballSpeed(), FireballSpeed+FireballSpeedRamp)
	}
}

func TestLaserDoesNotKillBase(t *testing.T) {
	g := New(combatCfg(skyTerrain(), nil, nil))
	g.shipY = toFx(100)
	g.bases = append(g.bases, base{worldX: g.cameraX + 120, y: 98, w: 12, h: 7, alive: true})
	for i := 0; i < 40; i++ {
		g.Update(laserEv())
	}
	if _, _, nb := g.EnemyCounts(); nb != 1 {
		t.Errorf("bases = %d, want 1 (laser must not destroy the base)", nb)
	}
	if g.State() == StateMissionComplete {
		t.Error("laser wrongly triggered mission complete")
	}
}
