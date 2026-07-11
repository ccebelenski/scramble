package soundboard

import (
	"bytes"
	"testing"

	"github.com/ccebelenski/scramble/internal/snd"
)

// syntheticROM hand-assembles a tiny Z80 sound program that drives the WHOLE
// harness path end-to-end: it runs on the same command-latch + IM1 interrupt +
// AY address/data port + timer plumbing the real Scramble ROM would, so a green
// test here proves latch read, IRQ vectoring, port decode for both chips, both
// register recorders, the timer read, and cycle-derived timestamps — everything
// except the Konami-specific [VALIDATE-ON-ROM] constants (which need a real dump).
//
// Assembly listing (addresses are ROM offsets; the board maps ROM at 0x0000):
//
//	; ---- reset ----
//	0000  F3           DI
//	0001  31 00 84     LD   SP,0x8400      ; stack in RAM (0x8000-0x83ff, mirrored)
//	0004  ED 56        IM   1
//	0006  FB           EI
//	0007  18 FE        JR   0x0007         ; spin waiting for the sound IRQ
//
//	; ---- IM1 vector ----
//	0038  C3 40 00     JP   0x0040         ; -> ISR
//
//	; ---- ISR: read latch, dispatch on command ----
//	0040  3E 0E        LD   A,0x0E         ; select AY2 R14 = command latch (port A)
//	0042  D3 40        OUT  (0x40),A
//	0044  DB 80        IN   A,(0x80)       ; A = command byte
//	0046  FE 01        CP   0x01
//	0048  CA 80 00     JP   Z,0x0080       ; cmd 0x01 -> tone sweep on chip 0
//	004B  FE 02        CP   0x02
//	004D  CA B0 00     JP   Z,0x00B0       ; cmd 0x02 -> noise+envelope on chip 1
//	0050  FB           EI                  ; unknown command: return
//	0051  ED 4D        RETI
//
//	; ---- waittimer: poll AY2 R15 (timer) until it changes; paces writes ----
//	0053  3E 0F        LD   A,0x0F         ; select AY2 R15 = timer (port B)
//	0055  D3 40        OUT  (0x40),A
//	0057  DB 80        IN   A,(0x80)
//	0059  57           LD   D,A            ; D = timer sample
//	005A  3E 0F        LD   A,0x0F         ; wt_loop:
//	005C  D3 40        OUT  (0x40),A
//	005E  DB 80        IN   A,(0x80)
//	0060  BA           CP   D
//	0061  28 F7        JR   Z,0x005A       ; loop while timer unchanged
//	0063  C9           RET
//
//	; ---- cmd 0x01: tone-A period sweep on chip 0, paced by the timer ----
//	0080  3E 07        LD   A,0x07         ; R7 mixer
//	0082  D3 10        OUT  (0x10),A       ; AY1 (chip 0) address
//	0084  3E 3E        LD   A,0x3E         ; tone A on, everything else off
//	0086  D3 20        OUT  (0x20),A       ; chip0 R7 = 0x3E
//	0088  3E 08        LD   A,0x08         ; R8 volume A
//	008A  D3 10        OUT  (0x10),A
//	008C  3E 0F        LD   A,0x0F
//	008E  D3 20        OUT  (0x20),A       ; chip0 R8 = 0x0F
//	0090  06 08        LD   B,0x08         ; 8 sweep steps
//	0092  0E A0        LD   C,0xA0         ; starting tone-A fine period
//	0094  3E 00        LD   A,0x00         ; sweeploop: R0 tone A fine
//	0096  D3 10        OUT  (0x10),A
//	0098  79           LD   A,C
//	0099  D3 20        OUT  (0x20),A       ; chip0 R0 = C   (recorded)
//	009B  CD 53 00     CALL 0x0053         ; waittimer (pace)
//	009E  0D           DEC  C
//	009F  10 F3        DJNZ 0x0094
//	00A1  FB           EI
//	00A2  ED 4D        RETI
//
//	; ---- cmd 0x02: noise + envelope on chip 1 ----
//	00B0  3E 06        LD   A,0x06         ; R6 noise period
//	00B2  D3 40        OUT  (0x40),A       ; AY2 (chip 1) address
//	00B4  3E 0F        LD   A,0x0F
//	00B6  D3 80        OUT  (0x80),A       ; chip1 R6 = 0x0F
//	00B8  3E 07        LD   A,0x07         ; R7 mixer
//	00BA  D3 40        OUT  (0x40),A
//	00BC  3E 37        LD   A,0x37         ; noise A on, tones off
//	00BE  D3 80        OUT  (0x80),A       ; chip1 R7 = 0x37
//	00C0  3E 08        LD   A,0x08         ; R8 volume A
//	00C2  D3 40        OUT  (0x40),A
//	00C4  3E 10        LD   A,0x10         ; envelope mode (bit 4)
//	00C6  D3 80        OUT  (0x80),A       ; chip1 R8 = 0x10
//	00C8  3E 0B        LD   A,0x0B         ; R11 envelope period low
//	00CA  D3 40        OUT  (0x40),A
//	00CC  3E 00        LD   A,0x00
//	00CE  D3 80        OUT  (0x80),A       ; chip1 R11 = 0x00
//	00D0  3E 0C        LD   A,0x0C         ; R12 envelope period high
//	00D2  D3 40        OUT  (0x40),A
//	00D4  3E 10        LD   A,0x10
//	00D6  D3 80        OUT  (0x80),A       ; chip1 R12 = 0x10
//	00D8  CD 53 00     CALL 0x0053         ; waittimer (pace before shape)
//	00DB  3E 0D        LD   A,0x0D         ; R13 envelope shape
//	00DD  D3 40        OUT  (0x40),A
//	00DF  3E 0E        LD   A,0x0E         ; triangle (restarts envelope)
//	00E1  D3 80        OUT  (0x80),A       ; chip1 R13 = 0x0E
//	00E3  FB           EI
//	00E4  ED 4D        RETI
func syntheticROM() []byte {
	rom := make([]byte, romRegionSize)
	put := func(addr int, b ...byte) { copy(rom[addr:], b) }

	put(0x0000, 0xF3, 0x31, 0x00, 0x84, 0xED, 0x56, 0xFB, 0x18, 0xFE)
	put(0x0038, 0xC3, 0x40, 0x00)
	put(0x0040,
		0x3E, 0x0E, 0xD3, 0x40, 0xDB, 0x80, 0xFE, 0x01, 0xCA, 0x80, 0x00,
		0xFE, 0x02, 0xCA, 0xB0, 0x00, 0xFB, 0xED, 0x4D)
	put(0x0053,
		0x3E, 0x0F, 0xD3, 0x40, 0xDB, 0x80, 0x57,
		0x3E, 0x0F, 0xD3, 0x40, 0xDB, 0x80, 0xBA, 0x28, 0xF7, 0xC9)
	put(0x0080,
		0x3E, 0x07, 0xD3, 0x10, 0x3E, 0x3E, 0xD3, 0x20,
		0x3E, 0x08, 0xD3, 0x10, 0x3E, 0x0F, 0xD3, 0x20,
		0x06, 0x08, 0x0E, 0xA0,
		0x3E, 0x00, 0xD3, 0x10, 0x79, 0xD3, 0x20, 0xCD, 0x53, 0x00,
		0x0D, 0x10, 0xF3, 0xFB, 0xED, 0x4D)
	put(0x00B0,
		0x3E, 0x06, 0xD3, 0x40, 0x3E, 0x0F, 0xD3, 0x80,
		0x3E, 0x07, 0xD3, 0x40, 0x3E, 0x37, 0xD3, 0x80,
		0x3E, 0x08, 0xD3, 0x40, 0x3E, 0x10, 0xD3, 0x80,
		0x3E, 0x0B, 0xD3, 0x40, 0x3E, 0x00, 0xD3, 0x80,
		0x3E, 0x0C, 0xD3, 0x40, 0x3E, 0x10, 0xD3, 0x80,
		0xCD, 0x53, 0x00,
		0x3E, 0x0D, 0xD3, 0x40, 0x3E, 0x0E, 0xD3, 0x80, 0xFB, 0xED, 0x4D)
	return rom
}

