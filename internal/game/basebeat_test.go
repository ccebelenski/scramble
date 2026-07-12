package game

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ccebelenski/scramble/internal/term"
)

func loadRealMission(t *testing.T) *Mission {
	t.Helper()
	dir := filepath.Join("..", "..", "assets", "stages")
	if _, err := os.Stat(dir); err != nil {
		t.Skip("stage assets not present")
	}
	m, err := LoadMission(dir)
	if err != nil {
		t.Fatalf("LoadMission: %v", err)
	}
	return m
}

func missionGameAtBaseSection(t *testing.T) (*Game, *Mission) {
	t.Helper()
	m := loadRealMission(t)
	cfg := combatCfg(m.Terrain(), m.Spawns(), nil)
	cfg.Mission = m
	g := New(cfg)
	g.checkpointX = m.SectionStart(m.NumSections() - 1)
	g.spawnAtCheckpoint()
	return g, m
}

// The Main Base must be killable by a plausibly-piloted bombing run on the real
// section 6 data (owner QA: "check the base level is correct and beatable").
func TestBaseIsBeatable(t *testing.T) {
	g, _ := missionGameAtBaseSection(t)
	for i := 0; i < 4000; i++ {
		if g.State() == StateMissionComplete {
			t.Logf("mission complete at tick %d, score %d", i, g.Score())
			return
		}
		if g.State() != StatePlaying {
			t.Fatalf("unexpected state %s at tick %d (lives %d)", g.State(), i, g.Lives())
		}
		// Pilot: hover 40px left of and 28px above the base once it exists,
		// dropping bombs. Before it appears, hold a safe high altitude.
		var ev []term.Event
		// Terrain-following: hover 40px above the most restrictive floor under
		// and ahead of the ship (what any player does by eye).
		px, _ := g.ShipPx()
		lo := 256
		for dx := 0; dx < g.shipW+60; dx++ {
			f, _ := g.terrain.ColumnAt(g.cameraX + px + dx)
			if f < lo {
				lo = f
			}
		}
		alt := lo - 40 - g.shipH
		if alt < 20 {
			alt = 20
		}
		g.shipY = toFx(alt)
		if len(g.bases) > 0 && g.bases[0].alive {
			// Attack run: hold near the right limit at ledge altitude and lob
			// when the lead distance matches the bomb arc (a human's dive line).
			b := g.bases[0]
			bx := b.worldX - g.cameraX
			g.shipX = toFx(117)
			g.clampShip()
			px, _ = g.ShipPx()
			// Dive to attack altitude only when the ground under the run is clear
			// (a human waits out the last tower, then commits).
			clear := 256
			for dx := -4; dx < g.shipW+12; dx++ {
				f, _ := g.terrain.ColumnAt(g.cameraX + px + dx)
				if f < clear {
					clear = f
				}
			}
			if clear >= 175 {
				g.shipY = toFx(149)
			}
			if d := bx - (px + g.shipW); d > 40 && d < 70 && i%10 == 0 {
				ev = bombEv()
			}
		}
		// Dodge launched rockets during the approach (none live near the ledge).
		for j := range g.rockets {
			if len(g.bases) > 0 {
				break
			}
			r := g.rockets[j]
			if r.alive && r.launched {
				rx := r.worldX - g.cameraX
				if rx > px-16 && rx < px+40 {
					g.shipX = toFx(max(8, rx-60))
				}
			}
		}
		g.Update(ev)
	}
	t.Fatal("base never destroyed in 4000 ticks of bombing runs")
}

// Missing the base must repeat the section (arcade behavior), not strand the
// player in scrolled-past-the-end limbo.
func TestBaseMissRepeatsSection(t *testing.T) {
	g, m := missionGameAtBaseSection(t)
	start := m.SectionStart(m.NumSections() - 1)
	for i := 0; i < 6000; i++ {
		g.shipY = toFx(30) // stay high, never engage the base
		px, _ := g.ShipPx()
		for j := range g.rockets { // sidestep climbers so the miss is a real miss,
			r := g.rockets[j] // not a death-respawn masquerading as a repeat
			if r.alive && r.launched {
				rx := r.worldX - g.cameraX
				if rx > px-16 && rx < px+40 {
					g.shipX = toFx(max(8, rx-60))
				}
			}
		}
		g.Update(nil)
		if g.State() != StatePlaying {
			t.Fatalf("state %s at tick %d (miss path must not involve dying)", g.State(), i)
		}
		if i > 100 && g.CameraX() == start && len(g.bases) == 0 {
			if g.Lives() != StartLives {
				t.Fatalf("repeat cost a life: %d", g.Lives())
			}
			t.Logf("clean base-miss repeat at tick %d", i)
			return
		}
	}
	t.Fatalf("section never repeated after missing the base (camera=%d, start=%d, lives=%d)",
		g.CameraX(), start, g.Lives())
}
