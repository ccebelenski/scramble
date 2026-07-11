// Package attract draws the title / score-table / pause screens for the game
// (DESIGN.md §8 M5). It renders the spirit of the arcade's attract mode
// (assets/reference/img/title_native_224x256.png + section0_scoretable.png,
// NOTES.md §5/§6) using the existing gfx palette and fonts plus the bold wordmark
// font in gfx.DrawBig. It knows nothing about game state or timers — the app
// package (internal/app) owns the attract state machine and just calls these draw
// functions with the current high score and a tick for blink/animation.
package attract

import (
	"fmt"

	"github.com/ccebelenski/scramble/internal/gfx"
)

// Screen selects which attract page to draw. The app state machine (internal/app)
// toggles between the two on a timer; ScreenTitle is 0 and ScreenScore is 1 so it
// can flip with `screen ^= 1`.
type Screen int

const (
	ScreenTitle Screen = iota // the SCRAMBLE marquee
	ScreenScore               // the SCORE TABLE
)

// String renders a Screen for logs/tests.
func (s Screen) String() string {
	if s == ScreenScore {
		return "SCORE"
	}
	return "TITLE"
}

// Art holds the enemy sprites shown beside their point values on the score-table
// screen. Any field may be nil (its row's icon is simply omitted).
type Art struct {
	Rocket    *gfx.Sprite // ground missile (50)
	RocketFly *gfx.Sprite // in-flight missile (80)
	UFO       *gfx.Sprite // saucer (100)
	Fuel      *gfx.Sprite // fuel tank (150)
	Base      *gfx.Sprite // Main Base (800)
}

// blink reports the on/off phase of a blinking element: on for half of each
// period-tick cycle. period is in ticks.
func blink(tick int64, period int64) bool {
	if period <= 0 {
		return true
	}
	return (tick/period)%2 == 0
}

// drawStars scatters a static deterministic starfield over the black backdrop,
// echoing the arcade attract screens (NOTES.md §6). Purely cosmetic.
func drawStars(f *gfx.Frame) {
	for i := 0; i < 64; i++ {
		x := (i*67 + 13) % gfx.PlayW
		y := (i*41 + 5) % gfx.PlayH
		f.Set(x, y, gfx.LavenderWhite)
	}
}

// drawHeader draws the shared top-of-screen score header (NOTES.md §6): 1UP /
// HIGH SCORE labels in cyan with the player score and the live high score below.
func drawHeader(f *gfx.Frame, score, high int) {
	gfx.DrawText(f, 4, 2, "1UP", gfx.Cyan)
	gfx.DrawText(f, 80, 2, "HIGH SCORE", gfx.Cyan)
	gfx.DrawText(f, 4, 9, fmt.Sprintf("%06d", score), gfx.Yellow)
	gfx.DrawText(f, 96, 9, fmt.Sprintf("%06d", high), gfx.Yellow)
}

// centerText draws s horizontally centred at row y in the built-in font.
func centerText(f *gfx.Frame, s string, y int, idx uint8) {
	gfx.DrawText(f, (gfx.PlayW-gfx.TextWidth(s))/2, y, s, idx)
}

// centerScaled draws s horizontally centred at row y using the scaled font.
func centerScaled(f *gfx.Frame, s string, y int, idx uint8, scale int) {
	gfx.DrawTextScaled(f, (gfx.PlayW-gfx.ScaledTextWidth(s, scale))/2, y, s, idx, scale)
}

// centerBig draws s horizontally centred at row y using the bold wordmark font.
func centerBig(f *gfx.Frame, s string, y int, idx uint8) {
	gfx.DrawBig(f, (gfx.PlayW-gfx.BigTextWidth(s))/2, y, s, idx)
}

