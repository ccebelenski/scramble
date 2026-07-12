package game

import (
	"github.com/ccebelenski/scramble/internal/gfx"
	"github.com/ccebelenski/scramble/internal/snd"
)

// --- Combat tunables ([IMPL]; NOTES.md §7/§8 guidance) --------------------
//
// Projectile caps: bombs are confirmed at 2 (NOTES.md §8, War_Doc FAQ verbatim);
// the laser cap is undocumented — DESIGN.md's estimate of 4 is kept as a tunable
// (NOTES.md §8 "best estimate: keep the design's 4").
const (
	MaxLasers = 4
	MaxBombs  = 2

	// LaserSpeed: horizontal laser travel in whole screen px/tick. "Fast" per
	// §6.2 — 6 px/tick crosses the 224-wide field in ~37 ticks (~0.6 s). [IMPL]
	LaserSpeed = 6

	// Bomb arc (screen space, 8.8 fixed px/tick and px/tick²), §6.2 "forward
	// velocity + gravity". [IMPL] tuned so a bomb dropped near mid-screen reaches
	// area-1 ground (~100 px below) in ~80 ticks while drifting ~60 px forward —
	// a readable lob that the scrolling terrain slides back under.
	BombVX0     fx = 192 // 0.75 px/tick initial forward velocity
	// BombGravity retuned 2026-07-12 (owner QA): 8 (~0.031 px/t²) gave a floaty
	// 1-1.5s hang with a huge forward lead requirement — the arcade bomb drops
	// briskly. 16 (~0.0625 px/t²) halves the hang (~35 ticks from ledge height).
	BombGravity fx = 16

	// LaserCooldownTicks: minimum ticks between shots. The arcade meters fire
	// (~7-8 shots/s observed in longplays, evenly spaced even when mashed) —
	// event-per-shot firing let kitty-mode key repeat spray as fast as the
	// in-flight cap allowed. 8 ticks = 7.5/s, uniform across input modes.
	LaserCooldownTicks = 8

	// RocketRiseSpeed: launched-missile climb in 8.8 px/tick. [IMPL] 1.0 px/tick
	// — slower than the ship's 1.5 so a triggered missile is dodgeable but a real
	// threat if ignored (NOTES.md §4: "rise up to meet you").
	RocketRiseSpeed fx = 256
	// RocketRiseRamp: extra climb speed per mission loop (8.8 px/tick), part of the
	// per-loop "faster enemies" ramp (NOTES.md §4).
	RocketRiseRamp fx = 48

	// --- UFO (section 2) ---------------------------------------------------
	// A UFO is anchored in the world (carried left by the scroll) and weaves
	// vertically as an integer sinusoid (isin, terrain.go), so its motion is
	// replay-exact. [IMPL] amplitude ~28 px and a ~96-tick period give the lazy
	// green-saucer weave of NOTES.md §4; killable, 100 pts.
	UFOAmplitude = 28 // peak vertical excursion from the weave centre (px)
	UFOPeriod    = 96 // ticks per full weave cycle at loop 0
	UFOPhaseStep = 1  // phase advance per tick at loop 0 (+1 per loop => faster weave)
	UFODefaultY  = 96 // weave centre when a spawn gives no y= (upper sky)

	// --- Fireball (section 3) ---------------------------------------------
	// Streams right-to-left in SCREEN space faster than the scroll, indestructible
	// (NOTES.md §4). [IMPL] 2 px/tick at loop 0 — clearly outruns the ~0.5 px/tick
	// scroll so it reads as an incoming hazard; +1 px/tick per loop.
	FireballSpeed     = 2
	FireballSpeedRamp = 1
	FireballDefaultY  = 120 // entry row when a spawn gives no y=
	fireballAnimDiv   = 5   // ticks per fireball spin frame

	// explFrameTicks: ticks each explosion animation frame is shown.
	explFrameTicks = 4

	// rocketAnimDiv: ticks per launching-rocket animation frame.
	rocketAnimDiv = 6

	// spawnMargin: activate a spawn once it is within this many px to the right of
	// the visible field, so it is on-screen the moment it scrolls in.
	spawnMargin = 8
)

