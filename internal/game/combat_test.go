package game

import (
	"testing"

	"github.com/ccebelenski/scramble/internal/gfx"
	"github.com/ccebelenski/scramble/internal/snd"
	"github.com/ccebelenski/scramble/internal/term"
)

// combatCfg builds a Config with real-dimension test sprites for every combat
// object (dims match the committed art: ship 24x11, rocket/fuel 16x16, laser
// 6x3, bomb 4x4, explosions 16x16). terr is any Terrain; spawns may be nil.
func combatCfg(terr Terrain, spawns []Spawn, sink snd.Sink) Config {
	return Config{
		Terrain:       terr,
		Ship:          testSprite(24, 11),
		Sink:          sink,
		Spawns:        spawns,
		Rocket:        testSprite(16, 16),
		RocketFly:     []*gfx.Sprite{testSprite(16, 16), testSprite(16, 16)},
		Fuel:          testSprite(16, 16),
		Laser:         testSprite(6, 3),
		Bomb:          testSprite(4, 4),
		ExplodeAir:    []*gfx.Sprite{testSprite(16, 16), testSprite(16, 16), testSprite(16, 16), testSprite(16, 16)},
		ExplodeGround: []*gfx.Sprite{testSprite(16, 16), testSprite(16, 16), testSprite(16, 16)},
		// M4 entity art (dims match the committed sprites).
		UFO:       testSprite(16, 10),
		UFOBurst:  []*gfx.Sprite{testSprite(13, 11), testSprite(13, 11)},
		Fireball:  []*gfx.Sprite{testSprite(10, 9), testSprite(10, 9)},
		Base:      testSprite(14, 9),
		Mystery:   testSprite(12, 8),
		ScorePops: [3]*gfx.Sprite{testSprite(11, 5), testSprite(11, 5), testSprite(11, 5)},
	}
}

// skyTerrain never collides (floor below the field, no ceiling).
func skyTerrain() Terrain { return flatTerrain{floor: gfx.PlayH, ceil: 0} }

func laserEv() []term.Event { return []term.Event{{Key: term.KeyLaser}} }
func bombEv() []term.Event  { return []term.Event{{Key: term.KeyBomb}} }

func countCmd(sink *snd.Stub, want snd.Command) int {
	n := 0
	for _, c := range sink.Recent() {
		if c == want {
			n++
		}
	}
	return n
}

func TestLaserCooldownMetersFire(t *testing.T) {
	g := New(combatCfg(skyTerrain(), nil, nil))
	// Hold fire for 30 ticks: shots land only every LaserCooldownTicks
	// (arcade-metered ~7.5/s), regardless of event rate.
	fired := 0
	last := uint64(0)
	sink := snd.NewStub(64)
	g.sink = sink
	for i := 0; i < 30; i++ {
		g.Update(laserEv())
		if sink.Total() > last {
			fired++
			last = sink.Total()
		}
	}
	want := 30/LaserCooldownTicks + 1 // shots at ticks 0,8,16,24
	if fired != want {
		t.Errorf("shots in 30 held ticks = %d, want %d (cooldown %d)", fired, want, LaserCooldownTicks)
	}
}

func TestLaserCap(t *testing.T) {
	g := New(combatCfg(skyTerrain(), nil, nil))
	// The in-flight cap still guards even with slow lasers: use a wide window and
	// verify flight count never exceeds MaxLasers.
	maxSeen := 0
	for i := 0; i < 80; i++ {
		g.Update(laserEv())
		if nl, _, _, _, _ := g.Counts(); nl > maxSeen {
			maxSeen = nl
		}
	}
	if maxSeen > MaxLasers {
		t.Errorf("lasers in flight peaked at %d, cap is %d", maxSeen, MaxLasers)
	}
	if maxSeen == 0 {
		t.Error("no lasers ever in flight")
	}
}

func TestBombCap(t *testing.T) {
	g := New(combatCfg(skyTerrain(), nil, nil))
	for i := 0; i < 5; i++ {
		g.Update(bombEv())
	}
	if _, nb, _, _, _ := g.Counts(); nb != MaxBombs {
		t.Errorf("bombs in flight = %d, want cap %d", nb, MaxBombs)
	}
}

