// Command scramble is, at milestone M1, a renderer demo: it enters raw mode and
// the alternate screen, runs the 60 Hz fixed-timestep game loop, and renders a
// static composed mock Scramble frame (terrain, sprites, HUD row) through the
// REAL pipeline — gfx.Frame framebuffer -> internal/term diff renderer -> a single
// stdout Write per frame (DESIGN.md §4, §8). The FPS/frametime overlay and decoded
// input echo are drawn into the framebuffer with the built-in debug font, and test
// sound commands are still posted to the stub sink.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/ccebelenski/scramble/internal/gfx"
	"github.com/ccebelenski/scramble/internal/snd"
	"github.com/ccebelenski/scramble/internal/term"
)

const (
	tickHz       = 60
	maxEventLog  = 8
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

	// Build the static mock background once; each frame we copy it into a work
	// frame and draw the live overlay on top. If the sprites can't be found the
	// background is left blank (still a valid frame — the overlay renders).
	bg := gfx.NewFrame()
	if dir := gfx.FindAssetDir("assets/sprites"); dir != "" {
		if scene, err := gfx.MockScene(dir); err == nil {
			bg = scene
		}
	}

	st := &demo{
		out:      t.Out(),
		sink:     sink,
		renderer: term.NewRenderer(),
		bg:       bg,
		work:     gfx.NewFrame(),
		lastTick: time.Now(),
		tooSmall: false,
	}

	ticker := time.NewTicker(time.Second / tickHz)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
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
			// A resize invalidates the terminal contents: force a full redraw on
			// the next frame (DESIGN.md §4.3).
			st.renderer.Invalidate()
		}
	}
}

// demo holds the M1 demo state.
type demo struct {
	out      *os.File
	sink     *snd.Stub
	renderer *term.Renderer
	bg       *gfx.Frame
	work     *gfx.Frame
	events   []string
	paused   bool
	tooSmall bool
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
		d.renderer.Invalidate() // unpause repaints (DESIGN.md §4.3)
	case term.KeyLaser:
		d.sink.Post(snd.Command(0x01)) // test: laser command byte
	case term.KeyBomb:
		d.sink.Post(snd.Command(0x04)) // test: bomb command byte
	}
	d.logEvent(ev)
	return false
}

func (d *demo) logEvent(ev term.Event) {
	line := fmt.Sprintf("%s %s", time.Now().Format("15:04:05.000"), ev.Key)
	d.events = append(d.events, line)
	if len(d.events) > maxEventLog {
		d.events = d.events[len(d.events)-maxEventLog:]
	}
}

// frame updates timing and renders one frame through the diff renderer.
func (d *demo) frame(t *term.Terminal) {
	start := time.Now()
	dt := start.Sub(d.lastTick)
	d.lastTick = start
	if dt > 0 {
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
		d.tooSmall = true
		return
	}
	if d.tooSmall {
		// We were showing the plain-ANSI resize prompt; the framebuffer must be
		// fully repainted now that we own the screen again.
		d.tooSmall = false
		d.renderer.Invalidate()
	}

	// Compose: static background + live overlay, then diff-render in one Write.
	copy(d.work.Pix, d.bg.Pix)
	d.drawOverlay()
	_, _ = d.renderer.RenderTo(d.out, d.work)

	d.frameNs = time.Since(start).Nanoseconds()
}

// drawOverlay draws the FPS/frametime line, input-event echo, and sound-ring
// debug text into the work framebuffer using the built-in font.
func (d *demo) drawOverlay() {
	f := d.work
	y := 20
	gfx.DrawText(f, 4, y, fmt.Sprintf("M1 FPS %5.1f  MS %5.2f  PAUSE %v",
		d.fps, float64(d.frameNs)/1e6, d.paused), gfx.LavenderWhite)
	y += gfx.FontH + 2
	gfx.DrawText(f, 4, y, "WASD MOVE  Z LASER  X BOMB  P PAUSE  Q QUIT", gfx.Cyan)

	y += gfx.FontH + 4
	gfx.DrawText(f, 4, y, "INPUT", gfx.Yellow)
	for _, ln := range d.events {
		y += gfx.FontH + 1
		gfx.DrawText(f, 4, y, ln, gfx.LavenderWhite)
	}

	y += gfx.FontH + 4
	gfx.DrawText(f, 4, y, fmt.Sprintf("SND POSTED %d", d.sink.Total()), gfx.Yellow)
	y += gfx.FontH + 1
	gfx.DrawText(f, 4, y, "RING "+formatRing(d.sink.Recent()), gfx.LavenderWhite)
}

func formatRing(cmds []snd.Command) string {
	if len(cmds) == 0 {
		return "EMPTY"
	}
	s := ""
	for i, c := range cmds {
		if i > 0 {
			s += " "
		}
		s += fmt.Sprintf("%02X", byte(c))
	}
	return s
}