// explKind selects which frame set an explosion animates through.
type explKind int

const (
	explAir    explKind = iota // in-flight target / ship burst (explode_air.*)
	explGround                 // ground target / bomb-on-terrain burst (explode_ground.*)
	explUFO                    // saucer spinning-star burst (ufo_burst.*)
)

// --- Entity types ---------------------------------------------------------

// rocket is a ground missile placed from a spawn. It rests on the terrain until
// (if launch-capable) the ship comes within trigger px, then climbs vertically
// (NOTES.md §4). Killable by laser or bomb in either state (§6.2).
type rocket struct {
	worldX    int // fixed world column of the sprite's left edge
	y         fx  // top-left y (playfield == screen vertically), 8.8 for smooth climb
	w, h      int
	canLaunch bool
	trigger   int
	launched  bool
	alive     bool
}

// fuel is a bombable fuel tank (§6.2): points now, the refill effect is an M4
// hook (see the TODO where it is destroyed).
type fuel struct {
	worldX int
	y      int
	w, h   int
	alive  bool
}

// laser is a horizontal shot in SCREEN space (it outruns the slow scroll, so
// screen coordinates are the natural frame and keep collision cheap).
type laser struct {
	x, y  int
	w, h  int
	alive bool
}

// bomb is a lobbed shot in SCREEN space, 8.8 fixed point for a smooth arc.
type bomb struct {
	x, y   fx
	vx, vy fx
	w, h   int
	alive  bool
}

// ufo is a weaving saucer (section 2). It is anchored in the world (scroll carries
// it left) and its screen y is worldY == baseY + amplitude*sin(phase). Killable by
// laser or bomb (100 pts); lethal to the ship on contact (NOTES.md §4/§5).
type ufo struct {
	worldX int
	baseY  int
	phase  int // advances by ufoPhaseStep() per tick
	w, h   int
	alive  bool
}

// fireball is an indestructible leftward stream (section 3), tracked in SCREEN
// space (it outruns the scroll). Lethal on contact; cannot be shot (NOTES.md §4).
type fireball struct {
	x, y  int
	w, h  int
	alive bool
}

// base is the static Main Base target on a ledge at the end of section 6. Bombing
// it awards 800 and completes the mission (NOTES.md §4/§5); a laser will not do —
// the arcade requires a bomb/dive.
type base struct {
	worldX int
	y      int
	w, h   int
	alive  bool
}

// explosion is a short-lived animation at a fixed screen position; kind selects
// the frame set (air / ground / ufo-burst).
type explosion struct {
	x, y  int
	kind  explKind
	frame int
	timer int
}

// --- Firing (called from Update on z/x) -----------------------------------

// fireLaser spawns a laser from the ship nose if under the cap and the sprite is
// available (dims come from the sprite, never hardcoded). Posts CmdLaser only on
// an actual shot.
func (g *Game) fireLaser() {
	if g.sprLaser == nil || len(g.lasers) >= MaxLasers || g.laserCooldown > 0 {
		return
	}
	g.laserCooldown = LaserCooldownTicks
	px, py := g.ShipPx()
	g.lasers = append(g.lasers, laser{
		x:     px + g.shipW,
		y:     py + g.shipH/2 - g.sprLaser.H/2,
		w:     g.sprLaser.W,
		h:     g.sprLaser.H,
		alive: true,
	})
	g.sink.Post(snd.CmdLaser)
}

