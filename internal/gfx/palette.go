package gfx

// PaletteSize is the fixed number of palette entries (DESIGN.md §4.2: "<=32 RGB
// entries"). The renderer precomputes its full PaletteSize x PaletteSize table of
// SGR escapes at startup, so this must stay <= 32 and constant.
const PaletteSize = 32

// RGB is one 8-bit-per-channel palette colour.
type RGB struct {
	R, G, B uint8
}

// Authentic palette indices. These are the 11 distinct on-screen colours of the
// Galaxian/Scramble hardware (3-bit R, 3-bit G, 2-bit B resistor network), pixel-
// sampled from native-resolution MAME screenshots. See assets/reference/NOTES.md
// §2 for the full table, hex values, and where each colour is used. Index 0 is
// black and doubles as the transparent index for sprite blits (DESIGN.md §4.2).
const (
	Black         uint8 = 0  // #000000 background / transparent
	DeepNavy      uint8 = 1  // #000056 in-game starfield background (mountains)
	Blue          uint8 = 2  // #0000D9 terrain variant, fuel-gauge remaining block
	BrightRed     uint8 = 3  // #E00000 ground rockets, warning text, terrain variant
	OrangeRed     uint8 = 4  // #E03E00 rocket flame, fuel bar, explosions, title text
	Yellow        uint8 = 5  // #E0E000 score digits, FUEL label, buildings
	Green         uint8 = 6  // #1DC300 UFOs, fuel-tank body, terrain variant
	Magenta       uint8 = 7  // #E000D9 section-1 terrain (dominant), city walls, trails
	Purple        uint8 = 8  // #8500D9 terrain shading, city buildings
	Cyan          uint8 = 9  // #00C3D9 HUD 1UP/HIGH SCORE, ship accents, cave walls
	LavenderWhite uint8 = 10 // #C3C3D9 ship hull, stars, white text/digits

	// Extended entries added 2026-07-12 for the graphics-accuracy overhaul,
	// pixel-sampled from the owner's per-stage arcade screenshots
	// (assets/reference/img/stage*_owner.png). These fill the brick/pattern
	// textures of sections 4-6 and the Main Base dome; see the RGBs below.
	BrickDark uint8 = 11 // #700000 stage-4 Great Wall darker brick / mortar (dominant)
	Amber     uint8 = 12 // #E08F00 stage-6 accents + Main Base dome body
)

// Palette maps index -> RGB. Values are the authentic hardware colours from
// assets/reference/NOTES.md §2 (not eyeballed). Keep exactly PaletteSize entries;
// unused tail slots (11..31) stay black and are available if a later reference
// pass finds additional distinct colours (budget allows up to 32).
var Palette = [PaletteSize]RGB{
	Black:         {0, 0, 0},
	DeepNavy:      {0, 0, 86},
	Blue:          {0, 0, 217},
	BrightRed:     {224, 0, 0},
	OrangeRed:     {224, 62, 0},
	Yellow:        {224, 224, 0},
	Green:         {29, 195, 0},
	Magenta:       {224, 0, 217},
	Purple:        {133, 0, 217},
	Cyan:          {0, 195, 217},
	LavenderWhite: {195, 195, 217},
	BrickDark:     {112, 0, 0},   // #700000
	Amber:         {224, 143, 0}, // #E08F00
	// 13..31 remain {0,0,0}.
}

// Semantic aliases for game/art/test code — they read as intent while resolving
// to the authentic entries above. NOTES.md §2/§3: the ship hull is lavender-white
// with red+cyan detail; scores and the FUEL label are yellow; section-1 terrain
// is dominantly magenta with purple shading.
const (
	HUDWhite     = LavenderWhite
	ShipRed      = BrightRed
	FuelYellow   = Yellow
	TerrainGreen = Green
)

// DefaultLegend maps the letters used in the hand-authored .spr files to palette
// indices (DESIGN.md §6.3, "shared default legend"). Letters hint at their colour.
// A sprite file may override or extend this per-file with @X=NN lines. '.' is
// always transparent and never in the legend.
var DefaultLegend = map[byte]uint8{
	'W': LavenderWhite, // white/hull
	'R': BrightRed,
	'O': OrangeRed,
	'Y': Yellow,
	'G': Green,
	'M': Magenta,
	'P': Purple,
	'C': Cyan,
	'B': Blue,
	'N': DeepNavy,
	'K': BrickDark, // darK red brick
	'A': Amber,
}
