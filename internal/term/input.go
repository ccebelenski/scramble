package term

import (
	"io"
	"time"
)

// Hold-timeout defaults for the SYNTHESIZED held-movement fallback (DESIGN.md §5).
// On a legacy terminal there are no key-release events, so a direction is "held"
// from its first event until one of these timeouts elapses with no repeat. On a
// terminal that speaks the kitty keyboard protocol (detected at startup, see
// DetectKitty/Reader.Probe) real releases drive held-state instead and these
// timeouts are unused.
//
// HoldInitial was retuned 550ms -> 150ms after owner QA (2026-07-12): a single tap
// at 550ms armed ~50px of travel, making the legacy path uncontrollable. Both are
// overridable at runtime via cmd/scramble's -hold-initial / -hold-repeat flags so
// feel can be dialed live per keyboard/terminal.
const (
	HoldInitial = 150 * time.Millisecond // after the first event of a press
	HoldRepeat  = 150 * time.Millisecond // after any subsequent autorepeat event
)

// EscTimeout disambiguates a lone ESC keypress from the start of an escape
// sequence (DESIGN.md §5): if no follow-byte arrives within this window, the ESC
// is treated as lone (and, having no mapping, ignored).
const EscTimeout = 10 * time.Millisecond

// Kitty keyboard-protocol probe (DESIGN.md §5 "future" door, now implemented).
// On terminal enter we write kittyQuery — a progressive-enhancement query
// (CSI ? u) immediately followed by a primary Device Attributes request (CSI c).
// A terminal that supports the protocol answers the first with CSI ? <flags> u
// BEFORE the DA reply; a terminal that does not simply answers the DA. The DA
// reply is guaranteed by any VT-ish terminal, so it bounds the wait; KittyProbeTimeout
// bounds it further so a dumb pipe (no DA at all) cannot hang startup.
const (
	kittyQuery        = "\x1b[?u\x1b[c"
	KittyProbeTimeout = 50 * time.Millisecond
)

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

// EventType distinguishes a key press from an OS/terminal repeat and from a
// release. Legacy terminals only ever deliver presses (the zero value), so
// EventPress being 0 keeps every legacy code path and table test unchanged. The
// kitty keyboard protocol reports all three; the simulation uses Release to clear
// held movement instantly (game.HoldMachine) instead of waiting out a timeout.
type EventType int

const (
	EventPress   EventType = iota // press, or "no event field" (legacy + kitty default)
	EventRepeat                   // key held down, auto-repeat (kitty event 2)
	EventRelease                  // key released (kitty event 3)
)

// String renders an EventType for the debug overlay/tests.
func (e EventType) String() string {
	switch e {
	case EventRepeat:
		return "repeat"
	case EventRelease:
		return "release"
	default:
		return "press"
	}
}

// Event is a single decoded key event. On a legacy terminal every Event is a
// press (Type == EventPress); with the kitty keyboard protocol active, Type
// carries press/repeat/release (DESIGN.md §5).
type Event struct {
	Key  Key
	Type EventType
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
//
// It decodes BOTH the legacy encodings (arrows as CSI A/B/C/D, letters as raw
// bytes) and the kitty keyboard-protocol encodings (CSI <cp> ; <mods>:<event> u
// for text keys, CSI 1 ; <mods>:<event> [ABCD] for arrows). Kitty parsing is
// always on: a legacy terminal never emits those sequences, so it is inert there.
type Decoder struct {
	st decState

	// csi accumulates the parameter/intermediate bytes of an in-progress control
	// sequence (everything between "ESC[" and the final byte), for kitty parsing.
	csi    [32]byte
	csiLen int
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
			d.csiLen = 0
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
		return Event{Key: KeyUp}, true
	case 's', 'S':
		return Event{Key: KeyDown}, true
	case 'a', 'A':
		return Event{Key: KeyLeft}, true
	case 'd', 'D':
		return Event{Key: KeyRight}, true
	case 'z', 'Z':
		return Event{Key: KeyLaser}, true
	case 'x', 'X':
		return Event{Key: KeyBomb}, true
	case 'p', 'P':
		return Event{Key: KeyPause}, true
	case 'q', 'Q':
		return Event{Key: KeyQuit}, true
	case 0x03: // Ctrl-C (raw mode: no SIGINT, we see the byte)
		return Event{Key: KeyQuit}, true
	case 0x09: // Tab: toggle debug overlay (DESIGN.md §8, M2)
		return Event{Key: KeyToggleDebug}, true
	default:
		return Event{}, false // ignore unrecognized bytes
	}
}