// dropBomb spawns an arcing bomb from the ship if under the 2-bomb cap.
func (g *Game) dropBomb() {
	if g.sprBomb == nil || len(g.bombs) >= MaxBombs {
		return
	}
	px, py := g.ShipPx()
	g.bombs = append(g.bombs, bomb{
		x:     toFx(px + g.shipW),
		y:     toFx(py + g.shipH/2),
		vx:    BombVX0,
		vy:    0,
		w:     g.sprBomb.W,
		h:     g.sprBomb.H,
		alive: true,
	})
	g.sink.Post(snd.CmdBomb)
}

// --- Per-tick combat update (called from updatePlaying) -------------------

// updateCombat activates spawns, moves projectiles and rockets, resolves all
// projectile/entity collisions, advances explosions, and compacts the dead. It
// runs entirely in integer/fixed-point math for deterministic replays.
func (g *Game) updateCombat() {
	if g.laserCooldown > 0 {
		g.laserCooldown--
	}
	g.activateSpawns()
	g.updateRockets()
	g.updateUFOs()
	g.updateFireballs()
	g.updateBases()
	g.updateMysteries()
	g.updateLasers()
	g.updateBombs()
	g.updateExplosions()
	g.compact()
}

// activateSpawns instantiates spawns as the camera reaches them. Spawns are
// sorted by X and nextSpawn only advances, so this is O(total) across the run.
func (g *Game) activateSpawns() {
	for g.nextSpawn < len(g.spawns) {
		sp := g.spawns[g.nextSpawn]
		if sp.X-g.cameraX >= gfx.PlayW+spawnMargin {
			break // still off to the right
		}
		g.nextSpawn++
		g.instantiate(sp)
	}
}

// instantiate turns a Spawn into a live entity resting on the terrain floor at
// its column. Missing sprites (dims unknown) skip the spawn rather than guess.
func (g *Game) instantiate(sp Spawn) {
	floorY, _ := g.terrain.ColumnAt(sp.X)
	switch sp.Type {
	case SpawnRocket:
		if g.sprRocket == nil {
			return
		}
		w, h := g.sprRocket.W, g.sprRocket.H
		g.rockets = append(g.rockets, rocket{
			worldX:    sp.X,
			y:         toFx(floorY - h),
			w:         w,
			h:         h,
			canLaunch: sp.Launch,
			trigger:   sp.Trigger,
			alive:     true,
		})
	case SpawnFuel:
		if g.sprFuel == nil {
			return
		}
		w, h := g.sprFuel.W, g.sprFuel.H
		g.fuels = append(g.fuels, fuel{worldX: sp.X, y: floorY - h, w: w, h: h, alive: true})
	case SpawnUFO:
		if g.sprUFO == nil {
			return
		}
		baseY := sp.Y
		if baseY == 0 {
			baseY = UFODefaultY
		}
		g.ufos = append(g.ufos, ufo{
			worldX: sp.X, baseY: baseY, w: g.sprUFO.W, h: g.sprUFO.H, alive: true,
		})
	case SpawnFireball:
		if g.sprFireball == nil {
			return
		}
		y := sp.Y
		if y == 0 {
			y = FireballDefaultY
		}
		fr := g.sprFireball[0]
		// Enter from the right screen edge and stream left (screen space).
		g.fireballs = append(g.fireballs, fireball{
			x: gfx.PlayW, y: y, w: fr.W, h: fr.H, alive: true,
		})
	case SpawnBase:
		if g.sprBase == nil {
			return
		}
		w, h := g.sprBase.W, g.sprBase.H
		g.bases = append(g.bases, base{worldX: sp.X, y: floorY - h, w: w, h: h, alive: true})
	case SpawnMystery:
		if g.sprMystery == nil {
			return
		}
		w, h := g.sprMystery.W, g.sprMystery.H
		g.mysteries = append(g.mysteries, mystery{
			worldX: sp.X, y: floorY - h, w: w, h: h, value: mysteryValue(sp.X), alive: true,
		})
	}
}

