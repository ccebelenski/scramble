// Package game holds the deterministic, integer-only Scramble simulation: the
// fixed-timestep Update, the camera/scroll, the ship entity and its two-phase
// hold-to-move input, terrain collision, and the death/respawn/lives state machine
// (DESIGN.md §3, §5, §6.2, §8 M2). It depends only on internal/gfx (framebuffer +
// sprites), internal/snd (sound-command sink), and internal/term (decoded key
// events) — never on the terminal or any timer. Every position is an integer or an
// 8.8 fixed-point value so replays and tests are exact (DESIGN.md §3).
package game

import (
	"github.com/ccebelenski/scramble/internal/gfx"
	"github.com/ccebelenski/scramble/internal/snd"
	"github.com/ccebelenski/scramble/internal/term"
)

// TickHz is the fixed simulation rate (DESIGN.md §3: 60 ticks/sec). The design's
// hold-timeout durations (term.HoldInitial/HoldRepeat) are converted to ticks at
// this rate; the arcade actually ran at 60.606 Hz (NOTES.md §1) but the game loop
// is nominal 60 and everything downstream is tick-relative.
const TickHz = 60

// --- Fixed point (8.8) ----------------------------------------------------
// Ship sub-pixel position uses 8.8 fixed point (DESIGN.md §3: "sub-pixel via
// fixed-point 8.8"). fx is the unit type; one pixel == fxOne.

type fx = int32

const (
	fxShift = 8
	fxOne   = 1 << fxShift
	fxHalf  = fxOne / 2
)

func toFx(px int) fx { return fx(px) << fxShift }
func fxPx(v fx) int  { return int((v + fxHalf) >> fxShift) } // round to nearest px

// --- Tunable simulation constants -----------------------------------------

const (
	// ScrollDiv: the camera advances 1 world pixel every ScrollDiv ticks — the
	// measured area-1 auto-scroll rate (NOTES.md §7: ~0.46 px/frame ≈ 1 px / 2
	// frames, correlation 0.96). Ramps up per mission loop later (M4).
	ScrollDiv = 2

	// Ship speed in 8.8 px/tick. NOTES.md §7: vertical speed "appears comparable
	// to horizontal", exact px/frame not measured — recommends measuring during M2
	// feel-tuning. [IMPL] 1.5 px/tick both axes: distinctly faster than the 0.5
	// px/tick scroll so the player can push to the right limit or drift back, as in
	// the arcade. Named + tunable; owner QA on a real terminal pending (PROGRESS.md).
	ShipSpeedX fx = 384 // 1.5 * fxOne
	ShipSpeedY fx = 384 // 1.5 * fxOne

	// PlayfieldRightFrac: the ship is confined to the left ~2/3 of the playfield
	// horizontally (DESIGN.md §6.2). Its right edge may not pass PlayW*2/3.
	playRightLimit = gfx.PlayW * 2 / 3

	// RespawnPauseTicks: brief freeze after a fatal collision before respawn
	// (DESIGN.md §8: "death → brief pause → respawn"). [IMPL] 90 ticks = 1.5 s.
	RespawnPauseTicks = 90

	// GameOverTicks: how long the game-over state lingers before auto-resetting to a
	// fresh 3-life game (deterministic so headless runs and tests are exact).
	GameOverTicks = 180

	// StartLives is the initial life count (NOTES.md §5: 3 rockets).
	StartLives = 3

	// Ship spawn position (screen pixels) at a checkpoint. Left third, vertically
	// centered-ish. Checkpoint camera x is 0 = start of the test terrain (DESIGN.md
	// §8: "checkpoint = start of test terrain for now").
	spawnPxX = 40
	spawnPxY = gfx.PlayH/2 - 24
)

// State is the top-level game state (DESIGN.md §6.2 / §8 death→respawn→game-over).
type State int

