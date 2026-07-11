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
	f.Fill(skyColor)
	g.drawStars(f)
	g.drawTerrain(f)
	g.drawFuels(f)
	g.drawRockets(f)
	g.drawBombs(f)
	g.drawLasers(f)
	g.drawShip(f)
	g.drawExplosions(f) // bursts on top so kills read clearly
	g.drawHUD(f)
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
		frames := g.sprExplAir
		if e.ground {
			frames = g.sprExplGround
		}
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

// drawHUD draws the persistent HUD strip: score placeholder, lives, and a static
// fuel gauge (fuel is M4) — the arcade layout from NOTES.md §6.
func (g *Game) drawHUD(f *gfx.Frame) {
	gfx.DrawText(f, 4, 2, "1UP", gfx.Cyan)
	gfx.DrawText(f, 80, 2, "HIGH SCORE", gfx.Cyan)
	gfx.DrawText(f, 4, 9, fmt.Sprintf("%06d", g.score), gfx.Yellow)
	gfx.DrawText(f, 96, 9, "020000", gfx.Yellow)

	// Lives counter, top-right.
	gfx.DrawText(f, gfx.PlayW-56, 2, fmt.Sprintf("LIVES %d", g.lives), gfx.LavenderWhite)

	// Big centered banner for the terminal states.
	switch g.state {
	case StateGameOver:
		msg := "GAME OVER"
		gfx.DrawText(f, (gfx.PlayW-gfx.TextWidth(msg))/2, gfx.PlayH/2-2, msg, gfx.BrightRed)
	}

	// Static fuel gauge along the bottom (NOTES.md §6).
	gfx.DrawText(f, 4, gfx.PlayH-9, "FUEL", gfx.Yellow)
	f.FillRect(40, gfx.PlayH-9, 140, gfx.FontH, gfx.OrangeRed)
	f.FillRect(40, gfx.PlayH-9, 120, gfx.FontH, gfx.Blue)
}

// DebugLines returns the overlay text lines describing the feel-critical hold state
// and recent sound activity — used by cmd/scramble's toggleable overlay and the
// headless summary (DESIGN.md §8: overlay shows hold-state + recent sound cmds).
func (g *Game) DebugLines() []string {
	nl, nb, nr, nf, ne := g.Counts()
	return []string{
		fmt.Sprintf("TICK %d STATE %s", g.tick, g.state),
		fmt.Sprintf("SHIP %d,%d WX %d CAM %d", fxPx(g.shipX), fxPx(g.shipY), g.ShipWorldX(), g.cameraX),
		fmt.Sprintf("HOLD %s LIVES %d SCORE %d KILLS %d", g.hold.String(), g.lives, g.score, g.kills),
		fmt.Sprintf("LZR %d BMB %d RKT %d FUEL %d EXP %d", nl, nb, nr, nf, ne),
	}
}

// StateSummary is a one-line-per-field textual dump of the whole game state, for
// the headless spot-check tool (DESIGN.md §8: state summary to stdout).
func (g *Game) StateSummary() string {
	px, py := g.ShipPx()
	nl, nb, nr, nf, ne := g.Counts()
	return fmt.Sprintf(
		"tick=%d state=%s lives=%d score=%d kills=%d camera_x=%d ship_px=%d,%d ship_world_x=%d held=%s "+
			"lasers=%d bombs=%d rockets=%d fuels=%d explosions=%d",
		g.tick, g.state, g.lives, g.score, g.kills, g.cameraX, px, py, g.ShipWorldX(), g.hold.String(),
		nl, nb, nr, nf, ne,
	)
}
