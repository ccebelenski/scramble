package game

import (
	"testing"

	"github.com/ccebelenski/scramble/internal/gfx"
	"github.com/ccebelenski/scramble/internal/snd"
	"github.com/ccebelenski/scramble/internal/term"
)

// flatCols builds n columns of a constant open-sky floor for building test stages.
func flatCols(n, floor int) [][2]int {
	cols := make([][2]int, n)
	for i := range cols {
		cols[i] = [2]int{floor, 0}
	}
	return cols
}

// missionCfg wires a full-mission Config over the given mission with the M4 art.
func missionCfg(m *Mission, sink snd.Sink) Config {
	cfg := combatCfg(m.Terrain(), m.Spawns(), sink)
	cfg.Mission = m
	return cfg
}

// TestMissionLoadsAndCensus loads the committed six-section mission and checks that
// each authored section carries the entities its reference frame calls for
// (NOTES.md §4): UFOs in §2, fireballs in §3, a ceiling + plentiful fuel in §5, the
// Main Base and no fuel in §6.
func TestMissionLoadsAndCensus(t *testing.T) {
	dir := gfx.FindAssetDir("assets/stages")
	if dir == "" {
		t.Skip("assets/stages not found from test cwd")
	}
	m, err := LoadMission(dir)
	if err != nil {
		t.Fatalf("LoadMission: %v", err)
	}
	if m.NumSections() != 6 {
		t.Fatalf("sections = %d, want 6", m.NumSections())
	}

	// Per-section spawn census (map each spawn to its section by X).
	type census struct{ rocket, fuel, ufo, fireball, base, launchers int }
	secs := make([]census, m.NumSections())
	for _, sp := range m.Spawns() {
		c := &secs[m.SectionAt(sp.X)]
		switch sp.Type {
		case SpawnRocket:
			c.rocket++
			if sp.Launch {
				c.launchers++
			}
		case SpawnFuel:
			c.fuel++
		case SpawnUFO:
			c.ufo++
		case SpawnFireball:
			c.fireball++
		case SpawnBase:
			c.base++
		}
	}

	if secs[1].ufo < 5 {
		t.Errorf("section 2 UFOs = %d, want >=5 (a chain)", secs[1].ufo)
	}
	if secs[1].launchers != 0 {
		t.Errorf("section 2 has %d launching rockets, want 0 (no firing in area 2)", secs[1].launchers)
	}
	if secs[2].fireball < 8 {
		t.Errorf("section 3 fireballs = %d, want >=8 (a stream)", secs[2].fireball)
	}
	if secs[3].launchers < 1 {
		t.Errorf("section 4 launching silos = %d, want >=1", secs[3].launchers)
	}
	if secs[4].fuel < 6 {
		t.Errorf("section 5 fuel tanks = %d, want >=6 (plentiful)", secs[4].fuel)
	}
	if secs[5].base != 1 {
		t.Errorf("section 6 bases = %d, want exactly 1", secs[5].base)
	}
	if secs[5].fuel != 0 {
		t.Errorf("section 6 fuel tanks = %d, want 0 (no fuel at the Base)", secs[5].fuel)
	}

	// Caves (§5) must have real ceiling terrain with an always-flyable gap.
	start, end := m.SectionStart(4), m.SectionStart(5)
	ceilCols, minGap := 0, 1<<30
	terr := m.Terrain()
	for x := start; x < end; x++ {
		f, c := terr.ColumnAt(x)
		if c > 0 {
			ceilCols++
			if f-c < minGap {
				minGap = f - c
			}
		}
	}
	if ceilCols < 200 {
		t.Errorf("section 5 ceiling columns = %d, want a long tunnel", ceilCols)
	}
	if minGap < gfx.PlayH/8 {
		t.Errorf("section 5 min flight gap = %d px, want a navigable passage", minGap)
	}
}

// TestMissionSeamsAreOpenSky: neighbouring sections meet at open sky with a small
// floor step, so the plain concatenation reads as a seamless scroll.
func TestMissionSeamsAreOpenSky(t *testing.T) {
	dir := gfx.FindAssetDir("assets/stages")
	if dir == "" {
		t.Skip("assets/stages not found from test cwd")
	}
	m, err := LoadMission(dir)
	if err != nil {
		t.Fatalf("LoadMission: %v", err)
	}
	terr := m.Terrain()
	for s := 1; s < m.NumSections(); s++ {
		x := m.SectionStart(s)
		fPrev, cPrev := terr.ColumnAt(x - 1)
		fCur, cCur := terr.ColumnAt(x)
		if cPrev != 0 || cCur != 0 {
			t.Errorf("seam at section %d (x=%d) is not open sky: ceil %d|%d", s+1, x, cPrev, cCur)
		}
		if d := fCur - fPrev; d < -12 || d > 12 {
			t.Errorf("seam at section %d (x=%d) floor jumps %d px (want small)", s+1, x, d)
		}
	}
}

