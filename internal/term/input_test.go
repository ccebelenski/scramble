package term

import "testing"

// feedAll runs a byte sequence through a fresh Decoder and returns all emitted
// events. A step of -1 means "fire the EscTimeout" instead of feeding a byte.
func feedAll(steps []int) []Event {
	var d Decoder
	var out []Event
	for _, s := range steps {
		if s < 0 {
			if ev, ok := d.Timeout(); ok {
				out = append(out, ev)
			}
			continue
		}
		if ev, ok := d.Feed(byte(s)); ok {
			out = append(out, ev)
		}
	}
	return out
}

func TestDecoderTable(t *testing.T) {
	const esc = 0x1b
	const timeout = -1

	cases := []struct {
		name  string
		steps []int
		want  []Key
	}{
		{"wasd", []int{'w', 'a', 's', 'd'}, []Key{KeyUp, KeyLeft, KeyDown, KeyRight}},
		{"wasd upper", []int{'W', 'A', 'S', 'D'}, []Key{KeyUp, KeyLeft, KeyDown, KeyRight}},
		{"fire keys", []int{'z', 'x'}, []Key{KeyLaser, KeyBomb}},
		{"meta keys", []int{'p', 'q'}, []Key{KeyPause, KeyQuit}},
		{"ctrl-c", []int{0x03}, []Key{KeyQuit}},
		{"tab toggles debug", []int{0x09}, []Key{KeyToggleDebug}},
		{"arrow up", []int{esc, '[', 'A'}, []Key{KeyUp}},
		{"arrow down", []int{esc, '[', 'B'}, []Key{KeyDown}},
		{"arrow right", []int{esc, '[', 'C'}, []Key{KeyRight}},
		{"arrow left", []int{esc, '[', 'D'}, []Key{KeyLeft}},
		{"all arrows", []int{esc, '[', 'A', esc, '[', 'B', esc, '[', 'C', esc, '[', 'D'},
			[]Key{KeyUp, KeyDown, KeyRight, KeyLeft}},
		{"lone esc then timeout", []int{esc, timeout}, nil},
		{"lone esc then key", []int{esc, 'z'}, []Key{KeyLaser}},
		{"esc esc then arrow", []int{esc, esc, '[', 'A'}, []Key{KeyUp}},
		{"unknown csi ignored", []int{esc, '[', 'Z'}, nil},
		{"parametrized arrow", []int{esc, '[', '1', ';', '2', 'A'}, []Key{KeyUp}},
		{"unknown byte ignored", []int{'k', 'z'}, []Key{KeyLaser}},
		{"timeout mid-csi resets", []int{esc, '[', timeout, 'z'}, []Key{KeyLaser}},
		{"key then arrow", []int{'x', esc, '[', 'C'}, []Key{KeyBomb, KeyRight}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := feedAll(tc.steps)
			if len(got) != len(tc.want) {
				t.Fatalf("event count = %d, want %d (got %v)", len(got), len(tc.want), got)
			}
			for i := range got {
				if got[i].Key != tc.want[i] {
					t.Fatalf("event[%d] = %v, want %v", i, got[i].Key, tc.want[i])
				}
			}
		})
	}
}

// TestDecoderSplitEscape verifies the pending-state flag drives timeout arming:
// a bare ESC leaves the decoder pending; a completed sequence does not.
func TestDecoderSplitEscape(t *testing.T) {
	var d Decoder
	if d.Pending() {
		t.Fatal("fresh decoder should not be pending")
	}
	d.Feed(0x1b)
	if !d.Pending() {
		t.Fatal("after ESC decoder should be pending (arm timeout)")
	}
	d.Feed('[')
	if !d.Pending() {
		t.Fatal("after ESC[ decoder should still be pending")
	}
	if ev, ok := d.Feed('A'); !ok || ev.Key != KeyUp {
		t.Fatalf("ESC[A = (%v,%v), want (Up,true)", ev.Key, ok)
	}
	if d.Pending() {
		t.Fatal("after full arrow sequence decoder should be idle")
	}
}
