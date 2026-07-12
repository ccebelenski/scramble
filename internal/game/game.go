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

	// MissionCompleteTicks: how long the "MISSION COMPLETE" banner shows after the
	// Main Base is destroyed, before the game loops back to section 1 at the next
	// difficulty (NOTES.md §4). [IMPL] 180 ticks = 3 s.
	MissionCompleteTicks = 180

	// StartLives is the initial life count (NOTES.md §5: 3 rockets).
	StartLives = 3

	// --- Fuel (NOTES.md §4/§6/§9.7; DESIGN.md §6.2) ------------------------
	// Fuel is an integer gauge that drains every playing tick and is topped up by
	// bombing fuel tanks. Numbers are undocumented in any source (NOTES.md §9.7),
	// so these are [IMPL], tuned to the qualitative facts: a full gauge lasts about
	// one area of normal flight and a tank refills a good fraction of it.
	FuelMax = 8000 // full gauge; at FuelDrainBase this is ~2666 ticks (~44 s of flight)
	// FuelDrainBase: units drained per playing tick at loop 0.
	FuelDrainBase = 3
	// FuelDrainRampPerLoop: extra drain per tick added each mission loop (faster
	// consumption each loop, NOTES.md §4).
	FuelDrainRampPerLoop = 1
	// FuelRefill: units restored by bombing one fuel tank (~30% of a full gauge).
	FuelRefill = 2400
	// FuelLowThreshold: at/below this the low-fuel alarm sounds (~20% of full).
	FuelLowThreshold = 1600
	// FuelFallAccel: downward acceleration (8.8 px/tick²) of the uncontrollable
	// ship once the tank runs dry — it falls into the terrain and dies (NOTES.md §4:
	// "running dry -> loss of control -> death").
	FuelFallAccel fx = 16

	// Ship spawn position (screen pixels) at a checkpoint. Left third, vertically
	// centered-ish. Checkpoint camera x is 0 = start of the test terrain (DESIGN.md
	// §8: "checkpoint = start of test terrain for now").
	spawnPxX = 40
	spawnPxY = gfx.PlayH/2 - 24
)

// State is the top-level game state (DESIGN.md §6.2 / §8 death→respawn→game-over).
type State int

const (
	StatePlaying         State = iota // ship is under player control, world scrolling
	StateDying                        // fatal collision: frozen for RespawnPauseTicks
	StateGameOver                     // out of lives: lingers, then auto-resets
	StateMissionComplete              // base destroyed: banner, then loop to section 1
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
	case StateMissionComplete:
		return "MISSIONDONE"
	default:
		return "?"
	}
}

// Config injects the collaborators a Game needs. Ship dimensions are taken from
// the loaded sprite (never hardcoded — a parallel agent is replacing the art).
type Config struct {
	Terrain Terrain     // height map (generator or *Stage from the .stg loader, M3)
	Ship    *gfx.Sprite // ship sprite: source of ship W/H and the drawn pixels
	// ShipAnim, when non-empty, is the exhaust-flicker animation cycled during
	// play (arcade sheet has 4 frames; all share Ship's dimensions). Optional —
	// nil falls back to the static Ship sprite.
	ShipAnim []*gfx.Sprite
	Sink    snd.Sink    // sound-command sink (stub during the game thread)

	// Spawns is the stage's spawn list (Stage.Spawns()); nil for the bare
	// generator terrain. Positions are world columns; entities are instantiated as
	// the camera reaches them (combat.go).
	Spawns []Spawn

	// Mission, when non-nil, makes this the full six-section run: checkpoints are
	// per-section (death respawns at the current section start), the HUD shows the
	// section indicator, and destroying the Base loops to section 1 at higher
	// difficulty (M4, DESIGN.md §6.1). Terrain/Spawns must be the mission's
	// (cfg.Terrain = mission.Terrain(); cfg.Spawns = mission.Spawns()). Without a
	// Mission the game is a single stage checkpointed at world x=0 (M2/M3 behaviour).
	Mission *Mission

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

	// M4 art: the weaving UFO and its spinning-star burst, the fireball spin
	// frames, and the Main Base target. A nil sprite disables that entity cleanly
	// (its spawns are skipped), as with the M3 combat art.
	UFO      *gfx.Sprite
	UFOBurst []*gfx.Sprite
	Fireball []*gfx.Sprite
	Base     *gfx.Sprite

	// Mystery ground target + the floating 100/200/300 score-popup sprites shown
	// when one is destroyed (stage_area1_owner.jpg). ScorePops is indexed 0..2 for
	// 100/200/300; a nil Mystery disables mystery spawns.
	Mystery   *gfx.Sprite
	ScorePops [3]*gfx.Sprite

	// Optional hold-timeout overrides in ticks (0 => derive from term.HoldInitial /
	// term.HoldRepeat at TickHz). Tests set these to small values. Unused when
	// RealReleases is set (the timeout fallback is off).
	HoldInitialTicks int64
	HoldRepeatTicks  int64

	// RealReleases is true when the input source delivers real key-release events
	// (kitty keyboard protocol detected at startup). It switches the HoldMachine to
	// the true held-state path: held == pressed and not yet released, no timeout
	// synthesis. False on legacy terminals (autorepeat + two-phase timeout).
	RealReleases bool
}

