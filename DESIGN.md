# Terminal Scramble — Design Specification

**Status:** Approved design, ready for implementation.
**Design session:** 2026-07-11 (ccebelenski + Claude Fable 5).
**Implementer:** Claude Opus — this document is written to be sufficient without the
design conversation. Where a judgment call is left open it is marked **[IMPL]**;
where a fact needs verification against reference material it is marked **[TBV]**.

---

## 1. What this is

A clone of Konami's **Scramble** (1981) that runs entirely in a stock Linux terminal
emulator — no graphics protocols (no kitty/sixel/iTerm), no GUI toolkit. Plain ANSI
escape sequences render the game; a real-time synthesizer core emulates the original
sound hardware (two AY-3-8910 PSGs) for **arcade-accurate audio**, with effect data
reverse-engineered clean-room from the original sound ROM.

The two non-negotiable pillars, in priority order:

1. **Accurate sound** — the audio path emulates the actual chips and plays register
   streams captured from the original sound program's behavior.
2. **Native-resolution terminal graphics** — the full 224×256 arcade playfield
   rendered as truecolor Unicode half-blocks.

A faithful Scramble engine gets **Super Cobra** nearly free (same Konami board
family); that is an explicit non-goal for v1 but nothing in the design may preclude it.

### Decisions already made (do not relitigate)

| Decision | Choice | Rationale |
|---|---|---|
| Language | **Go** (1.22+) | Goroutines fit the render/audio/input split; sub-ms GC pauses are irrelevant against a 30–50 ms audio buffer; single static binary |
| Rendering | **Auto-fit integer scaling** (superseded "native-res only" after owner QA 2026-07-12) | Largest integer downscale (1:1 → 2:1 → 3:1) that fits the window, letterboxed, re-picked on resize; `-scale` pins. Floor ≈75×43 cells. Non-integer scaling rejected (smears pixel art) |
| Platform | **Linux only** | One audio stack, one terminal model. No portability shims |
| License | **MIT** | Permits porting the MIT-licensed `ayumi` AY core as reference. MAME source may be *read* for behavioral understanding, never copied |
| Sound data | **Local headless Z80 harness** (this repo) runs the original sound ROM and logs AY register writes | No MAME, no GUI needed. See §7 |
| No Rust | Owner's call | — |

---

## 2. Repository layout

```
scramble/
├── DESIGN.md            this file
├── CLAUDE.md            implementer conventions (read first each session)
├── README.md
├── LICENSE              MIT
├── Makefile             build / test / run / capture targets
├── go.mod
├── cmd/
│   ├── scramble/        the game binary
│   ├── soundlog/        Z80 sound-board harness → register logs (§7)
│   └── ayplay/          plays a register log through the AY core (audition/debug)
├── internal/
│   ├── term/            raw mode, screen setup/teardown, input decoding, renderer
│   ├── gfx/             framebuffer, palette, sprite loading/blitting
│   ├── ay/              AY-3-8910 core, dual-chip mixer, resampler
│   ├── snd/             sound driver: command byte → script playback → audio device
│   └── game/            entities, stages, collision, scoring, fuel, state machine
├── assets/
│   ├── sprites/         *.spr — text-format pixel art (§6.3)
│   ├── stages/          *.stg — terrain + spawn data (§6.4)
│   └── effects/         *.ayl — captured AY register logs (§7.3)
└── roms/                git-ignored; user-supplied sound ROM images for capture only
```

**Never commit `roms/`.** The shipped game contains zero Konami bytes: sprites are
hand-transcribed art, terrain is hand-authored data, sound effects are behavioral
register logs (parameters, not code). See §10 for the clean-room rules.

---

## 3. Process architecture

Three goroutines plus the audio callback:

```
┌─────────────┐  key events   ┌──────────────────┐   cell diff    ┌────────────┐
│ input reader ├──channel────▶│  game loop 60 Hz  ├──[]byte frame─▶│  stdout    │
│ (stdin, raw) │              │ update ▸ render   │  single Write  │ (terminal) │
└─────────────┘              └───────┬──────────┘                └────────────┘
                                     │ sound commands (channel, non-blocking send)
                                     ▼
                             ┌──────────────────┐   PCM pull    ┌────────────┐
                             │ sound driver +    ├──────────────▶│ audio dev  │
                             │ dual-AY synth     │  oto callback │ (ALSA/PW)  │
                             └──────────────────┘               └────────────┘
```

- **Game loop:** fixed timestep, 60 ticks/sec (`time.Ticker`). Each tick:
  drain input channel → update simulation → render diff → one `Write` to stdout.
  All game logic is **integer-only** (positions in pixels, sub-pixel via fixed-point
  8.8 where needed) so replays/tests are deterministic. Floats are permitted only
  inside `internal/ay` sample synthesis.
- **Input reader:** blocking reads on raw stdin, decodes escape sequences, posts
  typed events. Never touches game state directly.
- **Sound:** game posts opaque command bytes (same abstraction as the arcade's main
  CPU → sound-board latch). The driver interprets commands into scheduled AY register
  writes; the synth renders samples in the audio callback. Game loop never blocks on
  audio (buffered channel, drop-oldest on overflow). During the game build thread
  (§8) the driver is a **stub sink** behind the same interface — commands are wired
  from day one, synthesis arrives in the sound thread.

Shutdown: any path out of `main` (including panics — top-level `recover`) and
SIGINT/SIGTERM must restore the terminal (§4.4). This is M0's acceptance test.

---

## 4. Rendering

### 4.1 Geometry and the half-block scheme

- Logical playfield: **224 px wide × 256 px tall** (portrait, like the arcade's
  vertical monitor). HUD (score, fuel gauge, lives) lives inside this playfield as
  it did on the original. **[TBV]** Confirm exact visible area against MAME's
  scramble driver / reference footage during capture week; keep `PlayW`, `PlayH`
  as constants in one place.
- One terminal cell displays **1×2 pixels** via `▀` (U+2580 UPPER HALF BLOCK):
  foreground SGR colors the top pixel, background the bottom.
  Terminal cells are ~1:2 (w:h), so pixels render square.
- **Scaling (revised 2026-07-12 after owner QA — native-only proved impractical):**
  the game renders internally at native 224×256 always; the presentation layer
  picks the **largest integer downscale factor whose cell grid fits the current
  terminal** — 1:1 (224×128 cells), 2:1 (112×64), or 3:1 (75×43) — letterboxes
  it centered, and re-picks on SIGWINCH. Downscale samples the indexed
  framebuffer with a majority-vote per block (ties: lowest index wins,
  deterministic). `-scale 1|2|3` pins a factor (then too-small → resize prompt).
  Below 75×43 cells: pause + resize prompt as before. Non-integer scaling is
  rejected — it smears pixel art.

### 4.2 Framebuffer and palette

- `gfx.Frame`: `[PlayH][PlayW]uint8` of palette indices. Index 0 = black.
- Palette: ≤32 RGB entries, defined in one table in `internal/gfx`, transcribed
  from reference footage **[TBV]**. Sprites use index 0 as transparent.
- Renderer input is the framebuffer only — the renderer knows nothing about the game.

### 4.3 Diff renderer (`internal/term`)

The single most performance-sensitive component, though the budget is generous
(design-session benchmark: even naive full-frame generation in *Python* hit 280 fps;
diffed frames were ~7 KB / 0.34 ms).

Contract:

1. Convert framebuffer to a cell grid: cell `(cx, cy)` = pixels `(cx, 2cy)` top,
   `(cx, 2cy+1)` bottom → `(fgIdx, bgIdx)` pair.