// DrawTitle renders the title screen: the SCRAMBLE marquee, the arcade tagline, a
// homage credit line, and a blinking start prompt (our "start" is any fire key).
func DrawTitle(f *gfx.Frame, high int, tick int64) {
	f.Fill(gfx.Black)
	drawStars(f)
	drawHeader(f, 0, high)

	// Marquee: bold SCRAMBLE wordmark in cyan (arcade title colour, NOTES.md §2),
	// flanked by dashes in the small font for the "- SCRAMBLE -" flavour.
	centerBig(f, "SCRAMBLE", 70, gfx.Cyan)
	centerText(f, "-  T E R M I N A L  -", 92, gfx.OrangeRed)

	// Tagline (bright red, as on the arcade attract screen, NOTES.md §6).
	centerText(f, "HOW FAR CAN YOU INVADE", 128, gfx.BrightRed)
	centerText(f, "OUR SCRAMBLE SYSTEM ?", 140, gfx.BrightRed)

	// Blinking start prompt: our start is any fire key (z laser / x bomb).
	if blink(tick, 30) {
		centerText(f, "PUSH FIRE TO START", 176, gfx.LavenderWhite)
	}
	centerText(f, "FIRE  Z LASER   X BOMB", 190, gfx.Cyan)

	// Homage credit (clean-room clone; DESIGN.md §10).
	centerText(f, "SCRAMBLE (C) KONAMI 1981", 224, gfx.LavenderWhite)
	centerText(f, "A TERMINAL CLONE", 236, gfx.Purple)
}

// scoreRow is one line of the score table: an enemy sprite icon and its value.
type scoreRow struct {
	spr    *gfx.Sprite
	points string
}

// DrawScoreTable renders the rotating SCORE TABLE attract screen: each enemy icon
// beside its point value (NOTES.md §5), matching section0_scoretable.png.
func DrawScoreTable(f *gfx.Frame, art Art, high int, tick int64) {
	f.Fill(gfx.Black)
	drawStars(f)
	drawHeader(f, 0, high)

	centerScaled(f, "SCORE TABLE", 40, gfx.Yellow, 2)

	rows := []scoreRow{
		{art.Rocket, "50 PTS"},
		{art.RocketFly, "80 PTS"},
		{art.UFO, "100 PTS"},
		{art.Fuel, "150 PTS"},
		{art.Base, "800 PTS"},
	}
	const iconX, textX = 64, 108
	y := 74
	for _, r := range rows {
		if r.spr != nil {
			// Vertically centre the (up to 16px) icon against the 5px text row.
			gfx.Blit(f, r.spr, iconX, y-(r.spr.H-gfx.FontH)/2)
		}
		gfx.DrawText(f, textX, y, ". . .  "+r.points, gfx.Yellow)
		y += 28
	}

	if blink(tick, 30) {
		centerText(f, "PUSH FIRE TO START", 224, gfx.LavenderWhite)
	}
	centerText(f, "SCRAMBLE (C) KONAMI 1981", 240, gfx.Purple)
}

// DrawPauseOverlay dims the already-drawn game frame with a black stipple and
// prints a centred PAUSED label plus a resume hint (DESIGN.md §8: "dimmed/
// labelled overlay"). The caller draws the game first, then this on top; on
// unpause the app forces a full redraw (term.Renderer.Invalidate) to clear it.
func DrawPauseOverlay(f *gfx.Frame) {
	// Stipple every other pixel to black -> a ~50% dim that reads as "paused"
	// without an alpha channel (the framebuffer is palette indices).
	for y := 0; y < gfx.PlayH; y++ {
		row := y * gfx.PlayW
		start := y & 1
		for x := start; x < gfx.PlayW; x += 2 {
			f.Pix[row+x] = gfx.Black
		}
	}

	const label = "PAUSED"
	lw := gfx.ScaledTextWidth(label, 3)
	lx := (gfx.PlayW - lw) / 2
	ly := gfx.PlayH/2 - 12
	// Solid black plate behind the label for legibility over the stipple.
	f.FillRect(lx-8, ly-6, lw+16, 3*gfx.FontH+12, gfx.Black)
	gfx.DrawTextScaled(f, lx, ly, label, gfx.Yellow, 3)
	centerText(f, "PRESS P TO RESUME", ly+3*gfx.FontH+6, gfx.Cyan)
}
