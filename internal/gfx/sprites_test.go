package gfx

import (
	"os"
	"path/filepath"
	"testing"
)

// wantSpriteDims lists every committed sprite in assets/sprites and its expected
// pixel dimensions (DESIGN.md §6.3, hand-transcribed from assets/reference). The
// test loads each through the real loader and asserts the grid size, and also
// asserts there is exactly one table entry per file on disk (so adding a .spr
// without a dimension here — or deleting one — fails the build).
var wantSpriteDims = map[string][2]int{
	// Player jet: two thrust-flicker frames + a single-name alias for MockScene.
	"ship.0.spr": {32, 11},
	"ship.1.spr": {32, 11},
	"ship.2.spr": {32, 11},
	"ship.3.spr": {32, 11},
	"ship.spr":   {32, 11},
	// Ground rocket: idle + two launching frames.
	"rocket.spr":       {16, 16},
	"rocket_fly.0.spr": {16, 16},
	"rocket_fly.1.spr": {16, 16},
	// Fuel tank.
	"fuel.spr": {16, 16},
	// UFO/saucer + spinning-star death burst.
	"ufo.spr":         {16, 10},
	"ufo_burst.0.spr": {13, 11},
	"ufo_burst.1.spr": {13, 11},
	// Fireball (area 3), two spin frames.
	"fireball.0.spr": {10, 9},
	"fireball.1.spr": {10, 9},
	// Projectiles.
	"bomb.spr":    {4, 4},
	"laser.spr":   {6, 3},
	"missile.spr": {12, 3},
	// Air explosion (4 frames) and ground/terrain explosion (3 frames).
	"explode_air.0.spr":    {16, 16},
	"explode_air.1.spr":    {16, 16},
	"explode_air.2.spr":    {16, 16},
	"explode_air.3.spr":    {16, 16},
	"explode_ground.0.spr": {16, 16},
	"explode_ground.1.spr": {16, 16},
	"explode_ground.2.spr": {16, 16},
	// Main Base target (green/yellow dome), mystery ground target, score popups.
	"base.spr":      {14, 9},
	"mystery.spr":   {12, 8},
	"score_100.spr": {11, 5},
	"score_200.spr": {11, 5},
	"score_300.spr": {11, 5},
	// Terrain tile.
	"terrain.spr": {8, 8},
}

func TestAllSpritesLoadWithExpectedDims(t *testing.T) {
	dir := spritesDir(t)
	matches, err := filepath.Glob(filepath.Join(dir, "*.spr"))
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	if len(matches) == 0 {
		t.Fatalf("no .spr files found in %s", dir)
	}

	seen := make(map[string]bool, len(matches))
	for _, p := range matches {
		name := filepath.Base(p)
		seen[name] = true
		want, ok := wantSpriteDims[name]
		if !ok {
			t.Errorf("%s: no expected-dimension entry (add it to wantSpriteDims)", name)
			continue
		}
		s, err := LoadSprite(p, DefaultLegend)
		if err != nil {
			t.Errorf("LoadSprite(%s): %v", name, err)
			continue
		}
		if s.W != want[0] || s.H != want[1] {
			t.Errorf("%s: dims = %dx%d, want %dx%d", name, s.W, s.H, want[0], want[1])
		}
		if len(s.Pix) != s.W*s.H {
			t.Errorf("%s: Pix len %d != W*H %d", name, len(s.Pix), s.W*s.H)
		}
	}
	for name := range wantSpriteDims {
		if !seen[name] {
			t.Errorf("wantSpriteDims lists %s but it is missing from %s", name, dir)
		}
	}
}

// TestSpriteFramesLoad exercises the multi-frame loader for each animation set.
func TestSpriteFramesLoad(t *testing.T) {
	dir := spritesDir(t)
	cases := []struct {
		name  string
		count int
	}{
		{"ship", 4},
		{"rocket_fly", 2},
		{"ufo_burst", 2},
		{"fireball", 2},
		{"explode_air", 4},
		{"explode_ground", 3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			frames, err := LoadFrames(dir, c.name, DefaultLegend)
			if err != nil {
				t.Fatalf("LoadFrames(%s): %v", c.name, err)
			}
			if len(frames) != c.count {
				t.Fatalf("%s: got %d frames, want %d", c.name, len(frames), c.count)
			}
		})
	}
}

// TestSpritesUseOnlyRealPalette guards that every sprite pixel resolves to one of
// the 11 real (non-black-tail) palette entries (indices 0..10); the unused tail
// 11..31 must never appear in shipped art (NOTES.md §2).
func TestSpritesUseOnlyRealPalette(t *testing.T) {
	dir := spritesDir(t)
	matches, _ := filepath.Glob(filepath.Join(dir, "*.spr"))
	for _, p := range matches {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		s, err := ParseSprite(filepath.Base(p), data, DefaultLegend)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(p), err)
			continue
		}
		for _, idx := range s.Pix {
			if idx > 10 {
				t.Errorf("%s uses palette index %d outside the real 0..10 range",
					filepath.Base(p), idx)
				break
			}
		}
	}
}