func TestBombArcDeterminism(t *testing.T) {
	trace := func() [][2]int {
		// High floor so the bomb never hits ground during the trace window.
		g := New(combatCfg(flatTerrain{floor: gfx.PlayH, ceil: 0}, nil, nil))
		g.Update(bombEv())
		var pts [][2]int
		for i := 0; i < 30; i++ {
			if _, nb, _, _, _ := g.Counts(); nb == 0 {
				break
			}
			b := g.bombs[0]
			pts = append(pts, [2]int{fxPx(b.x), fxPx(b.y)})
			g.Update(nil)
		}
		return pts
	}
	a, b := trace(), trace()
	if len(a) < 10 {
		t.Fatalf("bomb arc too short to be meaningful: %d points", len(a))
	}
	if len(a) != len(b) {
		t.Fatalf("non-deterministic arc length: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("non-deterministic bomb arc at step %d: %v vs %v", i, a[i], b[i])
		}
	}
	// The arc must move forward (x increasing) and fall (y increasing).
	if a[len(a)-1][0] <= a[0][0] {
		t.Errorf("bomb did not travel forward: x %d -> %d", a[0][0], a[len(a)-1][0])
	}
	if a[len(a)-1][1] <= a[0][1] {
		t.Errorf("bomb did not fall: y %d -> %d", a[0][1], a[len(a)-1][1])
	}
}

func TestBombExplodesOnGround(t *testing.T) {
	sink := snd.NewStub(64)
	// Floor just below the ship so the bomb reaches it quickly.
	g := New(combatCfg(flatTerrain{floor: 130, ceil: 0}, nil, sink))
	g.Update(bombEv())
	exploded := false
	for i := 0; i < 200; i++ {
		g.Update(nil)
		if _, nb, _, _, _ := g.Counts(); nb == 0 {
			exploded = true
			break
		}
	}
	if !exploded {
		t.Fatal("bomb never left flight (should explode on the ground)")
	}
	if countCmd(sink, snd.CmdGroundExplosion) == 0 {
		t.Error("no CmdGroundExplosion posted on bomb ground contact")
	}
}

func TestRocketLaunchTrigger(t *testing.T) {
	sink := snd.NewStub(64)
	g := New(combatCfg(skyTerrain(), nil, sink))
	// A launch-capable rocket well above the ship (no contact), trigger 70 px.
	g.rockets = append(g.rockets, rocket{
		worldX: 120, y: toFx(180), w: 16, h: 16,
		canLaunch: true, trigger: 70, alive: true,
	})
	if g.rockets[0].launched {
		t.Fatal("rocket launched before the ship was in range")
	}
	launchedTick := -1
	for i := 0; i < 120; i++ {
		g.Update(nil) // ship holds; camera scroll closes the distance
		if len(g.rockets) > 0 && g.rockets[0].launched && launchedTick < 0 {
			launchedTick = i
		}
	}
	if launchedTick < 0 {
		t.Fatal("rocket never launched despite the ship approaching within trigger")
	}
	if countCmd(sink, snd.CmdRocketLaunch) != 1 {
		t.Errorf("CmdRocketLaunch posted %d times, want exactly 1", countCmd(sink, snd.CmdRocketLaunch))
	}
}

func TestRocketNoLaunchWhenNotLaunchCapable(t *testing.T) {
	g := New(combatCfg(skyTerrain(), nil, nil))
	g.rockets = append(g.rockets, rocket{
		worldX: 60, y: toFx(180), w: 16, h: 16,
		canLaunch: false, trigger: 0, alive: true,
	})
	for i := 0; i < 80; i++ {
		g.Update(nil)
		for j := range g.rockets {
			if g.rockets[j].launched {
				t.Fatalf("non-launch rocket launched at tick %d", i)
			}
		}
	}
}

