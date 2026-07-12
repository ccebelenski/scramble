# scramble

Konami's *Scramble* (1981), cloned for a stock Linux terminal.

<p align="center">
  <img src="docs/screenshot-mountains.png" width="45%" alt="Section 1 — Mountains, rendered as terminal half-blocks">
  <img src="docs/screenshot-greatwall.png" width="45%" alt="Section 4 — The Great Wall, brick battlement columns">
</p>

*Every pixel above is a terminal cell — `▀` glyphs with 24-bit color.*

- Truecolor Unicode half-block rendering of the arcade's native 224×256
  playfield, **auto-fit** to your terminal — the largest integer downscale
  (1:1, 2:1, or 3:1) that fits, letterboxed and re-picked on resize — no
  kitty/sixel, no GUI toolkit, just ANSI escapes.
- Six scrolling sections (Mountains, Cavern, Fireballs, Great Wall, Maze, The
  Base) as one continuous checkpointed mission, with a title/attract screen,
  high-score persistence, and pause.
- Arcade-accurate sound is a separate build thread: an emulated pair of
  AY-3-8910 PSGs playing register streams captured clean-room from the original
  sound program. **Sound is not yet wired in this build** — every trigger point
  posts a command to a stub sink (visible in the debug overlay); the audio path
  arrives in the sound thread (see `DESIGN.md` §8, "Sound thread").
- Go, Linux-only, MIT.

## Requirements

- **Linux.** (Raw-terminal I/O and the audio tooling target Linux only.)
- **Go 1.23+** (module `github.com/ccebelenski/scramble`).
- A **truecolor** terminal (24-bit SGR: `ESC[38;2;r;g;bm`). Most modern
  emulators qualify (`COLORTERM=truecolor`).