2. Compare with previous frame's cell grid; emit escapes only for changed cells.
3. Emission rules:
   - Cursor moves: contiguous changed runs share one CUP (`ESC[y;xH`); positions
     inside a run need none.
   - SGR batching: only emit `ESC[38;2;r;g;bm` / `48;2;…` when fg/bg actually
     change from the previous emitted cell. With ≤32×32 color pairs, **precompute
     the escape byte-slices per (fg,bg) pair at startup** — zero per-cell
     allocations, zero `fmt` calls in the hot path.
   - Wrap every frame in synchronized-output guards: `ESC[?2026h` … `ESC[?2026l`.
     Terminals that ignore it are unharmed; one buffered `Write` per frame is the
     real tear-prevention.
4. Reuse one output buffer (`[]byte`, cap ~256 KiB) across frames.
5. Full-redraw path (first frame, post-resize, post-pause) is the same code with
   the previous grid zeroed.

Scrolling note: when the camera moves 1 px horizontally, nearly every cell changes —
that's fine (≈180 KB batched worst case, ~11 MB/s at 60 fps, measured acceptable).
Scramble's scroll is slow; scroll ticks happen every N frames (`ScrollDiv` constant,
tune to footage **[TBV]**) and the frames between scroll steps are cheap sprite-only
diffs.

### 4.4 Terminal setup / teardown (`internal/term`)

Enter: save termios (`x/term.MakeRaw`), alt screen `ESC[?1049h`, hide cursor
`ESC[?25l`, disable autowrap `ESC[?7l` (bottom-right cell safety), clear.
Exit (always — defer + signal handler + panic recover): reverse everything,
then re-panic if recovering from a real panic so the trace is visible.

---

## 5. Input

Raw stdin. The terminal delivers key *presses* (plus OS autorepeat) — **there are no
release events**. All control feel is designed around that:

- **Movement (arrows / WASD):** a direction is "held" from its first event until
  `HoldTimeout` elapses with no repeat of that key. Two-phase timeout to bridge the
  X11 autorepeat initial delay (typically 250–500 ms):
  - after the *first* event of a press: `HoldInitial` (default **550 ms**)
  - after any *subsequent* repeat event: `HoldRepeat` (default **150 ms**)
  Both are constants in one place; **tuning these by feel is an explicit milestone
  task (M2)**, and the README should mention `xset r rate 200 40` as an optional
  responsiveness tweak. This is the feel-critical part of the whole game.
- **Fire buttons:** discrete per event — no hold semantics needed.
  Laser: `z`. Bomb: `x`. **[IMPL]** keymap as a single table; no config file in v1.
- **Meta:** `p` pause, `q`/`Ctrl-C` quit (clean teardown).
- Escape-sequence decoding: arrows arrive as `ESC [ A/B/C/D`; a lone ESC is
  disambiguated with a ~10 ms follow-byte timeout. Ignore unrecognized sequences.

**Implemented 2026-07-12 (owner QA round):** the kitty keyboard protocol with
runtime detection is the primary input path — supporting terminals get true
press/release events and held-state needs no synthesis (HoldMachine's
RealReleases mode). Legacy terminals use the two-phase timeout with
`HoldInitial` retuned to **150 ms** (550 ms produced a ~50 px tap quantum) and
`-hold-initial`/`-hold-repeat` ms flags for live tuning. evdev remains a
possible future door.

---

## 6. Game specification

### 6.1 Structure

Six scrolling **sections** forming one continuous mission (checkpointed).
Ordering corrected 2026-07-11 against the arcade (see
`assets/reference/NOTES.md` §4, which is authoritative for gameplay facts):

**Re-corrected 2026-07-12 against the owner's per-stage arcade screenshots
(authoritative, in assets/reference/img/stage*_owner.png) — these supersede the
FAQ-derived ordering AND add per-section terrain colors/textures:**

1. **Mountain** — rolling blue terrain w/ yellow rim, open black sky; ground
   missiles rise to meet you; fuel tanks.
2. **Cavern** — floor *and* ceiling terrain (blue/yellow), wide cave mouth;
   green UFOs weave inside; rockets + fuel tanks on the floor.