const (
	StatePlaying  State = iota // ship is under player control, world scrolling
	StateDying                 // fatal collision: frozen for RespawnPauseTicks
	StateGameOver              // out of lives: lingers, then auto-resets
)

// String renders a State for overlays/summaries.
func (s State) String() string {
	switch s {
	case StatePlaying:
		return "PLAYING"
	case StateDying:
		return "DYING"
	case StateGameOver:
		return "GAMEOVER"
	default:
		return "?"
	}
}

// Config injects the collaborators a Game needs. Ship dimensions are taken from
// the loaded sprite (never hardcoded — a parallel agent is replacing the art).
type Config struct {
	Terrain Terrain     // height map (generator or *Stage from the .stg loader, M3)
	Ship    *gfx.Sprite // ship sprite: source of ship W/H and the drawn pixels
	Sink    snd.Sink    // sound-command sink (stub during the game thread)

	// Spawns is the stage's spawn list (Stage.Spawns()); nil for the bare
	// generator terrain. Positions are world columns; entities are instantiated as
	// the camera reaches them (combat.go).
	Spawns []Spawn

	// Combat art (M3). Dimensions of every entity/projectile are taken from these
	// sprites — never hardcoded. A nil sprite disables that object cleanly (tests
	// that don't exercise combat leave them nil).
	Rocket        *gfx.Sprite
	RocketFly     []*gfx.Sprite
	Fuel          *gfx.Sprite
	Laser         *gfx.Sprite
	Bomb          *gfx.Sprite
	ExplodeAir    []*gfx.Sprite
	ExplodeGround []*gfx.Sprite

	// Optional hold-timeout overrides in ticks (0 => derive from term.HoldInitial /
	// term.HoldRepeat at TickHz). Tests set these to small values.
	HoldInitialTicks int64
	HoldRepeatTicks  int64
}

// Game is the whole simulation. All fields are integer/fixed-point.
type Game struct {
	terrain Terrain
	ship    *gfx.Sprite
	shipW   int
	shipH   int
	sink    snd.Sink
	hold    *HoldMachine

	tick int64

	// Camera: cameraX is the world column at screen x=0; cameraSub accumulates
	// fractional scroll (1 px per ScrollDiv ticks).
	cameraX   int
	cameraSub int

	// Ship position: SCREEN space, 8.8 fixed point. World column of the ship's left
	// edge is cameraX + fxPx(shipX). Idle ship holds its screen position; the scroll
	// carries the world past it (DESIGN.md §6.2 "carried forward by scroll").
	shipX fx
	shipY fx

	state            State
	stateTimer       int
	lives            int
	score            int
	scoreSub         int  // survival-bonus accumulator (NOTES.md §5: +10/sec)
	extraLifeAwarded bool // one-shot bonus life at 10,000 (NOTES.md §5)

	// Combat state (M3): stage spawns + the live entities/projectiles they become.
	spawns     []Spawn
	nextSpawn  int
	rockets    []rocket
	fuels      []fuel
	lasers     []laser
	bombs      []bomb
	explosions []explosion
	kills      int // destroyed targets this game (debug/summary)

	// Combat art (dims + pixels). See Config.
	sprRocket     *gfx.Sprite
	sprRocketFly  []*gfx.Sprite
	sprFuel       *gfx.Sprite
	sprLaser      *gfx.Sprite
	sprBomb       *gfx.Sprite
	sprExplAir    []*gfx.Sprite
	sprExplGround []*gfx.Sprite
}

