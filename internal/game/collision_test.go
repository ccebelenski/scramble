package game

import (
	"testing"

	"github.com/ccebelenski/scramble/internal/gfx"
)

// testSprite builds a solid w x h sprite (pixel values are irrelevant to the
// height-map collision, which uses the bounding box — only W/H matter).
func testSprite(w, h int) *gfx.Sprite {
	pix := make([]uint8, w*h)
	for i := range pix {
		pix[i] = gfx.LavenderWhite
	}
	return &gfx.Sprite{W: w, H: h, Pix: pix}
}

// flatTerrain is a constant floor/ceiling used by collision tests.
type flatTerrain struct{ floor, ceil int }

func (f flatTerrain) ColumnAt(int) (int, int) { return f.floor, f.ceil }

// stepTerrain drops the floor higher (smaller y) for columns >= step, so a ship
// spanning the boundary collides only via its right-hand columns.
type stepTerrain struct {
	step    int
	loFloor int // floor for x < step
	hiFloor int // floor for x >= step (higher = smaller y)
}

func (s stepTerrain) ColumnAt(x int) (int, int) {
	if x >= s.step {
		return s.hiFloor, 0
	}
	return s.loFloor, 0
}

// newTestGame builds a game over the given terrain with an 8x4 ship and no sound.
func newTestGame(terr Terrain) *Game {
	return New(Config{Terrain: terr, Ship: testSprite(8, 4)})
}

func TestCollisionFloor(t *testing.T) {
	g := newTestGame(flatTerrain{floor: 100, ceil: 0})
	g.cameraX = 0
	g.shipX = toFx(10)

	// Ship bottom row = y + H - 1 = y + 3. Collides when y+3 >= floor (100) => y>=97.
	cases := []struct {
		y    int
		want bool
	}{
		{90, false}, // bottom 93 < 100
		{96, false}, // bottom 99 < 100
		{97, true},  // bottom 100 == floor
		{110, true},
	}
	for _, c := range cases {
		g.shipY = toFx(c.y)
		if got := g.terrainCollision(); got != c.want {
			t.Errorf("floor collision at y=%d: got %v, want %v", c.y, got, c.want)
		}
	}
}

func TestCollisionCeiling(t *testing.T) {
	// Ceiling occupies rows [0, ceil). No floor (floor at PlayH => unreachable).
	g := newTestGame(flatTerrain{floor: gfx.PlayH, ceil: 20})
	g.cameraX = 0
	g.shipX = toFx(10)

	cases := []struct {
		y    int
		want bool
	}{
		{20, false}, // top 20 not < 20
		{19, true},  // top 19 < 20
		{0, true},
	}
	for _, c := range cases {
		g.shipY = toFx(c.y)
		if got := g.terrainCollision(); got != c.want {
			t.Errorf("ceiling collision at y=%d: got %v, want %v", c.y, got, c.want)
		}
	}
}

func TestCollisionPerColumn(t *testing.T) {
	// Floor is safe (y=200) for x<20 and lethal (y=100) for x>=20. An 8-wide ship at
	// world x=16 spans columns 16..23: only 20..23 are lethal, so it must collide;
	// at world x=10 (cols 10..17) it must not.
	g := newTestGame(stepTerrain{step: 20, loFloor: 200, hiFloor: 100})
	g.cameraX = 0
	g.shipY = toFx(110) // bottom 113: >= 100 (lethal cols) but < 200 (safe cols)

	g.shipX = toFx(16)
	if !g.terrainCollision() {
		t.Errorf("expected collision when ship spans the step boundary (cols 16..23)")
	}
	g.shipX = toFx(10)
	if g.terrainCollision() {
		t.Errorf("expected no collision when ship is entirely over the safe columns (cols 10..17)")
	}
}

func TestCollisionUsesCameraOffset(t *testing.T) {
	// The lethal step is at WORLD x=20; the camera scrolls the world under a
	// screen-fixed ship, so the same screen x collides once the camera advances.
	g := newTestGame(stepTerrain{step: 20, loFloor: 200, hiFloor: 100})
	g.shipY = toFx(110)
	g.shipX = toFx(0) // screen cols 0..7

	g.cameraX = 0 // world cols 0..7: safe
	if g.terrainCollision() {
		t.Fatal("unexpected collision before scroll")
	}
	g.cameraX = 20 // world cols 20..27: lethal
	if !g.terrainCollision() {
		t.Fatal("expected collision after camera scrolled into the lethal region")
	}
}
