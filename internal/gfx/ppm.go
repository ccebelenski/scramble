package gfx

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

// WritePPM writes f as a binary P6 PPM using Palette to resolve indices to RGB
// (DESIGN.md §9: headless mode renders framebuffers to PPM for golden-frame
// review). One byte-triple per pixel, row-major top-to-bottom.
func WritePPM(w io.Writer, f *Frame) error {
	return WritePPMBuf(w, f.Pix, PlayW, PlayH)
}

// WritePPMBuf writes an arbitrary width x height indexed buffer as a binary P6 PPM.
// It backs the auto-fit scaling dumps: -headless -scale 2|3 dumps the *downscaled*
// indexed buffer so the orchestrator sees exactly which cells the game will show
// (DESIGN.md §4.1). len(pix) must be width*height.
func WritePPMBuf(w io.Writer, pix []uint8, width, height int) error {
	bw := bufio.NewWriterSize(w, 64*1024)
	if _, err := bw.WriteString("P6\n"); err != nil {
		return err
	}
	if _, err := bw.WriteString(strconv.Itoa(width) + " " + strconv.Itoa(height) + "\n255\n"); err != nil {
		return err
	}
	var px [3]byte
	for _, idx := range pix {
		c := Palette[idx]
		px[0], px[1], px[2] = c.R, c.G, c.B
		if _, err := bw.Write(px[:]); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// WritePPMFile renders f to the given path (P6 PPM).
func WritePPMFile(path string, f *Frame) error {
	return WritePPMFileBuf(path, f.Pix, PlayW, PlayH)
}

// WritePPMFileBuf renders an arbitrary width x height indexed buffer to path.
func WritePPMFileBuf(path string, pix []uint8, width, height int) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	if err := WritePPMBuf(file, pix, width, height); err != nil {
		return err
	}
	return file.Close()
}

// Hash returns a stable content hash of the framebuffer's palette indices
// (hex-encoded SHA-256). This is what the golden-frame tests commit; the PPM is
// only for human inspection (DESIGN.md §9). The hash is palette-independent so
// tweaking RGB values does not churn it — only pixel/index changes do.
func Hash(f *Frame) string {
	sum := sha256.Sum256(f.Pix)
	return hex.EncodeToString(sum[:])
}

// FindAssetDir searches upward from the current working directory for a
// directory whose path matches rel (e.g. "assets/sprites"), returning the first
// hit. It lets the game binary and framedump locate committed assets regardless
// of where they are launched from. Returns "" if not found.
func FindAssetDir(rel string) string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		cand := filepath.Join(dir, rel)
		if fi, err := os.Stat(cand); err == nil && fi.IsDir() {
			return cand
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
