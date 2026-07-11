package snd

import (
	"bytes"
	"strings"
	"testing"
)

// TestWriteAYLRoundTrip proves WriteAYL is the exact inverse of ParseAYL: emit
// then parse yields the same writes in the same order, and header lines survive.
func TestWriteAYLRoundTrip(t *testing.T) {
	writes := []Write{
		{TimeUS: 0, Chip: 0, Reg: 7, Val: 0x38},
		{TimeUS: 1667, Chip: 0, Reg: 0, Val: 0xA0},
		{TimeUS: 1667, Chip: 0, Reg: 1, Val: 0x02}, // same timestamp, order matters
		{TimeUS: 3000, Chip: 1, Reg: 13, Val: 0x0E},
	}
	header := []string{
		"scramble cmd=0x04 name=bomb-drop harness=soundlog v1",
		"columns: time_us chip reg value",
	}
	var buf bytes.Buffer
	if err := WriteAYL(&buf, header, writes); err != nil {
		t.Fatal(err)
	}
	// Header lines must be commented.
	if !strings.HasPrefix(buf.String(), "# scramble cmd=0x04") {
		t.Errorf("header not emitted as comment:\n%s", buf.String())
	}
	s, err := ParseAYL(&buf)
	if err != nil {
		t.Fatalf("parse emitted output: %v", err)
	}
	if s.Header["cmd"] != "0x04" || s.Header["name"] != "bomb-drop" {
		t.Errorf("header round-trip: %v", s.Header)
	}
	if len(s.Writes) != len(writes) {
		t.Fatalf("write count %d != %d", len(s.Writes), len(writes))
	}
	for i := range writes {
		if s.Writes[i] != writes[i] {
			t.Errorf("write %d: %+v != %+v", i, s.Writes[i], writes[i])
		}
	}
}

// TestWriteAYLHeaderNotDoubled checks a header line already carrying "# " is not
// double-prefixed.
func TestWriteAYLHeaderNotDoubled(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteAYL(&buf, []string{"# already commented"}, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "# # ") {
		t.Errorf("header double-prefixed: %q", buf.String())
	}
}