// Game is the whole simulation. All fields are integer/fixed-point.
type Game struct {
	terrain Terrain
	ship     *gfx.Sprite
	shipAnim []*gfx.Sprite // exhaust-flicker frames; empty => static ship

	shipW   int
	shipH   int
	sink    snd.Sink
	hold    *HoldMachine

	// realReleases mirrors Config.RealReleases: true when the terminal reports real
	// key releases (kitty protocol) so the HoldMachine uses the true held-state path.
	realReleases bool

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
	highScore        int  // top score shown in the HUD; set by the app (M5)

	// Mission / section flow (M4). mission is nil for a single stage.
	mission     *Mission
	section     int // current section index (0-based); HUD shows section+1
	checkpointX int // world column the ship respawns at (current section start)
	loop        int // mission loop count (0 = first run); difficulty ramps with it

	// Fuel (M4). fuelLevel drains each playing tick; empty => outOfFuel: the ship
	// falls uncontrollably (fallV gravity) into the terrain and dies. alarmOn tracks
	// the continuous low-fuel alarm so start/stop are posted exactly once each.
	fuelLevel int
	outOfFuel bool
	fallV     fx
	alarmOn   bool

	// Combat state (M3/M4): stage spawns + the live entities/projectiles they become.
	spawns     []Spawn
	nextSpawn  int
	rockets    []rocket
	fuels      []fuel
	ufos       []ufo
	fireballs  []fireball
	bases      []base
	mysteries  []mystery
	scorePops  []scorePop
	lasers     []laser
	bombs      []bomb
	explosions []explosion
	kills      int  // destroyed targets this game (debug/summary)
	baseKilled bool // set by killBase; consumed by updatePlaying -> mission complete
	baseMissed bool // set when a live base scrolls off; consumed -> section repeat
	laserCooldown int // ticks until the next laser may fire (LaserCooldownTicks)

	// Combat art (dims + pixels). See Config.
	sprRocket     *gfx.Sprite
	sprRocketFly  []*gfx.Sprite
	sprFuel       *gfx.Sprite
	sprLaser      *gfx.Sprite
	sprBomb       *gfx.Sprite
	sprExplAir    []*gfx.Sprite
	sprExplGround []*gfx.Sprite
	sprUFO        *gfx.Sprite
	sprUfoBurst   []*gfx.Sprite
	sprFireball   []*gfx.Sprite
	sprBase       *gfx.Sprite
	sprMystery    *gfx.Sprite
	sprScore      [3]*gfx.Sprite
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
		shipAnim: cfg.ShipAnim,
		shipW:   cfg.Ship.W,
		shipH:   cfg.Ship.H,
		sink:    sink,
		hold:    NewHoldMachine(initial, repeat),

		realReleases:  cfg.RealReleases,
		mission:       cfg.Mission,
		spawns:        cfg.Spawns,
		sprRocket:     cfg.Rocket,
		sprRocketFly:  cfg.RocketFly,
		sprFuel:       cfg.Fuel,
		sprLaser:      cfg.Laser,
		sprBomb:       cfg.Bomb,
		sprExplAir:    cfg.ExplodeAir,
		sprExplGround: cfg.ExplodeGround,
		sprUFO:        cfg.UFO,
		sprUfoBurst:   cfg.UFOBurst,
		sprFireball:   cfg.Fireball,
		sprBase:       cfg.Base,
		sprMystery:    cfg.Mystery,
		sprScore:      cfg.ScorePops,
	}
	g.hold.RealReleases = cfg.RealReleases
	g.reset()
	return g
}

