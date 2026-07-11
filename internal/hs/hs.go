// Package hs is the single-value high-score persistence for the game (DESIGN.md
// §8 M5). The top score is stored as one plain-text decimal integer in a small
// file so it is trivial to inspect, diff, and reason about clean-room.
//
// File format (documented, stable):
//
//	one line: the high score in base-10 ASCII, optional trailing newline.
//	Example file contents: "12500\n". Nothing else is read or written.
//
// Location: ~/.scramble_hs by default (DESIGN.md §8). When the home directory
// cannot be determined, an XDG-respecting fallback is used
// ($XDG_DATA_HOME/scramble/highscore, else os.UserConfigDir). All I/O funnels
// through Load/Save so tests can point at a t.TempDir path and never touch the
// real home directory.
package hs

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// FileName is the dotfile used in the home directory.
const FileName = ".scramble_hs"

// DefaultPath returns the high-score file path: ~/.scramble_hs when a home
// directory is known, otherwise an XDG-respecting fallback. It never returns ""
// unless the process has no usable directory at all (then "" — callers treat a
// failed Load/Save as "no high score", so the game still runs).
func DefaultPath() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, FileName)
	}
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "scramble", "highscore")
	}
	if cfg, err := os.UserConfigDir(); err == nil && cfg != "" {
		return filepath.Join(cfg, "scramble", "highscore")
	}
	return ""
}

// Load reads the high score from path. A missing file, empty file, or malformed
// contents yields 0 with no error (a fresh install simply has no high score).
// Only genuine read errors on an existing, readable-but-broken path are worth
// surfacing, and even those degrade to 0 so the game is never blocked by a bad
// save file. Negative stored values are clamped to 0.
func Load(path string) int {
	if path == "" {
		return 0
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	v, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || v < 0 {
		return 0
	}
	return v
}

// Save writes score to path, creating parent directories as needed. It writes the
// decimal value plus a trailing newline. A negative score is clamped to 0.
func Save(path string, score int) error {
	if path == "" {
		return nil
	}
	if score < 0 {
		score = 0
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, []byte(strconv.Itoa(score)+"\n"), 0o644)
}
