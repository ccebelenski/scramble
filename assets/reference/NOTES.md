# Scramble (Konami, 1981) — Reference Fact File

Research compiled for the clean-room terminal clone. Every fact is tagged with its
source. Clock/geometry facts are read from MAME driver source (facts only, no code
copied — DESIGN.md §10). Gameplay/art facts are from an authoritative FAQ plus direct
observation of downloaded screenshots and a longplay video. Where a value is estimated
or sources disagree, it says so explicitly.

**Downloaded reference images** live in `assets/reference/img/` (git-ignored). See the
"Image inventory" section at the bottom — the implementer should open those PNGs to
transcribe sprite art; the descriptions here are a guide, not a replacement.

---

## 1. Hardware: resolution, orientation, clocks

| Fact | Value | Source |
|---|---|---|
| Native raster (unrotated) | 256 px wide × 224 px tall visible | MAME galaxian/scramble driver |
| Visible area | H: pixels 0–255 (256 wide); V: pixels 16–239 (224 tall) | MAME galaxian.cpp |
| Screen orientation | **ROT90** (vertical monitor) → displayed **224 wide × 256 tall (portrait)** | MAME scramble.cpp |
| Refresh rate | **60.606060 Hz** (HSYNC = 18.432 MHz/3/384 = 16 kHz; VSYNC = 16 kHz/264 = 60.606 Hz) | MAME galaxian.cpp |
| Main CPU | **Z80 @ 3.072 MHz** (18.432 MHz ÷ 6) | MAME scramble.cpp |
| Sound CPU | **Z80 @ 1.78975 MHz** (14.318 MHz ÷ 8) | MAME scramble.cpp |
| Sound chips | **2 × AY-3-8910**, each @ **1.78975 MHz** (14.318 MHz ÷ 8) | MAME scramble.cpp |
| Pixel clock | 6.144 MHz (18.432 MHz ÷ 3) | MAME galaxian.cpp |

Notes:
- The design's **224×256 portrait playfield is correct.** It is the 256×224 native
  raster rotated 90° for the vertical monitor. HUD is drawn inside this playfield.
- DESIGN.md §7.1 guessed the AY/CPU sound clock at 1.78977 MHz (14.31818 MHz ÷ 8).
  MAME's scramble driver uses the crystal value **14.318 MHz**, giving **1.78975 MHz**.
  Functionally identical; use 14.318 MHz/8 to match MAME exactly. The main game CPU is a
  **separate** Z80 at 3.072 MHz (18.432 MHz ÷ 6) — relevant only for behavioral context,
  the clone doesn't emulate it.
- Sources:
  - MAME scramble/galaxian driver: https://github.com/mamedev/mame/blob/master/src/mame/galaxian/scramble.cpp
  - MAME galaxian video/timing: https://github.com/mamedev/mame/blob/master/src/mame/galaxian/galaxian.cpp

---

## 2. Color palette (observed from native-resolution MAME screenshots)

The Galaxian/Scramble hardware uses a resistor-network palette (3-bit R, 3-bit G, 2-bit
B). The values below were sampled pixel-exact from the **224×256 native PNGs**
(`ingame_native_224x256.png`, `title_native_224x256.png`) — these are authentic MAME
output, so the RGBs are the true hardware palette, not eyeballed. Consolidated to the
distinct entries actually seen on screen (well under the 32-entry budget):

| Name | RGB | Hex | Where used |
|---|---|---|---|
| Black | (0, 0, 0) | `#000000` | Title/attract background, transparent index 0 |
| Deep navy | (0, 0, 86) | `#000056` | In-game starfield background (mountain sections) |
| Blue | (0, 0, 217) | `#0000D9` | Terrain (blue-section variant), fuel-gauge "remaining" block |
| Bright red | (224, 0, 0) | `#E00000` | Ground rockets, terrain (red variant), warning text |
| Orange-red | (224, 62, 0) | `#E03E00` | Rocket flame, fuel-gauge bar, explosions, title text |
| Yellow | (224, 224, 0) | `#E0E000` | Score digits, "FUEL" label, "SCORE TABLE"/PLAY text, buildings |
| Green | (29, 195, 0) | `#1DC300` | UFOs/saucers, fuel-tank body, terrain (green variant) |
| Magenta | (224, 0, 217) | `#E000D9` | **Section-1 terrain (dominant)**, rocket/ship trail accents, city walls |
| Purple | (133, 0, 217) | `#8500D9` | Terrain shading, city buildings, scoreboard "unreached" cells |
| Cyan | (0, 195, 217) | `#00C3D9` | HUD "1UP"/"HIGH SCORE" labels, ship accents, "CREDIT" text, cave walls |
| Light lavender-white | (195, 195, 217) | `#C3C3D9` | Ship body/hull, stars, white text, digits |

