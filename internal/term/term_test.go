package term

import (
	"bytes"
	"strings"
	"testing"
)

// TestSetupTeardownOrdering asserts the escape stream ordering for screen
// setup/teardown against a buffer (DESIGN.md §9). Termios raw-mode transitions
// are excluded here (no tty); this covers the pure escape emission.
func TestSetupTeardownOrdering(t *testing.T) {
	var buf bytes.Buffer
	if err := writeEnter(&buf); err != nil {
		t.Fatalf("writeEnter: %v", err)
	}
	got := buf.String()

	enterOrder := []string{escAltScreenOn, escCursorHide, escAutowrapOff, escClear}
	assertOrder(t, "enter", got, enterOrder)

	// Alt-screen must be entered first so nothing leaks onto the primary buffer.
	if !strings.HasPrefix(got, escAltScreenOn) {
		t.Errorf("enter must begin with alt-screen-on; got %q", got)
	}

	buf.Reset()
	if err := writeExit(&buf); err != nil {
		t.Fatalf("writeExit: %v", err)
	}
	got = buf.String()

	exitOrder := []string{escAutowrapOn, escCursorShow, escAltScreenOff}
	assertOrder(t, "exit", got, exitOrder)

	// Leaving the alt screen must be the last visible act so the primary buffer
	// is clean when we hand the tty back.
	if !strings.HasSuffix(got, escAltScreenOff) {
		t.Errorf("exit must end with alt-screen-off; got %q", got)
	}
}

// TestTeardownReversesSetup checks every setup toggle has its inverse in teardown.
func TestTeardownReversesSetup(t *testing.T) {
	var enter, exit bytes.Buffer
	_ = writeEnter(&enter)
	_ = writeExit(&exit)

	pairs := []struct{ on, off string }{
		{escAltScreenOn, escAltScreenOff},
		{escCursorHide, escCursorShow},
		{escAutowrapOff, escAutowrapOn},
	}
	for _, p := range pairs {
		if !strings.Contains(enter.String(), p.on) {
			t.Errorf("enter missing %q", p.on)
		}
		if !strings.Contains(exit.String(), p.off) {
			t.Errorf("exit missing inverse %q", p.off)
		}
	}
}

func assertOrder(t *testing.T, label, s string, seq []string) {
	t.Helper()
	pos := 0
	for _, tok := range seq {
		i := strings.Index(s[pos:], tok)
		if i < 0 {
			t.Fatalf("%s: %q not found after offset %d in %q", label, tok, pos, s)
		}
		pos += i + len(tok)
	}
}

func TestRequiredSizeConstants(t *testing.T) {
	if RequiredCols != 224 || RequiredRows != 129 {
		t.Fatalf("required size = %dx%d, want 224x129 (DESIGN.md §4.1)", RequiredCols, RequiredRows)
	}
}

func TestResizePromptRenders(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteResizePrompt(&buf, 80, 24); err != nil {
		t.Fatalf("WriteResizePrompt: %v", err)
	}
	out := buf.String()
	// The prompt states the current size, the 3:1 floor (75x43), and the
	// thresholds that unlock 2:1 (112x64) and 1:1 full fidelity (224x129).
	for _, want := range []string{"too small", "80 x 24", "75 x 43", "112 x 64", "224 x 129"} {
		if !strings.Contains(out, want) {
			t.Errorf("resize prompt missing %q; got %q", want, out)
		}
	}
}
