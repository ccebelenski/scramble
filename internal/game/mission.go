package game

import "fmt"

// SectionNames are the six mission sections in scroll order (DESIGN.md §6.1,
// NOTES.md §4 — the CORRECTED order: caves are §5, not §2). Used for the HUD
// section indicator and debug overlay.
var SectionNames = []string{
	"MOUNTAIN",   // 1 — rolling blue terrain, yellow rim, rising missiles
	"CAVERN",     // 2 — floor+ceiling cave, wide mouth, UFOs + rockets + fuel
	"FIREBALLS",  // 3 — red terrain, light rim, indestructible fireball stream
	"GREAT WALL", // 4 — brick battlement columns, crenellated tops, rockets on tops
	"MAZE",       // 5 — right-angle brick corridors, no enemies, plentiful fuel
	"BASE",       // 6 — blue/yellow brick towers, the Main Base dome; no fuel
}

// sectionFiles are the .stg filenames, in order, that make up the full mission.
var sectionFiles = []string{
	"section1.stg", "section2.stg", "section3.stg",
	"section4.stg", "section5.stg", "section6.stg",
}

// Mission is the whole six-section run concatenated into one continuous scroll
// (DESIGN.md §6.1: "one continuous mission"). The sections' terrain columns are
// laid end to end and each section's spawns are shifted by the running column
// offset, so the world is a single Stage; starts[] records the world column where
// each section begins (the per-section checkpoints, §6.1). The last section's
// terrain trails off via Stage.ColumnAt clamping.
type Mission struct {
	stage   *Stage   // combined terrain + offset spawns (implements Terrain)
	starts  []int    // world-x where each section begins (len == number of sections)
	names   []string
	appKeys []string // per-section terrain-appearance key (from each .stg header)
}

// NewMission stitches the given per-section stages into one continuous mission.
// The neighbouring stages are authored to meet at a common floor (open sky), so a
// plain concatenation reads as a seamless scroll (see the .stg headers). names
// labels each section for the HUD.
func NewMission(stages []*Stage, names []string) *Mission {
	var cols [][2]int
	var spawns []Spawn
	starts := make([]int, 0, len(stages))
	appKeys := make([]string, 0, len(stages))
	off := 0
	for _, st := range stages {
		starts = append(starts, off)
		appKeys = append(appKeys, st.appKey)
		cols = append(cols, st.cols...)
		for _, sp := range st.Spawns() {
			sp.X += off
			spawns = append(spawns, sp)
		}
		off += st.Len()
	}
	return &Mission{stage: NewStage(cols, spawns), starts: starts, names: names, appKeys: appKeys}
}

// LoadMission loads section1.stg..section6.stg from dir and stitches them into a
// full mission. A missing or invalid section is a hard error (the mission is the
// default game — cmd/scramble surfaces it).
func LoadMission(dir string) (*Mission, error) {
	stages := make([]*Stage, 0, len(sectionFiles))
	for _, name := range sectionFiles {
		st, err := LoadStage(dir + "/" + name)
		if err != nil {
			return nil, fmt.Errorf("mission: %w", err)
		}
		stages = append(stages, st)
	}
	return NewMission(stages, SectionNames), nil
}

// Terrain returns the combined height map (implements the Terrain interface).
func (m *Mission) Terrain() Terrain { return m.stage }

// Spawns returns the combined, offset spawn list (sorted by X).
func (m *Mission) Spawns() []Spawn { return m.stage.Spawns() }

// NumSections is the number of sections in the mission.
func (m *Mission) NumSections() int { return len(m.starts) }

// SectionStart is the world column where section i begins (i in [0,NumSections)).
func (m *Mission) SectionStart(i int) int { return m.starts[i] }

// SectionName is the label for section i (falls back to a number if unnamed).
func (m *Mission) SectionName(i int) string {
	if i >= 0 && i < len(m.names) {
		return m.names[i]
	}
	return fmt.Sprintf("SEC%d", i+1)
}

// TotalLen is the mission length in world columns.
func (m *Mission) TotalLen() int { return m.stage.Len() }

// AppearanceAt returns the terrain-appearance key of the section containing world
// column x (appearance.go / render.go). Total for any x >= 0.
func (m *Mission) AppearanceAt(x int) string {
	i := m.SectionAt(x)
	if i >= 0 && i < len(m.appKeys) {
		return m.appKeys[i]
	}
	return ""
}

// SectionAt returns the section index containing world column x (the last section
// whose start is <= x). Total for any x >= 0.
func (m *Mission) SectionAt(x int) int {
	s := 0
	for s+1 < len(m.starts) && x >= m.starts[s+1] {
		s++
	}
	return s
}
