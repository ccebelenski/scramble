package gfx

import "fmt"

// MockScene composes the deterministic static "mock Scramble frame" used by the
// M1 golden test, cmd/framedump, and as the demo background (DESIGN.md §8: a
// static composed frame with a terrain strip, a few sprites, and a HUD row). It
// approximates an area-1 (Mountains) screen per assets/reference/NOTES.md §6:
// deep-navy starfield, magenta/purple mountain terrain, cyan HUD header, yellow
// score, a fuel gauge along the bottom.
//
// It is intentionally free of any time/randomness so its hash is stable. It loads
// the placeholder sprites from spritesDir; a missing/invalid sprite is a hard
// error so the golden test catches asset breakage. The live FPS/input overlay in
// the demo is drawn on top of this by the caller, not here.
func MockScene(spritesDir string) (*Frame, error) {
	f := NewFrame()

	// --- Sky: deep-navy starfield (mountain sections use #000056, NOTES.md §6).
	f.Fill(DeepNavy)
	for i := 0; i < 40; i++ {
		x := (i*97 + 13) % PlayW
		y := (i*53 + 7) % 150
		f.Set(x, y, LavenderWhite)
	}

	// --- Terrain: a jagged magenta floor (section-1 dominant colour) with purple
	// shading beneath, plus a ceiling outcrop, from a deterministic height ripple.
	baseFloor := PlayH - 40
	for x := 0; x < PlayW; x++ {
		h := ((x/8)%3)*4 + ((x / 24) % 2 * 6)
		top := baseFloor - h
		for y := top; y < PlayH; y++ {
			idx := Magenta
			if y >= top+3 {
				idx = Purple
			}
			f.Set(x, y, idx)
		}
	}
	f.FillRect(150, 0, 40, 14, Purple)
	f.FillRect(158, 14, 24, 6, Magenta)

	// --- Sprites (placeholders for now), loaded from disk.
	load := func(name string) (*Sprite, error) {
		return LoadSprite(spritesDir+"/"+name, DefaultLegend)
	}
	ship, err := load("ship.spr")
	if err != nil {
		return nil, fmt.Errorf("mock scene: %w", err)
	}
	rocket, err := load("rocket.spr")
	if err != nil {
		return nil, fmt.Errorf("mock scene: %w", err)
	}
	fuel, err := load("fuel.spr")
	if err != nil {
		return nil, fmt.Errorf("mock scene: %w", err)
	}

	Blit(f, ship, 40, 96)
	Blit(f, rocket, 128, baseFloor-rocket.H)
	Blit(f, fuel, 190, baseFloor-fuel.H)

	// --- HUD (NOTES.md §6): cyan header labels, yellow score, a fuel gauge with an
	// orange-red bar and a blue "remaining" block at the bottom.
	DrawText(f, 4, 2, "1UP", Cyan)
	DrawText(f, 80, 2, "HIGH SCORE", Cyan)
	DrawText(f, 4, 9, "001250", Yellow)
	DrawText(f, 96, 9, "020000", Yellow)

	DrawText(f, 4, PlayH-9, "FUEL", Yellow)
	f.FillRect(40, PlayH-9, 140, FontH, OrangeRed) // gauge bar
	f.FillRect(40, PlayH-9, 90, FontH, Blue)       // remaining (blue block)

	return f, nil
}
