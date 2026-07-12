# Build progress

**Repo: https://github.com/ccebelenski/scramble (public). Pinned 2026-07-12 after QA round 1 + weapons-feel fixes.**

Living tracker for implementation state. **Update and commit at every milestone
boundary.** Written so a cold session (any model, or the owner) can resume from
it alone. Spec: DESIGN.md. Conventions: CLAUDE.md.

## Environment

- Dev VM (headless, no audio): Go 1.23.4 at `~/.local/go-sdk`, symlinked into
  `~/.local/bin` (on PATH). Module proxy reachable.
- Sound thread (S1–S3) deferred to owner's workstation per DESIGN.md §8.

## Milestone status

| Milestone | Status | Commit | Notes |
|---|---|---|---|
| Reference assets | **done** | — | NOTES.md: MAME-verified 224×256 ROT90 @60.606Hz, clocks confirmed, 11-color pixel-sampled palette, scoring, section order **corrected** (caves are §5 not §2 — DESIGN.md fixed), scroll ≈1px/2frames, bombs max 2. 15 reference images in git-ignored img/ incl. all six sections + sprite sheet. Unresolved: laser cap (est. 4), fuel drain/refill numbers — tune in M3/M4 |
| M0 plumbing | **done** | 13ea487 | vet/test/race green; pty-verified teardown on quit/SIGTERM/panic |
| Sprite transcription | **done** | 376c982 | 27 sprites, all animations; contact sheet reviewed — UFO + base weakest, owner eyeball pass wanted (`framedump -contact`) |
| M1 renderer | **done** | bee94e4 | internal/gfx (Frame, authentic 11-color palette from NOTES.md §2, .spr loader+blit, 3×5 debug font, PPM/hash, mock scene) + internal/term diff renderer (U+2580 half-block, precomputed 32×32 SGR, contiguous-run CUP, sync guards, single Write, **0 allocs/frame**). Golden-frame + zero-alloc + bench tests green (full 90µs/274KB, sparse 43µs/9KB). cmd/framedump tool; demo renders mock frame through the real pipeline. pty-verified end-to-end |
| M2 ship | **done** | dcc111f | hold machine + collision + respawn table-tested; scroll verified 1px/2frames in headless run; ShipSpeed 1.5px/tick + hold timeouts flagged for owner feel QA |
| M3 combat | **done** | 3eef3d5 | stage loader, section1.stg, lasers/bombs/rockets/explosions, score table + extra life; headless combat verified |
| M4 full game | **done** | 49a85a7 | six sections stitched w/ per-section checkpoints, UFO/fireball/base, fuel drain/refill/empty-fall, mission loop + ramp; city & cave frames verified. Fuel constants [IMPL] — owner feel QA. Mystery popups skipped (no reference evidence; score_*.spr unused) |
| M5 polish | **done** | 9f2e1ab | attract title/score-table cycle, ~/.scramble_hs, pause overlay, README rewritten. Optional -scale2/-color256 skipped. **GAME THREAD COMPLETE** |
| S1 AY core | **done (code)** | cb7fa09 | full synth pipeline verified numerically (tones <1%, FFT scale + 6-voice chord); synthetic .ayl demos ready to audition; **by-ear QA on workstation pending**; oto playback needs `go build -tags audio` + libasound there |
| S2 capture | **done (code)** | 9fedb02 | remogatto/z80 + board sim; synthetic-ROM end-to-end proof (latch/IRQ/ports/timer/.ayl); all Konami facts [VALIDATE-ON-ROM] in board.go; **real capture run needs roms/ on workstation.** Note: use `make vet` (scoped -stdmethods for dep interface) |
| S3 integration | not started | — | workstation: swap stub for real driver (interface ready in internal/snd), map captured .ayl to command bytes in commands.go, channel-collision check, A/B vs longplay |

## Known deferred items / owner QA list

- Input feel constants (HoldInitial/HoldRepeat) — tuned by agents' defaults only;
  needs human hands (M2).
- Flicker / visual smoothness judgment on a real terminal.
- Sprite/palette fidelity vs. arcade — art is agent-transcribed from reference
  images; owner eyeball pass expected.
- Entire sound thread.

## Owner QA round 1 (2026-07-12)

