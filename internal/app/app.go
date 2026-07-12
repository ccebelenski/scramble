// Package app is the top-level attract/play/game-over state machine that sits
// above the deterministic simulation (internal/game) and drives the presentation
// screens (internal/attract) — DESIGN.md §8 M5. It is UI-agnostic and fully
// unit-testable: it takes decoded key events, advances one tick, and draws the
// current screen into a framebuffer. cmd/scramble owns the terminal, the ticker,
// and the renderer; it calls App.Update / App.Draw and honours App.TakeRedraw to
// force a full repaint (term.Renderer.Invalidate) on unpause and screen changes.
//
// Flow: Attract (title <-> score-table on a timer) --fire--> Playing
// --game over--> GameOver (banner lingers) --> Attract. Pause (p) toggles only in
// Playing; unpausing forces a full redraw (DESIGN.md §8, §4.3).
package app

import (
	"github.com/ccebelenski/scramble/internal/attract"
	"github.com/ccebelenski/scramble/internal/game"
	"github.com/ccebelenski/scramble/internal/gfx"
	"github.com/ccebelenski/scramble/internal/snd"
	"github.com/ccebelenski/scramble/internal/term"
)

// Mode is the top-level presentation state.
type Mode int

const (
	ModeAttract  Mode = iota // title / score-table cycle
	ModePlaying              // a game is running (possibly paused)
	ModeGameOver             // out of lives: banner lingers, then back to attract
)

// String renders a Mode for logs/tests.
func (m Mode) String() string {
	switch m {
	case ModeAttract:
		return "ATTRACT"
	case ModePlaying:
		return "PLAYING"
	case ModeGameOver:
		return "GAMEOVER"
	default:
		return "?"
	}
}

// Session is the slice of *game.Game the app depends on. Defining it as an
// interface lets tests drive the state machine with a fake that can report
// game-over on demand, without scripting a real game to its death.
type Session interface {
	Update(events []term.Event)
	Draw(f *gfx.Frame)
	// DrawPlayfield draws the game without its HUD, so the presenter can draw the
	// HUD post-downscale for cell-sharp text (DESIGN.md §4.1 revised).
	DrawPlayfield(f *gfx.Frame)
	// HUDState is the flattened HUD view painted post-scale via game.DrawHUDBuf.
	HUDState() game.HUDState
	State() game.State
	Score() int
	SetHighScore(int)
	DebugLines() []string
}

// Defaults for the two app timers (in 60 Hz ticks).
const (
	DefaultAttractTicks  = 360 // 6 s per title/score-table screen
	DefaultGameOverTicks = 240 // 4 s of GAME OVER banner before returning to attract
)

// Config wires the app's collaborators.
type Config struct {
	// NewGame builds a fresh Session (a new *game.Game) each time a game starts.
	NewGame func() Session
	// Art is the enemy sprite set for the score-table screen (may be zero-valued).
	Art attract.Art
	// HighScore seeds the live high score (loaded from disk by the caller).
	HighScore int
	// AttractTicks / GameOverTicks override the timer defaults when > 0.
	AttractTicks  int
	GameOverTicks int
	// Sink, when non-nil, receives the game-start sound command (DESIGN.md §8 M5
	// item 5 — the one sanctioned new command).
	Sink snd.Sink
	// SaveHigh, when non-nil, persists a beaten high score (called at game over).
	SaveHigh func(int)
}

// App is the attract/play/game-over state machine.
type App struct {
	cfg           Config
	attractTicks  int
	gameOverTicks int

	mode    Mode
	sess    Session
	screen  attract.Screen
	scrTick int   // ticks on the current attract screen
	goTimer int   // remaining game-over banner ticks
	tick    int64 // free-running tick for blink/animation

	high   int
	paused bool
	redraw bool // pending full-redraw request (consumed by TakeRedraw)

	evbuf []term.Event // reusable gameplay-event scratch (no per-tick alloc)
}

// New builds an App in Attract mode.
func New(cfg Config) *App {
	at := cfg.AttractTicks
	if at <= 0 {
		at = DefaultAttractTicks
	}
	got := cfg.GameOverTicks
	if got <= 0 {
		got = DefaultGameOverTicks
	}
	return &App{
		cfg:           cfg,
		attractTicks:  at,
		gameOverTicks: got,
		mode:          ModeAttract,
		high:          cfg.HighScore,
		redraw:        true, // first paint is a full redraw
		evbuf:         make([]term.Event, 0, 32),
	}
}

// isFire reports whether k is a start/fire key (our start = any fire key).
func isFire(k term.Key) bool { return k == term.KeyLaser || k == term.KeyBomb }

// Update advances the app by one tick given this tick's key events (movement,
// fire, pause). Quit and debug-toggle are handled by cmd/scramble, not here.
func (a *App) Update(events []term.Event) {
	a.tick++
	switch a.mode {
	case ModeAttract:
		a.updateAttract(events)
	case ModePlaying:
		a.updatePlaying(events)
	case ModeGameOver:
		a.updateGameOver(events)
	}
}

func (a *App) updateAttract(events []term.Event) {
	// Cycle title <-> score table on the timer.
	a.scrTick++
	if a.scrTick >= a.attractTicks {
		a.scrTick = 0
		a.screen ^= 1 // toggle ScreenTitle <-> ScreenScore
		a.redraw = true
	}
	for _, ev := range events {
		if isFire(ev.Key) && ev.Type == term.EventPress {
			a.startGame()
			return
		}
	}
}

