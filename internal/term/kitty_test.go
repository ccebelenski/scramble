package term

import (
	"io"
	"testing"
	"time"
)

// feedStr runs every byte of s through a fresh Decoder and returns the emitted
// events (Key + Type), for kitty-protocol sequence tests.
func feedStr(s string) []Event {
	var d Decoder
	var out []Event
	for i := 0; i < len(s); i++ {
		if ev, ok := d.Feed(s[i]); ok {
			out = append(out, ev)
		}
	}
	return out
}

// TestKittyDecoderTable covers the kitty keyboard-protocol encodings: text keys
// (CSI cp ; mods:event u), functional/arrow keys (CSI 1 ; mods:event [ABCD]) with
// press/repeat/release event types, Ctrl-C via modifiers, and mixed legacy bytes.
func TestKittyDecoderTable(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []Event
	}{
		// Text keys, no event field -> press (kitty default).
		{"z press bare", "\x1b[122u", []Event{{KeyLaser, EventPress}}},
		{"x press bare", "\x1b[120u", []Event{{KeyBomb, EventPress}}},
		// Explicit event types on a text key.
		{"z press explicit", "\x1b[122;1:1u", []Event{{KeyLaser, EventPress}}},
		{"z repeat", "\x1b[122;1:2u", []Event{{KeyLaser, EventRepeat}}},
		{"z release", "\x1b[122;1:3u", []Event{{KeyLaser, EventRelease}}},
		{"x release", "\x1b[120;1:3u", []Event{{KeyBomb, EventRelease}}},
		// WASD as kitty text keys.
		{"w press", "\x1b[119u", []Event{{KeyUp, EventPress}}},
		{"a repeat", "\x1b[97;1:2u", []Event{{KeyLeft, EventRepeat}}},
		{"d release", "\x1b[100;1:3u", []Event{{KeyRight, EventRelease}}},
		// Meta keys.
		{"p press", "\x1b[112u", []Event{{KeyPause, EventPress}}},
		{"q press", "\x1b[113u", []Event{{KeyQuit, EventPress}}},
		{"tab press", "\x1b[9u", []Event{{KeyToggleDebug, EventPress}}},
		// Ctrl-C: 'c' (99) with ctrl modifier (mods = 1+4 = 5).
		{"ctrl-c", "\x1b[99;5u", []Event{{KeyQuit, EventPress}}},
		{"plain c ignored", "\x1b[99u", nil},
		// Arrows in kitty form, with event types.
		{"up press mods", "\x1b[1;1A", []Event{{KeyUp, EventPress}}},
		{"up repeat", "\x1b[1;1:2A", []Event{{KeyUp, EventRepeat}}},
		{"down release", "\x1b[1;1:3B", []Event{{KeyDown, EventRelease}}},
		{"right repeat", "\x1b[1;1:2C", []Event{{KeyRight, EventRepeat}}},
		{"left release", "\x1b[1;1:3D", []Event{{KeyLeft, EventRelease}}},
		// Legacy encodings must still decode identically (press) with kitty parsing on.
		{"legacy arrow up", "\x1b[A", []Event{{KeyUp, EventPress}}},
		{"legacy byte z", "z", []Event{{KeyLaser, EventPress}}},
		// Mixed legacy + kitty in one stream.
		{"mixed", "z\x1b[122;1:3ux", []Event{
			{KeyLaser, EventPress}, {KeyLaser, EventRelease}, {KeyBomb, EventPress},
		}},
		// Unknown kitty codepoint is ignored.
		{"unknown cp ignored", "\x1b[200u", nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := feedStr(tc.in)
			if len(got) != len(tc.want) {
				t.Fatalf("event count = %d, want %d (got %+v)", len(got), len(tc.want), got)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("event[%d] = %+v, want %+v", i, got[i], tc.want[i])
				}
			}
		})
	}
}

// TestKittyDetector feeds scripted probe-reply bytes to the detection state
// machine and asserts supported/done classification.
func TestKittyDetector(t *testing.T) {
	run := func(s string) (done, supported bool) {
		var d kittyDetector
		for i := 0; i < len(s); i++ {
			done, supported = d.feed(s[i])
			if done {
				return
			}
		}
		return
	}

	// Kitty reply (?...u) before the DA reply (?...c) -> supported.
	if done, sup := run("\x1b[?1u\x1b[?62;1c"); !done || !sup {
		t.Errorf("supported reply: done=%v supported=%v, want true/true", done, sup)
	}
	// DA reply only -> unsupported.
	if done, sup := run("\x1b[?62;1c"); !done || sup {
		t.Errorf("unsupported reply: done=%v supported=%v, want true/false", done, sup)
	}
	// DA reply without a leading '?' still terminates on 'c'.
	if done, sup := run("\x1b[62;1c"); !done || sup {
		t.Errorf("plain DA reply: done=%v supported=%v, want true/false", done, sup)
	}
	// Kitty reply with no following DA never completes (would rely on the timeout).
	if done, _ := run("\x1b[?1u"); done {
		t.Errorf("kitty-only reply: done=%v, want false (awaits DA/timeout)", done)
	}
}

// blockingReader never returns from Read until Close, simulating a dumb pipe that
// sends no reply — the probe must fall back to its timeout.
type blockingReader struct{ ch chan struct{} }

func (b *blockingReader) Read(p []byte) (int, error) {
	<-b.ch
	return 0, io.EOF
}
func (b *blockingReader) Close() { close(b.ch) }

// TestProbeSupported/Unsupported/Timeout drive Reader.Probe end-to-end with a
// scripted reply reader.
func TestProbeSupported(t *testing.T) {
	r := NewReader(&scriptReader{data: []byte("\x1b[?1u\x1b[?62;1c")})
	if !r.Probe(io.Discard, 200*time.Millisecond) {
		t.Error("Probe = false, want true (kitty reply present)")
	}
}

func TestProbeUnsupported(t *testing.T) {
	r := NewReader(&scriptReader{data: []byte("\x1b[?62;1c")})
	if r.Probe(io.Discard, 200*time.Millisecond) {
		t.Error("Probe = true, want false (DA reply only)")
	}
}

func TestProbeTimeout(t *testing.T) {
	br := &blockingReader{ch: make(chan struct{})}
	defer br.Close()
	r := NewReader(br)
	start := time.Now()
	if r.Probe(io.Discard, 30*time.Millisecond) {
		t.Error("Probe = true, want false (no reply -> timeout)")
	}
	if el := time.Since(start); el < 25*time.Millisecond {
		t.Errorf("Probe returned in %v, want >= ~30ms (bounded wait)", el)
	}
}

// scriptReader yields its bytes one Read at a time, then blocks forever (so the
// probe consumes the reply and returns on the DA terminator, not on EOF).
type scriptReader struct {
	data []byte
	pos  int
	done chan struct{}
}

func (s *scriptReader) Read(p []byte) (int, error) {
	if s.pos < len(s.data) {
		n := copy(p, s.data[s.pos:])
		s.pos += n
		return n, nil
	}
	if s.done == nil {
		s.done = make(chan struct{})
	}
	<-s.done // block until the test ends (probe returns on the 'c' terminator first)
	return 0, io.EOF
}