// New builds a Game at a fresh checkpoint (StatePlaying, StartLives). Panics if the
// ship sprite is nil — its dimensions are load-bearing.
func New(cfg Config) *Game {
	if cfg.Ship == nil {
		panic("game.New: nil ship sprite")
	}
	initial := cfg.HoldInitialTicks
	if initial == 0 {
		initial = TicksFor(term.HoldInitial, TickHz)
	}
	repeat := cfg.HoldRepeatTicks
	if repeat == 0 {
		repeat = TicksFor(term.HoldRepeat, TickHz)
	}
	sink := cfg.Sink
	if sink == nil {
		sink = snd.NewStub(1) // never nil; keeps Update branch-free
	}
	g := &Game{
		terrain: cfg.Terrain,
		ship:    cfg.Ship,
		shipW:   cfg.Ship.W,
		shipH:   cfg.Ship.H,
		sink:    sink,
		hold:    NewHoldMachine(initial, repeat),

		spawns:        cfg.Spawns,
		sprRocket:     cfg.Rocket,
		sprRocketFly:  cfg.RocketFly,
		sprFuel:       cfg.Fuel,
		sprLaser:      cfg.Laser,
		sprBomb:       cfg.Bomb,
		sprExplAir:    cfg.ExplodeAir,
		sprExplGround: cfg.ExplodeGround,
	}
	g.reset()
	return g
}

// reset returns to a brand-new game: full lives, zero score, ship at the checkpoint.
func (g *Game) reset() {
	g.lives = StartLives
	g.score = 0
	g.scoreSub = 0
	g.extraLifeAwarded = false
	g.kills = 0
	g.spawnAtCheckpoint()
}

// spawnAtCheckpoint places the ship at the checkpoint (start of the test terrain),
// clears held input, and enters StatePlaying. Fuel/positions reset here (fuel is
// M4; this is the reset hook DESIGN.md §8 calls for).
func (g *Game) spawnAtCheckpoint() {
	g.cameraX = 0
	g.cameraSub = 0
	g.shipX = toFx(spawnPxX)
	g.shipY = toFx(spawnPxY)
	g.state = StatePlaying
	g.stateTimer = 0
	g.hold.Reset()
	g.clearCombat()
	g.clampShip()
}

// Update advances the simulation by exactly one tick given the key events that
// occurred during this tick (DESIGN.md §3: pure function of state + inputs). Pass
// nil for an idle tick.
func (g *Game) Update(events []term.Event) {
	g.tick++

	for _, ev := range events {
		switch ev.Key {
		case term.KeyUp:
			g.hold.Press(DirUp, g.tick)
		case term.KeyDown:
			g.hold.Press(DirDown, g.tick)
		case term.KeyLeft:
			g.hold.Press(DirLeft, g.tick)
		case term.KeyRight:
			g.hold.Press(DirRight, g.tick)
		case term.KeyLaser:
			if g.state == StatePlaying {
				g.fireLaser() // spawns the shot (cap 4) and posts CmdLaser on fire
			}
		case term.KeyBomb:
			if g.state == StatePlaying {
				g.dropBomb() // spawns the arc (cap 2) and posts CmdBomb on drop
			}
		}
	}
	g.hold.Tick(g.tick)

	switch g.state {
	case StatePlaying:
		g.updatePlaying()
	case StateDying:
		g.stateTimer--
		if g.stateTimer <= 0 {
			g.finishDeath()
		}
	case StateGameOver:
		g.stateTimer--
		if g.stateTimer <= 0 {
			g.reset()
		}
	}
}

// updatePlaying handles a live tick: move ship, scroll, score, collide.
func (g *Game) updatePlaying() {
	// Ship movement from held directions (independent axes -> diagonals allowed).
	if g.hold.Held(DirLeft) {
		g.shipX -= ShipSpeedX
	}
	if g.hold.Held(DirRight) {
		g.shipX += ShipSpeedX
	}
	if g.hold.Held(DirUp) {
		g.shipY -= ShipSpeedY
	}
	if g.hold.Held(DirDown) {
		g.shipY += ShipSpeedY
	}
	g.clampShip()

	// Scroll the camera: 1 world px every ScrollDiv ticks.
	g.cameraSub++
	if g.cameraSub >= ScrollDiv {
		g.cameraSub = 0
		g.cameraX++
	}

	// Scroll the world under any projectiles/entities, then run combat (spawns,
	// rockets, lasers, bombs, explosions, kills, scoring).
	g.updateCombat()

	// Survival bonus: +10 points per second (NOTES.md §5), routed through addScore
	// so it can trip the extra-life award.
	g.scoreSub++
	if g.scoreSub >= TickHz {
		g.scoreSub = 0
		g.addScore(10)
	}

	if g.terrainCollision() || g.shipHitRocket() {
		g.die()
	}
}