// updateUFOs advances each saucer's weave phase and retires those scrolled off the
// left. Vertical position is derived on the fly (ufoScreenY) so it stays exact.
func (g *Game) updateUFOs() {
	step := g.ufoPhaseStep()
	for i := range g.ufos {
		u := &g.ufos[i]
		if !u.alive {
			continue
		}
		u.phase += step
		if u.worldX-g.cameraX+u.w < 0 { // scrolled off the left
			u.alive = false
		}
	}
}

// ufoScreenY is a UFO's current screen-space top-left y (weave centre + integer
// sinusoid, clamped into the playfield).
func (u *ufo) screenY() int {
	y := u.baseY + UFOAmplitude*isin(u.phase, UFOPeriod)/isinScale
	if y < 0 {
		y = 0
	} else if y > gfx.PlayH-u.h {
		y = gfx.PlayH - u.h
	}
	return y
}

// updateFireballs streams each fireball left at the loop-scaled speed and retires
// those that leave the field.
func (g *Game) updateFireballs() {
	sp := g.fireballSpeed()
	for i := range g.fireballs {
		fb := &g.fireballs[i]
		if !fb.alive {
			continue
		}
		fb.x -= sp
		if fb.x+fb.w < 0 {
			fb.alive = false
		}
	}
}

// updateBases retires a Main Base that scrolls off the left un-destroyed. That is
// a "miss" (NOTES.md §4: the Base screen repeats until you destroy it); the caller
// (updatePlaying) detects the miss and repeats the section.
func (g *Game) updateBases() {
	for i := range g.bases {
		b := &g.bases[i]
		if b.alive && b.worldX-g.cameraX+b.w < 0 {
			b.alive = false
			g.baseMissed = true
		}
	}
}

// updateRockets handles launch triggering (ship within trigger px), vertical
// climb, and off-screen retirement.
func (g *Game) updateRockets() {
	shipWX := g.ShipWorldX()
	for i := range g.rockets {
		r := &g.rockets[i]
		if !r.alive {
			continue
		}
		if r.canLaunch && !r.launched && abs(shipWX-r.worldX) <= r.trigger {
			r.launched = true
			g.sink.Post(snd.CmdRocketLaunch)
		}
		if r.launched {
			r.y -= g.rocketRise()
			if fxPx(r.y)+r.h < 0 { // climbed off the top
				r.alive = false
			}
		}
		if r.worldX-g.cameraX+r.w < 0 { // scrolled off the left
			r.alive = false
		}
	}
}

// updateLasers moves lasers right and resolves laser-vs-rocket hits.
func (g *Game) updateLasers() {
	for i := range g.lasers {
		l := &g.lasers[i]
		if !l.alive {
			continue
		}
		l.x += LaserSpeed
		if l.x >= gfx.PlayW {
			l.alive = false
			continue
		}
		if g.laserHitTargets(l) {
			l.alive = false
		}
	}
}

// laserHitTargets checks a laser against rockets, fuel tanks, and UFOs (all
// killable by laser — low strafing of tanks is arcade behavior; base/fireball
// are not). Returns true on the first hit, having destroyed it.
func (g *Game) laserHitTargets(l *laser) bool {
	for j := range g.rockets {
		r := &g.rockets[j]
		if !r.alive {
			continue
		}
		if aabb(l.x, l.y, l.w, l.h, r.worldX-g.cameraX, fxPx(r.y), r.w, r.h) {
			g.killRocket(r)
			return true
		}
	}
	for j := range g.fuels {
		fl := &g.fuels[j]
		if !fl.alive {
			continue
		}
		if aabb(l.x, l.y, l.w, l.h, fl.worldX-g.cameraX, fl.y, fl.w, fl.h) {
			g.killFuel(fl)
			return true
		}
	}
	for j := range g.ufos {
		u := &g.ufos[j]
		if !u.alive {
			continue
		}
		if aabb(l.x, l.y, l.w, l.h, u.worldX-g.cameraX, u.screenY(), u.w, u.h) {
			g.killUFO(u)
			return true
		}
	}
	for j := range g.mysteries {
		m := &g.mysteries[j]
		if !m.alive {
			continue
		}
		if aabb(l.x, l.y, l.w, l.h, m.worldX-g.cameraX, m.y, m.w, m.h) {
			g.killMystery(m)
			return true
		}
	}
	return false
}