// feedCSI accumulates a control sequence until its final byte (0x40–0x7e), then
// decodes it. Parameter/intermediate bytes (0x20–0x3f) are buffered for kitty
// parsing. Anything not recognized is ignored (DESIGN.md §5).
func (d *Decoder) feedCSI(b byte) (Event, bool) {
	if b >= 0x40 && b <= 0x7e {
		final := b
		d.st = stGround
		return d.decodeCSI(final)
	}
	if d.csiLen < len(d.csi) {
		d.csi[d.csiLen] = b
		d.csiLen++
	}
	return Event{}, false
}

// decodeCSI turns a completed control sequence (buffered params + final byte)
// into an Event. It handles legacy arrows (no params) and kitty encodings
// (params carry a codepoint + modifiers:event) uniformly — an absent event field
// is a press, so legacy sequences decode identically to before.
func (d *Decoder) decodeCSI(final byte) (Event, bool) {
	code, mods, event := parseCSIParams(d.csi[:d.csiLen])
	typ := eventType(event)

	switch final {
	case 'A':
		return Event{Key: KeyUp, Type: typ}, true
	case 'B':
		return Event{Key: KeyDown, Type: typ}, true
	case 'C':
		return Event{Key: KeyRight, Type: typ}, true
	case 'D':
		return Event{Key: KeyLeft, Type: typ}, true
	case 'u': // kitty text/functional key: params[0] is the unicode codepoint
		if k, ok := keyForCodepoint(code, mods); ok {
			return Event{Key: k, Type: typ}, true
		}
		return Event{}, false
	default:
		return Event{}, false // unrecognized final (DA replies, etc.) — ignore
	}
}

// eventType maps a kitty event number (1 press, 2 repeat, 3 release; 0/absent =
// press) to an EventType.
func eventType(event int) EventType {
	switch event {
	case 2:
		return EventRepeat
	case 3:
		return EventRelease
	default:
		return EventPress
	}
}

// keyForCodepoint maps a kitty base-key codepoint (reported unshifted) + modifier
// value to a Key. Letters match our WASD/fire/meta map regardless of shift; Ctrl-C
// maps to quit (in disambiguate mode the raw 0x03 byte is not delivered).
func keyForCodepoint(cp, mods int) (Key, bool) {
	switch cp {
	case 'w', 'W':
		return KeyUp, true
	case 's', 'S':
		return KeyDown, true
	case 'a', 'A':
		return KeyLeft, true
	case 'd', 'D':
		return KeyRight, true
	case 'z', 'Z':
		return KeyLaser, true
	case 'x', 'X':
		return KeyBomb, true
	case 'p', 'P':
		return KeyPause, true
	case 'q', 'Q':
		return KeyQuit, true
	case 'c', 'C':
		if modCtrl(mods) {
			return KeyQuit, true // Ctrl-C
		}
		return KeyNone, false
	case 9: // Tab
		return KeyToggleDebug, true
	default:
		return KeyNone, false
	}
}

// modCtrl reports whether a kitty modifier value has the Ctrl bit set. Kitty
// encodes modifiers as 1 + bitmask, with Ctrl == bit 2 (value 4).
func modCtrl(mods int) bool {
	if mods <= 0 {
		return false
	}
	return (mods-1)&4 != 0
}

// parseCSIParams parses the buffered CSI parameter bytes into (code, mods, event).
// Grammar (kitty): <code>[:alts] ; <mods>[:event] [; ...]. code and mods default
// to 0, event to 0 (== press). Legacy sequences have empty params -> all zero.
func parseCSIParams(buf []byte) (code, mods, event int) {
	if len(buf) == 0 {
		return 0, 0, 0
	}
	// First ';'-group: code (take the sub-field before any ':').
	g0, rest := splitByte(buf, ';')
	code = atoiPrefix(subfield(g0))
	if rest == nil {
		return code, 0, 0
	}
	// Second ';'-group: mods[:event].
	g1, _ := splitByte(rest, ';')
	modBytes, evBytes := splitColon(g1)
	mods = atoiPrefix(modBytes)
	event = atoiPrefix(evBytes)
	return code, mods, event
}

