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
| Reference assets | in progress | — | agent gathering sprite/palette/scoring reference → `assets/reference/` |
| M0 plumbing | in progress | — | |
| M1 renderer | not started | — | |
| M2 ship | not started | — | feel-tuning constants need owner QA on real terminal |
| M3 combat | not started | — | |
| M4 full game | not started | — | |
| M5 polish | not started | — | |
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
