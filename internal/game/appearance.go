package game

import "github.com/ccebelenski/scramble/internal/gfx"

// Per-section terrain appearance (DESIGN.md §6.1 re-corrected 2026-07-12 against
// the owner's per-stage arcade screenshots). Each section paints its terrain body
// either as a solid fill with a coloured rim (sections 1-3: mountain/cavern/
// fireballs) or with a repeating 8x8 brick PatternTile (sections 4-6: Great Wall,
// Maze, Base). Wall/tower sections additionally get a castellated (crenellated)
// top edge drawn from the rim colour.
//
// The look is selected per WORLD column via a section-appearance key carried on
// each .stg file's `# meta appearance=<key>` header (stage.go) and stitched by the
// Mission (mission.go). Everything here is package-level and allocation-free — no
// per-frame allocation, preserving the render zero-alloc guarantee.

// patternTile is an 8x8 indexed texture, row-major (t[y*8+x]). It tiles in WORLD
// space so the brick pattern scrolls locked to the terrain rather than shimmering.
type patternTile [64]uint8

// at samples the tile at world column wx, playfield row y (both wrapped mod 8).
func (t *patternTile) at(wx, y int) uint8 { return t[(y&7)<<3|(wx&7)] }

// buildBrick composes a 4x4-block brick tile: two brick colours alternate in a
// checker, separated by a one-pixel mortar grid (columns/rows where x%4==3 or
// y%4==3). It matches the coarse red/purple, green/magenta and blue/yellow brick
// checkers observed in the stage 4/5/6 owner screenshots.
func buildBrick(a, b, mortar uint8) *patternTile {
	var t patternTile
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			var c uint8
			switch {
			case x&3 == 3 || y&3 == 3:
				c = mortar
			case ((x>>2)+(y>>2))&1 == 0:
				c = a
			default:
				c = b
			}
			t[y<<3|x] = c
		}
	}
	return &t
}

// Section brick tiles, sampled from the owner images:
//   - Great Wall (§4): bright-red / purple bricks, dark-red mortar (#700000).
//   - Maze (§5): green / magenta bricks, black mortar.
//   - Base (§6): blue / yellow tower bricks, black mortar.
var (
	tileGreatWall = buildBrick(gfx.BrightRed, gfx.Purple, gfx.BrickDark)
	tileMaze      = buildBrick(gfx.Green, gfx.Magenta, gfx.Black)
	tileBase      = buildBrick(gfx.Blue, gfx.Yellow, gfx.Black)
)

// terrainLook describes how one section's terrain is painted.
type terrainLook struct {
	body   uint8        // solid body fill colour (used only when tile == nil)
	rim    uint8        // surface rim / crenellation colour
	rimH   int          // rim thickness in px (solid) or cap height (pattern)
	tile   *patternTile // nil => solid fill; non-nil => textured brick body
	crenel bool         // draw a castellated (notched) top edge in the rim colour
}

// The six section looks, keyed by the .stg `appearance` meta value. Sections 1-3
// are solid + rim; 4-6 are brick-textured. All sit under a true-black sky now
// (render.go), matching every owner screenshot.
var (
	lookMountain  = &terrainLook{body: gfx.Blue, rim: gfx.Yellow, rimH: 2}
	lookCavern    = &terrainLook{body: gfx.Blue, rim: gfx.Yellow, rimH: 2}
	lookFireballs = &terrainLook{body: gfx.BrightRed, rim: gfx.LavenderWhite, rimH: 2}
	lookGreatWall = &terrainLook{rim: gfx.Yellow, rimH: 3, tile: tileGreatWall, crenel: true}
	lookMaze      = &terrainLook{rim: gfx.Yellow, rimH: 1, tile: tileMaze}
	lookBase      = &terrainLook{rim: gfx.Yellow, rimH: 2, tile: tileBase, crenel: true}
)

// lookFor resolves an appearance key to its terrainLook (a switch, not a map, so
// the hot path is allocation-free and branch-predictable). Unknown/blank keys
// fall back to the mountain look.
func lookFor(key string) *terrainLook {
	switch key {
	case "cavern":
		return lookCavern
	case "fireballs":
		return lookFireballs
	case "greatwall":
		return lookGreatWall
	case "maze":
		return lookMaze
	case "base":
		return lookBase
	default:
		return lookMountain
	}
}

// floorPixel returns the colour for a floor pixel at world column wx, playfield
// row y, where floorY is the topmost solid ground row (ground fills [floorY,PlayH)).
func (l *terrainLook) floorPixel(wx, y, floorY int) uint8 {
	return l.surfacePixel(wx, y, y-floorY)
}

// ceilPixel returns the colour for a ceiling pixel; the ceiling fills [0,ceilY)
// and its surface (nearest the flight gap) is row ceilY-1.
func (l *terrainLook) ceilPixel(wx, y, ceilY int) uint8 {
	return l.surfacePixel(wx, y, (ceilY-1)-y)
}

// surfacePixel is the shared body/rim/crenellation rule; d is the pixel's depth
// from the terrain surface (0 = the outermost row facing the flight gap).
func (l *terrainLook) surfacePixel(wx, y, d int) uint8 {
	if l.tile == nil {
		if d < l.rimH {
			return l.rim
		}
		return l.body
	}
	if l.crenel && d < l.rimH {
		// Castellated cap: the outermost row alternates merlon (rim) / crenel
		// (black notch, invisible against the black sky); rows beneath are a solid
		// rim-coloured cap band.
		if d == 0 && (wx>>1)&1 == 1 {
			return gfx.Black
		}
		return l.rim
	}
	return l.tile.at(wx, y)
}
