package game

import (
	"fmt"

	"github.com/ccebelenski/scramble/internal/gfx"
)

// HUD rendering (NOTES.md §6; owner stage*_owner.png). The HUD is drawn into an
// arbitrary w×h indexed buffer so the SAME code paints it either into the native
// 224×256 frame (Game.Draw, for headless/golden) or into the DOWNSCALED buffer
// post-scale (cmd/scramble at 2:1/3:1) — the latter keeps HUD text cell-sharp
// (DESIGN.md §4.1 revised). All drawing is allocation-free.
//
// Band layout, measured from the buffer edges so it adapts to every scale:
//   - Top band  (~18px): 1UP + HIGH SCORE labels & values, the 1ST..BASE section
//     progress strip (reached = red, upcoming = purple, yellow borders).
//   - Bottom band (~14px): FUEL label + depleting orange/yellow gauge with a blue
//     empty-tail; spare-life ship marks (left) and completed-mission flags (right).
//   - Centre: GAME OVER / MISSION COMPLETE banners for the terminal states.

// HUDState is the flattened, render-only view of the game the HUD needs. The game
// builds it via HUDState(); the drawer never touches *Game so it is trivially
// reusable and testable.
type HUDState struct {
	Score, High int
	Lives       int
	FuelNum     int // fuel level (numerator)
	FuelDen     int // fuel max   (denominator)
	Section     int // 0-based current section; strip lights cells 0..Section
	NumSections int
	Loop        int // completed mission loops => completed-mission flags
	State       State
	AlarmBlink  bool  // FUEL label blinks red under the low-fuel alarm
	Tick        int64 // for blink phase
	HasMission  bool  // draw the section strip only for a real mission
}

// HUDState snapshots the current game into a HUDState for the HUD drawer.
func (g *Game) HUDState() HUDState {
	return HUDState{
		Score:       g.score,
		High:        g.highScore,
		Lives:       g.lives,
		FuelNum:     g.fuelLevel,
		FuelDen:     FuelMax,
		Section:     g.section,
		NumSections: g.NumSections(),
		Loop:        g.loop,
		State:       g.state,
		AlarmBlink:  g.alarmOn && (g.tick/8)%2 == 0,
		Tick:        g.tick,
		HasMission:  g.mission != nil,
	}
}

// sectionLabels are the six progress-strip cells (NOTES.md §6).
var sectionLabels = [6]string{"1ST", "2ND", "3RD", "4TH", "5TH", "BASE"}

// drawHUD paints the HUD into the native frame (Game.Draw path).
func (g *Game) drawHUD(f *gfx.Frame) {
	DrawHUDBuf(f.Pix, gfx.PlayW, gfx.PlayH, g.HUDState())
}

// DrawHUDBuf paints the whole HUD into a w×h indexed buffer for state st. Used both
// at native size (w,h = PlayW,PlayH) and on the downscaled buffer (post-scale).
func DrawHUDBuf(pix []uint8, w, h int, st HUDState) {
	drawHUDHeader(pix, w, h, st)
	if st.HasMission {
		drawHUDStrip(pix, w, h, st)
	}
	drawHUDFuel(pix, w, h, st)
	drawHUDLives(pix, w, h, st)
	drawHUDBanners(pix, w, h, st)
}

// drawHUDHeader draws 1UP / HIGH SCORE labels and the score/high values.
func drawHUDHeader(pix []uint8, w, h int, st HUDState) {
	gfx.DrawTextBuf(pix, w, h, 1, 0, "1UP", gfx.Cyan)
	// HIGH label + values on the second text row.
	high := fmt.Sprintf("%06d", st.High)
	score := fmt.Sprintf("%06d", st.Score)
	gfx.DrawTextBuf(pix, w, h, 1, 6, score, gfx.Yellow)
	hx := w - 1 - gfx.TextWidth(high)
	gfx.DrawTextBuf(pix, w, h, hx, 6, high, gfx.Yellow)
	lx := w - 1 - gfx.TextWidth("HIGH")
	gfx.DrawTextBuf(pix, w, h, lx, 0, "HIGH", gfx.Cyan)
}

// drawHUDStrip draws the 1ST..BASE progress strip: reached cells red, upcoming
// purple, each in a yellow-bordered box; labels appear when the cells are wide
// enough for the 3x5 font (narrow scales show colour boxes only).
func drawHUDStrip(pix []uint8, w, h int, st HUDState) {
	const y, boxH = 12, 6
	n := st.NumSections
	if n <= 0 {
		n = 6
	}
	cellW := w / n
	if cellW < 3 {
		return
	}
	for i := 0; i < n; i++ {
		x := i * cellW
		cw := cellW - 1
		fill := gfx.Purple
		if i <= st.Section {
			fill = gfx.BrightRed
		}
		// Yellow border box with the reached/upcoming fill inside.
		gfx.FillRectBuf(pix, w, h, x, y, cw, boxH, gfx.Yellow)
		gfx.FillRectBuf(pix, w, h, x+1, y+1, cw-2, boxH-2, fill)
		if i < len(sectionLabels) && cw >= gfx.TextWidth(sectionLabels[i])+2 {
			gfx.DrawTextBuf(pix, w, h, x+2, y+1, sectionLabels[i], gfx.Yellow)
		}
	}
}