// clampShip confines the ship to the left ~2/3 horizontally and the full playfield
// height vertically (DESIGN.md §6.2), in fixed point.
func (g *Game) clampShip() {
	maxX := toFx(playRightLimit - g.shipW)
	if maxX < 0 {
		maxX = 0
	}
	maxY := toFx(gfx.PlayH - g.shipH)
	if maxY < 0 {
		maxY = 0
	}
	if g.shipX < 0 {
		g.shipX = 0
	} else if g.shipX > maxX {
		g.shipX = maxX
	}
	if g.shipY < 0 {
		g.shipY = 0
	} else if g.shipY > maxY {
		g.shipY = maxY
	}
}

// terrainCollision runs the per-column height-map test over the ship's occupied
// columns (DESIGN.md §6.2: cheap, exact for this art style). The ship is treated as
// its bounding box: a collision is any column where the box overlaps floor or
// ceiling terrain.
func (g *Game) terrainCollision() bool {
	px := fxPx(g.shipX)
	py := fxPx(g.shipY)
	top := py
	bottom := py + g.shipH - 1
	for sx := 0; sx < g.shipW; sx++ {
		worldX := g.cameraX + px + sx
		floorY, ceilY := g.terrain.ColumnAt(worldX)
		if bottom >= floorY { // box dips into the ground
			return true
		}
		if ceilY > 0 && top < ceilY { // box pokes into the ceiling
			return true
		}
	}
	return false
}

// die handles a fatal collision: lose a life, post the explosion command, and enter
// the brief death freeze (DESIGN.md §8).
func (g *Game) die() {
	g.lives--
	px, py := g.ShipPx()
	g.spawnExplosion(px, py, false) // air burst at the ship
	g.sink.Post(snd.CmdShipDeath)
	g.state = StateDying
	g.stateTimer = RespawnPauseTicks
}

// finishDeath ends the death freeze: respawn at the checkpoint if lives remain,
// else fall into the game-over state.
func (g *Game) finishDeath() {
	if g.lives > 0 {
		g.sink.Post(snd.CmdRespawn)
		g.spawnAtCheckpoint()
		return
	}
	g.state = StateGameOver
	g.stateTimer = GameOverTicks
}

// --- Accessors (overlay, headless summary, tests) -------------------------

// Tick is the number of ticks simulated so far.
func (g *Game) Tick() int64 { return g.tick }

// CameraX is the world column at screen x=0.
func (g *Game) CameraX() int { return g.cameraX }

// ShipPx returns the ship's screen-space top-left in whole pixels.
func (g *Game) ShipPx() (x, y int) { return fxPx(g.shipX), fxPx(g.shipY) }

// ShipWorldX is the ship's left-edge world column (for collision/entity code).
func (g *Game) ShipWorldX() int { return g.cameraX + fxPx(g.shipX) }

// Lives, Score, State, Held expose read-only game state.
func (g *Game) Lives() int         { return g.lives }
func (g *Game) Score() int         { return g.score }
func (g *Game) State() State       { return g.state }
func (g *Game) Held(d Dir) bool    { return g.hold.Held(d) }
func (g *Game) HeldString() string { return g.hold.String() }

// Kills is the number of targets destroyed this game.
func (g *Game) Kills() int { return g.kills }

// Counts reports the live projectile/entity counts (for the debug overlay and
// headless summaries).
func (g *Game) Counts() (lasers, bombs, rockets, fuels, explosions int) {
	return len(g.lasers), len(g.bombs), len(g.rockets), len(g.fuels), len(g.explosions)
}