// reset returns to a brand-new game: full lives, zero score, loop 0, ship at the
// first section's checkpoint (world x=0). This is the game-over -> fresh-game path,
// so the difficulty loop resets too (NOTES.md §4).
func (g *Game) reset() {
	g.lives = StartLives
	g.score = 0
	g.scoreSub = 0
	g.extraLifeAwarded = false
	g.kills = 0
	g.loop = 0
	g.section = 0
	g.checkpointX = 0
	g.spawnAtCheckpoint()
}

// spawnAtCheckpoint places the ship at the current section checkpoint (world
// column checkpointX; 0 without a mission), refuels, clears held input and all
// combat, and enters StatePlaying. This is the death/respawn hook and the
// section-repeat hook. Score/lives/loop are preserved (only reset() clears those).
func (g *Game) spawnAtCheckpoint() {
	if g.alarmOn { // silence a lingering low-fuel alarm across the respawn
		g.sink.Post(snd.CmdAlarmStop)
		g.alarmOn = false
	}
	g.cameraX = g.checkpointX
	g.cameraSub = 0
	g.shipX = toFx(spawnPxX)
	g.shipY = toFx(g.safeSpawnY())
	g.fuelLevel = FuelMax // fuel refills on death/respawn (DESIGN.md §6.2, NOTES.md §4)
	g.outOfFuel = false
	g.fallV = 0
	g.state = StatePlaying
	g.stateTimer = 0
	g.hold.Reset()
	g.clearCombat()
	g.seekSpawns()
	g.clampShip()
}

// RespawnSafePx is the safe zone ahead of a checkpoint: spawns inside it are
// skipped when (re)entering at that checkpoint, so nothing materializes on or
// beside the ship's spawn column (screen x=40) — during normal play entities
// only ever enter from the right edge, but the respawn camera jump would
// otherwise instantiate everything in the first visible screen at once,
// including inside the ship. 128 px leaves the slowest respawned threat ~3s
// of approach time.
const RespawnSafePx = 128

// seekSpawns advances nextSpawn past earlier sections' spawns AND past any
// spawn inside the checkpoint's safe zone (see RespawnSafePx). spawns are
// sorted by X (Stage guarantees it), so a linear scan from 0 is fine and total.
func (g *Game) seekSpawns() {
	g.nextSpawn = 0
	for g.nextSpawn < len(g.spawns) && g.spawns[g.nextSpawn].X < g.checkpointX+RespawnSafePx {
		g.nextSpawn++
	}
}

