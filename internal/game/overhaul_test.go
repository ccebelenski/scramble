package game

import (
	"testing"

	"github.com/ccebelenski/scramble/internal/snd"
	"github.com/ccebelenski/scramble/internal/term"
)

// TestStageMetaAppearance: the `# meta appearance=` header is parsed and drives the
// per-section terrain look; an unknown/missing key falls back to the mountain look.
func TestStageMetaAppearance(t *testing.T) {
	src := "# meta appearance=greatwall\n# a comment\n212 0\n150 0\n"
	st, err := ParseStage("t.stg", []byte(src))
	if err != nil {
		t.Fatalf("ParseStage: %v", err)
	}
	if st.Appearance() != "greatwall" {
		t.Fatalf("appearance = %q, want greatwall", st.Appearance())
	}
	if lookFor(st.Appearance()) != lookGreatWall {
		t.Errorf("lookFor(greatwall) did not resolve to the Great Wall look")
	}
	if lookFor("") != lookMountain || lookFor("nonsense") != lookMountain {
		t.Errorf("blank/unknown appearance must fall back to the mountain look")
	}
}

// TestBrickTileTextured: a brick pattern tile actually varies across its 8x8 span
// (so terrain reads as texture, not a flat fill) and samples in world space.
func TestBrickTileTextured(t *testing.T) {
	distinct := map[uint8]bool{}
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			distinct[tileGreatWall.at(x, y)] = true
		}
	}
	if len(distinct) < 3 {
		t.Fatalf("great-wall tile has %d colours, want >=3 (red/purple/mortar)", len(distinct))
	}
	// World-space sampling: same (wx&7,y&7) maps to the same texel 8px apart.
	if tileMaze.at(3, 5) != tileMaze.at(11, 13) {
		t.Errorf("pattern tile does not repeat every 8px in world space")
	}
}

// TestMysteryBombScoresAndPops: bombing a mystery target awards its (100/200/300)
// value, spawns a floating score popup, and removes the target.
func TestMysteryBombScoresAndPops(t *testing.T) {
	sink := snd.NewStub(64)
	g := New(combatCfg(skyTerrain(), nil, sink))
	g.shipX = toFx(40)
	g.shipY = toFx(100)
	val := mysteryValue(g.cameraX + 70)
	if val != 100 && val != 200 && val != 300 {
		t.Fatalf("mystery value = %d, want 100/200/300", val)
	}
	// A tall mystery box in front of the ship so a dropped bomb's arc intersects it.
	g.mysteries = append(g.mysteries, mystery{
		worldX: g.cameraX + 60, y: 100, w: 16, h: 130, value: val, alive: true,
	})
	before := g.score
	killed := false
	for i := 0; i < 90 && !killed; i++ {
		ev := []term.Event(nil)
		if i == 0 {
			ev = bombEv()
		}
		g.Update(ev)
		if len(g.mysteries) == 0 {
			killed = true
		}
	}
	if !killed {
		t.Fatal("mystery target was never destroyed by the bomb")
	}
	if g.score-before != val {
		t.Errorf("score delta = %d, want %d", g.score-before, val)
	}
	if len(g.scorePops) == 0 {
		t.Error("no score popup spawned on mystery kill")
	}
}

// TestDrawHUDBufFitsEveryScale: the post-scale HUD draws into the native and every
// downscaled buffer size without writing out of bounds (all writes clip), for the
// three integer scales' destination dimensions.
func TestDrawHUDBufFitsEveryScale(t *testing.T) {
	st := HUDState{
		Score: 12340, High: 20000, Lives: 3, FuelNum: 4000, FuelDen: FuelMax,
		Section: 2, NumSections: 6, Loop: 1, State: StatePlaying, HasMission: true,
	}
	// Native 224x256 and the ceil(224/f) x ceil(256/f) downscale destinations.
	dims := [][2]int{{224, 256}, {112, 128}, {75, 86}}
	for _, d := range dims {
		w, h := d[0], d[1]
		buf := make([]uint8, w*h)
		DrawHUDBuf(buf, w, h, st) // must not panic / index out of range
		nonzero := false
		for _, p := range buf {
			if p != 0 {
				nonzero = true
				break
			}
		}
		if !nonzero {
			t.Errorf("HUD drew nothing into %dx%d buffer", w, h)
		}
	}
}

// TestMysteryValueDeterministic: the payout is a pure function of the spawn column.
func TestMysteryValueDeterministic(t *testing.T) {
	for x := 0; x < 500; x++ {
		if mysteryValue(x) != mysteryValue(x) {
			t.Fatalf("mysteryValue not deterministic at x=%d", x)
		}
	}
}
