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
	BombGravity fx = 8   // ~0.031 px/tick² downward acceleration

	// RocketRiseSpeed: launched-missile climb in 8.8 px/tick. [IMPL] 1.0 px/tick
	// — slower than the ship's 1.5 so a triggered missile is dodgeable but a real
	// threat if ignored (NOTES.md §4: "rise up to meet you").
	RocketRiseSpeed fx = 256

	// explFrameTicks: ticks each explosion animation frame is shown.
	explFrameTicks = 4

	// rocketAnimDiv: ticks per launching-rocket animation frame.
	rocketAnimDiv = 6

	// spawnMargin: activate a spawn once it is within this many px to the right of
	// the visible field, so it is on-screen the moment it scrolls in.
	spawnMargin = 8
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

// explosion is a short-lived animation at a fixed screen position. ground==true
// selects the ground-burst frames, else the air-burst frames.
type explosion struct {
	x, y   int
	ground bool
	frame  int
	timer  int
}

// --- Firing (called from Update on z/x) -----------------------------------

// fireLaser spawns a laser from the ship nose if under the cap and the sprite is
// available (dims come from the sprite, never hardcoded). Posts CmdLaser only on
// an actual shot.
func (g *Game) fireLaser() {
	if g.sprLaser == nil || len(g.lasers) >= MaxLasers {
		return
	}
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
	g.activateSpawns()
	g.updateRockets()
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
			r.y -= RocketRiseSpeed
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
		for j := range g.rockets {
			r := &g.rockets[j]
			if !r.alive {
				continue
			}
			rx := r.worldX - g.cameraX
			if aabb(l.x, l.y, l.w, l.h, rx, fxPx(r.y), r.w, r.h) {
				g.killRocket(r)
				l.alive = false
				break
			}
		}
	}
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
			g.spawnExplosion(bx, by, true)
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
	return false
}

// killRocket destroys a rocket, scoring 80 (in flight) or 50 (on ground) and
// spawning the matching burst + sound (NOTES.md §5, §4).
func (g *Game) killRocket(r *rocket) {
	r.alive = false
	rx, ry := r.worldX-g.cameraX, fxPx(r.y)
	if r.launched {
		g.addScore(TargetRocketAir.Points())
		g.spawnExplosion(rx, ry, false)
		g.sink.Post(snd.CmdAirExplosion)
	} else {
		g.addScore(TargetRocketGround.Points())
		g.spawnExplosion(rx, ry, true)
		g.sink.Post(snd.CmdGroundExplosion)
	}
	g.kills++
}

// killFuel destroys a fuel tank: award points and post the hit sound now; the
// actual fuel REFILL is an M4 effect.
func (g *Game) killFuel(fl *fuel) {
	fl.alive = false
	g.addScore(TargetFuel.Points())
	g.spawnExplosion(fl.worldX-g.cameraX, fl.y, true)
	g.sink.Post(snd.CmdFuelHit)
	// TODO(M4): apply fuel refill to the (not-yet-existing) fuel gauge here.
	g.kills++
}

// spawnExplosion queues a burst animation at screen (x,y); no-op if the frames
// for that kind are not loaded.
func (g *Game) spawnExplosion(x, y int, ground bool) {
	frames := g.sprExplAir
	if ground {
		frames = g.sprExplGround
	}
	if len(frames) == 0 {
		return
	}
	g.explosions = append(g.explosions, explosion{x: x, y: y, ground: ground, timer: explFrameTicks})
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

// shipHitRocket reports whether the ship's bounding box overlaps any live rocket
// (idle or in flight) — either is lethal on contact (§6.2, task 6).
func (g *Game) shipHitRocket() bool {
	px, py := g.ShipPx()
	for i := range g.rockets {
		r := &g.rockets[i]
		if !r.alive {
			continue
		}
		if aabb(px, py, g.shipW, g.shipH, r.worldX-g.cameraX, fxPx(r.y), r.w, r.h) {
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
	g.explosions = compactExplosions(g.explosions, len(g.sprExplAir), len(g.sprExplGround))
}

// clearCombat drops all live combat state (used on respawn/reset so nothing
// carries across a life or a fresh game).
func (g *Game) clearCombat() {
	g.rockets = g.rockets[:0]
	g.fuels = g.fuels[:0]
	g.lasers = g.lasers[:0]
	g.bombs = g.bombs[:0]
	g.explosions = g.explosions[:0]
	g.nextSpawn = 0
}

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

func compactExplosions(s []explosion, air, ground int) []explosion {
	n := 0
	for _, e := range s {
		max := air
		if e.ground {
			max = ground
		}
		if e.frame < max {
			s[n] = e
			n++
		}
	}
	return s[:n]
}
