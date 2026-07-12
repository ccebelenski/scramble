package game

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"

	"github.com/ccebelenski/scramble/internal/gfx"
)

// SpawnType identifies what a spawn line places on the terrain (DESIGN.md §6.4).
// M3 supports rockets (idle/launching ground missiles) and fuel tanks; UFOs,
// fireballs and the base arrive with the later sections in M4.
type SpawnType int

const (
	SpawnRocket   SpawnType = iota // "rocket":   ground missile, optionally launching
	SpawnFuel                      // "fuel":     bombable fuel tank
	SpawnUFO                       // "ufo":      weaving saucer (M4, section 2)
	SpawnFireball                  // "fireball": leftward indestructible stream (M4, section 3)
	SpawnBase                      // "base":     the Main Base target (M4, section 6)
	SpawnMystery                   // "mystery":  bombable ground target, random 100/200/300
)

// String renders a SpawnType for error messages and debug dumps.
func (t SpawnType) String() string {
	switch t {
	case SpawnRocket:
		return "rocket"
	case SpawnFuel:
		return "fuel"
	case SpawnUFO:
		return "ufo"
	case SpawnFireball:
		return "fireball"
	case SpawnBase:
		return "base"
	case SpawnMystery:
		return "mystery"
	default:
		return "?"
	}
}

// Spawn is one placed object, parsed from a stage-file spawn line
// (`x type k=v...`, DESIGN.md §6.4). X is the WORLD column of the object's
// anchor; the object rests on the terrain floor at that column. Launch/Trigger
// are meaningful only for rockets (§6.2: some rockets rise when the ship is
// within Trigger px).
type Spawn struct {
	X       int
	Type    SpawnType
	Launch  bool
	Trigger int
	// Y is an optional playfield row: for ufo it is the vertical centre of the
	// weave; for fireball the entry row of the leftward stream. 0 (the default)
	// means "use the entity's default height" (combat.go). Ignored for rocket/
	// fuel/base, which sit on the terrain floor.
	Y int
}

// Stage is a parsed .stg file: a per-column terrain height map plus the list of
// spawns. It implements the Terrain interface so it drops in behind the M2
// generator (terrain.go) unchanged, and adds Spawns() for the entity system.
// Coordinates are playfield pixels (DESIGN.md §6.4): FloorY is the topmost solid
// ground row; CeilY the bottom of the ceiling (0 = open sky, area 1).
type Stage struct {
	cols   [][2]int // per world column: {floorY, ceilY}
	spawns []Spawn  // sorted ascending by X
	appKey string   // terrain-appearance key from the `# meta appearance=` header
}

// Appearance returns the stage's terrain-appearance key (appearance.go / render);
// "" or an unknown key renders as the mountain look.
func (s *Stage) Appearance() string { return s.appKey }

// ColumnAt returns the floor/ceiling for world column x, clamped to the stage
// ends (before the start repeats column 0; past the end the last column repeats
// so a finite section trails off into flat ground). Pure and total for any x.
func (s *Stage) ColumnAt(x int) (floorY, ceilY int) {
	if len(s.cols) == 0 {
		return gfx.PlayH, 0
	}
	if x < 0 {
		x = 0
	} else if x >= len(s.cols) {
		x = len(s.cols) - 1
	}
	c := s.cols[x]
	return c[0], c[1]
}

// Len is the stage length in world columns.
func (s *Stage) Len() int { return len(s.cols) }

// Spawns returns the stage's spawn list (sorted by X). The slice is owned by the
// Stage; callers must not mutate it.
func (s *Stage) Spawns() []Spawn { return s.spawns }

// NewStage builds a Stage directly from decoded data — used by tests and any
// programmatic terrain. Spawns are copied and sorted by X.
func NewStage(cols [][2]int, spawns []Spawn) *Stage {
	sp := append([]Spawn(nil), spawns...)
	sort.SliceStable(sp, func(i, j int) bool { return sp[i].X < sp[j].X })
	return &Stage{cols: cols, spawns: sp}
}