// drawHUDFuel draws the FUEL label and the depleting gauge (orange/yellow stripes
// for the filled portion, blue tail for the empty portion), blinking the label red
// while the low-fuel alarm sounds.
func drawHUDFuel(pix []uint8, w, h int, st HUDState) {
	y := h - 13
	lcol := gfx.Yellow
	if st.AlarmBlink {
		lcol = gfx.BrightRed
	}
	gfx.DrawTextBuf(pix, w, h, 1, y, "FUEL", lcol)
	barX := 2 + gfx.TextWidth("FUEL") + 2
	barW := w - 1 - barX
	if barW < 4 {
		return
	}
	const barH = 5
	// Empty background first (blue tail shows wherever not overpainted).
	gfx.FillRectBuf(pix, w, h, barX, y, barW, barH, gfx.Blue)
	filled := 0
	if st.FuelDen > 0 {
		filled = st.FuelNum * barW / st.FuelDen
	}
	if filled < 0 {
		filled = 0
	} else if filled > barW {
		filled = barW
	}
	// Filled portion: orange base with yellow tick stripes every other 2px column.
	gfx.FillRectBuf(pix, w, h, barX, y, filled, barH, gfx.OrangeRed)
	for x := barX; x < barX+filled; x++ {
		if ((x - barX) & 3) < 2 {
			gfx.SetBuf(pix, w, h, x, y, gfx.Yellow)
			gfx.SetBuf(pix, w, h, x, y+barH-1, gfx.Yellow)
		}
	}
}

// drawHUDLives draws spare-life ship marks at the bottom-left and one flag per
// completed mission loop at the bottom-right (NOTES.md §4/§6).
func drawHUDLives(pix []uint8, w, h int, st HUDState) {
	y := h - 6
	// Spare ships (lives-1, the current life is in play), small right-pointing marks.
	spare := st.Lives - 1
	if spare > 6 {
		spare = 6
	}
	for i := 0; i < spare; i++ {
		drawShipMark(pix, w, h, 2+i*8, y, gfx.LavenderWhite)
	}
	// Completed-mission flags at the right.
	flags := st.Loop
	if flags > 6 {
		flags = 6
	}
	for i := 0; i < flags; i++ {
		drawFlagMark(pix, w, h, w-6-i*8, y, gfx.BrightRed)
	}
}

// drawShipMark draws a tiny 6x5 right-pointing ship glyph.
func drawShipMark(pix []uint8, w, h, x, y int, idx uint8) {
	rows := [5]uint8{0b000100, 0b011110, 0b111111, 0b011110, 0b000100}
	for gy := 0; gy < 5; gy++ {
		bits := rows[gy]
		for gx := 0; gx < 6; gx++ {
			if bits&(1<<(5-gx)) != 0 {
				gfx.SetBuf(pix, w, h, x+gx, y+gy, idx)
			}
		}
	}
}

// drawFlagMark draws a tiny 5x5 pennant.
func drawFlagMark(pix []uint8, w, h, x, y int, idx uint8) {
	rows := [5]uint8{0b11110, 0b11100, 0b11000, 0b10000, 0b10000}
	for gy := 0; gy < 5; gy++ {
		bits := rows[gy]
		for gx := 0; gx < 5; gx++ {
			if bits&(1<<(4-gx)) != 0 {
				c := idx
				if gy < 3 && (gx+gy)&1 == 0 {
					c = gfx.LavenderWhite // red/white checkered pennant
				}
				gfx.SetBuf(pix, w, h, x+gx, y+gy, c)
			}
		}
	}
}

// drawHUDBanners draws the centred terminal-state banners.
func drawHUDBanners(pix []uint8, w, h int, st HUDState) {
	switch st.State {
	case StateGameOver:
		centerBuf(pix, w, h, "GAME OVER", h/2-2, gfx.BrightRed)
	case StateMissionComplete:
		centerBuf(pix, w, h, "MISSION COMPLETE", h/2-8, gfx.Yellow)
		centerBuf(pix, w, h, fmt.Sprintf("LOOP %d", st.Loop+2), h/2, gfx.Cyan)
	}
}

// centerBuf draws s horizontally centred at row y in the w×h buffer.
func centerBuf(pix []uint8, w, h int, s string, y int, idx uint8) {
	gfx.DrawTextBuf(pix, w, h, (w-gfx.TextWidth(s))/2, y, s, idx)
}