// updateBombs advances the bomb arc and resolves bomb-vs-entity and bomb-vs-
// terrain collisions (a bomb explodes on ground contact, §6.2/§8).
func (g *Game) updateBombs() {
	for i := range g.bombs {
		b := &g.bombs[i]
		if !b.alive {
			continue
		}
		b.vy += BombGravity
		b.x += b.vx
		b.y += b.vy

		bx, by := fxPx(b.x), fxPx(b.y)
		if bx >= gfx.PlayW || by >= gfx.PlayH { // left the field
			b.alive = false
			continue
		}

		// Entity hits first (a bomb can strike a tall rocket in the air).
		if g.bombHitEntities(b, bx, by) {
			continue
		}

		// Terrain: explode when the bomb's base reaches the floor at its column.
		floorY, ceilY := g.terrain.ColumnAt(g.cameraX + bx)
		if by+b.h-1 >= floorY || (ceilY > 0 && by < ceilY) {
			g.spawnExplosion(bx, by, explGround)
			g.sink.Post(snd.CmdGroundExplosion)
			b.alive = false
		}
	}
}

// bombHitEntities checks a bomb against rockets and fuel tanks; on a hit it
// destroys the target, spawns the bomb's own ground burst, and reports true.
func (g *Game) bombHitEntities(b *bomb, bx, by int) bool {
	for j := range g.rockets {
		r := &g.rockets[j]
		if !r.alive {
			continue
		}
		if aabb(bx, by, b.w, b.h, r.worldX-g.cameraX, fxPx(r.y), r.w, r.h) {
			g.killRocket(r)
			b.alive = false
			return true
		}
	}
	for j := range g.fuels {
		fl := &g.fuels[j]
		if !fl.alive {
			continue
		}
		if aabb(bx, by, b.w, b.h, fl.worldX-g.cameraX, fl.y, fl.w, fl.h) {
			g.killFuel(fl)
			b.alive = false
			return true
		}
	}
	for j := range g.ufos {
		u := &g.ufos[j]
		if !u.alive {
			continue
		}
		if aabb(bx, by, b.w, b.h, u.worldX-g.cameraX, u.screenY(), u.w, u.h) {
			g.killUFO(u)
			b.alive = false
			return true
		}
	}
	for j := range g.bases {
		bs := &g.bases[j]
		if !bs.alive {
			continue
		}
		if aabb(bx, by, b.w, b.h, bs.worldX-g.cameraX, bs.y, bs.w, bs.h) {
			g.killBase(bs)
			b.alive = false
			return true
		}
	}
	for j := range g.mysteries {
		m := &g.mysteries[j]
		if !m.alive {
			continue
		}
		if aabb(bx, by, b.w, b.h, m.worldX-g.cameraX, m.y, m.w, m.h) {
			g.killMystery(m)
			b.alive = false
			return true
		}
	}
	return false
}

// killRocket destroys a rocket, scoring 80 (in flight) or 50 (on ground) and
// spawning the matching burst + sound (NOTES.md §5, §4).
func (g *Game) killRocket(r *rocket) {
	r.alive = false
	rx, ry := r.worldX-g.cameraX, fxPx(r.y)
	if r.launched {
		g.addScore(TargetRocketAir.Points())
		g.spawnExplosion(rx, ry, explAir)
		g.sink.Post(snd.CmdAirExplosion)
	} else {
		g.addScore(TargetRocketGround.Points())
		g.spawnExplosion(rx, ry, explGround)
		g.sink.Post(snd.CmdGroundExplosion)
	}
	g.kills++
}

