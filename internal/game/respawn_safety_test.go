package game

import (
	"testing"
)

// A spawn inside the checkpoint safe zone must NOT materialize on respawn —
// the ship spawns at screen x=40 and anything instantiated beside it is an
// unavoidable death loop (owner QA bug: respawning into an enemy). Spawns
// beyond the zone but inside the first screen still appear, on the far right.
func TestRespawnSkipsSpawnsInSafeZone(t *testing.T) {
	inZone := 50
	outZone := RespawnSafePx + 60
	spawns := []Spawn{
		{X: inZone, Type: SpawnRocket},  // inside safe zone: skipped forever
		{X: outZone, Type: SpawnRocket}, // outside: appears, far from the ship
	}
	g := New(combatCfg(skyTerrain(), spawns, nil))
	// Simulate the death->respawn camera jump to checkpoint 0.
	g.spawnAtCheckpoint()
	g.Update(nil)
	for i := range g.rockets {
		r := g.rockets[i]
		if r.worldX == inZone {
			t.Fatalf("safe-zone spawn at x=%d materialized on respawn", inZone)
		}
		if rx := r.worldX - g.cameraX; rx < RespawnSafePx-16 {
			t.Fatalf("rocket appeared at screen x=%d, inside the safe zone", rx)
		}
	}
	if _, _, nr, _, _ := g.Counts(); nr != 1 {
		t.Fatalf("rockets after respawn = %d, want 1 (only the outside-zone spawn)", nr)
	}
	// The ship must survive the respawn moment untouched.
	if g.State() != StatePlaying {
		t.Fatal("ship died at the respawn instant")
	}
}