func newSyntheticBoard(t *testing.T) *Board {
	t.Helper()
	b := NewBoard()
	b.setROMImage(syntheticROM())
	return b
}

// TestSyntheticCmd01 drives command 0x01 and checks the exact chip-0 tone-sweep
// register writes come back, proving latch read, IRQ, chip-0 port decode, the
// recorder, and the timer poll (which paces the sweep).
func TestSyntheticCmd01(t *testing.T) {
	b := newSyntheticBoard(t)
	writes, active, err := b.Capture(0x01, 200)
	if err != nil {
		t.Fatal(err)
	}
	if !active {
		t.Fatal("expected AY activity for cmd 0x01")
	}
	want := []snd.Write{
		{Chip: 0, Reg: 7, Val: 0x3E},
		{Chip: 0, Reg: 8, Val: 0x0F},
		{Chip: 0, Reg: 0, Val: 0xA0},
		{Chip: 0, Reg: 0, Val: 0x9F},
		{Chip: 0, Reg: 0, Val: 0x9E},
		{Chip: 0, Reg: 0, Val: 0x9D},
		{Chip: 0, Reg: 0, Val: 0x9C},
		{Chip: 0, Reg: 0, Val: 0x9B},
		{Chip: 0, Reg: 0, Val: 0x9A},
		{Chip: 0, Reg: 0, Val: 0x99},
	}
	if len(writes) != len(want) {
		t.Fatalf("got %d writes, want %d:\n%v", len(writes), len(want), writes)
	}
	for i, w := range want {
		if writes[i].Chip != w.Chip || writes[i].Reg != w.Reg || writes[i].Val != w.Val {
			t.Errorf("write %d = %+v, want chip=%d reg=%d val=0x%02X", i, writes[i], w.Chip, w.Reg, w.Val)
		}
	}
	// Timestamps must strictly advance.
	for i := 1; i < len(writes); i++ {
		if writes[i].TimeUS < writes[i-1].TimeUS {
			t.Errorf("timestamp went backwards at %d: %d < %d", i, writes[i].TimeUS, writes[i-1].TimeUS)
		}
	}
	// The 8 sweep writes are paced by waittimer, which blocks until the timer
	// advances (~512 CPU cycles ≈ 286 µs). Require at least half a timer tick
	// between consecutive R0 writes — impossible without the timer poll blocking
	// (unpaced back-to-back OUTs are only ~12 µs apart).
	minGapUS := cyclesToUS(timerCycleDiv / 2) // ≈ 143 µs
	for i := 3; i < len(writes); i++ {        // sweep writes start at index 2
		gap := writes[i].TimeUS - writes[i-1].TimeUS
		if gap < minGapUS {
			t.Errorf("paced write %d gap %d µs < one timer tick %d µs (timer pacing broken)", i, gap, minGapUS)
		}
	}
}

