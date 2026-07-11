// Command soundlog is the Scramble sound-capture harness (DESIGN.md §7.4). It
// boots the original Konami sound-board ROM images from a git-ignored roms/
// directory in a headless Z80 simulation (internal/soundboard), injects a
// sound-command byte, and records the resulting AY-3-8910 register writes as a
// timestamped .ayl log (internal/snd format, DESIGN.md §7.3) — behavioural facts
// only, no Konami code (DESIGN.md §10).
//
// It needs no audio device and builds without ALSA (recording, not synthesis).
// The ROMs never leave roms/; only the .ayl register logs are committed.
//
// Usage:
//
//	soundlog -roms roms/ -cmd 0x04 -ms 4000 -o assets/effects/cmd04.ayl
//	soundlog -roms roms/ -scan -ms 2000                 # list active commands
//	soundlog -roms roms/ -scan -ms 2000 -o-dir capture/ # + dump each active one
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/ccebelenski/scramble/internal/snd"
	"github.com/ccebelenski/scramble/internal/soundboard"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "soundlog: "+err.Error())
		os.Exit(1)
	}
}

func run() error {
	var (
		romsDir = flag.String("roms", "roms", "directory holding the Scramble sound-CPU ROM images")
		cmdStr  = flag.String("cmd", "", "sound command byte to capture (e.g. 0x04 or 4)")
		ms      = flag.Int("ms", 4000, "capture window in milliseconds of emulated time")
		out     = flag.String("o", "", "output .ayl path (single -cmd capture; default stdout)")
		scan    = flag.Bool("scan", false, "sweep all 256 command bytes and report which produce AY activity")
		outDir  = flag.String("o-dir", "", "with -scan: directory to write cmdNN.ayl for each active command")
		name    = flag.String("name", "", "optional effect name recorded in the .ayl header")
	)
	flag.Parse()

	if *ms <= 0 {
		return fmt.Errorf("-ms must be positive")
	}

	board := soundboard.NewBoard()
	if err := board.LoadROMs(*romsDir); err != nil {
		return err // already actionable, points at README
	}

	if *scan {
		return doScan(board, *ms, *outDir)
	}

	if *cmdStr == "" {
		return fmt.Errorf("nothing to do: pass -cmd 0xNN to capture one command, or -scan to sweep all 256")
	}
	cmd, err := parseCmd(*cmdStr)
	if err != nil {
		return err
	}
	return doCapture(board, cmd, *ms, *out, *name)
}

func parseCmd(s string) (byte, error) {
	v, err := strconv.ParseUint(s, 0, 8) // base 0: accepts 0x.., 0.., decimal
	if err != nil {
		return 0, fmt.Errorf("bad -cmd %q (want a byte like 0x04 or 4): %w", s, err)
	}
	return byte(v), nil
}

func doCapture(board *soundboard.Board, cmd byte, ms int, out, name string) error {
	writes, active, err := board.Capture(cmd, ms)
	if err != nil {
		return err
	}
	if !active {
		fmt.Fprintf(os.Stderr, "cmd 0x%02X produced no AY activity in %d ms\n", cmd, ms)
	}
	header := aylHeader(cmd, name)

	if out == "" {
		if err := snd.WriteAYL(os.Stdout, header, writes); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "cmd 0x%02X: %d register writes (stdout)\n", cmd, len(writes))
		return nil
	}
	if err := writeAYLFile(out, header, writes); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "cmd 0x%02X: %d register writes -> %s\n", cmd, len(writes), out)
	return nil
}

func doScan(board *soundboard.Board, ms int, outDir string) error {
	if outDir != "" {
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create -o-dir %q: %w", outDir, err)
		}
	}
	activeCount := 0
	for c := 0; c < 256; c++ {
		cmd := byte(c)
		writes, active, err := board.Capture(cmd, ms)
		if err != nil {
			return err
		}
		if !active {
			continue
		}
		activeCount++
		fmt.Printf("cmd 0x%02X: %d register writes\n", cmd, len(writes))
		if outDir != "" {
			path := filepath.Join(outDir, fmt.Sprintf("cmd%02x.ayl", cmd))
			if err := writeAYLFile(path, aylHeader(cmd, ""), writes); err != nil {
				return err
			}
		}
	}
	fmt.Printf("scan complete: %d/256 commands active", activeCount)
	if outDir != "" {
		fmt.Printf(" (written to %s)", outDir)
	}
	fmt.Println()
	return nil
}

func aylHeader(cmd byte, name string) []string {
	h := fmt.Sprintf("scramble cmd=0x%02X", cmd)
	if name != "" {
		h += " name=" + name
	}
	h += fmt.Sprintf(" captured=%s harness=soundlog v1", time.Now().Format("2006-01-02"))
	return []string{h, "columns: time_us chip reg value"}
}

func writeAYLFile(path string, header []string, writes []snd.Write) error {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create output dir for %q: %w", path, err)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := snd.WriteAYL(f, header, writes); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
