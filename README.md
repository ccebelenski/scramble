# scramble

Konami's *Scramble* (1981), cloned for a stock Linux terminal.

- Truecolor Unicode half-block rendering at the arcade's native 224×256
  resolution — no kitty/sixel, no GUI toolkit, just ANSI escapes.
- Six scrolling sections (mountains, UFOs, fireballs, city, caves, base) as one
  continuous checkpointed mission, with a title/attract screen, high-score
  persistence, and pause.
- Arcade-accurate sound is a separate build thread: an emulated pair of
  AY-3-8910 PSGs playing register streams captured clean-room from the original
  sound program. **Sound is not yet wired in this build** — every trigger point
  posts a command to a stub sink (visible in the debug overlay); the audio path
  arrives in the sound thread (see `DESIGN.md` §8, "Sound thread").
- Go, Linux-only, MIT.

## Requirements

- **Go 1.23+** (module `github.com/ccebelenski/scramble`).
- A **truecolor** terminal (24-bit SGR: `ESC[38;2;r;g;bm`). Most modern
  emulators qualify (`COLORTERM=truecolor`).
- **Terminal size: at least 224 columns × 129 rows.** The playfield is 224×256
  pixels drawn two pixels per cell (`▀`, upper half block), so it needs a
  224×128 cell grid plus a spare row. If the window is too small the game pauses
  and shows the current and required size — maximize the window and shrink the
  font until it fits.
- **Font size guidance:** 224×128 cells is large. On a 1440p display a ~5×10 px
  cell is comfortable; on 1080p you need roughly a 4×8 px font. Use your
  terminal's zoom-out (`Ctrl`-`-`) to shrink glyphs. A monospace font with a
  solid, gap-free upper-half-block glyph looks best.

## Build, run, test

```
make build     # -> bin/scramble and bin/framedump
make run        # go run ./cmd/scramble (needs a real terminal >= 224x129)
make test        # unit tests
make race         # race-detector run of the whole suite
make vet           # go vet ./...
make bench          # renderer bytes/frame + ns/frame benchmarks
```

Or directly:

```
go run ./cmd/scramble
```

Useful flags:

- `-stage path/to/section.stg` — play a single stage in isolation (no mission
  wrapper, no attract screen flow around it is unaffected).
- `-headless N -script ".30 R120 Z10" -o out.ppm` — run N ticks of scripted
  input with no terminal and dump the final frame as a PPM plus a state summary
  (for spot-checking on a GUI-less box). Script tokens are `<key><ticks>` with
  key in `U D L R Z X .` (dot = idle).

## Controls

| Key | Action |
|---|---|
| Arrows / **WASD** | Move the ship (4-way, free within the left ⅔) |
| **Z** | Fire laser |
| **X** | Drop bomb (arcs; max 2 in flight) |
| **Fire (Z or X)** | Start a game from the attract screen |
| **P** | Pause / resume (dimmed overlay; resume forces a full redraw) |
| **Tab** | Toggle the FPS / hold-state / sound-command debug overlay |
| **Q** / **Ctrl-C** | Quit (restores the terminal on every exit path) |

### Input feel note

Terminals deliver key *presses* only (no releases), so held-movement is
synthesized from OS autorepeat with a two-phase hold timeout. If controls feel
laggy, raise your keyboard repeat rate, e.g.:

```
xset r rate 200 40
```

## Gameplay

Fly one continuous mission of six scrolling sections — **Mountains → UFOs →
Fireballs → City → Caves → Base** — without hitting terrain, enemies, or running
out of fuel. Bomb fuel tanks to refill the gauge (the Caves are your last
top-up; the Base has none). Reach and bomb the **Main Base** to complete the
mission; it then loops back to section 1 with faster fuel drain and enemies.

Scoring (arcade values): ground missile **50**, in-flight missile **80**, UFO
**100**, fuel tank **150**, Main Base **800**, plus **10 points per second**
survived. You start with **3** lives and earn one extra at **10,000**. Dying
respawns you at the current section's checkpoint with a full tank.

The attract screen cycles between the **SCRAMBLE** title and a **SCORE TABLE**;
press a fire key to start. Game over returns to the attract screen.

### High score

The top score is persisted to **`~/.scramble_hs`** (a single plain-text decimal
integer, with an XDG-respecting fallback if no home directory is available). It
is shown live in the HUD and saved when beaten.

## Sound

The audio path emulates the two AY-3-8910 PSGs of the Scramble sound board
(`internal/ay`, a behavioural port of the MIT-licensed
[ayumi](https://github.com/true-grue/ayumi) core: same non-linear volume DAC,
17-bit noise LFSR, and envelope shapes). Effects are stored as `.ayl` register
logs — timestamped `time_us chip reg value` lines (`DESIGN.md` §7.3) — and
rendered by `cmd/ayplay`.

`ayplay` renders a script to a WAV file with **no audio device required**, which
is how sound is verified on the headless dev VM:

```
make ayplay                                            # builds bin/ayplay (WAV-only)
./bin/ayplay -wav out.wav assets/effects/synthetic/scale.ayl
./bin/ayplay -wav out.wav -dur 3 file.ayl              # cap the render length
```

Output is 16-bit PCM, mono, 48 kHz. Hand-written demonstration scripts live in
`assets/effects/synthetic/` (`scale`, `envelope`, `noise`, `two_chip`).

**Live speaker playback** uses [ebitengine/oto](https://github.com/ebitengine/oto)
and is compiled in only behind a build tag (it needs ALSA/PipeWire dev tooling,
so it does not build on the headless VM):

```
make ayplay-audio                    # go build -tags audio ./cmd/ayplay
./bin/ayplay-audio file.ayl          # plays through the default audio device
```

Without `-tags audio`, `ayplay` given no `-wav` explains that it can only render
to WAV.

### Sound ROMs

Building and playing the *game* needs no ROMs. Regenerating the *captured*
effect data (the eventual `assets/effects/*.ayl` from the real sound program)
uses `cmd/soundlog`, which runs the original sound-board ROM images from a
git-ignored `roms/` directory you supply yourself. The repo ships no Konami
content.

## More

- **`DESIGN.md`** — the full approved specification (architecture, rendering,
  input, game spec, sound, milestones, clean-room rules).
- **`PROGRESS.md`** — living build tracker and per-milestone status.
- **`assets/reference/NOTES.md`** — the reference fact file (hardware, palette,
  sprites, sections, scoring, HUD) with sources.