func (a *App) updatePlaying(events []term.Event) {
	// Separate pause toggles from gameplay events (no allocation: reuse evbuf).
	gameEvents := a.evbuf[:0]
	for _, ev := range events {
		if ev.Key == term.KeyPause {
			// Toggle on press only; repeat/release (kitty protocol) are swallowed so a
			// held 'p' toggles once, not once per repeat.
			if ev.Type == term.EventPress {
				a.setPaused(!a.paused)
			}
			continue
		}
		gameEvents = append(gameEvents, ev)
	}
	a.evbuf = gameEvents

	if a.paused {
		return
	}
	a.sess.Update(gameEvents)

	// Live high score: rises with the current score during play (HUD shows it via
	// SetHighScore); persisted at game over (DESIGN.md §8 M5 item 2, "update on
	// beat").
	if s := a.sess.Score(); s > a.high {
		a.high = s
		a.sess.SetHighScore(a.high)
	}
	if a.sess.State() == game.StateGameOver {
		a.enterGameOver()
	}
}

func (a *App) updateGameOver(events []term.Event) {
	for _, ev := range events {
		if isFire(ev.Key) && ev.Type == term.EventPress { // let the player skip the banner
			a.enterAttract()
			return
		}
	}
	a.goTimer--
	if a.goTimer <= 0 {
		a.enterAttract()
	}
}

// setPaused toggles the pause flag; unpausing requests a full redraw so the dim
// overlay is cleanly wiped (DESIGN.md §8/§4.3: unpause forces a full repaint).
func (a *App) setPaused(p bool) {
	if p == a.paused {
		return
	}
	a.paused = p
	if !p {
		a.redraw = true
	}
}

func (a *App) startGame() {
	a.sess = a.cfg.NewGame()
	a.sess.SetHighScore(a.high)
	a.mode = ModePlaying
	a.paused = false
	a.redraw = true
	if a.cfg.Sink != nil {
		a.cfg.Sink.Post(snd.CmdGameStart)
	}
}

func (a *App) enterGameOver() {
	a.mode = ModeGameOver
	a.goTimer = a.gameOverTicks
	if a.cfg.SaveHigh != nil {
		a.cfg.SaveHigh(a.high) // persist the (possibly beaten) high score
	}
}

func (a *App) enterAttract() {
	a.mode = ModeAttract
	a.sess = nil
	a.screen = attract.ScreenTitle
	a.scrTick = 0
	a.paused = false
	a.redraw = true
}

// Draw renders the current screen into f. In Playing/GameOver it draws the game
// (the game draws its own HUD and GAME OVER banner); when paused it dims and
// labels the frame on top.
func (a *App) Draw(f *gfx.Frame) {
	switch a.mode {
	case ModeAttract:
		if a.screen == attract.ScreenTitle {
			attract.DrawTitle(f, a.high, a.tick)
		} else {
			attract.DrawScoreTable(f, a.cfg.Art, a.high, a.tick)
		}
	case ModePlaying:
		a.sess.Draw(f)
		if a.paused {
			attract.DrawPauseOverlay(f)
		}
	case ModeGameOver:
		a.sess.Draw(f)
	}
}

// DrawPlayfield renders the current screen WITHOUT the game HUD, for the
// post-scale HUD path (cmd/scramble). In attract it draws the full attract screen
// (which has no separate HUD); in playing/game-over it draws only the playfield
// (plus the pause overlay). The caller draws the HUD afterwards via HUDState when
// HasHUD reports true.
func (a *App) DrawPlayfield(f *gfx.Frame) {
	switch a.mode {
	case ModeAttract:
		if a.screen == attract.ScreenTitle {
			attract.DrawTitle(f, a.high, a.tick)
		} else {
			attract.DrawScoreTable(f, a.cfg.Art, a.high, a.tick)
		}
	case ModePlaying:
		a.sess.DrawPlayfield(f)
		if a.paused {
			attract.DrawPauseOverlay(f)
		}
	case ModeGameOver:
		a.sess.DrawPlayfield(f)
	}
}

// HasHUD reports whether the current mode has a game HUD to draw post-scale.
func (a *App) HasHUD() bool { return a.mode == ModePlaying || a.mode == ModeGameOver }

// HUDState returns the running game's HUD snapshot (and true), or a zero state
// (and false) when no game is active.
func (a *App) HUDState() (game.HUDState, bool) {
	if a.sess == nil {
		return game.HUDState{}, false
	}
	return a.sess.HUDState(), true
}

// TakeRedraw returns whether a full redraw is pending and clears the flag. The
// render loop calls term.Renderer.Invalidate when this is true (first paint,
// screen change, unpause).
func (a *App) TakeRedraw() bool {
	r := a.redraw
	a.redraw = false
	return r
}

// --- Accessors (render loop, tests) ---------------------------------------

// Mode reports the current top-level mode.
func (a *App) Mode() Mode { return a.mode }

// Screen reports the current attract screen (meaningful in ModeAttract).
func (a *App) Screen() attract.Screen { return a.screen }

// Paused reports whether a running game is paused.
func (a *App) Paused() bool { return a.paused }

// High reports the live high score.
func (a *App) High() int { return a.high }

// DebugLines returns the running game's debug overlay lines, or nil when no game
// is active (attract/game-over between sessions).
func (a *App) DebugLines() []string {
	if a.sess == nil {
		return nil
	}
	return a.sess.DebugLines()
}
