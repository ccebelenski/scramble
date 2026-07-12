// Package term owns the terminal: raw-mode entry/exit, alt-screen setup and
// guaranteed teardown, size checking with a resize prompt, and raw-stdin input
// decoding (see input.go). It is the only package that talks to the tty.
package term

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"golang.org/x/term"
)

// Terminal-size thresholds for auto-fit scaling (DESIGN.md §4.1, revised
// 2026-07-12). RequiredCols/RequiredRows are the 1:1 full-fidelity size (native
// 224x256 playfield at 2 px/cell = a 224x128 grid plus one legacy safety row).
// MinCols/MinRows are the absolute floor — the 3:1 grid (75x43); below it the game
// pauses with a resize prompt. The scale table and selection live in scale.go.
const (
	RequiredCols = 224
	RequiredRows = 129
	MinCols      = 75
	MinRows      = 43
)

// ANSI control sequences used for screen setup/teardown (DESIGN.md §4.4).
const (
	escAltScreenOn  = "\x1b[?1049h" // enter alternate screen buffer
	escAltScreenOff = "\x1b[?1049l" // leave alternate screen buffer
	escCursorHide   = "\x1b[?25l"
	escCursorShow   = "\x1b[?25h"
	escAutowrapOff  = "\x1b[?7l" // bottom-right-cell safety
	escAutowrapOn   = "\x1b[?7h"
	escClear        = "\x1b[2J"
	escHome         = "\x1b[H"

	// Kitty keyboard-protocol push/pop (DESIGN.md §5). Push enables flags 1|2 =
	// "disambiguate escape codes" + "report event types" (CSI > 3 u); pop restores
	// the previous stack entry (CSI < u). The pop MUST run on every teardown path —
	// a terminal left in kitty mode is a broken shell — so Exit emits it inside the
	// same guaranteed-teardown once-block as the screen restore.
	escKittyPush = "\x1b[>3u"
	escKittyPop  = "\x1b[<u"
)

// writeEnter emits the screen-setup escape stream (order matters; asserted by
// tests). Termios raw mode is handled separately by Terminal.Enter.
func writeEnter(w io.Writer) error {
	_, err := io.WriteString(w, escAltScreenOn+escCursorHide+escAutowrapOff+escClear+escHome)
	return err
}

// writeExit emits the teardown escape stream, reversing writeEnter. Termios
// restoration is handled separately by Terminal.Exit.
func writeExit(w io.Writer) error {
	_, err := io.WriteString(w, escAutowrapOn+escCursorShow+escAltScreenOff)
	return err
}

// Terminal manages raw-mode entry/exit and screen state for a tty. All exit
// paths (normal, panic, SIGINT/SIGTERM) must route through Exit, which is
// idempotent so defer + signal handler may both call it.
type Terminal struct {
	fd       int
	in       *os.File
	out      *os.File
	oldState *term.State

	kittyOn bool // kitty keyboard mode was pushed and must be popped on teardown

	exitOnce sync.Once
	sigCh    chan os.Signal
	winCh    chan os.Signal
	resized  chan struct{}
	done     chan struct{}
}

// New builds a Terminal over os.Stdin/os.Stdout.
func New() *Terminal {
	return &Terminal{
		fd:      int(os.Stdin.Fd()),
		in:      os.Stdin,
		out:     os.Stdout,
		resized: make(chan struct{}, 1),
		done:    make(chan struct{}),
	}
}

// Enter switches the tty into raw mode and sets up the alternate screen. It
// installs signal handlers for SIGINT/SIGTERM (restore + exit) and SIGWINCH
// (surfaced via Resized). On any error the terminal is left untouched.
func (t *Terminal) Enter() error {
	if !term.IsTerminal(t.fd) {
		return fmt.Errorf("term: stdin is not a terminal")
	}
	st, err := term.MakeRaw(t.fd)
	if err != nil {
		return fmt.Errorf("term: make raw: %w", err)
	}
	t.oldState = st

	if err := writeEnter(t.out); err != nil {
		// Best-effort restore, then report.
		_ = term.Restore(t.fd, t.oldState)
		return fmt.Errorf("term: setup: %w", err)
	}

	t.sigCh = make(chan os.Signal, 1)
	signal.Notify(t.sigCh, syscall.SIGINT, syscall.SIGTERM)
	go t.handleSignals()

	t.winCh = make(chan os.Signal, 1)
	signal.Notify(t.winCh, syscall.SIGWINCH)
	go t.handleWinch()

	return nil
}

