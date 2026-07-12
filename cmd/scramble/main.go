// Command scramble is the game binary. At milestone M2 it runs the real 60 Hz
// fixed-timestep simulation (internal/game) — scrolling area-1 test terrain, a
// player ship with two-phase hold-to-move input, terrain collision, and the
// death/respawn/lives loop — rendering each frame through the M1 pipeline
// (gfx.Frame -> internal/term diff renderer -> one stdout Write). A Tab-toggleable
// debug overlay shows FPS, the feel-critical hold state, and recent sound commands.
//
// The -headless flag runs N ticks of scripted input WITHOUT a terminal and dumps
// the final frame as a PPM plus a state summary, so an orchestrator on a GUI-less
// box can spot-check gameplay visually (DESIGN.md §8/§9).
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/ccebelenski/scramble/internal/app"
	"github.com/ccebelenski/scramble/internal/attract"
	"github.com/ccebelenski/scramble/internal/game"
	"github.com/ccebelenski/scramble/internal/gfx"
	"github.com/ccebelenski/scramble/internal/hs"
	"github.com/ccebelenski/scramble/internal/snd"
	"github.com/ccebelenski/scramble/internal/term"
)

const (
	tickHz       = game.TickHz
	soundRingLen = 16
)

func main() {
	headless := flag.Int("headless", 0, "run N ticks of scripted input with no terminal, then dump a PPM + state summary")
	script := flag.String("script", "", "headless input script: space-separated <key><ticks> tokens, key in U/D/L/R/Z/X/. (idle), e.g. \".30 R120 Z10 X5\"")
	out := flag.String("o", "scramble_headless.ppm", "headless PPM output path ('-' = stdout binary, summary then goes to stderr)")
	stage := flag.String("stage", "", "path to a single .stg stage file for isolated testing (default: the full six-section mission)")
	scale := flag.Int("scale", 0, "downscale factor to pin: 1|2|3 (0 = auto-fit the terminal). Headless: >1 dumps the DOWNSCALED buffer as PPM")
	holdInitial := flag.Int("hold-initial", 0, "legacy-fallback hold: ms a tap stays 'held' before the first autorepeat (0 = default 150; ignored on kitty-protocol terminals)")
	holdRepeat := flag.Int("hold-repeat", 0, "legacy-fallback hold: ms a direction stays held after an autorepeat event (0 = default 150; ignored on kitty-protocol terminals)")
	flag.Parse()

	if *scale < 0 || *scale > term.MaxScaleFactor {
		fmt.Fprintf(os.Stderr, "scramble: -scale must be 0 (auto) or 1..%d\n", term.MaxScaleFactor)
		os.Exit(2)
	}

	if *holdInitial < 0 || *holdRepeat < 0 {
		fmt.Fprintln(os.Stderr, "scramble: -hold-initial/-hold-repeat must be >= 0")
		os.Exit(2)
	}
	feel := feelConfig{
		holdInitialTicks: msToTicks(*holdInitial),
		holdRepeatTicks:  msToTicks(*holdRepeat),
	}

	if *headless > 0 {
		os.Exit(runHeadless(*headless, *script, *out, *stage, *scale))
	}

	t := term.New()
	if err := t.Enter(); err != nil {
		fmt.Fprintln(os.Stderr, "scramble:", err)
		os.Exit(1)
	}

	// Guaranteed teardown on normal return AND on panic: restore the terminal first,
	// then re-panic so the trace prints against a sane tty (DESIGN.md §3/§4.4).
	exitCode := 0
	defer func() {
		t.Exit()
		if r := recover(); r != nil {
			panic(r)
		}
		os.Exit(exitCode)
	}()

	exitCode = run(t, *stage, *scale, feel)
}

// feelConfig carries the runtime input-feel knobs from the -hold-* flags into the
// game. Both are in game ticks (0 => the game derives the default from
// term.HoldInitial/HoldRepeat). They tune only the legacy autorepeat fallback; a
// kitty-protocol terminal uses real releases and ignores them.
type feelConfig struct {
	holdInitialTicks int64
	holdRepeatTicks  int64
}

// msToTicks converts a flag's milliseconds to whole game ticks (0 stays 0 = "use
// the built-in default").
func msToTicks(ms int) int64 {
	if ms <= 0 {
		return 0
	}
	return game.TicksFor(time.Duration(ms)*time.Millisecond, tickHz)
}