// killFuel destroys a fuel tank: award points, post the hit sound, and REFILL the
// gauge (NOTES.md §4/§7.7 — the tank tops off the fuel; M4).
func (g *Game) killFuel(fl *fuel) {
	fl.alive = false
	g.addScore(TargetFuel.Points())
	g.spawnExplosion(fl.worldX-g.cameraX, fl.y, explGround)
	g.sink.Post(snd.CmdFuelHit)
	g.refuel()
	g.kills++
}

// killUFO destroys a saucer: 100 pts, its spinning-star burst, and the UFO sound.
func (g *Game) killUFO(u *ufo) {
	u.alive = false
	g.addScore(TargetUFO.Points())
	g.spawnExplosion(u.worldX-g.cameraX, u.screenY(), explUFO)
	g.sink.Post(snd.CmdUFODestroyed)
	g.kills++
}

// killBase destroys the Main Base: 800 pts, a ground burst, the destroyed sound,
// and it flags mission completion (handled by updatePlaying -> enterMissionComplete).
func (g *Game) killBase(bs *base) {
	bs.alive = false
	g.addScore(TargetBase.Points())
	g.spawnExplosion(bs.worldX-g.cameraX, bs.y, explGround)
	g.sink.Post(snd.CmdBaseDestroyed)
	g.baseKilled = true
	g.kills++
}

// spawnExplosion queues a burst animation at screen (x,y); no-op if the frames
// for that kind are not loaded.
func (g *Game) spawnExplosion(x, y int, kind explKind) {
	if len(g.explFrames(kind)) == 0 {
		return
	}
	g.explosions = append(g.explosions, explosion{x: x, y: y, kind: kind, timer: explFrameTicks})
}

// explFrames returns the frame set for an explosion kind.
func (g *Game) explFrames(kind explKind) []*gfx.Sprite {
	switch kind {
	case explGround:
		return g.sprExplGround
	case explUFO:
		return g.sprUfoBurst
	default:
		return g.sprExplAir
	}
}

// updateExplosions advances each burst's animation and retires finished ones.
func (g *Game) updateExplosions() {
	for i := range g.explosions {
		e := &g.explosions[i]
		e.timer--
		if e.timer <= 0 {
			e.frame++
			e.timer = explFrameTicks
		}
	}
}

// shipHitHazard reports whether the ship's bounding box overlaps any lethal live
// entity — a rocket (idle or in flight), a fuel tank (ground structures are
// fatal to touch, arcade behavior), a weaving UFO, or a streaming fireball
// (§6.2, NOTES.md §4). Only the (bomb-only) base is not lethal on touch.
func (g *Game) shipHitHazard() bool {
	px, py := g.ShipPx()
	for i := range g.rockets {
		r := &g.rockets[i]
		if r.alive && aabb(px, py, g.shipW, g.shipH, r.worldX-g.cameraX, fxPx(r.y), r.w, r.h) {
			return true
		}
	}
	for i := range g.fuels {
		fl := &g.fuels[i]
		if fl.alive && aabb(px, py, g.shipW, g.shipH, fl.worldX-g.cameraX, fl.y, fl.w, fl.h) {
			return true
		}
	}
	for i := range g.ufos {
		u := &g.ufos[i]
		if u.alive && aabb(px, py, g.shipW, g.shipH, u.worldX-g.cameraX, u.screenY(), u.w, u.h) {
			return true
		}
	}
	for i := range g.fireballs {
		fb := &g.fireballs[i]
		if fb.alive && aabb(px, py, g.shipW, g.shipH, fb.x, fb.y, fb.w, fb.h) {
			return true
		}
	}
	for i := range g.mysteries {
		m := &g.mysteries[i]
		if m.alive && aabb(px, py, g.shipW, g.shipH, m.worldX-g.cameraX, m.y, m.w, m.h) {
			return true
		}
	}
	return false
}

