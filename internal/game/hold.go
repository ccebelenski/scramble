package game

import "time"

// Dir is one of the four movement directions. The four cardinals are tracked
// independently so simultaneously-held directions compose into diagonals (the
// arcade cabinet used an 8-way stick, NOTES.md §7); "4-way" in the task refers to
// the four input axes, not a restriction to one at a time.
type Dir int

const (
	DirUp Dir = iota
	DirDown
	DirLeft
	DirRight
	numDirs
)

// String renders a Dir for debug/overlay text.
func (d Dir) String() string {
	switch d {
	case DirUp:
		return "U"
	case DirDown:
		return "D"
	case DirLeft:
		return "L"
	case DirRight:
		return "R"
	default:
		return "?"
	}
}

// HoldMachine turns discrete key-press events (there are NO release events in a
// terminal, DESIGN.md §5) into a held-direction state, using the two-phase timeout
// scheme that bridges the OS autorepeat initial delay:
//
//   - after the FIRST event of a press, the direction stays held for InitialTicks
//     ticks with no further event (default 550 ms, term.HoldInitial);
//   - after any SUBSEQUENT (autorepeat) event, it stays held for RepeatTicks ticks
//     (default 150 ms, term.HoldRepeat).
//
// It is a pure, deterministic component: feed it Press(dir, tick) as events arrive
// and Tick(now) once per game tick; it never reads a real clock. This makes it
// exhaustively table-testable (hold_test.go) — the feel-critical code of the whole
// game (DESIGN.md §5, risk #1).
//
// TRUE HELD-STATE PATH (kitty keyboard protocol): when the terminal reports real
// key releases, RealReleases is set. Press then simply latches the direction on,
// Release clears it instantly, and Tick performs NO timeout expiry — held == pressed
// and not yet released, with no synthesis and no 550/150ms tail. The two-phase
// timeout above is the FALLBACK for legacy terminals only. The same update path
// (Press/Release/Tick/Held) serves both modes; RealReleases just switches off the
// expiry, so there is one machine, not two.
type HoldMachine struct {
	InitialTicks int64
	RepeatTicks  int64

	// RealReleases, when true, means the input source delivers key-release events
	// (kitty protocol). Held-state is then driven by Press/Release directly and Tick
	// never expires a direction. Set from game.Config.RealReleases.
	RealReleases bool

	dirs [numDirs]dirHold
}

type dirHold struct {
	active   bool
	repeated bool  // has seen a second (autorepeat) event this press
	last     int64 // tick of the most recent event
}

// TicksFor converts a wall-clock hold duration into whole game ticks at hz. It is
// how the term.HoldInitial/HoldRepeat durations become the tick-domain thresholds
// the deterministic simulation uses.
func TicksFor(d time.Duration, hz int) int64 {
	return int64(d) * int64(hz) / int64(time.Second)
}

// NewHoldMachine builds a machine with the given tick thresholds (see TicksFor).
func NewHoldMachine(initialTicks, repeatTicks int64) *HoldMachine {
	return &HoldMachine{InitialTicks: initialTicks, RepeatTicks: repeatTicks}
}

// Press records a key event for dir occurring at tick now. The first event of a
// press arms the InitialTicks window; any further event arms the shorter
// RepeatTicks window (autorepeat has kicked in).
func (m *HoldMachine) Press(d Dir, now int64) {
	if d < 0 || d >= numDirs {
		return
	}
	h := &m.dirs[d]
	if h.active {
		h.repeated = true
	} else {
		h.active = true
		h.repeated = false
	}
	h.last = now
}

// Release clears a direction immediately. It is driven by real terminal key-release
// events (kitty protocol); on a legacy terminal it is never called and expiry via
// Tick governs release instead.
func (m *HoldMachine) Release(d Dir) {
	if d < 0 || d >= numDirs {
		return
	}
	m.dirs[d] = dirHold{}
}

// Tick advances the clock to now and expires any direction whose window has
// elapsed with no fresh event. Call exactly once per game tick, AFTER feeding that
// tick's Press events. A direction is held for exactly its window length: it stays
// held on ticks last .. last+window-1 and releases at last+window.
//
// When RealReleases is set (kitty protocol) there is no timeout expiry: a pressed
// direction stays held until an explicit Release clears it.
func (m *HoldMachine) Tick(now int64) {
	if m.RealReleases {
		return
	}
	for i := range m.dirs {
		h := &m.dirs[i]
		if !h.active {
			continue
		}
		window := m.InitialTicks
		if h.repeated {
			window = m.RepeatTicks
		}
		if now-h.last >= window {
			h.active = false
			h.repeated = false
		}
	}
}

// Held reports whether dir is currently held.
func (m *HoldMachine) Held(d Dir) bool {
	if d < 0 || d >= numDirs {
		return false
	}
	return m.dirs[d].active
}

// Reset clears all held state (used on respawn/reset so stale input does not carry
// across a life or a game).
func (m *HoldMachine) Reset() {
	for i := range m.dirs {
		m.dirs[i] = dirHold{}
	}
}

// String renders the currently-held directions in U/D/L/R order (e.g. "UR"), or
// "-" when nothing is held. For the debug overlay and headless summaries.
func (m *HoldMachine) String() string {
	out := ""
	for d := Dir(0); d < numDirs; d++ {
		if m.dirs[d].active {
			out += d.String()
		}
	}
	if out == "" {
		return "-"
	}
	return out
}