// loadArt loads the ship plus every M3 combat sprite/animation from
// assets/sprites; dimensions drive movement/collision so a missing sprite is
// fatal (never hardcode sizes — the art is committed).
func loadArt() (*game.Config, error) {
	dir := gfx.FindAssetDir("assets/sprites")
	if dir == "" {
		return nil, fmt.Errorf("could not locate assets/sprites")
	}
	one := func(name string) (*gfx.Sprite, error) {
		return gfx.LoadSprite(dir+"/"+name, gfx.DefaultLegend)
	}
	frames := func(name string) ([]*gfx.Sprite, error) {
		return gfx.LoadFrames(dir, name, gfx.DefaultLegend)
	}

	ship, err := one("ship.spr")
	if err != nil {
		return nil, err
	}
	shipAnim, err := frames("ship")
	if err != nil {
		return nil, err
	}
	rocket, err := one("rocket.spr")
	if err != nil {
		return nil, err
	}
	fuel, err := one("fuel.spr")
	if err != nil {
		return nil, err
	}
	laser, err := one("laser.spr")
	if err != nil {
		return nil, err
	}
	bomb, err := one("bomb.spr")
	if err != nil {
		return nil, err
	}
	rocketFly, err := frames("rocket_fly")
	if err != nil {
		return nil, err
	}
	explAir, err := frames("explode_air")
	if err != nil {
		return nil, err
	}
	explGround, err := frames("explode_ground")
	if err != nil {
		return nil, err
	}
	ufo, err := one("ufo.spr")
	if err != nil {
		return nil, err
	}
	ufoBurst, err := frames("ufo_burst")
	if err != nil {
		return nil, err
	}
	fireball, err := frames("fireball")
	if err != nil {
		return nil, err
	}
	baseSpr, err := one("base.spr")
	if err != nil {
		return nil, err
	}
	mystery, err := one("mystery.spr")
	if err != nil {
		return nil, err
	}
	score100, err := one("score_100.spr")
	if err != nil {
		return nil, err
	}
	score200, err := one("score_200.spr")
	if err != nil {
		return nil, err
	}
	score300, err := one("score_300.spr")
	if err != nil {
		return nil, err
	}
	return &game.Config{
		Ship:          ship,
		ShipAnim:      shipAnim,
		Rocket:        rocket,
		RocketFly:     rocketFly,
		Fuel:          fuel,
		Laser:         laser,
		Bomb:          bomb,
		ExplodeAir:    explAir,
		ExplodeGround: explGround,
		UFO:           ufo,
		UFOBurst:      ufoBurst,
		Fireball:      fireball,
		Base:          baseSpr,
		Mystery:       mystery,
		ScorePops:     [3]*gfx.Sprite{score100, score200, score300},
	}, nil
}

// newGame wires a Game with the loaded art and a sink. By default (stagePath "")
// it loads the full six-section mission (assets/stages/section1..6.stg) as one
// continuous, checkpointed run (M4). A non-empty stagePath instead loads that
// single .stg for isolated testing (the -stage flag), with no mission wrapper. If
// neither the mission nor a stage can be located it falls back to the M2 generator.
func newGame(sink snd.Sink, stagePath string, feel feelConfig, realReleases bool) (*game.Game, error) {
	cfg, err := loadArt()
	if err != nil {
		return nil, err
	}
	cfg.Sink = sink
	cfg.HoldInitialTicks = feel.holdInitialTicks
	cfg.HoldRepeatTicks = feel.holdRepeatTicks
	cfg.RealReleases = realReleases

	if stagePath != "" {
		st, serr := game.LoadStage(stagePath)
		if serr != nil {
			return nil, fmt.Errorf("load stage %s: %w", stagePath, serr)
		}
		cfg.Terrain = st
		cfg.Spawns = st.Spawns()
		return game.New(*cfg), nil
	}

	if d := gfx.FindAssetDir("assets/stages"); d != "" {
		m, merr := game.LoadMission(d)
		if merr != nil {
			return nil, fmt.Errorf("load mission: %w", merr)
		}
		cfg.Mission = m
		cfg.Terrain = m.Terrain()
		cfg.Spawns = m.Spawns()
		return game.New(*cfg), nil
	}
	cfg.Terrain = game.NewGenTerrain(0)
	return game.New(*cfg), nil
}