// TestSyntheticCmd02 drives command 0x02 and checks the chip-1 noise+envelope
// writes, proving chip-1 port decode and the second recorder.
func TestSyntheticCmd02(t *testing.T) {
	b := newSyntheticBoard(t)
	writes, active, err := b.Capture(0x02, 200)
	if err != nil {
		t.Fatal(err)
	}
	if !active {
		t.Fatal("expected AY activity for cmd 0x02")
	}
	want := []snd.Write{
		{Chip: 1, Reg: 6, Val: 0x0F},
		{Chip: 1, Reg: 7, Val: 0x37},
		{Chip: 1, Reg: 8, Val: 0x10},
		{Chip: 1, Reg: 11, Val: 0x00},
		{Chip: 1, Reg: 12, Val: 0x10},
		{Chip: 1, Reg: 13, Val: 0x0E},
	}
	if len(writes) != len(want) {
		t.Fatalf("got %d writes, want %d:\n%v", len(writes), len(want), writes)
	}
	for i, w := range want {
		if writes[i].Chip != w.Chip || writes[i].Reg != w.Reg || writes[i].Val != w.Val {
			t.Errorf("write %d = %+v, want chip=%d reg=%d val=0x%02X", i, writes[i], w.Chip, w.Reg, w.Val)
		}
	}
	// The R13 shape write is paced (waittimer) after R12: well above the ~12 µs
	// of an unpaced back-to-back OUT.
	gap := writes[5].TimeUS - writes[4].TimeUS
	if gap < cyclesToUS(timerCycleDiv/2) {
		t.Errorf("R13 pacing gap %d µs too small (timer pacing broken)", gap)
	}
}