// ParseStage decodes the .stg text format (DESIGN.md §6.4) with strict,
// line-numbered errors. Two kinds of content line:
//
//   - Terrain column: exactly two integers `floorY ceilY`. Columns are consumed
//     in order; the Nth terrain line is world column N. Requires
//     0 <= ceilY < floorY <= PlayH (a non-empty flight gap, open sky = ceilY 0).
//   - Spawn: `x type [k=v ...]` — first token an int world-x, second a type
//     keyword (rocket|fuel|ufo|fireball|base). Recognised params: launch=0|1,
//     trigger=<int> (rockets only), y=<int> (ufo/fireball only). A rocket with
//     launch=1 must give trigger>0.
//
// '#' starts a comment to end of line (whole-line or trailing). Blank lines are
// ignored. name prefixes error messages (the file path).
func ParseStage(name string, data []byte) (*Stage, error) {
	var cols [][2]int
	var spawns []Spawn
	appKey := ""

	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 1024), 1<<20)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := sc.Bytes()
		// `# meta key=val ...` header lines carry per-section metadata (currently
		// the terrain-appearance key). They must be read before the comment strip
		// below removes them.
		if trimmed := bytes.TrimSpace(line); bytes.HasPrefix(trimmed, []byte("# meta ")) {
			for _, kv := range bytes.Fields(trimmed[len("# meta "):]) {
				if eq := bytes.IndexByte(kv, '='); eq > 0 {
					if string(kv[:eq]) == "appearance" {
						appKey = string(kv[eq+1:])
					}
				}
			}
			continue
		}
		if i := bytes.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		fields := bytes.Fields(line)
		if len(fields) == 0 {
			continue
		}

		// Terrain column: exactly two integer tokens.
		if len(fields) == 2 {
			if f, cok := atoi(fields[0]); cok {
				if c, dok := atoi(fields[1]); dok {
					if err := validateColumn(f, c); err != nil {
						return nil, fmt.Errorf("%s:%d: %w", name, lineNo, err)
					}
					cols = append(cols, [2]int{f, c})
					continue
				}
			}
		}

		// Otherwise a spawn line: `x type [k=v ...]`.
		sp, err := parseSpawnFields(fields)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", name, lineNo, err)
		}
		spawns = append(spawns, sp)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%s: read: %w", name, err)
	}
	if len(cols) == 0 {
		return nil, fmt.Errorf("%s: no terrain columns", name)
	}

	// Validate spawn x against the terrain extent now that its length is known.
	for _, sp := range spawns {
		if sp.X < 0 || sp.X >= len(cols) {
			return nil, fmt.Errorf("%s: spawn x=%d out of terrain range [0,%d)",
				name, sp.X, len(cols))
		}
	}
	st := NewStage(cols, spawns)
	st.appKey = appKey
	return st, nil
}

func validateColumn(floorY, ceilY int) error {
	if floorY <= 0 || floorY > gfx.PlayH {
		return fmt.Errorf("floorY %d out of range (0,%d]", floorY, gfx.PlayH)
	}
	if ceilY < 0 || ceilY >= gfx.PlayH {
		return fmt.Errorf("ceilY %d out of range [0,%d)", ceilY, gfx.PlayH)
	}
	if ceilY >= floorY {
		return fmt.Errorf("ceilY %d must be < floorY %d (need a flight gap)", ceilY, floorY)
	}
	return nil
}

func parseSpawnFields(fields [][]byte) (Spawn, error) {
	x, ok := atoi(fields[0])
	if !ok {
		return Spawn{}, fmt.Errorf("spawn: first token %q is not an integer x", fields[0])
	}
	if len(fields) < 2 {
		return Spawn{}, fmt.Errorf("spawn at x=%d: missing type", x)
	}
	sp := Spawn{X: x}
	switch string(fields[1]) {
	case "rocket":
		sp.Type = SpawnRocket
	case "fuel":
		sp.Type = SpawnFuel
	case "ufo":
		sp.Type = SpawnUFO
	case "fireball":
		sp.Type = SpawnFireball
	case "base":
		sp.Type = SpawnBase
	case "mystery":
		sp.Type = SpawnMystery
	default:
		return Spawn{}, fmt.Errorf("spawn at x=%d: unknown type %q (want rocket|fuel|ufo|fireball|base|mystery)", x, fields[1])
	}

	for _, kv := range fields[2:] {
		eq := bytes.IndexByte(kv, '=')
		if eq <= 0 {
			return Spawn{}, fmt.Errorf("spawn at x=%d: bad param %q (want k=v)", x, kv)
		}
		key := string(kv[:eq])
		val := kv[eq+1:]
		n, nok := atoi(val)
		if !nok {
			return Spawn{}, fmt.Errorf("spawn at x=%d: param %s=%q is not an integer", x, key, val)
		}
		switch key {
		case "launch":
			if n != 0 && n != 1 {
				return Spawn{}, fmt.Errorf("spawn at x=%d: launch must be 0 or 1, got %d", x, n)
			}
			sp.Launch = n == 1
		case "trigger":
			if n < 0 {
				return Spawn{}, fmt.Errorf("spawn at x=%d: trigger must be >= 0, got %d", x, n)
			}
			sp.Trigger = n
		case "y":
			if n < 0 || n >= gfx.PlayH {
				return Spawn{}, fmt.Errorf("spawn at x=%d: y must be in [0,%d), got %d", x, gfx.PlayH, n)
			}
			sp.Y = n
		default:
			return Spawn{}, fmt.Errorf("spawn at x=%d: unknown param %q", x, key)
		}
	}

	// Per-type param rules.
	if sp.Launch || sp.Trigger != 0 {
		if sp.Type != SpawnRocket {
			return Spawn{}, fmt.Errorf("spawn at x=%d: launch/trigger only apply to rockets", x)
		}
	}
	if sp.Type == SpawnRocket && sp.Launch && sp.Trigger <= 0 {
		return Spawn{}, fmt.Errorf("spawn at x=%d: launch=1 requires trigger>0", x)
	}
	if sp.Y != 0 && sp.Type != SpawnUFO && sp.Type != SpawnFireball {
		return Spawn{}, fmt.Errorf("spawn at x=%d: y only applies to ufo/fireball", x)
	}
	return sp, nil
}

// atoi parses a byte-slice integer without allocating a string on the happy path
// beyond strconv's needs; returns ok=false on any non-integer.
func atoi(b []byte) (int, bool) {
	n, err := strconv.Atoi(string(b))
	if err != nil {
		return 0, false
	}
	return n, true
}

// LoadStage reads and parses a .stg file.
func LoadStage(path string) (*Stage, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseStage(filepath.Base(path), data)
}