// TestSectionAdvanceAndCheckpoint: as the camera scrolls into a new section the
// current section advances (posting the section cue) and the checkpoint moves; a
// death then respawns at that section's start, not back at section 1.
func TestSectionAdvanceAndCheckpoint(t *testing.T) {
	sink := snd.NewStub(64)
	// Three 40-column open-sky sections; section starts at 0, 40, 80.
	mk := func() *Stage { return NewStage(flatCols(40, 212), nil) }
	m := NewMission([]*Stage{mk(), mk(), mk()}, []string{"A", "B", "C"})
	g := New(missionCfg(m, sink))
	if g.Section() != 0 {
		t.Fatalf("start section = %d, want 0", g.Section())
	}
	// Scroll until the camera reaches section 1 (world x >= 40): ScrollDiv=2 => ~80+
	// ticks. Ship idles safely above the floor.
	for i := 0; i < 100 && g.Section() == 0; i++ {
		g.Update(nil)
	}
	if g.Section() != 1 {
		t.Fatalf("section = %d after scrolling past 40, want 1 (cam=%d)", g.Section(), g.CameraX())
	}
	if countCmd(sink, snd.CmdSectionAdvance) < 1 {
		t.Error("no CmdSectionAdvance posted crossing a section boundary")
	}
	// Force a fatal terrain collision, then run out the death freeze: respawn must
	// land at section 1's start (checkpoint = 40), not at world x=0.
	g.shipY = toFx(210) // bottom pokes into floor 212
	g.Update(nil)
	if g.State() != StateDying {
		t.Fatalf("state = %s, want DYING after forced collision", g.State())
	}
	stepN(g, RespawnPauseTicks)
	if g.State() != StatePlaying {
		t.Fatalf("state = %s after freeze, want PLAYING", g.State())
	}
	if g.CameraX() != 40 {
		t.Errorf("respawn camera = %d, want 40 (section-1 checkpoint)", g.CameraX())
	}
	if g.Section() != 1 {
		t.Errorf("respawn section = %d, want 1 (per-section checkpoint)", g.Section())
	}
}

// TestFullGameSmokeAcrossBoundary is the scripted long-run smoke test: a mission
// with two sections is flown for many ticks, crossing the boundary, mixing idle,
// movement and fire, and must complete without a single death (DESIGN.md §8 M4
// exit criterion — the game is playable silently end to end).
func TestFullGameSmokeAcrossBoundary(t *testing.T) {
	sink := snd.NewStub(64)
	// Two 120-column open-sky sections; a fuel tank in each so the ~480-tick run
	// never starves. Section starts at 0 and 120; the boundary is crossed ~tick 240.
	s0 := NewStage(flatCols(120, 212), []Spawn{{X: 60, Type: SpawnFuel}})
	s1 := NewStage(flatCols(120, 212), []Spawn{{X: 60, Type: SpawnFuel}})
	m := NewMission([]*Stage{s0, s1}, []string{"A", "B"})
	g := New(missionCfg(m, sink))

	// A gentle, safe flight plan (the floor is at 212, the ship spawns near y=104):
	// idle, drift up/down within the sky, and occasionally fire — never into terrain.
	plan := []term.Key{term.KeyNone, term.KeyUp, term.KeyNone, term.KeyLaser,
		term.KeyDown, term.KeyNone, term.KeyBomb, term.KeyNone}
	for i := 0; i < 480; i++ {
		var ev []term.Event
		if k := plan[i%len(plan)]; k != term.KeyNone {
			ev = []term.Event{{Key: k}}
		}
		g.Update(ev)
		if g.State() != StatePlaying {
			t.Fatalf("tick %d: state = %s, expected uninterrupted PLAYING (no death)", i, g.State())
		}
	}
	if g.Lives() != StartLives {
		t.Errorf("lives = %d after the smoke run, want %d (no deaths)", g.Lives(), StartLives)
	}
	if g.Section() != 1 {
		t.Errorf("section = %d after crossing the boundary, want 1", g.Section())
	}
	if g.Fuel() <= 0 {
		t.Errorf("ran out of fuel (%d) during the smoke run", g.Fuel())
	}
}