// splitByte splits buf at the first occurrence of sep, returning the part before
// and the part after (after == nil when sep is absent).
func splitByte(buf []byte, sep byte) (before, after []byte) {
	for i := 0; i < len(buf); i++ {
		if buf[i] == sep {
			return buf[:i], buf[i+1:]
		}
	}
	return buf, nil
}

// subfield returns the part of a ';'-group before its first ':' (a codepoint may
// be followed by ':alternate-keys' which we ignore).
func subfield(buf []byte) []byte {
	before, _ := splitByte(buf, ':')
	return before
}

// splitColon splits a modifier group into (mods, event) around its first ':'.
func splitColon(buf []byte) (mods, event []byte) {
	return splitByte(buf, ':')
}

// atoiPrefix parses the leading decimal digits of buf (0 if none). Total and
// allocation-free.
func atoiPrefix(buf []byte) int {
	n := 0
	for _, c := range buf {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// Timeout flushes a pending partial escape. A lone ESC has no mapping, so this
// simply returns the decoder to the ground state with no event.
func (d *Decoder) Timeout() (Event, bool) {
	d.st = stGround
	return Event{}, false
}

// kittyDetector is the tiny state machine that classifies the probe replies (see
// kittyQuery). It watches for CSI-sequences and records whether a 'u'-terminated
// one (the kitty progressive-enhancement reply) arrived, terminating when the DA
// reply's 'c' final is seen (or, upstream, when the probe deadline elapses).
type kittyDetector struct {
	st        int // 0 ground, 1 esc, 2 csi
	supported bool
}

// feed advances the detector by one reply byte. done becomes true when the DA
// reply completes (final 'c'); supported reflects whether a kitty 'u' reply was
// seen at any point before that.
func (d *kittyDetector) feed(b byte) (done, supported bool) {
	switch d.st {
	case 0:
		if b == 0x1b {
			d.st = 1
		}
	case 1:
		switch b {
		case '[':
			d.st = 2
		case 0x1b: // stay in esc
		default:
			d.st = 0
		}
	case 2:
		if b >= 0x40 && b <= 0x7e { // final byte
			d.st = 0
			switch b {
			case 'u':
				d.supported = true
			case 'c':
				return true, d.supported
			}
		}
	}
	return false, d.supported
}

// Reader runs the input decode loop: it reads raw bytes on a goroutine and emits
// decoded Events on a channel, applying the EscTimeout disambiguation. The game
// loop drains Events() each tick and never touches stdin directly (DESIGN.md §3).
type Reader struct {
	r      io.Reader
	dec    Decoder
	events chan Event
	byteCh chan byte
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

// Probe writes the kitty-protocol query to out and consumes the reply bytes to
// decide whether the terminal supports the protocol, bounding the wait by timeout
// so a dumb pipe cannot hang startup. It starts the byte-reading goroutine, which
// Start reuses — so the reply bytes are drained here and never leak into gameplay
// input, and no byte is stolen from the decode loop. Must be called at most once,
// before Start.
func (r *Reader) Probe(out io.Writer, timeout time.Duration) bool {
	r.byteCh = make(chan byte, 64)
	go r.readLoop(r.byteCh)

	if _, err := io.WriteString(out, kittyQuery); err != nil {
		return false
	}

	var det kittyDetector
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case b, ok := <-r.byteCh:
			if !ok {
				return det.supported
			}
			if done, sup := det.feed(b); done {
				return sup
			}
		case <-timer.C:
			return det.supported
		case <-r.done:
			return det.supported
		}
	}
}

// Start launches the read/decode goroutines. If Probe already started the reader,
// Start reuses its byte channel (so the fd is owned by a single goroutine across
// probe + gameplay).
func (r *Reader) Start() {
	if r.byteCh == nil {
		r.byteCh = make(chan byte, 64)
		go r.readLoop(r.byteCh)
	}
	go r.decodeLoop(r.byteCh)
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