- **Terminal size: at least 75 columns × 43 rows.** The game renders the native
  224×256 playfield and auto-fits it to your window by picking the largest
  integer downscale factor that fits, drawn two pixels per cell (`▀`, upper half
  block) and letterboxed centered. It re-picks on resize. If the window is
  smaller than the 3:1 floor the game pauses and shows the current size plus the
  thresholds below. Pin a factor with `-scale 1|2|3` (a pinned factor that
  doesn't fit shows the same resize prompt).

  | Scale | Cell grid | Minimum terminal | Notes |
  |------:|:---------:|:----------------:|-------|
  | 3:1   | 75 × 43   | **75 × 43**      | Floor. Fits an ordinary maximized window; HUD/score text is not legible at this scale (the 3×5 px font shrinks below a pixel) — shapes and terrain read fine |
  | 2:1   | 112 × 64  | 112 × 64         | Comfortable middle ground; HUD text still too small to read |
  | 1:1   | 224 × 128 | 224 × 129        | **Full fidelity** — every HUD digit and the debug overlay are crisp |

- **Full-fidelity (1:1) font guidance:** a 224×128 cell grid is large. On a
  1440p display a ~5×10 px cell is comfortable; on 1080p you need roughly a 4×8
  px font. Use your terminal's zoom-out (`Ctrl`-`-`) to shrink glyphs. A
  monospace font with a solid, gap-free upper-half-block glyph looks best. If you
  can't get there, 2:1 or 3:1 auto-fit keeps the game fully playable — only the
  HUD text legibility is traded away.

## Build, run, test

```
make build     # -> bin/scramble and bin/framedump
make run        # go run ./cmd/scramble (needs a real terminal >= 75x43)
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

- `-scale 1|2|3` — pin the downscale factor instead of auto-fitting (0/unset =
  auto). Headless, a factor > 1 dumps the **downscaled** buffer so you see
  exactly which cells will show.
- `-stage path/to/section.stg` — play a single stage in isolation (no mission
  wrapper, no attract screen flow around it is unaffected).
- `-headless N -script ".30 R120 Z10" -o out.ppm` — run N ticks of scripted
  input with no terminal and dump the final frame as a PPM plus a state summary
  (for spot-checking on a GUI-less box). Script tokens are `<key><ticks>` with
  key in `U D L R Z X .` (dot = idle). Add `-scale 2` or `-scale 3` to dump the
  downscaled cell buffer.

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

The game detects the **kitty keyboard protocol** at startup (Ghostty, kitty,
foot, WezTerm, alacritty, …). When it is available you get **exact control
automatically**: real key press/release events, so a direction is held for
precisely as long as you hold the key — no autorepeat guesswork. The debug
overlay (Tab) shows `INPUT KITTY-PROTO` in that case.

On a terminal without the protocol (`INPUT AUTOREPEAT`), there are no key-release
events, so held-movement is synthesized from OS autorepeat with a two-phase hold
timeout. Two knobs let you dial the feel to your keyboard:

```
scramble -hold-initial 150 -hold-repeat 150   # milliseconds (defaults shown)
```

`-hold-initial` is how long a single tap counts as "held" before autorepeat kicks
in; `-hold-repeat` is the hold window after each autorepeat event. Lower =
crisper stops, higher = smoother bridging of the autorepeat gap. Raising your
keyboard repeat rate also helps:

```
xset r rate 200 40
```

## Gameplay

Fly one continuous mission of six scrolling sections — **Mountains → Cavern
(UFO chain) → Fireballs → Great Wall → Maze → The Base** — without hitting
terrain, enemies, or running out of fuel. Shoot or bomb fuel tanks to refill
the gauge (the Maze is your last top-up; the Base has none). Reach and bomb the
**Main Base** to complete the mission; it then loops back to section 1 with
faster fuel drain and enemies.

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

`soundlog` is a headless simulation of the Scramble sound board (a Z80 running
the sound ROM, the command latch + interrupt, the two AY-3-8910 register ports,
and the counter-derived timer the program polls for tempo — `DESIGN.md` §7.1/
§7.4). It **records** register writes with cycle-accurate timestamps rather than
synthesising audio, so it builds and runs with no ALSA and no audio device.

**ROM files** (parent `scramble` set, sound-CPU region — file names/sizes are
derived from MAME's `ROM_START(scramble)` and are marked `[VALIDATE-ON-ROM]` in
`internal/soundboard/board.go` until confirmed against a real dump):

```
roms/ot1.5c   2048 bytes   loads at 0x0000
roms/ot2.5d   2048 bytes   loads at 0x0800
roms/ot3.5e   2048 bytes   loads at 0x1000
```

```
make soundlog                                                   # builds bin/soundlog (no audio libs)
./bin/soundlog -roms roms/ -scan -ms 2000                       # list every command byte that makes AY activity
./bin/soundlog -roms roms/ -cmd 0x04 -ms 4000 -o assets/effects/cmd04.ayl
./bin/soundlog -roms roms/ -scan -ms 2000 -o-dir capture/       # scan and dump each active cmd to capture/
```

`-scan` sweeps all 256 command bytes (each for `-ms` milliseconds) and prints
which produce register writes; it writes nothing unless `-o-dir` is given. A
single `-cmd` capture goes to `-o` (or stdout). Output is the `.ayl` format
above (`DESIGN.md` §7.3), round-trip compatible with `cmd/ayplay`.

**Workstation capture workflow** (the S2 sound-thread task — needs `roms/`, and
a real terminal + speakers for the by-ear gate):

1. **Scan** to find the live command bytes: `soundlog -roms roms/ -scan -ms 2000`.
2. **Capture** each active command to a file:
   `soundlog -roms roms/ -cmd 0xNN -ms 4000 -o assets/effects/cmdNN.ayl`.
3. **Audition** each with `ayplay` (`make ayplay-audio && ./bin/ayplay-audio
   assets/effects/cmdNN.ayl`) and A/B against a longplay — this is the gate that
   catches a wrong timer (everything would play at the wrong tempo).
4. **Name** the effect (`cmd04` → `bomb-drop`) in the file's `# ...` header and,
   for the driver, in `internal/snd/commands.go`; **commit** the `.ayl` files
   (parameters, not code — `DESIGN.md` §10). ROMs never leave `roms/`.

> The Konami-specific facts `soundlog` relies on (memory map, port numbers, ROM
> load list, and especially the sound timer's bit pattern) were read from MAME's
> Galaxian/Scramble driver and are all tagged `[VALIDATE-ON-ROM]` in
> `internal/soundboard/board.go`. The synthetic-ROM test suite
> (`internal/soundboard/board_test.go`) proves the harness plumbing end-to-end
> without any ROM; the tagged facts still need confirming on the first real
> capture run.

## More

- **`DESIGN.md`** — the full approved specification (architecture, rendering,
  input, game spec, sound, milestones, clean-room rules).
- **`PROGRESS.md`** — living build tracker and per-milestone status.
- **`assets/reference/NOTES.md`** — the reference fact file (hardware, palette,
  sprites, sections, scoring, HUD) with sources.

## License & provenance

[MIT](LICENSE). This is a from-scratch hobby clone written for the love of the
machine: all code, pixel art, and stage data were authored for this project
(art transcribed by eye from reference screenshots; sound-effect data is
captured as chip register *behavior*, never extracted code — see `DESIGN.md`
§10 for the clean-room rules). No Konami assets are included or required to
build and play. *Scramble* is a trademark of its respective owners; this
project is not affiliated with or endorsed by Konami.
