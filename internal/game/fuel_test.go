package game

import (
	"testing"

	"github.com/ccebelenski/scramble/internal/snd"
	"github.com/ccebelenski/scramble/internal/term"
)

// TestFuelDrainsPerTick: a fresh game starts full and drains FuelDrainBase per
// playing tick at loop 0.
func TestFuelDrainsPerTick(t *testing.T) {
	g := New(combatCfg(skyTerrain(), nil, nil))
	if g.Fuel() != FuelMax {
		t.Fatalf("start fuel = %d, want %d", g.Fuel(), FuelMax)
	}
	g.Update(nil)
	if g.Fuel() != FuelMax-FuelDrainBase {
		t.Errorf("fuel after 1 tick = %d, want %d", g.Fuel(), FuelMax-FuelDrainBase)
	}
	stepN(g, 9)
	if g.Fuel() != FuelMax-10*FuelDrainBase {
		t.Errorf("fuel after 10 ticks = %d, want %d", g.Fuel(), FuelMax-10*FuelDrainBase)
	}
}

// TestFuelEmptyLossOfControlDeathRefill: an empty tank kills control (inputs dead,
// gravity fall) and drops the ship into the terrain; death respawns with full fuel.
func TestFuelEmptyLossOfControlDeathRefill(t *testing.T) {
	sink := snd.NewStub(64)
	g := New(combatCfg(flatTerrain{floor: 150, ceil: 0}, nil, sink))
	lives0 := g.Lives()
	g.fuelLevel = 5 // about to run dry
	g.Update(nil)   // 5 -> 2
	g.Update(nil)   // 2 -> 0: out of fuel
	if !g.OutOfFuel() {
		t.Fatalf("ship should be out of fuel (level=%d)", g.Fuel())
	}
	if countCmd(sink, snd.CmdAlarmStart) == 0 {
		t.Error("no CmdAlarmStart posted when the tank ran dry")
	}
	// Inputs are dead: holding Right must not move the ship horizontally.
	xBefore, _ := g.ShipPx()
	g.Update([]term.Event{{Key: term.KeyRight}})
	if x, _ := g.ShipPx(); x != xBefore {
		t.Errorf("ship moved (%d->%d) while out of fuel: inputs must be dead", xBefore, x)
	}
	// It falls under gravity into the floor and dies, then respawns with full fuel.
	died := false
	for i := 0; i < 300; i++ {
		g.Update(nil)
		if g.State() == StateDying {
			died = true
			break
		}
	}
	if !died {
		t.Fatal("out-of-fuel ship never fell into the terrain and died")
	}
	stepN(g, RespawnPauseTicks)
	if g.State() != StatePlaying {
		t.Fatalf("state = %s after respawn, want PLAYING", g.State())
	}
	if g.Lives() != lives0-1 {
		t.Errorf("lives = %d, want %d after an out-of-fuel death", g.Lives(), lives0-1)
	}
	if g.Fuel() != FuelMax || g.OutOfFuel() {
		t.Errorf("fuel = %d outOfFuel=%v after respawn, want %d/false", g.Fuel(), g.OutOfFuel(), FuelMax)
	}
}

// TestFuelRefillFromTank: bombing a fuel tank tops the gauge back up and silences
// the low-fuel alarm once it lifts above the threshold.
func TestFuelRefillFromTank(t *testing.T) {
	sink := snd.NewStub(64)
	g := New(combatCfg(flatTerrain{floor: 240, ceil: 0}, nil, sink))
	g.fuelLevel = 200 // below threshold: alarm will be running
	g.fuels = append(g.fuels, fuel{worldX: g.cameraX + 70, y: 100, w: 60, h: 80, alive: true})
	before := g.Fuel()
	for i := 0; i < 200; i++ {
		g.Update(bombEv())
		if _, _, _, nf, _ := g.Counts(); nf == 0 {
			break
		}
	}
	if _, _, _, nf, _ := g.Counts(); nf != 0 {
		t.Fatal("bomb never destroyed the fuel tank")
	}
	if g.Fuel() <= before {
		t.Errorf("fuel not refilled: %d -> %d", before, g.Fuel())
	}
	if countCmd(sink, snd.CmdFuelHit) == 0 {
		t.Error("no CmdFuelHit posted on refuel")
	}
	if countCmd(sink, snd.CmdAlarmStop) == 0 {
		t.Error("alarm not stopped after refuel lifted fuel above threshold")
	}
}

// TestLowFuelAlarmStartStop: draining below the threshold starts the alarm exactly
// once; refuelling above it stops the alarm exactly once.
func TestLowFuelAlarmStartStop(t *testing.T) {
	sink := snd.NewStub(64)
	g := New(combatCfg(skyTerrain(), nil, sink))
	g.fuelLevel = FuelLowThreshold + 2*FuelDrainBase
	// Drain across the threshold.
	for i := 0; i < 5; i++ {
		g.Update(nil)
	}
	if countCmd(sink, snd.CmdAlarmStart) != 1 {
		t.Errorf("CmdAlarmStart posted %d times crossing the threshold, want 1",
			countCmd(sink, snd.CmdAlarmStart))
	}
	// Manually top off above the threshold via refuel and confirm a single stop.
	g.refuel()
	if countCmd(sink, snd.CmdAlarmStop) != 1 {
		t.Errorf("CmdAlarmStop posted %d times after refuel, want 1", countCmd(sink, snd.CmdAlarmStop))
	}
}