// run drives the interactive loop — attract screen, gameplay, pause, game over,
// high-score persistence — and returns the process exit code (DESIGN.md §8 M5).
// The attract/play/game-over state machine lives in internal/app; this function
// owns the terminal, the 60 Hz ticker, input draining, and the renderer.
func run(t *term.Terminal, stagePath string, pinScale int, feel feelConfig) int {
	reader := term.NewReader(t.In())

	// Kitty keyboard-protocol detection (DESIGN.md §5): probe before starting the
	// decode loop. On support, push kitty mode (Exit pops it on every teardown path)
	// and give the simulation the true held-state path via real key releases.
	kittyActive := reader.Probe(t.Out(), term.KittyProbeTimeout)
	if kittyActive {
		_ = t.PushKitty()
	}
	reader.Start()
	defer reader.Stop()

	inputMode := "AUTOREPEAT"
	if kittyActive {
		inputMode = "KITTY-PROTO"
	}

	sink := snd.NewStub(soundRingLen)
	defer sink.Close()

	// Load art once (sprite dimensions are load-bearing) and validate that a game
	// can be built before entering the loop.
	cfg, err := loadArt()
	if err != nil {
		fmt.Fprintln(os.Stderr, "scramble:", err)
		return 1
	}
	cfg.Sink = sink
	if _, gerr := newGame(sink, stagePath, feel, kittyActive); gerr != nil {
		fmt.Fprintln(os.Stderr, "scramble:", gerr)
		return 1
	}

	// Enemy icons for the score-table attract screen.
	art := attract.Art{Rocket: cfg.Rocket, UFO: cfg.UFO, Fuel: cfg.Fuel, Base: cfg.Base}
	if len(cfg.RocketFly) > 0 {
		art.RocketFly = cfg.RocketFly[0]
	}

	hsPath := hs.DefaultPath()
	startHigh := hs.Load(hsPath)

	a := app.New(app.Config{
		NewGame:   func() app.Session { g, _ := newGame(sink, stagePath, feel, kittyActive); return g },
		Art:       art,
		HighScore: startHigh,
		Sink:      sink,
		SaveHigh:  func(v int) { _ = hs.Save(hsPath, v) },
	})

	st := &loop{
		out:       t.Out(),
		sink:      sink,
		app:       a,
		renderer:  term.NewRenderer(),
		work:      gfx.NewFrame(),
		lastTick:  time.Now(),
		debug:     false,
		pinned:    pinScale,
		inputMode: inputMode,
	}
	st.selectScale(t) // pick the initial auto/pinned scale before the first frame

	ticker := time.NewTicker(time.Second / tickHz)
	defer ticker.Stop()

	// One reusable per-tick event buffer (movement/fire/pause events for the app).
	events := make([]term.Event, 0, 32)

	for {
		select {
		case <-ticker.C:
			events = events[:0]
			quit := false
		drain:
			for {
				select {
				case ev := <-reader.Events():
					switch ev.Key {
					case term.KeyQuit:
						// Act on press only; kitty repeat/release for 'q' are swallowed.
						if ev.Type == term.EventPress {
							quit = true
						}
					case term.KeyToggleDebug:
						if ev.Type == term.EventPress {
							st.debug = !st.debug
							st.renderer.Invalidate()
						}
					default:
						events = append(events, ev)
					}
				default:
					break drain
				}
			}
			if quit {
				if a.High() > startHigh {
					_ = hs.Save(hsPath, a.High())
				}
				return 0
			}
			a.Update(events)
			if a.TakeRedraw() {
				st.renderer.Invalidate()
			}
			st.frame(t)

		case <-t.Resized():
			// Re-pick the scale (auto) and recenter the letterbox; Configure forces
			// a full redraw + one-shot margin clear.
			st.selectScale(t)
		}
	}
}

// loop holds interactive-mode presentation state (the state machine is in *app.App).
type loop struct {
	out      *os.File
	sink     *snd.Stub
	app      *app.App
	renderer *term.Renderer
	work     *gfx.Frame      // native 224x256 framebuffer; everything draws here
	down     *gfx.Downscaler // nil at 1:1; set to a reused downscaler at 2:1/3:1

	pinned      int  // 0 = auto-fit; 1|2|3 = pinned by -scale
	factor      int  // current active downscale factor (0 = not yet selected)
	displayable bool // false = terminal too small for the (auto floor / pinned) scale

	debug     bool
	inputMode string // "KITTY-PROTO" or "AUTOREPEAT" — shown in the debug overlay
	lastTick  time.Time
	fps       float64
	frameNs   int64
}

