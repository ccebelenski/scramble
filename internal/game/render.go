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
	g.drawShip(f)
	g.drawHUD(f)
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
	return []string{
		fmt.Sprintf("TICK %d STATE %s", g.tick, g.state),
		fmt.Sprintf("SHIP %d,%d WX %d CAM %d", fxPx(g.shipX), fxPx(g.shipY), g.ShipWorldX(), g.cameraX),
		fmt.Sprintf("HOLD %s LIVES %d SCORE %d", g.hold.String(), g.lives, g.score),
	}
}

// StateSummary is a one-line-per-field textual dump of the whole game state, for
// the headless spot-check tool (DESIGN.md §8: state summary to stdout).
func (g *Game) StateSummary() string {
	px, py := g.ShipPx()
	return fmt.Sprintf(
		"tick=%d state=%s lives=%d score=%d camera_x=%d ship_px=%d,%d ship_world_x=%d held=%s",
		g.tick, g.state, g.lives, g.score, g.cameraX, px, py, g.ShipWorldX(), g.hold.String(),
	)
}