// Update advances the simulation by exactly one tick given the key events that
// occurred during this tick (DESIGN.md §3: pure function of state + inputs). Pass
// nil for an idle tick.
func (g *Game) Update(events []term.Event) {
	g.tick++

	for _, ev := range events {
		switch ev.Key {
		case term.KeyUp:
			g.moveEvent(DirUp, ev.Type)
		case term.KeyDown:
			g.moveEvent(DirDown, ev.Type)
		case term.KeyLeft:
			g.moveEvent(DirLeft, ev.Type)
		case term.KeyRight:
			g.moveEvent(DirRight, ev.Type)
		case term.KeyLaser:
			// Discrete fire: on press (or autorepeat), never on release. Inputs die
			// when the tank is empty.
			if ev.Type != term.EventRelease && g.state == StatePlaying && !g.outOfFuel {
				g.fireLaser() // spawns the shot (cap 4) and posts CmdLaser on fire
			}
		case term.KeyBomb:
			if ev.Type != term.EventRelease && g.state == StatePlaying && !g.outOfFuel {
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
	case StateMissionComplete:
		g.stateTimer--
		if g.stateTimer <= 0 {
			g.loopToStart()
		}
	case StateGameOver:
		g.stateTimer--
		if g.stateTimer <= 0 {
			g.reset()
		}
	}
}

// moveEvent applies one movement key event to the hold machine: a release clears
// the direction instantly (kitty protocol), any other event (press/repeat) latches
// it. On a legacy terminal only presses arrive and Tick's timeout governs release.
func (g *Game) moveEvent(d Dir, t term.EventType) {
	if t == term.EventRelease {
		g.hold.Release(d)
		return
	}
	g.hold.Press(d, g.tick)
}

// updatePlaying handles a live tick: fuel, ship movement, scroll, section flow,
// combat, scoring, and collision.
func (g *Game) updatePlaying() {
	g.updateFuel()

	if g.outOfFuel {
		// Loss of control: inputs are dead and the ship falls under gravity until it
		// meets the terrain (NOTES.md §4). Held state is ignored.
		g.fallV += FuelFallAccel
		g.shipY += g.fallV
		g.clampShip()
	} else {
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
	}

	// Scroll the camera: 1 world px every ScrollDiv ticks.
	g.cameraSub++
	if g.cameraSub >= ScrollDiv {
		g.cameraSub = 0
		g.cameraX++
	}
	g.advanceSection()

	// Scroll the world under any projectiles/entities, then run combat (spawns,
	// rockets, UFOs, fireballs, base, lasers, bombs, explosions, kills, scoring).
	g.updateCombat()

	// Base destroyed this tick -> mission complete (before the death check so a
	// point-blank bomb that also grazes terrain still wins).
	if g.baseKilled {
		g.baseKilled = false
		g.enterMissionComplete()
		return
	}
	// Base scrolled off un-destroyed -> repeat the section (a "miss", no life lost).
	if g.baseMissed {
		g.baseMissed = false
		g.spawnAtCheckpoint()
		return
	}

	// Survival bonus: +10 points per second (NOTES.md §5), routed through addScore
	// so it can trip the extra-life award.
	g.scoreSub++
	if g.scoreSub >= TickHz {
		g.scoreSub = 0
		g.addScore(10)
	}

	if g.terrainCollision() || g.shipHitHazard() {
		g.die()
	}
}

// updateFuel drains the gauge for this tick, drives the low-fuel alarm start/stop
// exactly once at the threshold crossings, and trips the out-of-fuel fall when the
// tank runs dry (NOTES.md §4). No-op once already out of fuel (the gauge stays 0).
func (g *Game) updateFuel() {
	if g.outOfFuel {
		return
	}
	g.fuelLevel -= FuelDrainBase + g.loop*FuelDrainRampPerLoop
	if g.fuelLevel <= 0 {
		g.fuelLevel = 0
		g.outOfFuel = true
		g.fallV = 0
		if !g.alarmOn { // ensure the alarm is sounding as the ship goes down
			g.sink.Post(snd.CmdAlarmStart)
			g.alarmOn = true
		}
		return
	}
	// Low-fuel alarm: on when at/below the threshold, off above it.
	if !g.alarmOn && g.fuelLevel <= FuelLowThreshold {
		g.sink.Post(snd.CmdAlarmStart)
		g.alarmOn = true
	} else if g.alarmOn && g.fuelLevel > FuelLowThreshold {
		g.sink.Post(snd.CmdAlarmStop)
		g.alarmOn = false
	}
}

// refuel adds a tank's worth of fuel (capped at full) and silences the low-fuel
// alarm if the refill lifts the gauge back above the threshold (NOTES.md §4).
func (g *Game) refuel() {
	g.fuelLevel += FuelRefill
	if g.fuelLevel > FuelMax {
		g.fuelLevel = FuelMax
	}
	if g.alarmOn && g.fuelLevel > FuelLowThreshold {
		g.sink.Post(snd.CmdAlarmStop)
		g.alarmOn = false
	}
}

// advanceSection updates the current section as the camera crosses a section
// boundary, moving the checkpoint forward and posting the (speculative) section
// cue. No-op without a mission.
func (g *Game) advanceSection() {
	if g.mission == nil {
		return
	}
	sec := g.mission.SectionAt(g.cameraX)
	for g.section < sec {
		g.section++
		g.checkpointX = g.mission.SectionStart(g.section)
		g.sink.Post(snd.CmdSectionAdvance)
	}
}

// enterMissionComplete shows the mission-complete banner briefly, then loops to
// section 1 at higher difficulty (loopToStart).
func (g *Game) enterMissionComplete() {
	g.sink.Post(snd.CmdMissionComplete)
	g.state = StateMissionComplete
	g.stateTimer = MissionCompleteTicks
}

// loopToStart begins the next mission loop: harder (faster fuel drain + enemies),
// back at section 1, keeping score and lives (NOTES.md §4).
func (g *Game) loopToStart() {
	g.loop++
	g.section = 0
	g.checkpointX = 0
	g.spawnAtCheckpoint()
}

// safeSpawnY picks the respawn altitude: the classic row (spawnPxY) when it is
// clear, otherwise the middle of the largest clear vertical interval over the
// ship's spawn columns — checkpoints can sit beside towers (section 6) or
// inside maze corridors (section 5), where a fixed row would clip into terrain
// and death-loop (owner QA bug). Deterministic; integer only.
func (g *Game) safeSpawnY() int {
	// The most restrictive floor/ceiling across every column the ship will occupy
	// (plus a small forward margin so the first scroll ticks stay clear).
	loFloor, hiCeil := gfx.PlayH, 0
	for dx := 0; dx < g.shipW+8; dx++ {
		f, c := g.terrain.ColumnAt(g.cameraX + spawnPxX + dx)
		if f < loFloor {
			loFloor = f
		}
		if c > hiCeil {
			hiCeil = c
		}
	}
	const margin = 4
	top, bottom := hiCeil+margin, loFloor-margin-g.shipH
	if bottom < top { // no clear interval (should not happen in authored stages)
		return spawnPxY
	}
	if spawnPxY >= top && spawnPxY <= bottom {
		return spawnPxY // classic row is clear — keep arcade placement
	}
	return top + (bottom-top)/2 // centre of the clear corridor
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
	g.spawnExplosion(px, py, explAir) // air burst at the ship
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

// EnemyCounts reports the M4 entity counts (UFOs, fireballs, bases).
func (g *Game) EnemyCounts() (ufos, fireballs, bases int) {
	return len(g.ufos), len(g.fireballs), len(g.bases)
}

// Fuel is the current fuel gauge level in [0, FuelMax].
func (g *Game) Fuel() int { return g.fuelLevel }

// FuelFrac is the fuel gauge as a fraction in [0,1] (for the HUD bar).
func (g *Game) FuelFrac() float64 { return float64(g.fuelLevel) / float64(FuelMax) }

// OutOfFuel reports whether the tank has run dry (ship falling uncontrollably).
func (g *Game) OutOfFuel() bool { return g.outOfFuel }

// Section is the current 0-based section index; the HUD shows Section()+1.
func (g *Game) Section() int { return g.section }

// SectionName is the label for the current section ("" without a mission).
func (g *Game) SectionName() string {
	if g.mission == nil {
		return ""
	}
	return g.mission.SectionName(g.section)
}

// NumSections is the mission's section count (0 without a mission).
func (g *Game) NumSections() int {
	if g.mission == nil {
		return 0
	}
	return g.mission.NumSections()
}

// Loop is the mission loop count (0 on the first run; rises each time the Base is
// destroyed and the game loops with faster fuel drain + enemies).
func (g *Game) Loop() int { return g.loop }

// SetHighScore sets the high score displayed in the HUD (M5). The app feeds the
// persisted top score in and keeps it live as the current score beats it. It does
// not affect the simulation.
func (g *Game) SetHighScore(v int) { g.highScore = v }

// HighScore is the high score currently shown in the HUD.
func (g *Game) HighScore() int { return g.highScore }