// selectScale re-measures the terminal and (re)configures the renderer + downscaler
// for the current auto/pinned scale (DESIGN.md §4.1). Auto picks the best factor
// that fits; pinned uses -scale and does not auto-downgrade. When nothing fits it
// sets displayable=false so frame() shows the resize prompt. Called on startup and
// on every SIGWINCH; not the per-frame path.
func (l *loop) selectScale(t *term.Terminal) {
	cols, rows, err := t.Size()
	if err != nil {
		l.displayable = false
		return
	}
	var factor int
	var ok bool
	if l.pinned != 0 {
		if term.FitsScale(l.pinned, cols, rows) {
			factor, ok = l.pinned, true
		}
	} else {
		factor, ok = term.SelectScale(cols, rows)
	}
	if !ok {
		l.displayable = false
		return
	}
	l.displayable = true
	if factor != l.factor {
		if factor > 1 {
			l.down = gfx.NewDownscaler(factor)
		} else {
			l.down = nil
		}
		l.factor = factor
	}
	pw, ph := gfx.PlayW, gfx.PlayH
	if l.down != nil {
		pw, ph = l.down.W(), l.down.H()
	}
	l.renderer.Configure(pw, ph, cols, rows)
}

// frame renders one frame: the current app screen plus the optional debug overlay
// (only during play).
func (l *loop) frame(t *term.Terminal) {
	start := time.Now()
	dt := start.Sub(l.lastTick)
	l.lastTick = start
	if dt > 0 {
		inst := float64(time.Second) / float64(dt)
		if l.fps == 0 {
			l.fps = inst
		} else {
			l.fps = l.fps*0.9 + inst*0.1
		}
	}

	// Pause on a too-small terminal with the resize prompt (DESIGN.md §4.1). The
	// scale (and displayable flag) is chosen in selectScale on startup/resize.
	if !l.displayable {
		cols, rows, _ := t.Size()
		_ = term.WriteResizePrompt(l.out, cols, rows)
		return
	}

	// Draw the playfield only (no HUD) into the native frame, then downscale, then
	// draw the HUD into the FINAL buffer at 1:1 so its text stays cell-sharp at
	// 2:1/3:1 (DESIGN.md §4.1 revised; game.DrawHUDBuf). At 1:1 the native buffer
	// is the final buffer, so the HUD is drawn straight into it.
	l.app.DrawPlayfield(l.work)
	if l.debug && l.app.Mode() == app.ModePlaying {
		l.drawOverlay()
	}
	buf, bw, bh := l.work.Pix, gfx.PlayW, gfx.PlayH
	if l.down != nil {
		buf = l.down.Scale(l.work)
		bw, bh = l.down.W(), l.down.H()
	}
	if st, ok := l.app.HUDState(); ok && l.app.HasHUD() {
		game.DrawHUDBuf(buf, bw, bh, st)
	}
	_, _ = l.renderer.RenderToBuf(l.out, buf)

	l.frameNs = time.Since(start).Nanoseconds()
}

