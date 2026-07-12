package game

import (
	"testing"

	"github.com/ccebelenski/scramble/internal/gfx"
)

// terrainFunc adapts a func to the Terrain interface for tests.
type terrainFunc func(x int) (int, int)

func (f terrainFunc) ColumnAt(x int) (int, int) { return f(x) }

// A checkpoint whose classic spawn row is inside terrain must lift the ship
// into clear air instead of death-looping (owner QA: section 6 towers).
func TestRespawnLiftsShipClearOfTerrain(t *testing.T) {
	// Tower occupying the spawn columns from y=96 down (like section 6 col 52-69),
	// classic spawn row 104 is inside it.
	tower := terrainFunc(func(x int) (int, int) {
		if x >= 45 && x <= 75 {
			return 96, 0
		}
		return 212, 0
	})
	g := New(combatCfg(tower, nil, nil))
	g.spawnAtCheckpoint()
	_, py := g.ShipPx()
	if py+g.shipH >= 96-2 {
		t.Fatalf("respawn y=%d clips the tower (top 96)", py)
	}
	// Must survive several ticks without terrain death.
	for i := 0; i < 30; i++ {
		g.Update(nil)
		if g.State() != StatePlaying {
			t.Fatalf("ship died at tick %d after terrain-aware respawn", i)
		}
	}
}

// A ceiled corridor (maze/cavern) centers the ship inside the passage.
func TestRespawnCentersInCorridor(t *testing.T) {
	corridor := terrainFunc(func(x int) (int, int) { return 200, 140 }) // gap 140..200
	g := New(combatCfg(corridor, nil, nil))
	g.spawnAtCheckpoint()
	_, py := g.ShipPx()
	if py <= 140 || py+g.shipH >= 200 {
		t.Fatalf("respawn y=%d not inside corridor 140-200", py)
	}
	if g.State() != StatePlaying {
		t.Fatal("died at respawn in corridor")
	}
	_ = gfx.PlayH
}

// Open sky keeps the classic arcade spawn row.
func TestRespawnKeepsClassicRowWhenClear(t *testing.T) {
	g := New(combatCfg(skyTerrain(), nil, nil))
	g.spawnAtCheckpoint()
	_, py := g.ShipPx()
	if py != spawnPxY {
		t.Fatalf("clear-sky respawn moved to y=%d, want classic %d", py, spawnPxY)
	}
}
