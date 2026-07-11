package game

import (
	"strings"
	"testing"

	"github.com/ccebelenski/scramble/internal/gfx"
)

func TestParseStageValid(t *testing.T) {
	src := `# area-1 fixture
# terrain: floorY ceilY
212 0
210 0
208 4     # inline comment: a ceiling appears here

# spawns
1 rocket
2 fuel
0 rocket launch=1 trigger=90
`
	st, err := ParseStage("fixture.stg", []byte(src))
	if err != nil {
		t.Fatalf("ParseStage: %v", err)
	}
	if st.Len() != 3 {
		t.Fatalf("Len = %d, want 3", st.Len())
	}
	// Columns in scroll order.
	wantCols := [][2]int{{212, 0}, {210, 0}, {208, 4}}
	for x, w := range wantCols {
		f, c := st.ColumnAt(x)
		if f != w[0] || c != w[1] {
			t.Errorf("ColumnAt(%d) = %d,%d want %d,%d", x, f, c, w[0], w[1])
		}
	}
	// Clamp before start and past end.
	if f, c := st.ColumnAt(-5); f != 212 || c != 0 {
		t.Errorf("ColumnAt(-5) = %d,%d want 212,0 (clamp to first)", f, c)
	}
	if f, c := st.ColumnAt(99); f != 208 || c != 4 {
		t.Errorf("ColumnAt(99) = %d,%d want 208,4 (clamp to last)", f, c)
	}
	// Spawns sorted by X: 0(rocket launch), 1(rocket), 2(fuel).
	sp := st.Spawns()
	if len(sp) != 3 {
		t.Fatalf("Spawns len = %d, want 3", len(sp))
	}
	if sp[0].X != 0 || sp[0].Type != SpawnRocket || !sp[0].Launch || sp[0].Trigger != 90 {
		t.Errorf("spawn[0] = %+v, want x0 rocket launch trigger90", sp[0])
	}
	if sp[1].X != 1 || sp[1].Type != SpawnRocket || sp[1].Launch {
		t.Errorf("spawn[1] = %+v, want x1 idle rocket", sp[1])
	}
	if sp[2].X != 2 || sp[2].Type != SpawnFuel {
		t.Errorf("spawn[2] = %+v, want x2 fuel", sp[2])
	}
}

// TestParseStageM4Grammar exercises the M4 spawn types (ufo/fireball/base) and the
// new y= param.
func TestParseStageM4Grammar(t *testing.T) {
	src := `200 0
200 0
200 0
200 0
0 ufo y=90
1 fireball y=140
2 ufo
3 base
`
	st, err := ParseStage("m4.stg", []byte(src))
	if err != nil {
		t.Fatalf("ParseStage: %v", err)
	}
	sp := st.Spawns()
	if len(sp) != 4 {
		t.Fatalf("spawns = %d, want 4", len(sp))
	}
	if sp[0].Type != SpawnUFO || sp[0].Y != 90 {
		t.Errorf("spawn[0] = %+v, want ufo y=90", sp[0])
	}
	if sp[1].Type != SpawnFireball || sp[1].Y != 140 {
		t.Errorf("spawn[1] = %+v, want fireball y=140", sp[1])
	}
	if sp[2].Type != SpawnUFO || sp[2].Y != 0 {
		t.Errorf("spawn[2] = %+v, want ufo default y", sp[2])
	}
	if sp[3].Type != SpawnBase {
		t.Errorf("spawn[3] = %+v, want base", sp[3])
	}
	// Type round-trips through String().
	if SpawnUFO.String() != "ufo" || SpawnFireball.String() != "fireball" || SpawnBase.String() != "base" {
		t.Errorf("SpawnType.String mismatch: %s/%s/%s", SpawnUFO, SpawnFireball, SpawnBase)
	}
}

