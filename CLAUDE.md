# Terminal Scramble — implementer notes

**Read `DESIGN.md` before writing any code.** It is the approved spec from the
2026-07-11 design session; decisions in its "already made" table are settled —
don't relitigate them. `[IMPL]` marks your judgment calls, `[TBV]` marks facts to
verify against reference material (MAME source for hardware facts, longplay
footage for gameplay facts).

## Conventions

- Go 1.22+. External deps: only `golang.org/x/term`, `ebitengine/oto/v3`, and one
  vetted MIT/BSD Z80 core (harness only). Nothing else without asking.
- Game logic is integer-only and deterministic; floats only in `internal/ay`.
- Zero allocations in the render hot path (`testing.AllocsPerRun` guards this).
- Every milestone (DESIGN.md §8) ends runnable with tests green. Work in order:
  game thread M0–M5 first (this box, silent game, sound commands to the stub
  sink), sound thread S1–S3 last (workstation with audio + ROMs). Commit per
  milestone at minimum.
- The terminal must be restored on every exit path — panic, signal, or normal.
  This is non-negotiable and tested from M0 onward.
- **Never commit `roms/`** (git-ignored). Clean-room rules in DESIGN.md §10 are
  hard constraints: captured `.ayl` data yes; transcribed Z80 code structure never;
  MAME code never.
- Verify sound work by ear with `cmd/ayplay` as you go — audio accuracy is the
  project's first pillar, and silent regressions are easy.
