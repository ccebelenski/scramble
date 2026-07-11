package term

import (
	"io"
	"time"
)

// Hold-timeout defaults for synthesized held-movement (DESIGN.md §5). There are
// no key-release events in a terminal, so a direction is "held" from its first
// event until one of these timeouts elapses with no repeat. USED in M2; defined
// here so the constant lives in one place. Tuning these by feel is an M2 task.
const (
	HoldInitial = 550 * time.Millisecond // after the first event of a press
	HoldRepeat  = 150 * time.Millisecond // after any subsequent autorepeat event
)

// EscTimeout disambiguates a lone ESC keypress from the start of an escape
// sequence (DESIGN.md §5): if no follow-byte arrives within this window, the ESC
// is treated as lone (and, having no mapping, ignored).
const EscTimeout = 10 * time.Millisecond

// Key identifies a decoded key event. Movement keys are direction-typed (arrows
// and WASD collapse onto the same four directions); fire/meta keys are discrete.
type Key int

const (
	KeyNone Key = iota
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyLaser       // z
	KeyBomb        // x
	KeyPause       // p
	KeyQuit        // q or Ctrl-C
	KeyToggleDebug // Tab: toggle the FPS/debug overlay (DESIGN.md §8, M2)
)

// String renders a Key for the debug/event overlay.
func (k Key) String() string {
	switch k {
	case KeyUp:
		return "Up"
	case KeyDown:
		return "Down"
	case KeyLeft:
		return "Left"
	case KeyRight:
		return "Right"
	case KeyLaser:
		return "Laser(z)"
	case KeyBomb:
		return "Bomb(x)"
	case KeyPause:
		return "Pause(p)"
	case KeyQuit:
		return "Quit"
	case KeyToggleDebug:
		return "ToggleDebug(Tab)"
	default:
		return "None"
	}
}

// Event is a single decoded key press. The terminal delivers presses only (plus
// OS autorepeat); there are no release events (DESIGN.md §5).
type Event struct {
	Key Key
}

// decoder state.
type decState int

const (
	stGround decState = iota // normal byte stream
	stEsc                    // saw ESC, awaiting follow byte or timeout
	stCSI                    // saw ESC '[', accumulating a control sequence
)

// Decoder turns a raw byte stream into typed key Events. It is a pure state
// machine: Feed one byte at a time; call Timeout when EscTimeout elapses with no
// byte while a partial escape is pending. This split keeps it deterministically
// testable without real timers (the Reader goroutine supplies the timing).
type Decoder struct {
	st decState
}

// Pending reports whether the decoder is mid-escape (so the caller should arm the
// EscTimeout timer).
func (d *Decoder) Pending() bool { return d.st != stGround }

// Feed processes one input byte and returns any decoded event. A zero-Key
// (KeyNone) result means the byte produced no event (ignored/consumed).
func (d *Decoder) Feed(b byte) (Event, bool) {
	switch d.st {
	case stGround:
		return d.feedGround(b)
	case stEsc:
		if b == '[' {
			d.st = stCSI
			return Event{}, false
		}
		// The pending ESC was lone; it maps to nothing, so drop it and
		// reprocess this byte from the ground state (handles ESC-then-key and
		// ESC ESC).
		d.st = stGround
		return d.Feed(b)
	case stCSI:
		return d.feedCSI(b)
	default:
		d.st = stGround
		return Event{}, false
	}
}