| Finding | Status | Commit |
|---|---|---|
| Native-res impractical → auto-fit integer scaling (1:1/2:1/3:1, letterbox, floor 75×43) | **done** | b9fe0ef |
| Ship moves in ~50px increments (HoldInitial=550ms tap quantum) → kitty keyboard protocol w/ runtime detection + retuned 150ms fallback + -hold-* flags | **done** | 4572c41 |
| Fuel tanks: laser-destructible + lethal on contact (arcade behavior) | **done** | da4e5df |
| Graphics accuracy batch (owner's 6 per-stage screenshots, git-ignored img/stage*_owner.*): black sky, per-section terrain colors+brick textures, section list re-corrected (2=Cavern, 4=Great Wall, 5=Maze; spec 0a60b87), fuel tank resprite (red pylon/blue FUEL — green dome is actually the Base), boxed 1ST..BASE stage indicator, striped fuel gauge, lives icons/flags, mystery bases + score popups, post-scale HUD | **done** | 9813dbc |
| Maze (s5) geometry: texture right but more angular-cavern than the arcade's strict right-angle corridors (height-map ramps show); attract/pause text still pre-scale (mild blur at 2:1/3:1) | polish backlog | — |
| Respawn-into-enemy death loop (owner QA; worst in cavern) → 128px checkpoint safe zone in seekSpawns + regression test | **done** | 02a04a1 |
| Section 6 unplayable after death (fixed respawn row y=104 clips into towers topping at y=96) → terrain-aware safeSpawnY, keeps classic row when clear else centers in clear corridor; covers maze/cavern checkpoints too | **done** | 4435638 |
| Base level unbeatable (owner QA confirmed by math): guard towers blocked attack altitude until inside the bomb's minimum lead — empty drop window. Approach cleared to open ledge per arcade reference; TestBaseIsBeatable pilots a real line to mission-complete; miss→repeat verified life-neutral. Note for difficulty round: bomb arc is floaty (48-96 tick hang) vs arcade's snappier drop — BombGravity is the knob | **done** | 80fadfa |
| Weapons feel (owner QA): BombGravity 8→16 (hang ~1.5s→~0.6s, arcade-brisk arc); laser fire metered at 8-tick cooldown = 7.5/s (arcade paces shots evenly; we fired per key event) — uniform across kitty/legacy input | **done** | f6ead23 |
| Ship nose truncated + exhaust not animated (owner QA) → all 4 arcade flicker frames auto-extracted from reference sheet at full 32px width, right-aligned nose, cycled every 3 ticks | **done** | 106a746 |
| "Not navigable" stage — RESOLVED: it was stage 5 (maze), not 6. Shipped maze had 56-61px corridors, ceiling collapsing from the first seam column, lethal tanks inside. Re-authored at arcade scale (96px corridors, right-angle runs, 48px step overlap, ramped entry/exit); TestCeiledSectionsHumanScale now enforces ≥80px ceiled corridors + ≥40px step overlap mission-wide. The respawn half was real too and stays fixed (4435638) | **done** | 48bb679 |
| Watch: fuel-tank placements (authored when tanks were harmless; now lethal) | owner re-check | — |
| Game too easy / enemies don't feel right (owner, deferred to a later round). Candidate knobs: RocketRiseSpeed + per-spawn triggers, rocket launch aggression/density, UFO weave pattern (plain sine now), FireballSpeed flat, spawn density in .stg files, difficulty ramp constants. Arcade rockets also fire more unpredictably — consider randomized launch within trigger window | **deferred — next QA round** | — |

## Session log

- **2026-07-11 (overnight, Fable orchestrating Opus agents):** repo at design
  state (`5a114c2`). Installed Go. Started reference-research and M0 agents.
- **2026-07-11 (M1 renderer, Opus agent):** built internal/gfx + internal/term
  diff renderer per DESIGN.md §4/§6.3/§8/§9. Adopted the authentic 11-color
  palette from NOTES.md §2 (indices 0–10; 11–31 reserved). Zero-alloc per-frame
  path guarded by testing.AllocsPerRun. Placeholder .spr sprites (ship/rocket/
  fuel/terrain) + mock area-1 frame, golden hash committed in the gfx test.
- **2026-07-11/12 (overnight continued):** sprite transcription (27 .spr) +
  M2 (ship/scroll/collision) ran in parallel, then M3 (combat), M4 (full
  six-section mission), M5 (attract/high-score/pause) sequentially — each
  orchestrator-verified (vet + race tests re-run, headless PPM frames viewed,
  pty smoke tests for interactive/too-small/quit paths) before its commit.
  **Game thread M0–M5 complete at 9f2e1ab.** Every milestone's agent report
  (constants chosen, deviations) is summarized in the git commit messages.

## Next session starts here

1. **Owner QA (needs a real terminal):** play it — `make build && ./bin/scramble`
   at ≥224×129 cells. Feel-tune in internal/game/game.go + term/input.go:
   ShipSpeedX/Y, HoldInitial/HoldRepeat, fuel drain/refill, rocket rise/trigger.
   Eyeball sprites vs `go run ./cmd/framedump -contact sheet.ppm` (UFO + base
   weakest). Check flicker/tearing, autorepeat feel (`xset r rate 200 40`).
2. **Sound thread — S1 and S2 code are DONE** (built early on the dev VM per
   DESIGN §8's spare-time clause; both verified headlessly). Workstation work
   remaining: (a) audition the synthetic scripts — `make ayplay && bin/ayplay
   -wav t.wav assets/effects/synthetic/scale.ayl` or build with `-tags audio`
   (needs libasound-dev) for live playback; (b) drop sound ROMs into roms/,
   run `bin/soundlog -roms roms/ -scan`, validate the [VALIDATE-ON-ROM] facts
   in internal/soundboard/board.go (timer tempo sanity via ayplay is the gate),
   capture each active command to assets/effects/; (c) S3: implement the real
   snd.Sink using the existing scheduler+ay core, map captured .ayl to the
   placeholder bytes in internal/snd/commands.go, verify channel collisions,
   A/B against longplay audio.
3. Deferred nits: score_100/200/300.spr unused (mystery popups had no reference
   evidence); optional -scale2 / -color256 flags unbuilt; scroll cadence not
   ramped per loop (flagged tunable in M4 notes).
