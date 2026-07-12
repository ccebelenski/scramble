package game

import (
	"os"
	"path/filepath"
	"testing"
)

// Every column of the stitched mission must leave a vertical corridor the ship
// can fit through (owner QA: "section 6 wasn't navigable at all"). This scans
// the REAL stage files as the mission stitches them — the exact terrain the
// game collides against.
func TestMissionEveryColumnPassable(t *testing.T) {
	dir := filepath.Join("..", "..", "assets", "stages")
	if _, err := os.Stat(dir); err != nil {
		t.Skip("stage assets not present")
	}
	m, err := LoadMission(dir)
	if err != nil {
		t.Fatalf("LoadMission: %v", err)
	}
	const shipH = 11
	const need = shipH + 4
	worst, worstX := 1<<30, -1
	terr := m.Terrain()
	for x := 0; x < m.TotalLen(); x++ {
		f, c := terr.ColumnAt(x)
		gap := f - c
		if gap < worst {
			worst, worstX = gap, x
		}
		if gap < need {
			sec := m.SectionAt(x)
			t.Errorf("impassable column: world x=%d (section %d): floor=%d ceil=%d gap=%d < %d",
				x, sec, f, c, gap, need)
			if t.Failed() && x > worstX+50 {
				t.FailNow() // don't spam hundreds of columns
			}
		}
	}
	t.Logf("tightest corridor: %dpx at world x=%d (section %d)", worst, worstX, m.SectionAt(worstX))
}

// TestMissionTraversable propagates the set of reachable ship altitudes column
// by column (the ship climbs ~3px per scrolled column at full input) and fails
// where the reachable set empties — a true wall, even if every individual
// column has a gap. This is the real "navigable" property.
func TestMissionTraversable(t *testing.T) {
	dir := filepath.Join("..", "..", "assets", "stages")
	if _, err := os.Stat(dir); err != nil {
		t.Skip("stage assets not present")
	}
	m, err := LoadMission(dir)
	if err != nil {
		t.Fatalf("LoadMission: %v", err)
	}
	terr := m.Terrain()
	const shipH = 11
	const climb = 3 // px of altitude change available per column of scroll (1.5px/tick / 0.5px-col/tick)
	lo, hi := 0, 220 // reachable top-of-ship interval [lo,hi]
	blockedAt := -1
	for x := 0; x < m.TotalLen(); x++ {
		f, c := terr.ColumnAt(x)
		// expand by climb, then clip to this column's open window
		lo -= climb
		hi += climb
		if lo < c {
			lo = c
		}
		if hi > f-shipH {
			hi = f - shipH
		}
		if lo > hi {
			blockedAt = x
			t.Errorf("WALL at world x=%d (section %d): window [%d,%d] unreachable (floor=%d ceil=%d)",
				x, m.SectionAt(x), c, f-shipH, f, c)
			// restart from the local window to find further walls
			lo, hi = c, f-shipH
		}
	}
	if blockedAt < 0 {
		t.Log("mission fully traversable")
	}
}

// Human-pilotable geometry rules for ceiled sections (owner QA: the original
// maze shipped 56-61px corridors — mechanically traversable, humanly not):
// every ceiled column must leave >=80px of corridor, and consecutive columns'
// open windows must overlap by >=40px (right-angle steps stay reactable).
func TestCeiledSectionsHumanScale(t *testing.T) {
	dir := filepath.Join("..", "..", "assets", "stages")
	if _, err := os.Stat(dir); err != nil {
		t.Skip("stage assets not present")
	}
	m, err := LoadMission(dir)
	if err != nil {
		t.Fatalf("LoadMission: %v", err)
	}
	terr := m.Terrain()
	pf, pc := terr.ColumnAt(0)
	for x := 1; x < m.TotalLen(); x++ {
		f, c := terr.ColumnAt(x)
		if c > 0 && f-c < 80 {
			t.Fatalf("corridor too tight at world x=%d (section %d): gap=%d < 80", x, m.SectionAt(x), f-c)
		}
		if ov := min(pf, f) - max(pc, c); ov < 40 {
			t.Fatalf("step too abrupt at world x=%d (section %d): window overlap=%d < 40", x, m.SectionAt(x), ov)
		}
		pf, pc = f, c
	}
}
