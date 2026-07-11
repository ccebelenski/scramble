// Command framedump renders the M1 static mock Scramble frame to a binary PPM
// (P6) file so a human can inspect the renderer's output on a headless box
// (DESIGN.md §9). It also prints the frame's golden hash — the value committed by
// the golden-frame test — so regenerating the golden after an intended art change
// is a one-liner.
//
//	framedump                       # writes mockframe.ppm, prints the hash
//	framedump -o /tmp/frame.ppm     # custom output path
//	framedump -sprites path/to/dir  # override sprite directory
//	framedump -contact sprites.ppm  # contact sheet of every loaded sprite
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ccebelenski/scramble/internal/gfx"
)

func main() {
	out := flag.String("o", "mockframe.ppm", "output PPM path")
	sprites := flag.String("sprites", "", "sprite directory (default: search upward for assets/sprites)")
	contact := flag.String("contact", "", "if set, write a labeled contact sheet of every sprite to this PPM and exit")
	flag.Parse()

	dir := *sprites
	if dir == "" {
		dir = gfx.FindAssetDir("assets/sprites")
	}
	if dir == "" {
		fmt.Fprintln(os.Stderr, "framedump: could not locate assets/sprites; pass -sprites")
		os.Exit(1)
	}

	if *contact != "" {
		if err := writeContactSheet(*contact, dir); err != nil {
			fmt.Fprintln(os.Stderr, "framedump:", err)
			os.Exit(1)
		}
		return
	}

	f, err := gfx.MockScene(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "framedump:", err)
		os.Exit(1)
	}
	if err := gfx.WritePPMFile(*out, f); err != nil {
		fmt.Fprintln(os.Stderr, "framedump:", err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s (%dx%d P6)\n", *out, gfx.PlayW, gfx.PlayH)
	fmt.Printf("hash %s\n", gfx.Hash(f))
}

// writeContactSheet loads every *.spr in dir and blits it into a labeled grid on
// one framebuffer, then writes it as a PPM the orchestrator can eyeball. Labels
// use the debug font (gfx.DrawText). Layout is deterministic (sorted by filename).
func writeContactSheet(path, dir string) error {
	matches, err := filepath.Glob(filepath.Join(dir, "*.spr"))
	if err != nil {
		return err
	}
	if len(matches) == 0 {
		return fmt.Errorf("no .spr files in %s", dir)
	}
	sort.Strings(matches)

	f := gfx.NewFrame()
	f.Fill(gfx.DeepNavy) // dark backdrop so transparent (black) sprite pixels read as navy

	const (
		cols   = 4
		cellW  = gfx.PlayW / cols // 56
		cellH  = 36                // 7 rows * 36 = 252 <= PlayH (256)
		labelY = 2
		artY   = 9
	)
	col, row := 0, 0
	for _, p := range matches {
		name := strings.TrimSuffix(filepath.Base(p), ".spr")
		s, err := gfx.LoadSprite(p, gfx.DefaultLegend)
		if err != nil {
			return fmt.Errorf("load %s: %w", name, err)
		}
		cx := col * cellW
		cy := row * cellH
		if cy+cellH > gfx.PlayH {
			break // ran out of vertical room; sheet is capped at the playfield
		}
		// Cell separators: a thin frame so cells are visually distinct.
		f.FillRect(cx, cy, cellW-1, 1, gfx.Purple)
		f.FillRect(cx, cy, 1, cellH-1, gfx.Purple)
		// Label (truncated to fit the cell width in the 3x5 font).
		label := name
		for gfx.TextWidth(label) > cellW-3 && len(label) > 1 {
			label = label[:len(label)-1]
		}
		gfx.DrawText(f, cx+2, cy+labelY, label, gfx.Yellow)
		// Blit the sprite centered in the art region of the cell.
		ax := cx + (cellW-s.W)/2
		ay := cy + artY + (cellH-artY-s.H)/2
		gfx.Blit(f, s, ax, ay)

		col++
		if col >= cols {
			col = 0
			row++
		}
	}

	if err := gfx.WritePPMFile(path, f); err != nil {
		return err
	}
	fmt.Printf("wrote contact sheet %s (%dx%d P6, %d sprites)\n", path, gfx.PlayW, gfx.PlayH, len(matches))
	return nil
}