3. **Fireballs** — red terrain w/ light rim, low hills; indestructible
   fireballs stream right-to-left (dodge only).
4. **Great Wall** — a forest of tall brick-textured battlement columns
   (red/black brick, purple insets, yellow crenellated tops) with narrow gaps;
   rockets sit on column tops. NOT a city skyline.
5. **Maze** — right-angle corridors through thick brick walls (green/magenta
   brick texture); pure piloting; fuel plentiful.
6. **The Base** — blue/yellow brick towers, KONAMI lettering, the Main Base
   target (green/yellow dome) on a ledge; bomb it to complete the mission;
   a miss repeats the section. Completion loops to section 1 at higher
   difficulty (faster fuel drain, faster enemies).

Terrain is *textured* per section (repeating brick/pattern tiles for sections
4–6, solid fill + rim for 1–3) — the renderer supports a per-section pattern
tile, not just per-section colors.

Dying restarts at the current section's start (checkpoint). Fuel refills on death.
Section boundaries, lengths: transcribe from longplay footage; encode in stage
files, not code.

### 6.2 Entities and rules

| Entity | Behavior | Notes |
|---|---|---|
| **Ship** | Free 4-way movement within left ~⅔ of screen; constant forward scroll | Collides with terrain, entities, and projectiles → death |
| **Laser** | Horizontal, fast, from ship nose; max in flight: 4 **[TBV]** | Kills rockets/UFOs/base |
| **Bomb** | Arc: initial forward velocity + gravity; max 2 in flight **[TBV]** | Kills ground targets, fuel tanks |
| **Rocket** | Ground-based; some launch vertically when ship is near (trigger distance per-spawn from stage data) | In-flight rockets are the main threat; sections 1 & 4 |
| **Fuel tank** | Ground object; bombing it adds fuel | Also awards points |
| **UFO** | Sinusoidal vertical weave while drifting with scroll | Section 2 |
| **Fireball** | Streams leftward at fixed speed, indestructible | Section 3 (design formerly called these "meteors") |
| **Base core** | Static target at section 6 end; hit → mission complete | |

**Fuel:** depletes at a constant rate per tick (rate rises each loop); gauge in HUD;
empty tank → ship falls (loss of control, gravity) → death. Refill amount per tank
and drain rate: **[TBV]**, constants.

**Scoring** (initial values **[TBV]** against the arcade manual/footage — encode as
a table): rocket on ground 50 / in flight 80; fuel tank 150; UFO 100; meteor 0;
base 800; mystery bonus per section complete. Extra life at 10,000. Lives: 3.

**Collision:** ship/entities vs terrain = per-column height-map test (cheap, exact
for this art style); entity vs entity = AABB on sprite rectangles, then optional
pixel-mask confirm for the ship only **[IMPL]** (feel-fairness; decide in M3).

### 6.3 Sprite format (`assets/sprites/*.spr`)

Text files, hand-transcribed by eye from reference screenshots:

```
# ship.spr  16x8
..AAA...........
..AAAAAAAA......
BBAAAAAAAAAAA...
..AAAAAAAA......
..AAA...........
```

Header comment gives dimensions; one char per pixel; `.` = transparent (index 0);
letters map to palette indices via a legend block at the top of the file
(`@A=12` style) or a shared default legend. Loader in `internal/gfx` with strict
validation and golden tests. Multi-frame animation = suffixed files (`explode.0.spr`…).

### 6.4 Stage format (`assets/stages/*.stg`)

One file per section. Two parts:

1. **Terrain:** one line per column (in scroll order):
   `floorY ceilY` (ints, playfield coords; `ceilY=0` = open sky).
2. **Spawns:** `x type [params…]` — e.g. `312 rocket launch=1 trigger=90`,
   `480 fuel`, `520 ufo`.

Plain text, `#` comments. Authored by eye from footage; a tiny optional helper
(`cmd/stagepreview`, renders a .stg to the terminal, no game logic) is sanctioned
if it pays for itself **[IMPL]**.

