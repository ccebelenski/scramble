package gfx

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// Sprite is a decoded pixel rectangle. Pix is row-major (Pix[y*W+x]); index 0 is
// transparent. Dimensions are derived from the grid (DESIGN.md §6.3).
type Sprite struct {
	W, H int
	Pix  []uint8
}

// At returns the palette index at (x, y) within the sprite (0 if out of range).
func (s *Sprite) At(x, y int) uint8 {
	if x < 0 || y < 0 || x >= s.W || y >= s.H {
		return 0
	}
	return s.Pix[y*s.W+x]
}

// ParseSprite decodes the .spr text format (DESIGN.md §6.3):
//
//   - Lines beginning with '#' are comments (the header dimension hint is a
//     comment; the real dimensions come from the grid).
//   - Lines beginning with '@' are legend entries: "@X=NN" maps character X to
//     palette index NN. They may appear anywhere and layer on top of base.
//   - Every remaining non-empty line is a pixel row: one character per pixel,
//     '.' is transparent (index 0), any other character must resolve through the
//     merged legend (base + in-file @ lines).
//
// base is the fallback legend (e.g. DefaultLegend); pass nil for none. All rows
// must share one width; validation errors carry the offending line number and a
// useful message. name is used only to prefix error messages.
func ParseSprite(name string, data []byte, base map[byte]uint8) (*Sprite, error) {
	legend := make(map[byte]uint8, len(base)+8)
	for k, v := range base {
		legend[k] = v
	}

	var rows [][]byte
	width := -1
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 1024), 1<<20)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := bytes.TrimRight(sc.Bytes(), " \t\r")
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		if line[0] == '@' {
			ch, idx, err := parseLegendLine(line)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %w", name, lineNo, err)
			}
			legend[ch] = idx
			continue
		}
		// Pixel row. Copy: Scanner reuses its buffer.
		row := append([]byte(nil), line...)
		if width == -1 {
			width = len(row)
		} else if len(row) != width {
			return nil, fmt.Errorf("%s:%d: ragged sprite: row width %d != %d",
				name, lineNo, len(row), width)
		}
		rows = append(rows, row)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%s: read: %w", name, err)
	}
	if len(rows) == 0 || width == 0 {
		return nil, fmt.Errorf("%s: empty sprite (no pixel rows)", name)
	}

	s := &Sprite{W: width, H: len(rows), Pix: make([]uint8, width*len(rows))}
	for y, row := range rows {
		for x := 0; x < width; x++ {
			c := row[x]
			if c == '.' {
				continue // transparent (index 0)
			}
			idx, ok := legend[c]
			if !ok {
				return nil, fmt.Errorf("%s:%d: no legend entry for %q (col %d); "+
					"add an @%c=NN line or use a known letter",
					name, y+1, string(c), x, c)
			}
			s.Pix[y*width+x] = idx
		}
	}
	return s, nil
}

func parseLegendLine(line []byte) (byte, uint8, error) {
	// Form: @X=NN
	if len(line) < 4 || line[2] != '=' {
		return 0, 0, fmt.Errorf("bad legend line %q, want @X=NN", string(line))
	}
	ch := line[1]
	if ch == '.' {
		return 0, 0, fmt.Errorf("legend may not remap '.' (always transparent)")
	}
	n, err := strconv.Atoi(string(line[3:]))
	if err != nil {
		return 0, 0, fmt.Errorf("bad legend index in %q: %v", string(line), err)
	}
	if n < 0 || n >= PaletteSize {
		return 0, 0, fmt.Errorf("legend index %d out of range [0,%d)", n, PaletteSize)
	}
	return ch, uint8(n), nil
}

// LoadSprite reads and parses a single .spr file using base as the fallback
// legend (nil for none; DefaultLegend is the usual choice).
func LoadSprite(path string, base map[byte]uint8) (*Sprite, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseSprite(filepath.Base(path), data, base)
}

// LoadFrames loads a multi-frame animation stored as suffixed files
// name.0.spr, name.1.spr, ... in dir (DESIGN.md §6.3). It stops at the first
// missing index and requires at least one frame. All frames must parse; ragged
// dimensions between frames are allowed (callers align them).
func LoadFrames(dir, name string, base map[byte]uint8) ([]*Sprite, error) {
	var frames []*Sprite
	for i := 0; ; i++ {
		p := filepath.Join(dir, fmt.Sprintf("%s.%d.spr", name, i))
		if _, err := os.Stat(p); err != nil {
			break
		}
		s, err := LoadSprite(p, base)
		if err != nil {
			return nil, err
		}
		frames = append(frames, s)
	}
	if len(frames) == 0 {
		return nil, fmt.Errorf("no frames found for %q in %s", name, dir)
	}
	return frames, nil
}

// Blit draws s onto f with its top-left at (x, y). Index 0 pixels are
// transparent (skipped); everything is clipped at the frame edges (DESIGN.md
// §6.3). Zero allocations.
func Blit(f *Frame, s *Sprite, x, y int) {
	for sy := 0; sy < s.H; sy++ {
		py := y + sy
		if py < 0 || py >= PlayH {
			continue
		}
		srow := sy * s.W
		frow := py * PlayW
		for sx := 0; sx < s.W; sx++ {
			idx := s.Pix[srow+sx]
			if idx == 0 {
				continue
			}
			px := x + sx
			if px < 0 || px >= PlayW {
				continue
			}
			f.Pix[frow+px] = idx
		}
	}
}
