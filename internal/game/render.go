package game

import (
	"fmt"

	"github.com/ccebelenski/scramble/internal/gfx"
)

// starColors are the sparse multicoloured specks of the arcade starfield (every
// owner screenshot shows yellow/red/green/cyan flecks on a true-black sky, not the
// old solid-white dots on navy). Selected deterministically per star.
var starColors = [4]uint8{gfx.Yellow, gfx.BrightRed, gfx.Green, gfx.Cyan}

// Draw renders the whole playfield for the current state into f: sky + starfield,
// terrain from the height map, the ship sprite, and the base HUD. The live
// debug/FPS overlay (if any) is drawn on top by the caller. Allocation-free.
func (g *Game) Draw(f *gfx.Frame) {
	g.DrawPlayfield(f)
	g.drawHUD(f)
}

// DrawPlayfield renders everything except the HUD: sky, starfield, terrain,
// entities, projectiles, the ship and explosions. The HUD is split out so the
// presentation layer can draw it POST-downscale at 1:1 for cell-sharp text at
// 2:1/3:1 (DESIGN.md §4.1 revised; the HUDState/DrawHUDBuf path in hud.go). The
// native golden/headless renderer still uses Draw (playfield + HUD together).
func (g *Game) DrawPlayfield(f *gfx.Frame) {
	f.Fill(gfx.Black) // true-black sky everywhere (owner screenshots; was navy)
	g.drawStars(f)
	g.drawTerrain(f)
	g.drawFuels(f)
	g.drawMysteries(f)
	g.drawBases(f)
	g.drawRockets(f)
	g.drawUFOs(f)
	g.drawFireballs(f)
	g.drawBombs(f)
	g.drawLasers(f)
	g.drawShip(f)
	g.drawExplosions(f)  // bursts on top so kills read clearly
	g.drawScorePops(f)   // floating mystery-score numbers on top of all art
}

// drawUFOs blits each live saucer at its weaving screen position.
func (g *Game) drawUFOs(f *gfx.Frame) {
	if g.sprUFO == nil {
		return
	}
	for i := range g.ufos {
		u := &g.ufos[i]
		if u.alive {
			gfx.Blit(f, g.sprUFO, u.worldX-g.cameraX, u.screenY())
		}
	}
}

// drawFireballs blits each live fireball, animating its spin frames.
func (g *Game) drawFireballs(f *gfx.Frame) {
	if len(g.sprFireball) == 0 {
		return
	}
	spr := g.sprFireball[int(g.tick/fireballAnimDiv)%len(g.sprFireball)]
	for i := range g.fireballs {
		fb := &g.fireballs[i]
		if fb.alive {
			gfx.Blit(f, spr, fb.x, fb.y)
		}
	}
}

// drawBases blits the live Main Base target on its ledge.
func (g *Game) drawBases(f *gfx.Frame) {
	if g.sprBase == nil {
		return
	}
	for i := range g.bases {
		b := &g.bases[i]
		if b.alive {
			gfx.Blit(f, g.sprBase, b.worldX-g.cameraX, b.y)
		}
	}
}

// drawFuels blits each live fuel tank at its scrolled screen position.
func (g *Game) drawFuels(f *gfx.Frame) {
	if g.sprFuel == nil {
		return
	}
	for i := range g.fuels {
		fl := &g.fuels[i]
		if fl.alive {
			gfx.Blit(f, g.sprFuel, fl.worldX-g.cameraX, fl.y)
		}
	}
}

// drawMysteries blits each live mystery ground target at its scrolled position.
func (g *Game) drawMysteries(f *gfx.Frame) {
	if g.sprMystery == nil {
		return
	}
	for i := range g.mysteries {
		m := &g.mysteries[i]
		if m.alive {
			gfx.Blit(f, g.sprMystery, m.worldX-g.cameraX, m.y)
		}
	}
}

// drawScorePops blits the floating 100/200/300 score sprites left behind by a
// destroyed mystery target (stage_area1_owner.jpg).
func (g *Game) drawScorePops(f *gfx.Frame) {
	for i := range g.scorePops {
		p := &g.scorePops[i]
		idx := p.value/100 - 1
		if idx < 0 || idx >= len(g.sprScore) || g.sprScore[idx] == nil {
			continue
		}
		spr := g.sprScore[idx]
		gfx.Blit(f, spr, p.x-spr.W/2, p.y)
	}
}

// drawRockets blits each live rocket: the idle sprite on the ground, or an
// animated launching frame once it has fired.
func (g *Game) drawRockets(f *gfx.Frame) {
	for i := range g.rockets {
		r := &g.rockets[i]
		if !r.alive {
			continue
		}
		spr := g.sprRocket
		if r.launched && len(g.sprRocketFly) > 0 {
			spr = g.sprRocketFly[int(g.tick/rocketAnimDiv)%len(g.sprRocketFly)]
		}
		if spr != nil {
			gfx.Blit(f, spr, r.worldX-g.cameraX, fxPx(r.y))
		}
	}
}

// drawBombs blits each live bomb along its arc.
func (g *Game) drawBombs(f *gfx.Frame) {
	if g.sprBomb == nil {
		return
	}
	for i := range g.bombs {
		b := &g.bombs[i]
		if b.alive {
			gfx.Blit(f, g.sprBomb, fxPx(b.x), fxPx(b.y))
		}
	}
}

// drawLasers blits each live laser streak.
func (g *Game) drawLasers(f *gfx.Frame) {
	if g.sprLaser == nil {
		return
	}
	for i := range g.lasers {
		l := &g.lasers[i]
		if l.alive {
			gfx.Blit(f, g.sprLaser, l.x, l.y)
		}
	}
}