func TestLaserKillsGroundRocketScores50(t *testing.T) {
	sink := snd.NewStub(64)
	g := New(combatCfg(skyTerrain(), nil, sink))
	// Idle ground rocket lined up with the ship's laser line.
	g.shipY = toFx(100)
	g.rockets = append(g.rockets, rocket{
		worldX: g.cameraX + 120, y: toFx(98), w: 16, h: 16, alive: true,
	})
	killed := false
	for i := 0; i < 60 && !killed; i++ {
		g.Update(laserEv())
		if _, _, nr, _, _ := g.Counts(); nr == 0 {
			killed = true
		}
	}
	if !killed {
		t.Fatal("laser never destroyed the ground rocket")
	}
	if g.Score() != TargetRocketGround.Points() {
		t.Errorf("score = %d, want %d (ground rocket)", g.Score(), TargetRocketGround.Points())
	}
	if countCmd(sink, snd.CmdGroundExplosion) == 0 {
		t.Error("no CmdGroundExplosion posted for a ground rocket kill")
	}
}

func TestLaserKillsFlyingRocketScores80(t *testing.T) {
	sink := snd.NewStub(64)
	g := New(combatCfg(skyTerrain(), nil, sink))
	g.shipY = toFx(100)
	g.rockets = append(g.rockets, rocket{
		worldX: g.cameraX + 120, y: toFx(98), w: 16, h: 16,
		launched: true, alive: true,
	})
	for i := 0; i < 60; i++ {
		g.Update(laserEv())
		if _, _, nr, _, _ := g.Counts(); nr == 0 {
			break
		}
	}
	if g.Score() != TargetRocketAir.Points() {
		t.Errorf("score = %d, want %d (flying rocket)", g.Score(), TargetRocketAir.Points())
	}
	if countCmd(sink, snd.CmdAirExplosion) == 0 {
		t.Error("no CmdAirExplosion posted for a flying rocket kill")
	}
}

func TestBombKillsFuelScores150(t *testing.T) {
	sink := snd.NewStub(64)
	// Floor well below so the bomb reaches the tank before the ground. The tank is
	// a large catcher placed in the bomb's forward-and-down path (this test checks
	// the scoring/sound path, so an oversized box keeps it robust to arc tuning).
	g := New(combatCfg(flatTerrain{floor: 240, ceil: 0}, nil, sink))
	g.fuels = append(g.fuels, fuel{worldX: g.cameraX + 70, y: 100, w: 60, h: 80, alive: true})
	for i := 0; i < 200; i++ {
		g.Update(bombEv())
		if _, _, _, nf, _ := g.Counts(); nf == 0 {
			break
		}
	}
	if _, _, _, nf, _ := g.Counts(); nf != 0 {
		t.Fatal("bomb never destroyed the fuel tank")
	}
	if g.Score() != TargetFuel.Points() {
		t.Errorf("score = %d, want %d (fuel tank)", g.Score(), TargetFuel.Points())
	}
	if countCmd(sink, snd.CmdFuelHit) == 0 {
		t.Error("no CmdFuelHit posted for a fuel-tank kill")
	}
}

func TestLaserKillsFuelScores150(t *testing.T) {
	sink := snd.NewStub(64)
	g := New(combatCfg(skyTerrain(), nil, sink))
	g.shipY = toFx(100)
	g.fuels = append(g.fuels, fuel{worldX: g.cameraX + 120, y: 98, w: 16, h: 16, alive: true})
	for i := 0; i < 40; i++ { // <60 ticks: no survival bonus, so score is pure kill
		g.Update(laserEv())
		if _, _, _, nf, _ := g.Counts(); nf == 0 {
			break
		}
	}
	if _, _, _, nf, _ := g.Counts(); nf != 0 {
		t.Fatal("laser never destroyed the fuel tank (arcade: strafing works)")
	}
	if g.Score() != TargetFuel.Points() {
		t.Errorf("score = %d, want %d (fuel tank by laser)", g.Score(), TargetFuel.Points())
	}
	if countCmd(sink, snd.CmdFuelHit) == 0 {
		t.Error("no CmdFuelHit posted for a laser fuel-tank kill")
	}
}