Section terrain color is **not fixed** — the terrain silhouette recolors as you scroll
(magenta / blue / green / red / purple all appear across the mission). The sprite sheet
author's note confirms this: *"The gray sprites take on the palette of the level
terrain."* So fuel tanks and some structures inherit the current terrain color. For the
clone, treat terrain color as a per-region attribute in the stage data.

Sources: direct pixel sampling of `img/ingame_native_224x256.png` and
`img/title_native_224x256.png` (from The Arcade Database MAME snapshots,
http://adb.arcadeitalia.net/dettaglio_mame.php?game_name=scramble). Faint 1–2px count
colors in the sampling are anti-alias/compression fringe, not real palette entries, and
were dropped.

---

## 3. Sprite inventory

Original hardware sprites are **16×16**; small projectiles/bullets are effectively
**8×8** (missiles) or a few pixels (laser/bomb). Dimensions below are approximate,
transcribed from `img/sprites_sheet.png` (198×337, from The Spriters Resource, ripped by
"125scratch") and its upscaled crops (`sprites_zoom_*.png`). The sheet contains both the
JAPAN and USA ROM color variants side by side.

| Sprite | Approx size | Description (from sprite sheet + screenshots) |
|---|---|---|
| **Player ship** | 16×16 (art ~16 wide × ~10 tall) | Rocket-plane pointing **right**. Silver/white hull (`#C3C3D9`) with red and cyan detailing; a magenta/red exhaust plume trails to the left. **4 animation frames** (exhaust flicker). JAPAN variant leans cyan, USA leans orange/red. |
| **Ground rocket/missile (idle)** | 16×16 | Slim red-tipped rocket standing **vertically** on the terrain. Red body over silver. |
| **Rocket launching (in flight)** | 16×16 | Same rocket rising vertically; leaves a short trail. This is the main killer in areas 1 & 4. |
| **Small missile (horizontal)** | ~8×8 | Tiny red dashed projectile moving left (the "50 pt" score-table icon). |
| **Fuel tank** | 16×16 | Dome/mushroom shape on a small base; drawn **green** in play (`#1DC300`) but recolors with terrain. A distinct variant carries the letters **"FUEL"** on it (the larger fuel depot). |
| **UFO / saucer** | 16×16 | Lens/dome saucer, **green body with magenta rim/spokes**. Animates through a spoked "spinning/exploding star" burst. In some sections rendered as pink/red spotted orbs. |
| **Fireball / meteor** | 16×16 | Round pink-red spotted orb (area 3). Indestructible. Similar on-screen look to the saucer but streams horizontally and cannot be shot. |
| **Bomb** | ~4×4–8×8 | Small dropped projectile that arcs (forward velocity + gravity). Faint on the sheet. |
| **Laser shot** | ~8×2 | Short horizontal streak from the ship nose. |
| **Explosion** | 16×16 | Multiple burst styles: red/white/magenta starburst, green/magenta burst, orange/red burst — several frames each. |
| **Base / target** | 16×16 | The "Main Base" at the end: a small orange/red/magenta structure on a ledge, sitting beside the **"KONAMI"** sign building. Bomb it to win. |
| **Mystery-score markers** | ~16×16 | Floating **"100" / "200" / "300"** number sprites shown when a mystery base/target is destroyed. |
| **HUD font** | 8×8 per glyph | Full set: `0-9 A-Z`, plus `©`, `·`, `-`, `□`, `→`. Digits used in scores; letters for "HIGH SCORE", "FUEL", "PLAY", "SCRAMBLE", "KONAMI", etc. Gray on sheet; recolored yellow/cyan/red in use. |
| **Scoreboard section labels** | tile strip | `1ST 2ND 3RD 4TH 5TH BASE` red text in yellow-bordered boxes (top-of-screen progress strip). |
| **Fuel-gauge bar** | tile strip | Horizontal orange/yellow striped bar with red ends; a blue block marks the current remaining level. |
| **Terrain tiles** | 8×8 | Grayscale slope/hill/flat/peak tiles (recolored per section) that build the mountain, city, and cave silhouettes. |

Sources: https://www.spriters-resource.com/arcade/scramble/asset/115623/ (sprite sheet);
direct observation of the section screenshots.

---

## 4. Stage / section structure

**Authoritative source:** War_Doc's Scramble FAQ on GameFAQs
(https://gamefaqs.gamespot.com/arcade/584086-scramble/faqs/25028 — text retrieved via a
web-archive mirror). Cross-checked against direct observation of the archived longplay
(https://archive.org/details/Arcade_Longplay_236_Scramble).

The mission is **six areas, no break between them** — continuous scroll; you tell them
apart by terrain and enemies. The FAQ notes there are really **three base "playing
fields"** (Mountainous, City, Caves) plus the Base screen, reused across the six areas.

| # | Area | Terrain | Enemies | Fuel tanks | Notes |
|---|---|---|---|---|---|
| 1 | **1st Area (Mountains)** | Rolling mountains, open sky; can spike up suddenly | **Ground missiles that rise up to meet you** (launch when you approach) | Yes, on the ground | Intro area, low threat. Main danger = rising missiles. |
| 2 | **2nd Area (Mountains + UFOs)** | Mountainous, valleys | **A "chain" of UFOs**; green saucers weaving. **Missiles do NOT fire here.** | Yes | Easiest area; a timing pattern. Bomb tanks + shoot UFOs. |
| 3 | **3rd Area (Fireballs)** | Mountains with valleys; stay low in the valleys | **Fireballs stream at you, indestructible (dodge only).** Missiles don't fire. | Yes (on valley floor) | Time crossings of exposed hilltops between fireballs. |
| 4 | **4th Area (City)** | Skyscraper skyline; building tops can scrape the ship | **Missile silos on/between buildings** (rockets rise from silos) | Yes, sometimes hidden behind tall buildings | Tight vertical gaps; precise bombing to hit silo missiles. |
| 5 | **5th Area (Caves/Tunnel)** | **Narrow cave: floor AND ceiling**, maze of ledges | **None** — pure piloting; "you will end up part of the wall" | **Plentiful** — top off here, the Base has none | Hardest piloting area. Accelerate/decelerate through each cave mouth. |
| 6 | **Base** | City-like buildings; the **"KONAMI" sign** sits atop a tall building | Static **Main Base** target on a ledge | **None** | Decelerate, drop down, plant a bomb on the Main Base. If you miss, the screen repeats until you destroy it or run out of lives. |

**After completing the Base:** the game loops back to the **1st Area**, with **faster fuel
consumption and faster enemies** each loop (difficulty ramp). A "mission complete" screen
shows briefly — the longplay displays **"CONGRATULATIONS / YOU COMPLETED YOUR DUTIES /
GOOD LUCK NEXT TIME AGAIN"** — and a completed-mission flag is shown (Wikipedia: "a flag
indicating a completed mission is displayed at the bottom right of the screen").

**Checkpoint on death:** dying restarts at the current area's start; fuel refills on death
(per DESIGN.md; the FAQ does not contradict this).

> **Important correction to DESIGN.md §6.1:** the design's section list had the
> **caverns (floor+ceiling) as section 2** and **UFOs in section 2**. In the real game the
> floor+ceiling **caves are section 5 (the "Tunnel")**, section 2 is **open-sky mountains
> with a UFO chain (no ground missiles)**, and section 3 is **mountains + fireballs**. The
> design's per-area *content* is right; the **ordering of caverns vs. mountains-with-UFOs
> is wrong.** Use the table above.

Sources: War_Doc FAQ (above); https://archive.org/details/Arcade_Longplay_236_Scramble;
https://en.wikipedia.org/wiki/Scramble_(video_game).

---

## 5. Scoring

From the in-game **SCORE TABLE** attract screen (read directly from
`img/section0_scoretable.png`) and confirmed exactly by War_Doc's FAQ:

| Target | Points | Source |
|---|---|---|
| Missile/rocket **on ground** | **50** | Score-table screen + FAQ |
| Missile/rocket **in air** (in flight) | **80** | Score-table screen + FAQ |
| **UFO** | **100** | Score-table screen + FAQ |
| **Fuel tank** | **150** | Score-table screen + FAQ |
| **Mystery Base** (mystery target) | **100, 200, or 300** (varies) | FAQ; "100/200/300" number sprites on sheet |
| **Main Base** (end of area 6) | **800** | Score-table screen + FAQ |
| **Fireball / meteor** | **0** (cannot be destroyed) | FAQ (indestructible) |
| Survival bonus | **10 points per second of flying** | FAQ + Wikipedia |

- **Lives:** start with **3** rockets. — FAQ.
- **Extra life:** one bonus rocket at **10,000 points**, none thereafter. — FAQ + Wikipedia.

This matches DESIGN.md §6.2's provisional numbers almost exactly (design had UFO 100,
rocket 50/80, fuel 150, base 800). Design listed fuel tank and UFO the same; both are
confirmed. The only nuance: the **mystery base is 100/200/300**, and there is a
**10 pts/sec** survival trickle the design didn't mention.

Sources: score-table attract screen (`img/section0_scoretable.png`); War_Doc FAQ
(https://gamefaqs.gamespot.com/arcade/584086-scramble/faqs/25028);
https://en.wikipedia.org/wiki/Scramble_(video_game).

---

## 6. HUD layout

Observed from `img/section1_mountains.png`, `img/ingame_native_224x256.png`,
`img/title_native_224x256.png` (all authentic 224-wide frames):

**Top of playfield (2 header lines):**
- Line 1: `1UP` (cyan) at left, `HIGH SCORE` (cyan) centered.
- Line 2: player score (yellow/white digits) under 1UP; high-score value (yellow) under
  HIGH SCORE. During play "1UP" blinks. Scores use the 8×8 digit font.

**Progress strip (just below the header):** a horizontal boxed strip labeled
`1ST 2ND 3RD 4TH 5TH BASE` (red text, yellow borders). The cells **fill left-to-right**
(orange/red = reached, purple = not yet reached) to show how far through the six areas
you are — this is the "section indicator/scoreboard strip." It is present on every
gameplay screen.

**Playfield:** starfield (deep navy `#000056` in mountain areas, black elsewhere) with
terrain silhouette along the bottom (and top too, in the caves). Ship sits in the left
~⅓–½ of the screen.

**Bottom of playfield:** the word `FUEL` (yellow) at far left, then a long horizontal
**fuel gauge bar** — orange/yellow striped, red-capped — with a **blue block** marking the
current fuel level (bar empties right-to-left as fuel drains). Below the fuel bar is a row
of small cyan **chevron/arrow markers** (`»»»`), a decorative border strip.

**Title/attract screens:** `PLAY` / `- SCRAMBLE -` / `HOW FAR CAN YOU INVADE OUR SCRAMBLE
SYSTEM ?` (red) / `© KONAMI 1981` / `CREDIT 0` (cyan); and a rotating `- SCORE TABLE -`
screen listing the point values with enemy icons.

---

## 7. Scroll speed & ship movement

- **Auto-scroll is constant** (camera moves the world leftward at a fixed rate; the player
  cannot change scroll speed — only the ship's position *within* the screen window, by
  pushing forward/back). FAQ: *"you can go no faster than the right side and no slower than
  the left side… you can vary your speed in-between."*
- **Measured scroll rate:** cross-correlating city-section building edges between two
  frames 2.0 s apart in the longplay (correlation 0.96) gives **≈ 27 native px/sec ≈ 0.46
  px/frame at 60 Hz ≈ 1 pixel every ~2 frames.** So a **`ScrollDiv` of ~2** (advance the
  camera 1 px every 2 ticks) is a good starting point for loop 1. This **ramps up each
  mission loop** (faster enemies + fuel per the FAQ). *Estimate — verify precisely during
  capture week; a mountain-section measurement was too low-contrast to trust, the city
  value is the reliable one.*
- **Ship movement:** free 8-way joystick (the cabinet has an 8-way stick per the FAQ),
  confined to roughly the left ⅓–½ of the screen. Vertical speed appears comparable to
  horizontal; exact px/frame not separately measured (recommend measuring from input logs
  during M2 feel-tuning rather than from footage).

Source: measurement script over `img`-equivalent frames from
https://archive.org/details/Arcade_Longplay_236_Scramble; War_Doc FAQ for the control
model.

---

## 8. Player projectile limits

- **Bombs on screen: max 2.** FAQ, verbatim: *"You can only have two bombs on the screen
  at any one time."* — **This confirms DESIGN.md §6.2's `[TBV]` guess of 2.**
- **Lasers on screen: NOT documented.** No source found states a hard laser cap. DESIGN.md
  guessed 4. The original Galaxian-family shot behaviour is typically a small fixed number;
  **best estimate: keep the design's 4**, and treat it as a tunable constant to verify
  against footage/behavior during M3. Marked unresolved.
- Controls: **8-way joystick, one Fire (laser) button, one Bomb button** (FAQ §6.1).

---

## 9. DESIGN.md [TBV] resolutions

Going through every `[TBV]` marker in DESIGN.md:

1. **§4.1 — exact visible area / PlayW×PlayH.**
   **RESOLVED: 224 wide × 256 tall** (portrait). Native raster 256×224 visible, rotated
   ROT90. Keep `PlayW=224`, `PlayH=256`. (MAME galaxian/scramble driver.)

2. **§4.2 — palette (≤32 RGB) transcribed from footage.**
   **RESOLVED:** see §2 above — 11 distinct on-screen entries sampled pixel-exact from
   native MAME PNGs, well within the 32-entry budget. Terrain color is per-region.

3. **§4.3 — `ScrollDiv` scroll cadence.**
   **RESOLVED (estimate):** ~0.46 px/frame ≈ **1 px every ~2 frames** on loop 1 (measured,
   corr 0.96, §7). Ramps up each loop. Verify precisely during capture week.

4. **§6.1 — section boundaries / lengths / difficulty ramp; caverns vs. order.**
   **RESOLVED (order corrected):** six areas =
   1 Mountains(rising missiles), 2 Mountains(UFO chain, no missiles), 3 Mountains(fireballs),
   4 City(missile silos), 5 Caves(floor+ceiling maze, no enemies, lots of fuel),
   6 Base(KONAMI sign + Main Base target). **Caves are area 5, not area 2.** After area 6 the
   game loops to area 1 with faster fuel drain + faster enemies. Exact pixel lengths of each
   area are **not documented** — author them by eye from the longplay into `.stg` files
   (rough per-area durations in loop 1 of the reference longplay: area1 ≈36 s, area2 ≈15 s,
   area3 ≈20 s, area4 ≈50 s, area5 ≈25 s, area6 ≈10 s — treat as loose guidance, they vary
   with player speed).

5. **§6.2 — max lasers in flight (guessed 4).**
   **UNRESOLVED — best estimate: 4.** No source documents a laser cap; keep as a tunable
   constant, verify against footage/behavior in M3.

6. **§6.2 — max bombs in flight (guessed 2).**
   **RESOLVED: 2.** FAQ states exactly two bombs on screen at once.

7. **§6.2 — fuel refill per tank / drain rate.**
   **UNRESOLVED (not documented numerically).** Qualitative facts: fuel drains
   continuously; drain rate **increases each mission loop**; caves (area 5) are stocked with
   plentiful tanks because the Base (area 6) has none; running dry → loss of control → death.
   Best estimate: tune a per-tick drain so a full gauge lasts ~1 area of normal flight, and a
   tank refill of ~15–25% of the gauge. Verify by eye against the longplay fuel bar in M3/M4.

8. **§6.2 — scoring table.**
   **RESOLVED:** ground rocket 50 / air rocket 80 / UFO 100 / fuel tank 150 / mystery base
   100–300 / Main Base 800 / +10 per second survived; 3 lives; extra life at 10,000. (Score
   table attract screen + FAQ; §5 above.)

9. **§7.1 — sound CPU + AY clocks (reading MAME allowed).**
   **RESOLVED:** sound Z80 and both AY-3-8910s run at **14.318 MHz ÷ 8 = 1.78975 MHz**
   (design's 1.78977 MHz was essentially right). Two AY chips. Main game Z80 (not emulated
   by the clone) is 18.432 MHz ÷ 6 = 3.072 MHz. Confirm the `konami_sound_timer_r` behavior
   and memory map from the same driver during the sound thread (S2).

---

## 10. Image inventory (`assets/reference/img/`, git-ignored)

Open these in an image viewer to transcribe sprites/terrain; descriptions are guides.

| File | What it shows |
|---|---|
| `title_native_224x256.png` | **Native-res** title/attract: "PLAY / - SCRAMBLE - / HOW FAR CAN YOU INVADE OUR SCRAMBLE SYSTEM ? / © KONAMI 1981 / CREDIT 0" on black starfield. Pixel-exact palette source. |
| `ingame_native_224x256.png` | **Native-res** area-1 gameplay: full HUD, magenta mountains, ship, ground rockets, fuel gauge. Pixel-exact palette + HUD-layout source. |
| `section0_scoretable.png` | Attract **SCORE TABLE** screen: enemy icons with 50/80/100 (…150/800/mystery) point values. Scoring source. |
| `section1_mountains.png` | **Area 1** — green/magenta rolling mountains, ship, standing ground rockets, rising missile. |
| `section2_ufos.png` | **Area 2** — blue valley terrain, green spiky **UFOs**, ground rockets + fuel depot. |
| `section3_fireballs.png` | **Area 3** — dark-blue sky, low green terrain, pink spotted **fireballs** streaming, fuel tanks. |
| `section4_city.png` | **Area 4** — orange/yellow/blue **skyscrapers** with rockets on rooftops (missile silos). |
| `section5_caves.png` | **Area 5** — red/orange **cave maze** with ceiling + floor, tight passages. |
| `section6_base.png` | **Area 6** — the **"KONAMI" sign** atop a building and the **Main Base** target on a ledge; ship approaching. |
| `mission_complete.png` | End-of-mission "CONGRATULATIONS / YOU COMPLETED YOUR DUTIES / GOOD LUCK NEXT TIME AGAIN" screen. |
| `sprites_sheet.png` | **Full sprite sheet** (198×337, The Spriters Resource, JAPAN+USA color variants) — ships, rockets, UFOs, fuel tanks, explosions, base, mystery numbers, HUD font, terrain tiles, fuel gauge. **Primary art-transcription source.** |
| `sprites_zoom_ships_enemies.png` | 4× upscale of the sheet's top band: ship animation frames, UFO/saucer + explosions, projectiles. |
| `sprites_zoom_tanks_terrain_scores.png` | 4× upscale: vertical rockets, fuel tanks (incl. "FUEL" depot), 200/300 markers, terrain slope tiles, fuel-gauge bar, section labels. |
| `sprites_zoom_font_labels.png` | 4× upscale: full 8×8 HUD font (0-9 A-Z © · - □ →) and the 1ST/BASE scoreboard labels; plus the ripper's attribution note. |
| `flyer_us.png` | US arcade flyer (marketing art; secondary color/theme reference). |

**Image sources:**
- Native MAME snapshots + flyer: The Arcade Database — http://adb.arcadeitalia.net/dettaglio_mame.php?game_name=scramble
- Sprite sheet: The Spriters Resource — https://www.spriters-resource.com/arcade/scramble/asset/115623/
- Section frames + mission-complete: extracted with ffmpeg from the archived longplay — https://archive.org/details/Arcade_Longplay_236_Scramble

---

## 11. Source list (quick reference)

- MAME scramble driver (clocks, geometry, orientation): https://github.com/mamedev/mame/blob/master/src/mame/galaxian/scramble.cpp
- MAME galaxian driver (raster timing, refresh): https://github.com/mamedev/mame/blob/master/src/mame/galaxian/galaxian.cpp
- War_Doc Scramble FAQ (sections, scoring, controls, bomb limit): https://gamefaqs.gamespot.com/arcade/584086-scramble/faqs/25028
- Wikipedia — Scramble (video game): https://en.wikipedia.org/wiki/Scramble_(video_game)
- The Spriters Resource — Scramble sprite sheet: https://www.spriters-resource.com/arcade/scramble/asset/115623/
- The Arcade Database — Scramble media: http://adb.arcadeitalia.net/dettaglio_mame.php?game_name=scramble
- Archive.org — Arcade Longplay [236] Scramble: https://archive.org/details/Arcade_Longplay_236_Scramble
- Museum of the Game (KLOV): https://www.arcade-museum.com/Videogame/scramble--konami

### Conflicts / caveats
- **Section ordering:** DESIGN.md §6.1 placed the floor+ceiling caverns as area 2; the FAQ
  and longplay both put the caves at **area 5**. The §4/§9 table above reflects the game.
- **Laser cap** and **exact fuel numbers** are not in any written source — flagged as
  estimates to verify against footage/behavior during implementation.
- **Scroll speed** is a single reliable measurement (city section, loop 1); other sections
  and later loops will differ. Verify during capture week.
- Sprite pixel dimensions are approximations from a fan-ripped sheet; the hardware grid is
  16×16 (and 8×8 for the font/small projectiles).