// PushKitty enables the kitty keyboard protocol (disambiguate escape codes +
// report event types) and records that it must be popped on teardown. Call it
// only after DetectKitty/Reader.Probe reports support; Exit guarantees the pop on
// every path (normal/panic/signal). Safe no-op semantics: on write error the flag
// is not set, so Exit will not emit a pop for a push that did not take.
func (t *Terminal) PushKitty() error {
	if _, err := io.WriteString(t.out, escKittyPush); err != nil {
		return err
	}
	t.kittyOn = true
	return nil
}

// KittyActive reports whether kitty keyboard mode is currently pushed.
func (t *Terminal) KittyActive() bool { return t.kittyOn }

// Exit restores the tty. Safe to call multiple times and from any goroutine.
func (t *Terminal) Exit() {
	t.exitOnce.Do(func() {
		close(t.done)
		if t.sigCh != nil {
			signal.Stop(t.sigCh)
		}
		if t.winCh != nil {
			signal.Stop(t.winCh)
		}
		if t.kittyOn { // pop kitty keyboard mode before leaving the alt screen
			_, _ = io.WriteString(t.out, escKittyPop)
		}
		_ = writeExit(t.out)
		if t.oldState != nil {
			_ = term.Restore(t.fd, t.oldState)
		}
	})
}

// handleSignals restores the terminal on SIGINT/SIGTERM and exits, mirroring the
// received signal's disposition where possible.
func (t *Terminal) handleSignals() {
	select {
	case sig := <-t.sigCh:
		s := sig.(syscall.Signal)
		t.Exit()
		// Re-raise with the default handler so our exit disposition reflects the
		// signal, then fall back to the conventional 128+signum exit code if the
		// async re-raise has not terminated us in time.
		signal.Reset(s)
		_ = syscall.Kill(os.Getpid(), s)
		time.Sleep(200 * time.Millisecond)
		os.Exit(128 + int(s))
	case <-t.done:
		return
	}
}

// handleWinch coalesces SIGWINCH into the Resized channel (depth 1).
func (t *Terminal) handleWinch() {
	for {
		select {
		case <-t.winCh:
			select {
			case t.resized <- struct{}{}:
			default:
			}
		case <-t.done:
			return
		}
	}
}

// Resized fires (non-blocking, coalesced) whenever the window size changes.
func (t *Terminal) Resized() <-chan struct{} { return t.resized }

// Size reports the current terminal size in cells.
func (t *Terminal) Size() (cols, rows int, err error) {
	return term.GetSize(t.fd)
}

// SizeOK reports whether the terminal is large enough to display any scale (i.e.
// at least the 3:1 floor), returning the measured size for prompting. The presenter
// uses SelectScale to choose which factor; this is the coarse displayable check.
func (t *Terminal) SizeOK() (cols, rows int, ok bool) {
	cols, rows, err := term.GetSize(t.fd)
	if err != nil {
		return 0, 0, false
	}
	_, ok = SelectScale(cols, rows)
	return cols, rows, ok
}

// In returns the input file (raw stdin) for the input Reader.
func (t *Terminal) In() *os.File { return t.in }

// Out returns the output file for the renderer/overlay.
func (t *Terminal) Out() *os.File { return t.out }

// WriteResizePrompt renders a centered "enlarge the terminal" message stating the
// minimum size (3:1) and the thresholds that unlock the sharper 2:1 and 1:1 scales
// (DESIGN.md §4.1). Used while paused on a too-small window — either the auto floor
// or a pinned `-scale` that doesn't fit. Plain ANSI; not the hot-path renderer.
func WriteResizePrompt(w io.Writer, curCols, curRows int) error {
	c3, r3 := ScaleMin(3)
	c2, r2 := ScaleMin(2)
	c1, r1 := ScaleMin(1)
	lines := []string{
		"Terminal too small",
		fmt.Sprintf("current: %d x %d", curCols, curRows),
		fmt.Sprintf("minimum (3:1): %d x %d", c3, r3),
		fmt.Sprintf("2:1 scale at: %d x %d", c2, r2),
		fmt.Sprintf("1:1 full fidelity at: %d x %d", c1, r1),
		"enlarge the window or reduce the font (Ctrl+minus)",
	}
	var b []byte
	b = append(b, escClear...)
	for i, ln := range lines {
		row := curRows/2 - len(lines)/2 + i
		if row < 1 {
			row = 1 + i
		}
		col := (curCols-len(ln))/2 + 1
		if col < 1 {
			col = 1
		}
		b = append(b, fmt.Sprintf("\x1b[%d;%dH%s", row, col, ln)...)
	}
	_, err := w.Write(b)
	return err
}