func TestParseStageErrors(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		wantSub string // substring the error must contain (incl. line number)
	}{
		{"no terrain", "# just comments\n1 rocket\n", "no terrain columns"},
		{"empty file", "# nothing\n", "no terrain columns"},
		{"ceil ge floor", "100 100\n", "fixture.stg:1"},
		{"floor range", "300 0\n", "fixture.stg:1"},
		{"ceil range", "200 260\n", "fixture.stg:1"},
		{"unknown type", "200 0\n0 tank\n", "unknown type"},
		{"bad param", "200 0\n0 rocket speed=3\n", "unknown param"},
		{"non-int param", "200 0\n0 rocket trigger=fast\n", "not an integer"},
		{"launch no trigger", "200 0\n0 rocket launch=1\n", "requires trigger>0"},
		{"launch bad value", "200 0\n0 rocket launch=2\n", "launch must be 0 or 1"},
		{"spawn out of range", "200 0\n5 rocket\n", "out of terrain range"},
		{"single token", "200 0\nhello\n", "not an integer x"},
		{"y on rocket", "200 0\n0 rocket y=40\n", "y only applies to ufo/fireball"},
		{"y on base", "200 0\n0 base y=40\n", "y only applies to ufo/fireball"},
		{"y out of range", "200 0\n0 ufo y=300\n", "y must be in"},
		{"launch on ufo", "200 0\n0 ufo launch=1\n", "launch/trigger only apply to rockets"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ParseStage("fixture.stg", []byte(c.src))
			if err == nil {
				t.Fatalf("expected error, got nil")
			}
			if !strings.Contains(err.Error(), c.wantSub) {
				t.Errorf("error %q does not contain %q", err.Error(), c.wantSub)
			}
		})
	}
}

func TestParseStageLineNumbersInErrors(t *testing.T) {
	src := "212 0\n210 0\n50 40\n" // line 3 has ceil(40) < floor(50): OK actually
	// Make line 3 invalid: ceil >= floor.
	src = "212 0\n210 0\n40 50\n"
	_, err := ParseStage("area.stg", []byte(src))
	if err == nil || !strings.Contains(err.Error(), "area.stg:3") {
		t.Fatalf("want error citing area.stg:3, got %v", err)
	}
}

// TestSection1StageLoads exercises the committed, authored area-1 stage through
// the real loader: it must parse, be a plausible length, be open sky, and place
// both rockets (some launching) and fuel tanks (task 2 / DESIGN.md §6.4).
func TestSection1StageLoads(t *testing.T) {
	dir := gfx.FindAssetDir("assets/stages")
	if dir == "" {
		t.Skip("assets/stages not found from test cwd")
	}
	st, err := LoadStage(dir + "/section1.stg")
	if err != nil {
		t.Fatalf("LoadStage(section1): %v", err)
	}
	if st.Len() < 1500 || st.Len() > 2500 {
		t.Errorf("section1 length = %d cols, want ~1500..2500", st.Len())
	}
	// Open sky, floor in range, and some variation (rolling + spikes).
	minF, maxF := 1<<30, -1
	for x := 0; x < st.Len(); x++ {
		f, c := st.ColumnAt(x)
		if c != 0 {
			t.Fatalf("area 1 must be open sky, got ceilY=%d at x=%d", c, x)
		}
		if f <= 0 || f > gfx.PlayH {
			t.Fatalf("floorY %d out of range at x=%d", f, x)
		}
		if f < minF {
			minF = f
		}
		if f > maxF {
			maxF = f
		}
	}
	if maxF-minF < 30 {
		t.Errorf("terrain too flat: floor range %d px, want rolling+spikes", maxF-minF)
	}
	// Spawn census.
	var rockets, launchers, fuels int
	for _, sp := range st.Spawns() {
		switch sp.Type {
		case SpawnRocket:
			rockets++
			if sp.Launch {
				launchers++
				if sp.Trigger <= 0 {
					t.Errorf("launching rocket at x=%d has trigger=%d", sp.X, sp.Trigger)
				}
			}
		case SpawnFuel:
			fuels++
		}
	}
	if rockets < 4 || launchers < 1 || fuels < 2 {
		t.Errorf("spawn census rockets=%d launchers=%d fuels=%d, want >=4/>=1/>=2",
			rockets, launchers, fuels)
	}
}
