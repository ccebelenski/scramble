package gfx

import (
	"bytes"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFrameSetAtClipAndClear(t *testing.T) {
	f := NewFrame()
	if len(f.Pix) != PlayW*PlayH {
		t.Fatalf("Pix len = %d, want %d", len(f.Pix), PlayW*PlayH)
	}
	f.Set(5, 7, 9)
	if got := f.At(5, 7); got != 9 {
		t.Errorf("At(5,7) = %d, want 9", got)
	}
	// Out-of-bounds set is a no-op; out-of-bounds read is 0.
	f.Set(-1, 0, 3)
	f.Set(PlayW, 0, 3)
	f.Set(0, PlayH, 3)
	if got := f.At(-1, -1); got != 0 {
		t.Errorf("At(-1,-1) = %d, want 0", got)
	}
	f.Clear()
	if got := f.At(5, 7); got != 0 {
		t.Errorf("after Clear At(5,7) = %d, want 0", got)
	}
}

func TestFillRectClip(t *testing.T) {
	f := NewFrame()
	f.FillRect(-2, -2, 4, 4, 7) // partly off top-left
	if f.At(0, 0) != 7 || f.At(1, 1) != 7 {
		t.Errorf("FillRect did not fill clipped region")
	}
	if f.At(2, 2) != 0 {
		t.Errorf("FillRect overfilled")
	}
}

const shipSpr = `# ship 4x3
.AB.
ABBA
.AB.
`

func TestParseSpriteBasic(t *testing.T) {
	legend := map[byte]uint8{'A': 12, 'B': 5}
	s, err := ParseSprite("ship", []byte(shipSpr), legend)
	if err != nil {
		t.Fatalf("ParseSprite: %v", err)
	}
	if s.W != 4 || s.H != 3 {
		t.Fatalf("dims = %dx%d, want 4x3", s.W, s.H)
	}
	// '.' transparent -> 0; A->12; B->5.
	want := []uint8{
		0, 12, 5, 0,
		12, 5, 5, 12,
		0, 12, 5, 0,
	}
	for i := range want {
		if s.Pix[i] != want[i] {
			t.Fatalf("Pix[%d] = %d, want %d", i, s.Pix[i], want[i])
		}
	}
}

func TestParseSpriteInlineLegendOverride(t *testing.T) {
	src := "@A=3\n@Z=7\n.A.\nZAZ\n"
	s, err := ParseSprite("t", []byte(src), map[byte]uint8{'A': 99})
	if err != nil {
		t.Fatalf("ParseSprite: %v", err)
	}
	// Inline @A=3 overrides base A=99.
	if s.At(1, 0) != 3 {
		t.Errorf("A override = %d, want 3", s.At(1, 0))
	}
	if s.At(0, 1) != 7 {
		t.Errorf("Z = %d, want 7", s.At(0, 1))
	}
}

func TestParseSpriteErrors(t *testing.T) {
	cases := []struct {
		name, src, want string
	}{
		{"ragged", ".A.\n.AA.\n", "ragged"},
		{"unknown", ".Q.\n", "no legend entry"},
		{"empty", "# only a comment\n", "empty"},
		{"badlegend", "@A9\n.A.\n", "want @X=NN"},
		{"rangelegend", "@A=99\n.A.\n", "out of range"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ParseSprite(c.name, []byte(c.src), nil)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want containing %q", err, c.want)
			}
		})
	}
}

func TestBlitTransparentAndClip(t *testing.T) {
	f := NewFrame()
	s := &Sprite{W: 3, H: 2, Pix: []uint8{0, 4, 0, 5, 0, 6}}
	Blit(f, s, 1, 1)
	if f.At(1, 1) != 0 { // transparent stays background
		t.Errorf("transparent pixel overwrote background")
	}
	if f.At(2, 1) != 4 || f.At(1, 2) != 5 || f.At(3, 2) != 6 {
		t.Errorf("opaque pixels not blitted correctly")
	}
	// Clip at the left edge: negative x should not panic or wrap.
	Blit(f, s, -2, 0)
	if f.At(0, 1) != 6 { // sprite col 2 lands at x=0
		t.Errorf("clip-left blit wrong: got %d", f.At(0, 1))
	}
}

