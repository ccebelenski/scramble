// Command scramble is, at milestone M0, a plumbing demo: it enters raw mode and
// the alternate screen, runs the 60 Hz fixed-timestep game loop, echoes decoded
// input events, posts test sound commands to the stub sink, shows an
// FPS/frametime overlay, and tears the terminal down cleanly on every exit path.
//
// The overlay here uses plain fmt/ANSI writes. The real diff renderer is M1;
// this file must not grow into it.
package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ccebelenski/scramble/internal/snd"
	"github.com/ccebelenski/scramble/internal/term"
)

const (
	tickHz       = 60
	maxEventLog  = 12
	soundRingLen = 16
)

func main() {
	t := term.New()
	if err := t.Enter(); err != nil {
		fmt.Fprintln(os.Stderr, "scramble:", err)
		os.Exit(1)
	}

	// Guaranteed teardown on normal return AND on panic: restore the terminal
	// first, then re-panic so the stack trace prints against a sane tty
	// (DESIGN.md §3/§4.4). SIGINT/SIGTERM are handled inside internal/term.
	exitCode := 0
	defer func() {
		t.Exit()
		if r := recover(); r != nil {
			panic(r)
		}
		os.Exit(exitCode)
	}()

	exitCode = run(t)
}

// run drives the demo loop and returns the process exit code.
func run(t *term.Terminal) int {
	reader := term.NewReader(t.In())
	reader.Start()
	defer reader.Stop()

	sink := snd.NewStub(soundRingLen)
	defer sink.Close()

	st := &demo{
		out:      t.Out(),
		sink:     sink,
		buf:      bytes.NewBuffer(make([]byte, 0, 8192)),
		lastTick: time.Now(),
	}

	ticker := time.NewTicker(time.Second / tickHz)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			// Drain all input available this tick (non-blocking).
			quit := false
		drain:
			for {
				select {
				case ev := <-reader.Events():
					if st.handle(ev) {
						quit = true
					}
				default:
					break drain
				}
			}
			if quit {
				return 0
			}
			st.frame(t)

		case <-t.Resized():
			// Handled lazily on the next tick via size check in frame().
		}
	}
}

// demo holds the M0 demo state: recent input events, timing, and the stub sink.
type demo struct {
	out      *os.File
	sink     *snd.Stub
	buf      *bytes.Buffer
	events   []string
	paused   bool
	lastTick time.Time
	fps      float64
	frameNs  int64
}

// handle applies one input event; it returns true if the program should quit.
func (d *demo) handle(ev term.Event) bool {
	switch ev.Key {
	case term.KeyQuit:
		return true
	case term.KeyPause:
		d.paused = !d.paused
	case term.KeyLaser:
		d.sink.Post(snd.Command(0x01)) // test: laser command byte
	case term.KeyBomb:
		d.sink.Post(snd.Command(0x04)) // test: bomb command byte
	}
	d.logEvent(ev)
	return false
}

func (d *demo) logEvent(ev term.Event) {
	line := fmt.Sprintf("%s  %s", time.Now().Format("15:04:05.000"), ev.Key)
	d.events = append(d.events, line)
	if len(d.events) > maxEventLog {
		d.events = d.events[len(d.events)-maxEventLog:]
	}
}

// frame updates timing and renders the overlay in a single Write.
func (d *demo) frame(t *term.Terminal) {
	start := time.Now()
	dt := start.Sub(d.lastTick)
	d.lastTick = start
	if dt > 0 {
		// Light smoothing of the measured tick interval.
		inst := float64(time.Second) / float64(dt)
		if d.fps == 0 {
			d.fps = inst
		} else {
			d.fps = d.fps*0.9 + inst*0.1
		}
	}

	// Pause on a too-small terminal with the resize prompt (DESIGN.md §4.1).
	if cols, rows, ok := t.SizeOK(); !ok {
		_ = term.WriteResizePrompt(d.out, cols, rows)
		return
	}

	d.render()
	d.frameNs = time.Since(start).Nanoseconds()
}

func (d *demo) render() {
	b := d.buf
	b.Reset()
	b.WriteString("\x1b[H\x1b[2J")

	writeLine(b, 1, "Terminal Scramble — M0 plumbing demo")
	writeLine(b, 2, fmt.Sprintf("fps: %6.2f   frametime: %6.3f ms   pause: %v",
		d.fps, float64(d.frameNs)/1e6, d.paused))
	writeLine(b, 3, "keys: WASD / arrows = move   z = laser   x = bomb   p = pause   q / Ctrl-C = quit")

	writeLine(b, 5, "input events (newest last):")
	for i, ln := range d.events {
		writeLine(b, 6+i, "  "+ln)
	}

	row := 6 + maxEventLog + 1
	writeLine(b, row, fmt.Sprintf("sound stub ring (last %d, total posted %d):",
		soundRingLen, d.sink.Total()))
	writeLine(b, row+1, "  "+formatRing(d.sink.Recent()))

	_, _ = d.out.Write(b.Bytes())
}

func writeLine(b *bytes.Buffer, row int, s string) {
	fmt.Fprintf(b, "\x1b[%d;1H\x1b[K%s", row, s)
}

func formatRing(cmds []snd.Command) string {
	if len(cmds) == 0 {
		return "(empty)"
	}
	parts := make([]string, len(cmds))
	for i, c := range cmds {
		parts[i] = fmt.Sprintf("0x%02X", byte(c))
	}
	return strings.Join(parts, " ")
}