// TestUnknownCommandSilent proves -scan can distinguish active from inactive
// commands: an unhandled command produces no AY writes.
func TestUnknownCommandSilent(t *testing.T) {
	b := newSyntheticBoard(t)
	writes, active, err := b.Capture(0x7F, 50)
	if err != nil {
		t.Fatal(err)
	}
	if active || len(writes) != 0 {
		t.Errorf("unknown command should be silent, got %d writes active=%v", len(writes), active)
	}
}

// TestRoundTripAYL proves the capture -> .ayl emit -> parse path is lossless.
func TestRoundTripAYL(t *testing.T) {
	b := newSyntheticBoard(t)
	writes, _, err := b.Capture(0x01, 200)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	header := []string{
		"scramble cmd=0x01 captured=test harness=soundlog v1",
		"columns: time_us chip reg value",
	}
	if err := snd.WriteAYL(&buf, header, writes); err != nil {
		t.Fatal(err)
	}
	script, err := snd.ParseAYL(&buf)
	if err != nil {
		t.Fatalf("parse emitted .ayl: %v", err)
	}
	if script.Header["cmd"] != "0x01" || script.Header["harness"] != "soundlog" {
		t.Errorf("header round-trip wrong: %v", script.Header)
	}
	if len(script.Writes) != len(writes) {
		t.Fatalf("round-trip changed write count: %d -> %d", len(writes), len(script.Writes))
	}
	for i := range writes {
		if script.Writes[i] != writes[i] {
			t.Errorf("round-trip mismatch at %d: %+v != %+v", i, script.Writes[i], writes[i])
		}
	}
}

// TestTimerValue checks the derived timer against MAME's table and shows the
// divide-by-512 phase advance.
func TestTimerValue(t *testing.T) {
	b := NewBoard()
	// Force known cycle counts and read the timer bit pattern.
	for phase := 0; phase < 20; phase++ {
		b.cpu.Tstates = phase * timerCycleDiv
		got := b.timerValue()
		want := scrambleTimer[phase%10]
		if got != want {
			t.Errorf("phase %d: timer=0x%02X want 0x%02X", phase, got, want)
		}
		// Low nibble is always unused/zero.
		if got&0x0f != 0 {
			t.Errorf("phase %d: timer low nibble nonzero (0x%02X)", phase, got)
		}
	}
}

// TestLoadROMsMissing checks the friendly error path when roms/ is absent.
func TestLoadROMsMissing(t *testing.T) {
	b := NewBoard()
	err := b.LoadROMs("/nonexistent/roms/dir")
	if err == nil {
		t.Fatal("expected error for missing roms dir")
	}
	if !bytes.Contains([]byte(err.Error()), []byte("README")) {
		t.Errorf("error should point at README: %v", err)
	}
}
