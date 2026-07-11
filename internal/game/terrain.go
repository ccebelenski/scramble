package game

import "github.com/ccebelenski/scramble/internal/gfx"

// Terrain is the height-map the ship flies through, addressed in WORLD columns
// (playfield x + camera x). It is deliberately tiny so the real .stg stage loader
// (M3, DESIGN.md §6.4) can implement the same interface and drop in cleanly behind
// it. Coordinates are playfield pixels (DESIGN.md §6.4):
//
//   - FloorY: the topmost solid ground row; ground occupies rows [FloorY, PlayH).
//   - CeilY:  the bottom of the ceiling; ceiling occupies rows [0, CeilY).
//     CeilY == 0 means open sky (area 1).
//
// ColumnAt must be a pure function of x for determinism, and defined for every
// x >= 0 (the generator is procedurally infinite; a stage file clamps to its ends).
type Terrain interface {
	ColumnAt(x int) (floorY, ceilY int)
}

// Area-1 rolling-hills generator constants (DESIGN.md §8: "deterministic generated
// height-map strip, area-1 flavor"; NOTES.md §4 area 1 = rolling mountains, open
// sky). [IMPL] amplitudes/periods chosen by eye for a mountains feel; the real
// terrain comes from .stg files in M3.
const (
	genBaseFloor = gfx.PlayH - 44 // mean ground height (44 px of hills above the floor)
	genAmp1      = 20             // primary rolling-hill amplitude (px)
	genPeriod1   = 96             // primary hill wavelength (px)
	genAmp2      = 7              // secondary ripple amplitude (px)
	genPeriod2   = 31             // secondary ripple wavelength (px) — coprime-ish with 96
	genFloorMinY = gfx.PlayH - 78 // clamp: highest a peak may reach
	genFloorMaxY = gfx.PlayH - 12 // clamp: lowest a valley floor may sink
)

// GenTerrain is a procedurally-infinite area-1 height map: two summed integer sine
// waves make rolling hills, no ceiling (open sky). Deterministic and allocation-
// free; behind the Terrain interface so a stage file replaces it in M3.
type GenTerrain struct {
	phase int // world-x offset so different runs/checkpoints can vary the strip
}

// NewGenTerrain builds the area-1 generator. phase shifts the hill pattern (0 for
// the canonical strip used by the golden headless dumps and tests).
func NewGenTerrain(phase int) *GenTerrain { return &GenTerrain{phase: phase} }

// ColumnAt returns the floor/ceiling for world column x. Pure and total for x>=0.
func (g *GenTerrain) ColumnAt(x int) (floorY, ceilY int) {
	xx := x + g.phase
	if xx < 0 {
		xx = -xx
	}
	h := genAmp1*isin(xx, genPeriod1) + genAmp2*isin(xx, genPeriod2)
	// isin returns -isinScale..+isinScale; scale hill height into pixels.
	dy := (h + isinScale/2) / isinScale // round to nearest px, in [-A1-A2, +A1+A2]
	floorY = genBaseFloor - dy
	if floorY < genFloorMinY {
		floorY = genFloorMinY
	}
	if floorY > genFloorMaxY {
		floorY = genFloorMaxY
	}
	return floorY, 0
}

// --- Integer sine ---------------------------------------------------------
//
// isin(x, period) returns a sine of x with the given period, scaled to
// [-isinScale, +isinScale], using a fixed 16-entry quarter-wave table. Integer-
// only and deterministic so terrain (and anything built on it) is replay-stable
// (DESIGN.md §3: no floats in game logic).

const isinScale = 1024

// quarter holds sin(0..pi/2) at 16 sample points, scaled by isinScale.
var quarter = [17]int{
	0, 100, 200, 297, 391, 483, 569, 650,
	724, 792, 851, 903, 946, 979, 1004, 1019, 1024,
}

func isin(x, period int) int {
	if period <= 0 {
		return 0
	}
	// Map x to a 0..63 index around the full wave (4 quarters * 16).
	const steps = 64
	idx := (x % period) * steps / period
	quad := idx / 16
	off := idx % 16
	switch quad {
	case 0:
		return quarter[off]
	case 1:
		return quarter[16-off]
	case 2:
		return -quarter[off]
	default:
		return -quarter[16-off]
	}
}
