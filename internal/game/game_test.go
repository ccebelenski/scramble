package game

import (
	"testing"

	"github.com/ccebelenski/scramble/internal/gfx"
	"github.com/ccebelenski/scramble/internal/snd"
	"github.com/ccebelenski/scramble/internal/term"
)

// openTerrain: a floor beyond the playfield and no ceiling, so the ship never
// collides — used to test movement/scroll math in isolation.
func openTerrain() Terrain { return flatTerrain{floor: gfx.PlayH, ceil: 0} }

func stepN(g *Game, n int) {
	for i := 0; i < n; i++ {
		g.Update(nil)
	}
}

func TestDeterministicMovementAndScroll(t *testing.T) {
	g := newTestGame(openTerrain())
	right := []term.Event{{Key: term.KeyRight}}
	// Pressing Right every tick (OS autorepeat) keeps it held from tick 1.
	for i := 0; i < 40; i++ {
		g.Update(right)
	}
	// 40 ticks * 1.5 px/tick = 60 px; start x=40 -> 100 (below the 141 clamp).
	x, y := g.ShipPx()
	if x != 100 {
		t.Errorf("ship x = %d, want 100 (40 + 40*1.5)", x)
	}
	if y != spawnPxY {
		t.Errorf("ship y = %d, want %d (unchanged)", y, spawnPxY)
	}
	// Scroll: 1 px every ScrollDiv(2) ticks => 20 px after 40 ticks.
	if g.CameraX() != 20 {
		t.Errorf("camera x = %d, want 20", g.CameraX())
	}
	if g.Tick() != 40 {
		t.Errorf("tick = %d, want 40", g.Tick())
	}
	// Survival bonus: +10 per 60 ticks => 0 at tick 40.
	if g.Score() != 0 {
		t.Errorf("score = %d, want 0 at tick 40", g.Score())
	}
}

func TestReplayDeterminism(t *testing.T) {
	// The same scripted input from the same start must yield an identical summary.
	run := func() string {
		g := newTestGame(openTerrain())
		seq := [][]term.Event{
			{{Key: term.KeyRight}}, nil, {{Key: term.KeyRight}}, {{Key: term.KeyDown}},
			{{Key: term.KeyDown}}, nil, {{Key: term.KeyUp}}, {{Key: term.KeyLeft}},
		}
		for i := 0; i < 300; i++ {
			g.Update(seq[i%len(seq)])
		}
		return g.StateSummary()
	}
	if a, b := run(), run(); a != b {
		t.Errorf("non-deterministic replay:\n a=%s\n b=%s", a, b)
	}
}

func TestHorizontalClampLeftTwoThirds(t *testing.T) {
	g := newTestGame(openTerrain())
	right := []term.Event{{Key: term.KeyRight}}
	for i := 0; i < 400; i++ {
		g.Update(right)
	}
	wantX := playRightLimit - g.shipW // 149 - 8 = 141
	if x, _ := g.ShipPx(); x != wantX {
		t.Errorf("clamped x = %d, want %d (left 2/3 limit)", x, wantX)
	}
}

func TestVerticalClampFullHeight(t *testing.T) {
	g := newTestGame(openTerrain())
	up := []term.Event{{Key: term.KeyUp}}
	for i := 0; i < 400; i++ {
		g.Update(up)
	}
	if _, y := g.ShipPx(); y != 0 {
		t.Errorf("clamped y = %d, want 0 (top of playfield)", y)
	}
}

func TestDeathRespawnLivesSequence(t *testing.T) {
	sink := snd.NewStub(16)
	g := New(Config{Terrain: flatTerrain{floor: 110, ceil: 0}, Ship: testSprite(8, 4), Sink: sink})
	if g.Lives() != StartLives || g.State() != StatePlaying {
		t.Fatalf("fresh game: lives=%d state=%s", g.Lives(), g.State())
	}

	// kill forces the ship into the ground and steps one tick, causing a fatal
	// collision this tick.
	kill := func() {
		g.shipY = toFx(120) // bottom 123 >= floor 110
		g.Update(nil)
	}

	// Death 1: lose a life, enter the death freeze, post the explosion command.
	kill()
	if g.State() != StateDying {
		t.Fatalf("after death 1: state=%s, want DYING", g.State())
	}
	if g.Lives() != 2 {
		t.Fatalf("after death 1: lives=%d, want 2", g.Lives())
	}
	// Freeze lasts RespawnPauseTicks, then respawn at the checkpoint.
	stepN(g, RespawnPauseTicks)
	if g.State() != StatePlaying {
		t.Fatalf("after respawn 1: state=%s, want PLAYING", g.State())
	}
	if x, y := g.ShipPx(); x != spawnPxX || y != g.safeSpawnY() {
		t.Fatalf("respawn position = %d,%d, want %d,%d (terrain-aware row)",
			x, y, spawnPxX, g.safeSpawnY())
	}
	if g.CameraX() != 0 {
		t.Fatalf("respawn camera = %d, want 0 (checkpoint)", g.CameraX())
	}

	// Death 2.
	kill()
	stepN(g, RespawnPauseTicks)
	if g.Lives() != 1 || g.State() != StatePlaying {
		t.Fatalf("after respawn 2: lives=%d state=%s, want 1/PLAYING", g.Lives(), g.State())
	}

	// Death 3: out of lives -> game over (after the freeze).
	kill()
	if g.Lives() != 0 || g.State() != StateDying {
		t.Fatalf("after death 3: lives=%d state=%s, want 0/DYING", g.Lives(), g.State())
	}
	stepN(g, RespawnPauseTicks)
	if g.State() != StateGameOver {
		t.Fatalf("after final freeze: state=%s, want GAMEOVER", g.State())
	}

	// Sound: 3 explosions + 2 respawns (game-over doesn't respawn) = 5 posts,
	// ring = death,respawn,death,respawn,death.
	if sink.Total() != 5 {
		t.Errorf("sound posts = %d, want 5", sink.Total())
	}
	wantRing := []snd.Command{snd.CmdShipDeath, snd.CmdRespawn, snd.CmdShipDeath, snd.CmdRespawn, snd.CmdShipDeath}
	got := sink.Recent()
	if len(got) != len(wantRing) {
		t.Fatalf("sound ring len = %d, want %d", len(got), len(wantRing))
	}
	for i := range wantRing {
		if got[i] != wantRing[i] {
			t.Errorf("sound ring[%d] = %02X, want %02X", i, byte(got[i]), byte(wantRing[i]))
		}
	}

	// Game-over lingers, then auto-resets to a fresh 3-life game.
	stepN(g, GameOverTicks)
	if g.State() != StatePlaying || g.Lives() != StartLives || g.Score() != 0 {
		t.Fatalf("after game-over reset: state=%s lives=%d score=%d, want PLAYING/3/0",
			g.State(), g.Lives(), g.Score())
	}
}

func TestFireKeysPostSoundCommands(t *testing.T) {
	sink := snd.NewStub(8)
	// Combat sprites present so the keys actually spawn a shot and post their
	// command (M3: firing is gated on the sprite dims, never hardcoded).
	g := New(combatCfg(openTerrain(), nil, sink))
	g.Update([]term.Event{{Key: term.KeyLaser}})
	g.Update([]term.Event{{Key: term.KeyBomb}})
	got := sink.Recent()
	if len(got) != 2 || got[0] != snd.CmdLaser || got[1] != snd.CmdBomb {
		t.Errorf("fire sound ring = %v, want [Laser Bomb]", got)
	}
}