// compact removes dead entries from every combat slice in place (so the caps and
// draw loops see only live objects) and drops finished explosions.
func (g *Game) compact() {
	g.lasers = compactLasers(g.lasers)
	g.bombs = compactBombs(g.bombs)
	g.rockets = compactRockets(g.rockets)
	g.fuels = compactFuels(g.fuels)
	g.ufos = compactUFOs(g.ufos)
	g.fireballs = compactFireballs(g.fireballs)
	g.bases = compactBases(g.bases)
	g.mysteries = compactMysteries(g.mysteries)
	g.scorePops = compactScorePops(g.scorePops)
	g.explosions = compactExplosions(g.explosions,
		len(g.sprExplAir), len(g.sprExplGround), len(g.sprUfoBurst))
}

// clearCombat drops all live combat state (used on respawn/reset so nothing
// carries across a life or a fresh game).
func (g *Game) clearCombat() {
	g.laserCooldown = 0
	g.rockets = g.rockets[:0]
	g.fuels = g.fuels[:0]
	g.ufos = g.ufos[:0]
	g.fireballs = g.fireballs[:0]
	g.bases = g.bases[:0]
	g.mysteries = g.mysteries[:0]
	g.scorePops = g.scorePops[:0]
	g.lasers = g.lasers[:0]
	g.bombs = g.bombs[:0]
	g.explosions = g.explosions[:0]
	g.nextSpawn = 0
	g.baseKilled = false
	g.baseMissed = false
}

// --- per-loop difficulty ramp (NOTES.md §4: faster enemies each mission loop) ---

// rocketRise is the launched-missile climb speed for the current loop (8.8 px/tick).
func (g *Game) rocketRise() fx { return RocketRiseSpeed + fx(g.loop)*RocketRiseRamp }

// ufoPhaseStep is the UFO weave-phase advance per tick for the current loop.
func (g *Game) ufoPhaseStep() int { return UFOPhaseStep + g.loop }

// fireballSpeed is the leftward fireball speed (screen px/tick) for the current loop.
func (g *Game) fireballSpeed() int { return FireballSpeed + g.loop*FireballSpeedRamp }

// --- small helpers --------------------------------------------------------

func aabb(ax, ay, aw, ah, bx, by, bw, bh int) bool {
	return ax < bx+bw && bx < ax+aw && ay < by+bh && by < ay+ah
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func compactLasers(s []laser) []laser {
	n := 0
	for _, v := range s {
		if v.alive {
			s[n] = v
			n++
		}
	}
	return s[:n]
}

func compactBombs(s []bomb) []bomb {
	n := 0
	for _, v := range s {
		if v.alive {
			s[n] = v
			n++
		}
	}
	return s[:n]
}

func compactRockets(s []rocket) []rocket {
	n := 0
	for _, v := range s {
		if v.alive {
			s[n] = v
			n++
		}
	}
	return s[:n]
}

func compactFuels(s []fuel) []fuel {
	n := 0
	for _, v := range s {
		if v.alive {
			s[n] = v
			n++
		}
	}
	return s[:n]
}

func compactUFOs(s []ufo) []ufo {
	n := 0
	for _, v := range s {
		if v.alive {
			s[n] = v
			n++
		}
	}
	return s[:n]
}

func compactFireballs(s []fireball) []fireball {
	n := 0
	for _, v := range s {
		if v.alive {
			s[n] = v
			n++
		}
	}
	return s[:n]
}

func compactBases(s []base) []base {
	n := 0
	for _, v := range s {
		if v.alive {
			s[n] = v
			n++
		}
	}
	return s[:n]
}

func compactExplosions(s []explosion, air, ground, ufo int) []explosion {
	n := 0
	for _, e := range s {
		var max int
		switch e.kind {
		case explGround:
			max = ground
		case explUFO:
			max = ufo
		default:
			max = air
		}
		if e.frame < max {
			s[n] = e
			n++
		}
	}
	return s[:n]
}
