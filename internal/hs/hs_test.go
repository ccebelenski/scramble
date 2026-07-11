package hs

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRoundTrip saves then loads a high score in an isolated temp dir (never the
// real home directory).
func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if got := Load(path); got != 0 {
		t.Fatalf("Load of missing file = %d, want 0", got)
	}
	if err := Save(path, 12500); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got := Load(path); got != 12500 {
		t.Fatalf("Load after Save = %d, want 12500", got)
	}
	// Overwrite with a higher value.
	if err := Save(path, 30000); err != nil {
		t.Fatalf("Save 2: %v", err)
	}
	if got := Load(path); got != 30000 {
		t.Fatalf("Load after overwrite = %d, want 30000", got)
	}
}

// TestSaveCreatesParentDirs ensures a nested XDG-style path is created.
func TestSaveCreatesParentDirs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scramble", "highscore")
	if err := Save(path, 777); err != nil {
		t.Fatalf("Save nested: %v", err)
	}
	if got := Load(path); got != 777 {
		t.Fatalf("Load nested = %d, want 777", got)
	}
}

// TestLoadMalformed returns 0 for garbage/negative contents rather than erroring.
func TestLoadMalformed(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ name, body string }{
		{"empty", ""},
		{"garbage", "not a number\n"},
		{"negative", "-5\n"},
		{"whitespace", "   9001  \n"},
	} {
		path := filepath.Join(dir, tc.name)
		if err := os.WriteFile(path, []byte(tc.body), 0o644); err != nil {
			t.Fatal(err)
		}
		got := Load(path)
		switch tc.name {
		case "whitespace":
			if got != 9001 {
				t.Errorf("%s: Load = %d, want 9001", tc.name, got)
			}
		default:
			if got != 0 {
				t.Errorf("%s: Load = %d, want 0", tc.name, got)
			}
		}
	}
}

// TestDefaultPathNonEmpty sanity-checks that a path is resolvable in this env.
func TestDefaultPathNonEmpty(t *testing.T) {
	if DefaultPath() == "" {
		t.Fatal("DefaultPath returned empty string")
	}
}