func (d *Decoder) feedGround(b byte) (Event, bool) {
	switch b {
	case 0x1b: // ESC
		d.st = stEsc
		return Event{}, false
	case 'w', 'W':
		return Event{KeyUp}, true
	case 's', 'S':
		return Event{KeyDown}, true
	case 'a', 'A':
		return Event{KeyLeft}, true
	case 'd', 'D':
		return Event{KeyRight}, true
	case 'z', 'Z':
		return Event{KeyLaser}, true
	case 'x', 'X':
		return Event{KeyBomb}, true
	case 'p', 'P':
		return Event{KeyPause}, true
	case 'q', 'Q':
		return Event{KeyQuit}, true
	case 0x03: // Ctrl-C (raw mode: no SIGINT, we see the byte)
		return Event{KeyQuit}, true
	case 0x09: // Tab: toggle debug overlay (DESIGN.md §8, M2)
		return Event{KeyToggleDebug}, true
	default:
		return Event{}, false // ignore unrecognized bytes
	}
}

// feedCSI accumulates a control sequence until its final byte (0x40–0x7e), then
// decodes it. Only cursor-arrow finals are mapped; everything else is ignored
// (DESIGN.md §5). Parameter/intermediate bytes (0x20–0x3f) keep us in-sequence.
func (d *Decoder) feedCSI(b byte) (Event, bool) {
	if b >= 0x40 && b <= 0x7e {
		d.st = stGround
		switch b {
		case 'A':
			return Event{KeyUp}, true
		case 'B':
			return Event{KeyDown}, true
		case 'C':
			return Event{KeyRight}, true
		case 'D':
			return Event{KeyLeft}, true
		default:
			return Event{}, false
		}
	}
	// Intermediate/parameter byte: stay in the sequence, consume it.
	return Event{}, false
}

// Timeout flushes a pending partial escape. A lone ESC has no mapping, so this
// simply returns the decoder to the ground state with no event.
func (d *Decoder) Timeout() (Event, bool) {
	d.st = stGround
	return Event{}, false
}

// Reader runs the input decode loop: it reads raw bytes on a goroutine and emits
// decoded Events on a channel, applying the EscTimeout disambiguation. The game
// loop drains Events() each tick and never touches stdin directly (DESIGN.md §3).
type Reader struct {
	r      io.Reader
	dec    Decoder
	events chan Event
	done   chan struct{}
}

// NewReader builds a Reader over r (raw stdin in the game).
func NewReader(r io.Reader) *Reader {
	return &Reader{
		r:      r,
		events: make(chan Event, 64),
		done:   make(chan struct{}),
	}
}

// Events is the channel of decoded key events.
func (r *Reader) Events() <-chan Event { return r.events }

// Start launches the read/decode goroutines.
func (r *Reader) Start() {
	byteCh := make(chan byte, 64)
	go r.readLoop(byteCh)
	go r.decodeLoop(byteCh)
}

// Stop signals the decode loop to exit. The blocking byte read may remain parked
// until the next byte or process exit; that is acceptable at shutdown.
func (r *Reader) Stop() { close(r.done) }

func (r *Reader) readLoop(byteCh chan<- byte) {
	buf := make([]byte, 64)
	for {
		n, err := r.r.Read(buf)
		for i := 0; i < n; i++ {
			select {
			case byteCh <- buf[i]:
			case <-r.done:
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (r *Reader) decodeLoop(byteCh <-chan byte) {
	var timer *time.Timer
	var timerC <-chan time.Time
	arm := func() {
		if timer == nil {
			timer = time.NewTimer(EscTimeout)
		} else {
			timer.Reset(EscTimeout)
		}
		timerC = timer.C
	}
	disarm := func() {
		if timer != nil && !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timerC = nil
	}

	for {
		select {
		case b, ok := <-byteCh:
			if !ok {
				return
			}
			disarm()
			if ev, has := r.dec.Feed(b); has {
				r.emit(ev)
			}
			if r.dec.Pending() {
				arm()
			}
		case <-timerC:
			timerC = nil
			if ev, has := r.dec.Timeout(); has {
				r.emit(ev)
			}
		case <-r.done:
			disarm()
			return
		}
	}
}

func (r *Reader) emit(ev Event) {
	select {
	case r.events <- ev:
	case <-r.done:
	default:
		// Overflow: drop rather than block the decode loop.
	}
}
