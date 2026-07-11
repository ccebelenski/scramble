# Build progress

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
| M5 polish | in progress | — | title/attract, high-score persistence, pause, README |
| S1 AY core | not started | — | workstation thread |
| S2 capture | not started | — | workstation thread; needs `roms/` |
| S3 integration | not started | — | workstation thread |

## Known deferred items / owner QA list

- Input feel constants (HoldInitial/HoldRepeat) — tuned by agents' defaults only;
  needs human hands (M2).
- Flicker / visual smoothness judgment on a real terminal.
- Sprite/palette fidelity vs. arcade — art is agent-transcribed from reference
  images; owner eyeball pass expected.
- Entire sound thread.

## Session log

- **2026-07-11 (overnight, Fable orchestrating Opus agents):** repo at design
  state (`5a114c2`). Installed Go. Started reference-research and M0 agents.
- **2026-07-11 (M1 renderer, Opus agent):** built internal/gfx + internal/term
  diff renderer per DESIGN.md §4/§6.3/§8/§9. Adopted the authentic 11-color
  palette from NOTES.md §2 (indices 0–10; 11–31 reserved). Zero-alloc per-frame
  path guarded by testing.AllocsPerRun. Placeholder .spr sprites (ship/rocket/
  fuel/terrain) + mock area-1 frame, golden hash committed in the gfx test.
  Uncommitted per task instruction.
