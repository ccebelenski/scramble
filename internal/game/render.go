package game

import (
	"fmt"

	"github.com/ccebelenski/scramble/internal/gfx"
)

// Terrain surface colours (area-1: magenta surface over purple shading, matching
// NOTES.md §2/§6 and the M1 mock scene). surfaceBand rows are magenta, the rest
// purple.
const (
	terrainSurface = gfx.Magenta
	terrainBody    = gfx.Purple
	surfaceBand    = 3
	skyColor       = gfx.DeepNavy
)

// Draw renders the whole playfield for the current state into f: sky + starfield,
// terrain from the height map, the ship sprite, and the base HUD. The live
// debug/FPS overlay (if any) is drawn on top by the caller. Allocation-free.
func (g *Game) Draw(f *gfx.Frame) {
	f.Fill(g.skyColor())
	g.drawStars(f)
	g.drawTerrain(f)
	g.drawFuels(f)
	g.drawBases(f)
	g.drawRockets(f)
	g.drawUFOs(f)
	g.drawFireballs(f)
	g.drawBombs(f)
	g.drawLasers(f)
	g.drawShip(f)
	g.drawExplosions(f) // bursts on top so kills read clearly
	g.drawHUD(f)
}

// skyColor picks the backdrop for the current section: the mountain sections use
// the deep-navy starfield; city/cave/base sections are black (NOTES.md §6).
func (g *Game) skyColor() uint8 {
	switch g.section {
	case 3, 4, 5: // CITY, CAVES, BASE
		return gfx.Black
	default:
		return skyColor
	}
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
	for i := 0; i < 48; i++ {
		wx := (i*79 + 11) - g.cameraX/2
		sx := ((wx % gfx.PlayW) + gfx.PlayW) % gfx.PlayW
		sy := (i*53 + 7) % (gfx.PlayH - 60)
		f.Set(sx, sy, gfx.LavenderWhite)
	}
}

// drawTerrain fills each screen column from the height map.
func (g *Game) drawTerrain(f *gfx.Frame) {
	for sx := 0; sx < gfx.PlayW; sx++ {
		floorY, ceilY := g.terrain.ColumnAt(g.cameraX + sx)
		if ceilY > 0 {
			for y := 0; y < ceilY && y < gfx.PlayH; y++ {
				idx := terrainSurface
				if y < ceilY-surfaceBand {
					idx = terrainBody
				}
				f.Set(sx, y, idx)
			}
		}
		for y := floorY; y < gfx.PlayH; y++ {
			idx := terrainSurface
			if y >= floorY+surfaceBand {
				idx = terrainBody
			}
			f.Set(sx, y, idx)
		}
	}
}

// drawShip blits the ship sprite, blinking it during the death freeze.
func (g *Game) drawShip(f *gfx.Frame) {
	if g.state == StateGameOver {
		return
	}
	if g.state == StateDying && (g.stateTimer/6)%2 == 0 {
		return // blink off
	}
	px, py := g.ShipPx()
	gfx.Blit(f, g.ship, px, py)
}

// sectionLabels are the six progress-strip cells (NOTES.md §6).
var sectionLabels = [6]string{"1ST", "2ND", "3RD", "4TH", "5TH", "BASE"}

// drawHUD draws the persistent HUD: score header, lives, the section-progress
// strip, the live fuel gauge, and the state banners (NOTES.md §6).
func (g *Game) drawHUD(f *gfx.Frame) {
	gfx.DrawText(f, 4, 2, "1UP", gfx.Cyan)
	gfx.DrawText(f, 80, 2, "HIGH SCORE", gfx.Cyan)
	gfx.DrawText(f, 4, 9, fmt.Sprintf("%06d", g.score), gfx.Yellow)
	gfx.DrawText(f, 96, 9, fmt.Sprintf("%06d", g.highScore), gfx.Yellow)

	// Lives counter, top-right.
	gfx.DrawText(f, gfx.PlayW-56, 2, fmt.Sprintf("LIVES %d", g.lives), gfx.LavenderWhite)

	g.drawSectionStrip(f)

	// Big centered banners for the terminal states.
	switch g.state {
	case StateGameOver:
		g.centerText(f, "GAME OVER", gfx.PlayH/2-2, gfx.BrightRed)
	case StateMissionComplete:
		g.centerText(f, "MISSION COMPLETE", gfx.PlayH/2-8, gfx.Yellow)
		g.centerText(f, fmt.Sprintf("LOOP %d", g.loop+2), gfx.PlayH/2, gfx.Cyan)
	}

	g.drawFuelGauge(f)
}

// drawSectionStrip renders the 1ST..BASE progress cells just below the header:
// sections up to and including the current one are lit (orange), the rest are
// unreached (purple) — NOTES.md §6. Only shown for a mission.
func (g *Game) drawSectionStrip(f *gfx.Frame) {
	if g.mission == nil {
		return
	}
	for i, lbl := range sectionLabels {
		x := 6 + i*36
		col := gfx.Purple
		if i <= g.section {
			col = gfx.OrangeRed
		}
		gfx.DrawText(f, x, 16, lbl, col)
	}
}

// drawFuelGauge draws the bottom fuel bar with the blue "remaining" block sized to
// the real gauge level; the FUEL label blinks red while the low-fuel alarm sounds
// (NOTES.md §6).
func (g *Game) drawFuelGauge(f *gfx.Frame) {
	label, lcol := "FUEL", gfx.Yellow
	if g.alarmOn && (g.tick/8)%2 == 0 {
		lcol = gfx.BrightRed // blink while low / empty
	}
	gfx.DrawText(f, 4, gfx.PlayH-9, label, lcol)

	const barX, barW = 40, 140
	f.FillRect(barX, gfx.PlayH-9, barW, gfx.FontH, gfx.OrangeRed)
	blue := g.fuelLevel * barW / FuelMax
	if blue < 0 {
		blue = 0
	} else if blue > barW {
		blue = barW
	}
	if blue > 0 {
		f.FillRect(barX, gfx.PlayH-9, blue, gfx.FontH, gfx.Blue)
	}
}

// centerText draws s horizontally centred at row y.
func (g *Game) centerText(f *gfx.Frame, s string, y int, idx uint8) {
	gfx.DrawText(f, (gfx.PlayW-gfx.TextWidth(s))/2, y, s, idx)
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