// drawExplosions blits the current animation frame of each active burst.
func (g *Game) drawExplosions(f *gfx.Frame) {
	for i := range g.explosions {
		e := &g.explosions[i]
		frames := g.explFrames(e.kind)
		if e.frame < len(frames) {
			gfx.Blit(f, frames[e.frame], e.x, e.y)
		}
	}
}

// drawStars scatters a deterministic starfield that parallax-scrolls slowly with
// the camera (half scroll rate), so motion is visible even over flat terrain.
func (g *Game) drawStars(f *gfx.Frame) {
	for i := 0; i < 44; i++ {
		wx := (i*79 + 11) - g.cameraX/2
		sx := ((wx % gfx.PlayW) + gfx.PlayW) % gfx.PlayW
		sy := (i*53 + 7) % (gfx.PlayH - 60)
		f.Set(sx, sy, starColors[(i*7)&3])
	}
}

// drawTerrain fills each screen column from the height map, painting floor and
// ceiling with the per-WORLD-column section appearance (solid+rim for §1-3, brick
// PatternTile for §4-6; appearance.go). Appearance is resolved per column so it
// flips exactly at a section boundary as the world scrolls past.
func (g *Game) drawTerrain(f *gfx.Frame) {
	for sx := 0; sx < gfx.PlayW; sx++ {
		wx := g.cameraX + sx
		floorY, ceilY := g.terrain.ColumnAt(wx)
		look := g.appearanceAt(wx)
		if ceilY > 0 {
			for y := 0; y < ceilY && y < gfx.PlayH; y++ {
				f.Set(sx, y, look.ceilPixel(wx, y, ceilY))
			}
		}
		for y := floorY; y < gfx.PlayH; y++ {
			f.Set(sx, y, look.floorPixel(wx, y, floorY))
		}
	}
}

// appearanceAt resolves the terrain look for a world column: the mission maps the
// column to its section's appearance; a lone -stage test uses that stage's own
// meta appearance; the bare generator falls back to the mountain look.
func (g *Game) appearanceAt(wx int) *terrainLook {
	key := "mountain"
	if g.mission != nil {
		key = g.mission.AppearanceAt(wx)
	} else if st, ok := g.terrain.(*Stage); ok && st.appKey != "" {
		key = st.appKey
	}
	return lookFor(key)
}

// shipAnimDiv: ticks per exhaust-flicker frame (arcade plume shimmers fast).
const shipAnimDiv = 3

// drawShip blits the ship sprite, blinking it during the death freeze.
func (g *Game) drawShip(f *gfx.Frame) {
	if g.state == StateGameOver {
		return
	}
	if g.state == StateDying && (g.stateTimer/6)%2 == 0 {
		return // blink off
	}
	px, py := g.ShipPx()
	spr := g.ship
	if len(g.shipAnim) > 0 {
		spr = g.shipAnim[int(g.tick/shipAnimDiv)%len(g.shipAnim)]
	}
	gfx.Blit(f, spr, px, py)
}

// DebugLines returns the overlay text lines describing the feel-critical hold state
// and recent sound activity — used by cmd/scramble's toggleable overlay and the
// headless summary (DESIGN.md §8: overlay shows hold-state + recent sound cmds).
func (g *Game) DebugLines() []string {
	nl, nb, nr, nf, ne := g.Counts()
	nu, nfb, nbase := g.EnemyCounts()
	sec := fmt.Sprintf("%d", g.section+1)
	if name := g.SectionName(); name != "" {
		sec = fmt.Sprintf("%d %s", g.section+1, name)
	}
	return []string{
		fmt.Sprintf("TICK %d STATE %s", g.tick, g.state),
		fmt.Sprintf("SEC %s LOOP %d CAM %d", sec, g.loop, g.cameraX),
		fmt.Sprintf("SHIP %d,%d WX %d", fxPx(g.shipX), fxPx(g.shipY), g.ShipWorldX()),
		fmt.Sprintf("FUEL %d/%d%s", g.fuelLevel, FuelMax, fuelTag(g.outOfFuel, g.alarmOn)),
		fmt.Sprintf("HOLD %s LIVES %d SCORE %d KILLS %d", g.hold.String(), g.lives, g.score, g.kills),
		fmt.Sprintf("LZR %d BMB %d RKT %d FTK %d UFO %d FBL %d BAS %d EXP %d",
			nl, nb, nr, nf, nu, nfb, nbase, ne),
	}
}

// fuelTag annotates the fuel debug line with the alarm/empty state.
func fuelTag(empty, alarm bool) string {
	switch {
	case empty:
		return " EMPTY"
	case alarm:
		return " LOW"
	default:
		return ""
	}
}

// StateSummary is a one-line-per-field textual dump of the whole game state, for
// the headless spot-check tool (DESIGN.md §8: state summary to stdout).
func (g *Game) StateSummary() string {
	px, py := g.ShipPx()
	nl, nb, nr, nf, ne := g.Counts()
	nu, nfb, nbase := g.EnemyCounts()
	return fmt.Sprintf(
		"tick=%d state=%s section=%d loop=%d fuel=%d/%d lives=%d score=%d kills=%d camera_x=%d "+
			"ship_px=%d,%d ship_world_x=%d held=%s "+
			"lasers=%d bombs=%d rockets=%d fuels=%d ufos=%d fireballs=%d bases=%d explosions=%d",
		g.tick, g.state, g.section+1, g.loop, g.fuelLevel, FuelMax, g.lives, g.score, g.kills, g.cameraX,
		px, py, g.ShipWorldX(), g.hold.String(),
		nl, nb, nr, nf, nu, nfb, nbase, ne,
	)
}
