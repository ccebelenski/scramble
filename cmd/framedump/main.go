// Command framedump renders the M1 static mock Scramble frame to a binary PPM
// (P6) file so a human can inspect the renderer's output on a headless box
// (DESIGN.md §9). It also prints the frame's golden hash — the value committed by
// the golden-frame test — so regenerating the golden after an intended art change
// is a one-liner.
//
//	framedump                       # writes mockframe.ppm, prints the hash
//	framedump -o /tmp/frame.ppm     # custom output path
//	framedump -sprites path/to/dir  # override sprite directory
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/ccebelenski/scramble/internal/gfx"
)

func main() {
	out := flag.String("o", "mockframe.ppm", "output PPM path")
	sprites := flag.String("sprites", "", "sprite directory (default: search upward for assets/sprites)")
	flag.Parse()

	dir := *sprites
	if dir == "" {
		dir = gfx.FindAssetDir("assets/sprites")
	}
	if dir == "" {
		fmt.Fprintln(os.Stderr, "framedump: could not locate assets/sprites; pass -sprites")
		os.Exit(1)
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