---

## 7. Sound

### 7.1 Hardware being emulated

Konami Scramble sound board: Z80 CPU + **two AY-3-8910** PSGs, nominal clock
**1.78977 MHz** (14.31818 MHz ÷ 8) **[TBV** confirm both CPU and AY clocks from
MAME's driver — reading MAME for facts like this is allowed**]**. The main CPU
writes a command byte to a latch; the sound Z80 services it (interrupt) and drives
AY registers over time. One AY's I/O port is wired to a **timer**: the sound
program polls a counter-derived bit pattern off that port for all its tempo/timing.
Reproducing this timer's behavior in the harness (§7.4) is **essential** — get it
wrong and every captured effect plays at the wrong speed. MAME's
`konami_sound_timer_r` documents the exact pattern; reimplement its *behavior*.

### 7.2 AY-3-8910 core (`internal/ay`)

Reference implementation: **ayumi** (MIT) — port freely, credit in the file header.
MAME's ay8910.cpp may be read for understanding only.

Per chip: 16 registers —

| Reg | Function |
|---|---|
| R0/R1, R2/R3, R4/R5 | Tone period A/B/C (12-bit; period 0 acts as 1) |
| R6 | Noise period (5-bit) |
| R7 | Mixer: tone/noise enables per channel (active-low) + I/O direction bits |
| R8/R9/R10 | Volume A/B/C (4-bit) or envelope mode (bit 4) |
| R11/R12 | Envelope period (16-bit) |
| R13 | Envelope shape (CONT/ATT/ALT/HOLD → the 10 distinct shapes); writing it restarts the envelope |
| R14/R15 | I/O ports (the game never needs these; the *harness* does) |

Synthesis: tone/noise/envelope prescaler ÷16 off chip clock; 17-bit noise LFSR and
the measured non-linear 16-step volume DAC table — take both exactly from ayumi.
Output: sum both chips (mono, as the cabinet was), simple DC-blocking filter,
resample chip-rate → 48 kHz. Ayumi's oversampling FIR is nice; a box-filter
decimator is acceptable **[IMPL]** — validate by ear with `ayplay`.

Unit tests: tone frequency math (register value → Hz at reference clock), all 10
envelope shapes as golden sample vectors, noise LFSR sequence prefix.

### 7.3 Effect log format (`assets/effects/*.ayl`)

The interchange format between capture and playback — the whole clean-room boundary
crosses here, so it is deliberately dumb:

```
# scramble cmd=0x04 name=bomb-drop captured=2026-07-XX harness=soundlog v1
# columns: time_us chip reg value
0        0 7 0x38
1667     0 0 0xA0
1667     0 1 0x02
...
```

Timestamps are µs since command injection; `chip` ∈ {0,1}; `reg` 0–15; value hex.
One file per sound command byte. Loader + scheduler in `internal/snd`.

### 7.4 Capture harness (`cmd/soundlog`)

A headless simulation of the sound board, runs on this (GUI-less) box:

- Existing Go Z80 core as a dependency (**[IMPL]** pick one: `koron-go/z80` or
  `remogatto/z80`; MIT/BSD only; evaluate correctness via its own test suite).
- Emulate: ROM mapping (user-supplied images from `roms/`, sizes/addresses per
  MAME's scramble memory map — facts only), RAM, the command latch + interrupt,
  the AY address/data ports, and the §7.1 timer read.
- The AY "chips" in the harness are just register-write recorders with timestamps
  derived from the emulated Z80 cycle count (cycles ÷ clock → µs) — cycle-accurate
  timing for free, no audio needed.
- CLI: `soundlog -cmd 0x04 -ms 4000 -o assets/effects/cmd04.ayl` (also `-scan` to
  sweep all command bytes and note which produce activity).
- Workflow: capture every active command; audition each with `ayplay`; name them
  (`cmd04` → `bomb-drop`) in the file header; commit the `.ayl` files. ROMs never
  leave `roms/`.

### 7.5 Sound driver (`internal/snd`)

- Game → driver: command bytes (buffered channel), mirroring the arcade latch.
- Driver: maps command → `.ayl` script; a scheduler advances all active scripts in
  audio-callback time and applies register writes to the synth cores at their
  timestamps.
- **Channel-collision policy:** the original driver multiplexed effects across the
  6 channels with fixed assignments; concurrent captured scripts *should* therefore
  coexist exactly as the arcade did. **Verify during S3** by inspecting captured
  logs' channel usage. If collisions appear, adopt priority rules matching observed
  arcade behavior (later-command-wins per channel is the fallback **[IMPL]**).
- Continuous sounds (engine drone, low-fuel alarm) are commands too — determine
  from capture whether the original loops them or re-triggers; mirror it.
- Audio output: `ebitengine/oto` (v3), 48 kHz, mono, ~40 ms buffer. The synth is
  pulled from oto's reader callback; all register-write scheduling happens there.
- Dev tool: `ayplay file.ayl` plays one script standalone — the audition and
  debugging path, built *before* the game integrates sound.

---

## 8. Milestones — two build threads

Development is split into two sequential threads (owner's call, 2026-07-11): the
**game thread** runs first on the dev VM (headless, no audio hardware); the
**sound thread** runs last, likely on the owner's workstation (audio device +
ROMs available there). The repo moves via git; nothing else changes.

**The contract that makes this safe:** from M0 onward, the game posts sound
command bytes through the `internal/snd` driver *interface* to a **stub sink**
(no-op, with an optional debug-overlay mode that displays recent command bytes).
Every trigger point — bomb drop, laser, explosion, fuel pickup, engine state
changes, low-fuel alarm on/off — is wired and testable during game development.
The sound thread later swaps the stub for the real driver behind the identical
interface; game code does not change in the sound thread, only `internal/snd`
and `internal/ay` grow.

Each milestone ends with something runnable and its tests green. In order:

### Game thread (this box)

- **M0 — Terminal plumbing.** Raw mode, alt screen, teardown-on-everything
  (panic/SIGINT/normal). Size check + resize prompt. Input decoder with event log
  demo. 60 Hz tick with FPS/frametime overlay. Sound command interface + stub sink.
- **M1 — Renderer.** Framebuffer, palette, sprite loader, diff renderer with SGR
  batching + sync-output guards. Deliverable: static mock Scramble frame (hand-made
  test sprites) rendered flicker-free; golden-frame test (headless render → hash);
  benchmark harness printing bytes/frame + µs/frame for full-change vs sparse frames.
- **M2 — Ship.** Ship sprite on scrolling test terrain; movement with the two-phase
  hold timeouts; **tune feel** (this task is real work, budget it); collision with
  terrain; death/respawn loop.
- **M3 — Combat.** Stage-file loader; section 1 authored; lasers, bombs, rockets
  (ground + launching), fuel tanks, explosions; scoring + HUD (score, fuel, lives).
  Sound commands posted for every event (visible in stub debug overlay).
- **M4 — Full game.** All six sections authored; UFOs, meteors, base; fuel drain +
  refill; checkpoints; mission loop with difficulty ramp; game over → restart.
- **M5 — Polish.** Title/attract screen, high-score persistence (~/.scramble_hs),
  pause overlay, README gameplay docs. Optional (only if wanted): integer 2:1
  downscale mode; 256-color fallback palette. **Game thread exit criterion: the
  complete game is playable silently, with every sound trigger observable in the
  stub overlay.**

### Sound thread (workstation; the acknowledged can of worms)

Not all of it actually needs audio hardware — S1's unit tests and all of S2 are
headless (the capture harness only *records* register writes). Only auditioning
(`ayplay` by ear) and final integration need speakers. If dev-VM time is spare,
S1/S2 code can be written early without violating this ordering; by-ear
verification still gates on the workstation.

- **S1 — AY core + ayplay.** Ported/implemented dual-AY synth with unit tests
  (headless); `ayplay` plays hand-written synthetic `.ayl` scripts (a scale, an
  envelope sweep, a noise burst) through oto. Audible checkpoint: a clean
  chip-tune beep suite.
- **S2 — Capture harness.** `soundlog` boots the real sound ROM, timer behavior
  verified (music tempo sanity via ayplay), full command sweep captured, effects
  named and committed. *Requires `roms/`.*
- **S3 — Integration.** Real driver replaces the stub behind the same interface;
  command bytes mapped to captured scripts; channel-collision verification;
  engine drone + alarm behavior matched to capture; A/B against longplay audio.

---

## 9. Testing & verification strategy

- **Determinism:** integer-only game logic makes `update()` a pure function of
  (state, inputs) — unit-test entity behaviors with scripted input sequences.
- **Golden frames:** headless mode renders framebuffers and writes PPM + hash;
  commit hashes, not images. Any renderer or sprite change that alters output is
  caught and reviewed visually via the PPM.
- **AY core:** golden sample vectors for tones/envelopes/noise (§7.2); `ayplay`
  for by-ear validation against arcade recordings (YouTube longplays are the
  reference for "does the bomb whistle sound right").
- **Renderer perf:** the M1 benchmark harness guards against per-cell allocation
  regressions (`testing.AllocsPerRun` on the diff path — target 0).
- **Terminal correctness:** manual matrix on the owner's terminals; automated
  escape-stream assertions for setup/teardown ordering (write to a buffer, assert
  prefix/suffix).

## 10. Clean-room and IP rules

- **Ship zero Konami bytes.** ROMs live only in git-ignored `roms/`, used only by
  `soundlog` locally.
- **Parameters, not code:** captured `.ayl` logs are behavioral observations
  (facts) — fine to commit. Never transcribe Z80 routine structure into Go. Static
  disassembly (z80dasm/Ghidra) is permitted for *resolving ambiguities* in captured
  behavior, but what lands in the repo is always data or independently written code.
- **MAME:** read for hardware facts (memory maps, clocks, timer behavior); copy
  nothing (license-incompatible and unnecessary).
- **ayumi:** MIT — porting into `internal/ay` with attribution is expressly OK.
- **Art:** sprites/terrain are hand-transcriptions by eye — customary for hobby
  clones, not risk-zero; the repo stays a personal/educational project.

## 11. Risks (ranked)

1. **Input feel** — autorepeat-bridging is inherently a compromise; mitigations:
   tunable two-phase timeouts (M2), `xset r rate` guidance, evdev as a future door.
2. **Native-res screen budget** — 224×128 cells needs a ~4×8 px font on 1080p;
   accepted at design time; 2:1 downscale is the pre-approved fallback (M5).
3. **Harness timer fidelity** — wrong timer behavior silently wrecks all captured
   tempo; mitigated by audible verification (S2 gate) against longplay audio.
   Deferred to the sound thread by design — acknowledged as the project's
   troublesome tail, isolated so it can't block the game.
4. **Channel-collision policy** — unknown until real logs exist; S3 task with a
   defined fallback.
5. **Z80 core dependency quality** — vet via its test suite before committing to it;
   both candidates are small enough to patch if needed.

## 12. Reference material

- MAME source (galaxian/scramble drivers, ay8910, konami sound timer) — *facts only*.
- ayumi (github.com/true-grue/ayumi) — MIT, portable AY core reference.
- AY-3-8910 datasheet (General Instrument) — register semantics.
- Arcade longplay footage — art transcription, stage layout, scoring, audio A/B.
- Design-session benchmark (2026-07-10): 160×48-cell truecolor grid in Python —
  naive full redraw 230 KB/frame @280 fps gen; batched 180 KB @342 fps; 300-cell
  diff 7 KB @2900 fps. Go will beat these by an order of magnitude; rendering
  throughput is a solved question, do not spend effort there beyond M1's targets.
