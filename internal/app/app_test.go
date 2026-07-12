package app

import (
	"testing"

	"github.com/ccebelenski/scramble/internal/attract"
	"github.com/ccebelenski/scramble/internal/game"
	"github.com/ccebelenski/scramble/internal/gfx"
	"github.com/ccebelenski/scramble/internal/snd"
	"github.com/ccebelenski/scramble/internal/term"
)

// fakeSession lets the app's state machine be driven without scripting a real
// game to its death: the test sets State()/Score() directly.
type fakeSession struct {
	state   game.State
	score   int
	high    int
	updates int
}

func (f *fakeSession) Update(_ []term.Event)     { f.updates++ }
func (f *fakeSession) Draw(_ *gfx.Frame)         {}
func (f *fakeSession) DrawPlayfield(_ *gfx.Frame) {}
func (f *fakeSession) HUDState() game.HUDState   { return game.HUDState{} }
func (f *fakeSession) State() game.State         { return f.state }
func (f *fakeSession) Score() int                { return f.score }
func (f *fakeSession) SetHighScore(v int)        { f.high = v }
func (f *fakeSession) DebugLines() []string      { return nil }

func fire(k term.Key) []term.Event { return []term.Event{{Key: k}} }

// TestStateMachine walks attract -> playing -> gameover -> attract, plus the
// attract title/score cycle, the live high score, and pause in/out with the
// full-redraw-on-unpause guarantee.
func TestStateMachine(t *testing.T) {
	fake := &fakeSession{state: game.StatePlaying}
	sink := snd.NewStub(8)
	saved := -1
	a := New(Config{
		NewGame:       func() Session { return fake },
		HighScore:     1000,
		AttractTicks:  4,
		GameOverTicks: 3,
		Sink:          sink,
		SaveHigh:      func(v int) { saved = v },
	})

	// Starts in attract on the title screen, with a full redraw pending.
	if a.Mode() != ModeAttract {
		t.Fatalf("initial mode = %v, want ATTRACT", a.Mode())
	}
	if a.Screen() != attract.ScreenTitle {
		t.Fatalf("initial screen = %v, want TITLE", a.Screen())
	}
	if !a.TakeRedraw() {
		t.Fatal("initial TakeRedraw = false, want true (first paint)")
	}
	if a.TakeRedraw() {
		t.Fatal("second TakeRedraw = true, want false (flag not cleared)")
	}

	// Attract cycle: after AttractTicks idle updates the screen flips to SCORE.
	for i := 0; i < 4; i++ {
		a.Update(nil)
	}
	if a.Screen() != attract.ScreenScore {
		t.Fatalf("after cycle screen = %v, want SCORE", a.Screen())
	}
	if !a.TakeRedraw() {
		t.Fatal("screen change did not request a redraw")
	}

	// Fire starts a game: mode Playing, redraw pending, start cue posted, the new
	// session is seeded with the high score.
	a.Update(fire(term.KeyLaser))
	if a.Mode() != ModePlaying {
		t.Fatalf("after fire mode = %v, want PLAYING", a.Mode())
	}
	if !a.TakeRedraw() {
		t.Fatal("starting a game did not request a redraw")
	}
	if fake.high != 1000 {
		t.Fatalf("session high = %d, want 1000 (seeded)", fake.high)
	}
	if got := sink.Recent(); len(got) == 0 || got[len(got)-1] != snd.CmdGameStart {
		t.Fatalf("start command not posted; ring = %v", got)
	}

	// Live high score: rises with the current score during play.
	fake.score = 1500
	a.Update(nil)
	if a.High() != 1500 {
		t.Fatalf("live high = %d, want 1500", a.High())
	}
	if fake.high != 1500 {
		t.Fatalf("session high not updated live: %d, want 1500", fake.high)
	}

	// Pause: the game is not updated while paused, and pausing does not force a
	// full redraw.
	beforePause := fake.updates
	a.Update(fire(term.KeyPause))
	if !a.Paused() {
		t.Fatal("after P mode not paused")
	}
	if fake.updates != beforePause {
		t.Fatalf("session updated while paused (%d -> %d)", beforePause, fake.updates)
	}
	if a.TakeRedraw() {
		t.Fatal("pausing requested a redraw; only unpause should")
	}

	// Unpause: forces a full redraw (DESIGN.md §8/§4.3).
	a.Update(fire(term.KeyPause))
	if a.Paused() {
		t.Fatal("second P did not unpause")
	}
	if !a.TakeRedraw() {
		t.Fatal("unpause did not force a full redraw")
	}

	// Game over: the app detects it, persists the high score, and lingers.
	fake.state = game.StateGameOver
	a.Update(nil)
	if a.Mode() != ModeGameOver {
		t.Fatalf("after death mode = %v, want GAMEOVER", a.Mode())
	}
	if saved != 1500 {
		t.Fatalf("high score not persisted at game over: saved = %d, want 1500", saved)
	}

	// The game-over banner lingers GameOverTicks, then returns to attract/title.
	updatesAtGameOver := fake.updates
	for i := 0; i < 3; i++ {
		a.Update(nil)
	}
	if a.Mode() != ModeAttract {
		t.Fatalf("after linger mode = %v, want ATTRACT", a.Mode())
	}
	if a.Screen() != attract.ScreenTitle {
		t.Fatalf("returned to attract on screen %v, want TITLE", a.Screen())
	}
	if fake.updates != updatesAtGameOver {
		t.Fatalf("session updated during game-over linger (%d -> %d)", updatesAtGameOver, fake.updates)
	}
	if !a.TakeRedraw() {
		t.Fatal("return to attract did not request a redraw")
	}
}

// TestGameOverFireSkips lets a fire press skip the banner straight to attract.
func TestGameOverFireSkips(t *testing.T) {
	fake := &fakeSession{state: game.StatePlaying}
	a := New(Config{
		NewGame:       func() Session { return fake },
		GameOverTicks: 1000, // long, so only the fire-skip can end it in this test
	})
	a.Update(fire(term.KeyBomb)) // start
	fake.state = game.StateGameOver
	a.Update(nil) // detect game over
	if a.Mode() != ModeGameOver {
		t.Fatalf("mode = %v, want GAMEOVER", a.Mode())
	}
	a.Update(fire(term.KeyLaser)) // skip
	if a.Mode() != ModeAttract {
		t.Fatalf("fire did not skip to attract; mode = %v", a.Mode())
	}
}

// TestDrawSmoke exercises each screen's Draw path for panics and confirms it
// writes into the framebuffer.
func TestDrawSmoke(t *testing.T) {
	fake := &fakeSession{state: game.StatePlaying}
	a := New(Config{NewGame: func() Session { return fake }})
	f := gfx.NewFrame()

	a.Draw(f) // title
	a.Update(nil)
	for i := 0; i < DefaultAttractTicks; i++ { // flip to score table
		a.Update(nil)
	}
	a.Draw(f) // score table
	a.Update(fire(term.KeyLaser))
	a.Update(fire(term.KeyPause)) // pause
	a.Draw(f)                     // playing + pause overlay
	if !nonzero(f) {
		t.Fatal("Draw produced an all-black frame")
	}
}

func nonzero(f *gfx.Frame) bool {
	for _, p := range f.Pix {
		if p != 0 {
			return true
		}
	}
	return false
}
