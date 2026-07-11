# scramble

Konami's *Scramble* (1981), cloned for a stock Linux terminal.

- Truecolor Unicode half-block rendering at the arcade's native 224×256 resolution
  — needs a ~224×128-cell terminal (maximize the window, shrink the font).
- Arcade-accurate sound: an emulated pair of AY-3-8910 PSGs playing register
  streams captured clean-room from the original sound program's behavior.
- Pure ANSI escapes — no kitty/sixel, no GUI. Go, Linux-only, MIT.

**Status: design phase.** See [DESIGN.md](DESIGN.md) for the full specification.

## Input note

Terminals deliver key presses only (no releases), so held-movement is synthesized
from autorepeat. If controls feel laggy, raise your keyboard repeat rate, e.g.:

```
xset r rate 200 40
```

## Sound ROMs

Building the *game* needs no ROMs. Regenerating the sound-effect data
(`assets/effects/*.ayl`) uses `cmd/soundlog`, which runs the original sound-board
ROM images from a git-ignored `roms/` directory you supply yourself. The repo
ships no Konami content.