func TestShipDiesOnFuelTankContact(t *testing.T) {
	g := New(combatCfg(skyTerrain(), nil, nil))
	px, py := g.ShipPx()
	g.fuels = append(g.fuels, fuel{
		worldX: g.cameraX + px, y: py, w: 16, h: 16, alive: true,
	})
	g.Update(nil)
	if g.State() != StateDying {
		t.Errorf("state = %s, want DYING after fuel-tank contact (ground structures are fatal)", g.State())
	}
	if g.Lives() != StartLives-1 {
		t.Errorf("lives = %d, want %d", g.Lives(), StartLives-1)
	}
}

func TestShipDiesOnRocketContact(t *testing.T) {
	g := New(combatCfg(skyTerrain(), nil, nil))
	// Place a rocket exactly on the ship's box.
	px, py := g.ShipPx()
	g.rockets = append(g.rockets, rocket{
		worldX: g.cameraX + px, y: toFx(py), w: 16, h: 16, alive: true,
	})
	g.Update(nil)
	if g.State() != StateDying {
		t.Errorf("state = %s, want DYING after rocket contact", g.State())
	}
	if g.Lives() != StartLives-1 {
		t.Errorf("lives = %d, want %d", g.Lives(), StartLives-1)
	}
}

func TestExtraLifeAt10000(t *testing.T) {
	sink := snd.NewStub(64)
	g := New(combatCfg(skyTerrain(), nil, sink))
	if g.Lives() != StartLives {
		t.Fatalf("start lives = %d", g.Lives())
	}
	g.addScore(9990)
	if g.Lives() != StartLives {
		t.Errorf("awarded extra life early at score %d", g.Score())
	}
	g.addScore(20) // crosses 10,000
	if g.Lives() != StartLives+1 {
		t.Errorf("no extra life at 10,000: lives = %d", g.Lives())
	}
	if countCmd(sink, snd.CmdExtraLife) != 1 {
		t.Errorf("CmdExtraLife posted %d times, want 1", countCmd(sink, snd.CmdExtraLife))
	}
	// One-shot: further points do not re-award.
	g.addScore(20000)
	if g.Lives() != StartLives+1 {
		t.Errorf("extra life awarded more than once: lives = %d", g.Lives())
	}
	if countCmd(sink, snd.CmdExtraLife) != 1 {
		t.Errorf("CmdExtraLife re-posted: %d", countCmd(sink, snd.CmdExtraLife))
	}
}

// TestScriptedKillExactTick is the deterministic scripted-sequence test: the same
// script from the same start fires a laser and destroys a rocket at the SAME
// exact tick every run, and the score updates on precisely that tick.
func TestScriptedKillExactTick(t *testing.T) {
	// A single rocket spawn that activates immediately (inside the first screen,
	// beyond the respawn safe zone so it is not skipped at game start).
	spawns := []Spawn{{X: RespawnSafePx + 20, Type: SpawnRocket}}

	run := func() (killTick int, scoreBefore, scoreAfter int) {
		g := New(combatCfg(flatTerrain{floor: 250, ceil: 0}, spawns, nil))
		g.shipY = toFx(232) // align the laser line with the rocket resting at floor-16=234
		prevScore := 0
		for i := 0; i < 100; i++ {
			var ev []term.Event
			if i == 0 {
				ev = laserEv() // fire once, on tick 0
			}
			_, _, nrBefore, _, _ := g.Counts()
			g.Update(ev)
			_, _, nrAfter, _, _ := g.Counts()
			if nrBefore == 1 && nrAfter == 0 {
				return i, prevScore, g.Score()
			}
			prevScore = g.Score()
		}
		return -1, 0, 0
	}

	kt, before, after := run()
	if kt < 0 {
		t.Fatal("rocket was never destroyed by the scripted laser")
	}
	if before != 0 {
		t.Errorf("score before the kill tick = %d, want 0", before)
	}
	if after != TargetRocketGround.Points() {
		t.Errorf("score at kill tick = %d, want %d", after, TargetRocketGround.Points())
	}
	// Determinism: identical kill tick and scores on a second run.
	kt2, before2, after2 := run()
	if kt != kt2 || before != before2 || after != after2 {
		t.Errorf("non-deterministic scripted kill: (%d,%d,%d) vs (%d,%d,%d)",
			kt, before, after, kt2, before2, after2)
	}
	t.Logf("scripted laser killed the rocket at tick %d (score %d -> %d)", kt, before, after)
}
