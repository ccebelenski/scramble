package game

import "testing"

func TestGenTerrainDeterministicAndBounded(t *testing.T) {
	a := NewGenTerrain(0)
	b := NewGenTerrain(0)
	minF, maxF := 1<<30, -1
	for x := 0; x < 4000; x++ {
		fa, ca := a.ColumnAt(x)
		fb, cb := b.ColumnAt(x)
		if fa != fb || ca != cb {
			t.Fatalf("non-deterministic at x=%d: (%d,%d) vs (%d,%d)", x, fa, ca, fb, cb)
		}
		if ca != 0 {
			t.Fatalf("area-1 should be open sky, got ceil=%d at x=%d", ca, x)
		}
		if fa < genFloorMinY || fa > genFloorMaxY {
			t.Fatalf("floor %d at x=%d outside clamp [%d,%d]", fa, x, genFloorMinY, genFloorMaxY)
		}
		if fa < minF {
			minF = fa
		}
		if fa > maxF {
			maxF = fa
		}
	}
	if maxF-minF < 15 {
		t.Errorf("terrain too flat: floor range = %d px, want rolling hills", maxF-minF)
	}
}

func TestGenTerrainPhaseShifts(t *testing.T) {
	a := NewGenTerrain(0)
	b := NewGenTerrain(50)
	diff := false
	for x := 0; x < 200; x++ {
		fa, _ := a.ColumnAt(x)
		fb, _ := b.ColumnAt(x)
		if fa != fb {
			diff = true
			break
		}
	}
	if !diff {
		t.Error("phase offset produced an identical terrain strip")
	}
}