func TestDrawTextInBounds(t *testing.T) {
	f := NewFrame()
	end := DrawText(f, 2, 2, "A1", HUDWhite)
	if end != 2+2*(FontW+1) {
		t.Errorf("advance = %d, want %d", end, 2+2*(FontW+1))
	}
	// 'A' top row is "###": three lit pixels at y=2.
	if f.At(2, 2) != HUDWhite || f.At(3, 2) != HUDWhite || f.At(4, 2) != HUDWhite {
		t.Errorf("glyph A top row not drawn")
	}
	if TextWidth("A1") != 2*(FontW+1)-1 {
		t.Errorf("TextWidth wrong")
	}
}

func TestPaletteSize(t *testing.T) {
	if PaletteSize > 32 {
		t.Fatalf("PaletteSize = %d, must be <= 32 (DESIGN.md §4.2)", PaletteSize)
	}
	if len(Palette) != PaletteSize {
		t.Fatalf("Palette len = %d, want %d", len(Palette), PaletteSize)
	}
	if Palette[Black] != (RGB{0, 0, 0}) {
		t.Fatalf("index 0 must be black")
	}
}

func TestPPMRoundTripHeader(t *testing.T) {
	f := NewFrame()
	f.Set(0, 0, ShipRed)
	var buf bytes.Buffer
	if err := WritePPM(&buf, f); err != nil {
		t.Fatalf("WritePPM: %v", err)
	}
	b := buf.Bytes()
	head := "P6\n224 256\n255\n"
	if !bytes.HasPrefix(b, []byte(head)) {
		t.Fatalf("bad PPM header: %q", b[:len(head)])
	}
	// First pixel RGB must equal Palette[ShipRed].
	c := Palette[ShipRed]
	px := b[len(head) : len(head)+3]
	if px[0] != c.R || px[1] != c.G || px[2] != c.B {
		t.Errorf("first pixel = %v, want %v", px, c)
	}
	if len(b) != len(head)+PlayW*PlayH*3 {
		t.Errorf("PPM body size wrong: %d", len(b))
	}
}

// spritesDir resolves assets/sprites relative to this source file, so the test
// works regardless of the working directory.
func spritesDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "assets", "sprites")
}

func TestLoadPlaceholderSprites(t *testing.T) {
	dir := spritesDir(t)
	for _, name := range []string{"ship.spr", "rocket.spr", "fuel.spr", "terrain.spr"} {
		s, err := LoadSprite(filepath.Join(dir, name), DefaultLegend)
		if err != nil {
			t.Fatalf("LoadSprite(%s): %v", name, err)
		}
		if s.W == 0 || s.H == 0 {
			t.Errorf("%s has zero dimension", name)
		}
	}
}

// goldenMockHash is the committed golden hash of the M1 mock scene (DESIGN.md §9).
// Regenerate with `go run ./cmd/framedump` after an intended art/palette-index
// change, and eyeball the emitted PPM before updating this.
const goldenMockHash = "3c7f9c8938086d912071b5194fea0b7d6dbc2ddad7538f1e444e933e6918ec4b"

func TestMockSceneGolden(t *testing.T) {
	f, err := MockScene(spritesDir(t))
	if err != nil {
		t.Fatalf("MockScene: %v", err)
	}
	got := Hash(f)
	if got != goldenMockHash {
		// Write the PPM to the test's temp dir for inspection (git-ignored path).
		ppm := filepath.Join(t.TempDir(), "mockframe.ppm")
		_ = WritePPMFile(ppm, f)
		t.Fatalf("mock scene hash changed:\n got  %s\n want %s\n PPM: %s\n"+
			"if intentional, update goldenMockHash", got, goldenMockHash, ppm)
	}
}