// drawOverlay draws the FPS/frametime line, the hold-state/game debug lines, and
// the recent sound-command ring using the built-in font (DESIGN.md §8).
func (l *loop) drawOverlay() {
	f := l.work
	y := 20
	pauseTag := ""
	if l.app.Paused() {
		pauseTag = " PAUSED"
	}
	gfx.DrawText(f, 4, y, fmt.Sprintf("FPS %5.1f MS %5.2f INPUT %s%s", l.fps, float64(l.frameNs)/1e6, l.inputMode, pauseTag), gfx.LavenderWhite)
	y += gfx.FontH + 2
	gfx.DrawText(f, 4, y, "WASD/ARROWS MOVE  Z X FIRE  P PAUSE  TAB DEBUG  Q QUIT", gfx.Cyan)

	for _, ln := range l.app.DebugLines() {
		y += gfx.FontH + 2
		gfx.DrawText(f, 4, y, ln, gfx.LavenderWhite)
	}

	y += gfx.FontH + 2
	gfx.DrawText(f, 4, y, fmt.Sprintf("SND POSTED %d RING %s", l.sink.Total(), formatRing(l.sink.Recent())), gfx.Yellow)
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

// runHeadless simulates n ticks of scripted input with no terminal, then writes the
// final frame PPM and a state summary (DESIGN.md §8/§9 spot-check path). When
// scale > 1 the frame is downscaled (majority vote) first and the DOWNSCALED
// indexed buffer is dumped, so an orchestrator sees exactly which cells the game
// will show at 2:1/3:1 (DESIGN.md §4.1).
func runHeadless(n int, script, out, stagePath string, scale int) int {
	sink := snd.NewStub(soundRingLen)
	// Headless runs the legacy path (no terminal to probe); scripted input is
	// press-only, so the two-phase timeout governs held-state as before.
	g, err := newGame(sink, stagePath, feelConfig{}, false)
	if err != nil {
		fmt.Fprintln(os.Stderr, "scramble -headless:", err)
		return 1
	}

	plan, err := parseScript(script)
	if err != nil {
		fmt.Fprintln(os.Stderr, "scramble -headless: bad script:", err)
		return 1
	}
	for i := 0; i < n; i++ {
		g.Update(scriptEvents(plan, i))
	}

	f := gfx.NewFrame()
	g.Draw(f)

	// Select the pixel buffer + dimensions to dump: native, or a downscale.
	dumpPix, dumpW, dumpH := f.Pix, gfx.PlayW, gfx.PlayH
	if scale > 1 {
		d := gfx.NewDownscaler(scale)
		dumpPix, dumpW, dumpH = d.Scale(f), d.W(), d.H()
	}

	summaryTo := os.Stdout
	if out == "-" {
		if err := gfx.WritePPMBuf(os.Stdout, dumpPix, dumpW, dumpH); err != nil {
			fmt.Fprintln(os.Stderr, "scramble -headless: write ppm:", err)
			return 1
		}
		summaryTo = os.Stderr
	} else {
		if err := gfx.WritePPMFileBuf(out, dumpPix, dumpW, dumpH); err != nil {
			fmt.Fprintln(os.Stderr, "scramble -headless: write ppm:", err)
			return 1
		}
	}

	fmt.Fprintf(summaryTo, "scramble headless: %d ticks, script %q, scale %d\n", n, script, scale)
	if out != "-" {
		fmt.Fprintf(summaryTo, "ppm: %s (%dx%d)\n", out, dumpW, dumpH)
	}
	fmt.Fprintln(summaryTo, g.StateSummary())
	fmt.Fprintf(summaryTo, "sound: posted=%d ring=%s\n", sink.Total(), formatRing(sink.Recent()))
	for _, ln := range g.DebugLines() {
		fmt.Fprintln(summaryTo, "  "+ln)
	}
	return 0
}

// scriptToken is one held segment of a headless input plan.
type scriptToken struct {
	key   term.Key // KeyNone for idle
	ticks int
}

// parseScript parses space-separated <key><ticks> tokens, key one of
// U/D/L/R/Z/X/. (dot = idle). e.g. ".30 R120 U40". A press of the token's key is
// injected on EVERY tick of the segment (simulating OS autorepeat while held).
func parseScript(s string) ([]scriptToken, error) {
	var out []scriptToken
	for _, tok := range fieldsSpace(s) {
		if len(tok) < 2 {
			return nil, fmt.Errorf("token %q too short", tok)
		}
		var k term.Key
		switch tok[0] {
		case 'U', 'u':
			k = term.KeyUp
		case 'D', 'd':
			k = term.KeyDown
		case 'L', 'l':
			k = term.KeyLeft
		case 'R', 'r':
			k = term.KeyRight
		case 'Z', 'z':
			k = term.KeyLaser
		case 'X', 'x':
			k = term.KeyBomb
		case '.':
			k = term.KeyNone
		default:
			return nil, fmt.Errorf("unknown key %q in token %q", string(tok[0]), tok)
		}
		nn := 0
		for _, c := range tok[1:] {
			if c < '0' || c > '9' {
				return nil, fmt.Errorf("bad tick count in token %q", tok)
			}
			nn = nn*10 + int(c-'0')
		}
		out = append(out, scriptToken{key: k, ticks: nn})
	}
	return out, nil
}

// scriptEvents returns the events to feed at tick i (0-based). A held movement/fire
// key emits one event per tick within its segment; idle emits none.
func scriptEvents(plan []scriptToken, i int) []term.Event {
	acc := 0
	for _, tk := range plan {
		if i < acc+tk.ticks {
			if tk.key == term.KeyNone {
				return nil
			}
			return []term.Event{{Key: tk.key}}
		}
		acc += tk.ticks
	}
	return nil
}

// fieldsSpace splits on ASCII spaces, dropping empties (avoids importing strings for
// one call and keeps the tokenizer explicit).
func fieldsSpace(s string) []string {
	var out []string
	start := -1
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' || s[i] == '\n' {
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}
