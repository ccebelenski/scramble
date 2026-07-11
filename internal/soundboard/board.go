// Package soundboard is a headless simulation of the Konami Scramble sound
// board (DESIGN.md §7.1/§7.4): a Z80 running the original sound ROM, two
// AY-3-8910 PSGs modelled as timestamped register-write RECORDERS (no audio
// synthesis), the main-CPU command latch with its interrupt, and the counter-
// derived timer the sound program polls for all its tempo.
//
// It exists only to run in roms/ locally and emit clean-room .ayl register logs
// (DESIGN.md §10): behavioural facts, never Konami code. The Z80 core is the
// MIT-licensed github.com/remogatto/z80 (public Tstates cycle counter + a clean
// IM1 Interrupt(); its bundled FUSE z80 test suite gives cycle-accurate timing).
//
// # Konami hardware facts and how they were obtained
//
// Every hardware constant below is a FACT read from MAME's Galaxian/Scramble
// driver (src/mame/galaxian/, current master) — read for understanding, no code
// copied (DESIGN.md §10, §12). Because there are no ROMs on the build box, none
// of it has been run against a real Scramble dump yet; each such fact is marked
// [VALIDATE-ON-ROM] and MUST be confirmed on the workstation capture run.
//
// MAME sources cited (file : symbol):
//
//	scramble.cpp   : scramble_sound_map        (program memory map)
//	scramble.cpp   : scramble_sound_io_map     (AY address/data port numbers)
//	scramble.cpp   : scramble() machine_config (which AY port reads latch/timer,
//	                                             IM1 irq-ack via konami_7474)
//	scramble_a.cpp : scramble_portB_r + scramble_timer[] (THE timer — §7.1)
//	scramble_a.cpp : scramble_sh_irq_callback  (irq cleared on ack)
//	galaxian.cpp   : ROM_START(scramble)       (audiocpu ROM files/offsets)
package soundboard

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/ccebelenski/scramble/internal/ay"
	"github.com/ccebelenski/scramble/internal/snd"
	"github.com/remogatto/z80"
)

// ---------------------------------------------------------------------------
// Konami Scramble sound-board constants — the ONE table-like place (DESIGN.md
// §7.4). All [VALIDATE-ON-ROM].
// ---------------------------------------------------------------------------

// CPUClockHz is the sound Z80 (and both AY) master clock: 14.31818 MHz / 8.
// MAME scramble.cpp: Z80(config, m_audiocpu, 14318000/8) and AY8910(...,14318000/8).
// Equal to internal/ay.Clock (NOTES.md §1). [VALIDATE-ON-ROM: clock divisor]
const CPUClockHz = ay.Clock // 1789750 Hz

// Program address map — MAME scramble_sound_map. [VALIDATE-ON-ROM]
//
//	map(0x0000, 0x2fff).rom()                  12 KiB ROM region
//	map(0x8000, 0x8fff).rw(...soundram...)     RAM, share masked & 0x03ff => 1 KiB
//	map(0x9000, 0x9fff).nopw()                 dead filter writes (ignored)
const (
	romRegionSize = 0x3000 // 0x0000..0x2fff inclusive region size
	romTop        = 0x2fff
	ramBase       = 0x8000
	ramTop        = 0x8fff
	ramMask       = 0x03ff // soundram offset mask => 1 KiB mirrored 4x
)

// I/O port map — MAME scramble_sound_io_map, global_mask(0xff) (only the low 8
// address bits decode). AY #1 => .ayl chip 0, AY #2 => .ayl chip 1. [VALIDATE-ON-ROM]
//
//	0x10 W   8910.1 address_w      0x20 R/W 8910.1 data
//	0x40 W   8910.2 address_w      0x80 R/W 8910.2 data
const (
	ay0AddrPort = 0x10
	ay0DataPort = 0x20
	ay1AddrPort = 0x40
	ay1DataPort = 0x80
)

// AY #2 (chip 1) port reads — MAME scramble() machine_config:
//
//	ay2.port_a_read_callback -> soundlatch (command byte from the main CPU)
//	ay2.port_b_read_callback -> scramble_portB_r (the timer)
//
// The Z80 reads a port by selecting its AY register (14 = port A, 15 = port B)
// then reading the data port (0x80). [VALIDATE-ON-ROM]
const (
	regCommandLatch = 14 // AY port A on chip 1
	regTimer        = 15 // AY port B on chip 1
)

// scrambleTimer / timerCycleDiv — THE §7.1 timer, the project's highest-risk
// fact. Reimplemented from the BEHAVIOUR of MAME scramble_a.cpp:
//
//	uint8_t scramble_state::scramble_portB_r() {
//	    return scramble_timer[(m_audiocpu->total_cycles()/512) % 10];
//	}
//	static const int scramble_timer[10] =
//	    { 0x00,0x10,0x20,0x30,0x40,0x90,0xa0,0xb0,0xa0,0xd0 };
//
// Per MAME's comment the value is a divide-by-5120 (÷512 then ÷10 via an LS90
// bi-quinary sequence) feeding the UPPER 4 bits of the AY port; the low nibble
// is unused (hence every table entry's low nibble is 0). Derived upper-nibble
// bit pattern across the 10 phases:
//
//	phase:  0    1    2    3    4    5    6    7    8    9
//	value: 00   10   20   30   40   90   a0   b0   a0   d0
//	bit4:   0    1    0    1    0    1    0    1    0    1   (÷1024 square wave)
//	bit5:   0    0    1    1    0    0    1    1    1    0   (LS90 QC)
//	bit6:   0    0    0    0    1    0    0    0    0    1   (LS90 QD)
//	bit7:   0    0    0    0    0    1    1    1    1    1   (LS90 QA)
//
// The sound program polls this to pace tempo; a wrong pattern makes every
// captured effect play at the wrong speed. [VALIDATE-ON-ROM] (verify captured
// music tempo by ear against a longplay — DESIGN.md §7.4 gate).
var scrambleTimer = [10]byte{0x00, 0x10, 0x20, 0x30, 0x40, 0x90, 0xa0, 0xb0, 0xa0, 0xd0}

const timerCycleDiv = 512

// romChunk is one sound-CPU ROM image and where it loads. From MAME
// galaxian.cpp ROM_START(scramble), region "audiocpu". [VALIDATE-ON-ROM:
// file names, offsets, sizes, load order.]
type romChunk struct {
	Name   string // file expected in roms/
	Offset int    // load address inside the ROM region
	Size   int    // expected file size (bytes)
}

// ScrambleSoundROMs is the parent "scramble" set's sound-CPU ROM load list
// (MAME galaxian.cpp ROM_START(scramble)):
//
//	ROM_LOAD( "ot1.5c", 0x0000, 0x0800, ... )
//	ROM_LOAD( "ot2.5d", 0x0800, 0x0800, ... )
//	ROM_LOAD( "ot3.5e", 0x1000, 0x0800, ... )
//
// Total 6 KiB populated in the 12 KiB region; 0x1800..0x2fff is unpopulated.
// [VALIDATE-ON-ROM]
var ScrambleSoundROMs = []romChunk{
	{Name: "ot1.5c", Offset: 0x0000, Size: 0x0800},
	{Name: "ot2.5d", Offset: 0x0800, Size: 0x0800},
	{Name: "ot3.5e", Offset: 0x1000, Size: 0x0800},
}

// irqVector is where an IM1 maskable interrupt vectors (RST 38h). The Konami
// board asserts the sound IRQ when the main CPU writes the latch (via a 7474
// flip-flop) and clears it on interrupt-acknowledge (MAME
// scramble_sh_irq_callback). Modelled here as a single-shot per latch write.
// [VALIDATE-ON-ROM: the sound program runs IM 1]
const irqVector = 0x0038

// ---------------------------------------------------------------------------

// Board is the simulated sound board. It satisfies both z80.MemoryAccessor and
// z80.PortAccessor and is passed as both to the core.
type Board struct {
	cpu *z80.Z80

	mem      [0x10000]byte       // flat address space (ROM copied in, RAM mirrored)
	romImage [romRegionSize]byte // pristine ROM, re-applied on every reset

	selReg [2]byte // per-chip AY address latch (register select)

	commandLatch byte
	intAsserted  bool // sound IRQ pending (7474 set, awaiting ack)

	// Recorder.
	writes    []snd.Write
	baseCyc   int  // cpu.Tstates at command injection => timestamp origin
	recording bool // record AY writes into .writes
	activity  bool // any AY register write seen since injection
}

// NewBoard returns a Board wired to a fresh Z80 core.
func NewBoard() *Board {
	b := &Board{}
	b.cpu = z80.NewZ80(b, b)
	return b
}

// LoadROMs reads the scramble sound-CPU ROM images from dir into the ROM region.
// It returns a descriptive, actionable error if the directory or any image is
// missing or the wrong size (pointing at the README Sound ROMs section).
func (b *Board) LoadROMs(dir string) error {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("sound ROM directory %q not found: supply the git-ignored roms/ "+
			"with the Scramble sound images (see README \"Sound ROMs\")", dir)
	}
	var img [romRegionSize]byte
	for _, c := range ScrambleSoundROMs {
		p := filepath.Join(dir, c.Name)
		data, err := os.ReadFile(p)
		if err != nil {
			return fmt.Errorf("sound ROM %q missing from %s: %w "+
				"(see README \"Sound ROMs\" for the required file names)", c.Name, dir, err)
		}
		if len(data) != c.Size {
			return fmt.Errorf("sound ROM %q is %d bytes, expected %d [VALIDATE-ON-ROM: "+
				"sizes read from MAME ROM_START(scramble)]", c.Name, len(data), c.Size)
		}
		copy(img[c.Offset:], data)
	}
	b.romImage = img
	return nil
}

// setROMImage installs a raw ROM image directly (used by the synthetic
// verification harness, which assembles its own tiny program).
func (b *Board) setROMImage(rom []byte) {
	b.romImage = [romRegionSize]byte{}
	copy(b.romImage[:], rom)
}

func (b *Board) reset() {
	b.mem = [0x10000]byte{}
	copy(b.mem[:], b.romImage[:])
	b.selReg = [2]byte{}
	b.commandLatch = 0
	b.intAsserted = false
	b.writes = b.writes[:0]
	b.baseCyc = 0
	b.recording = false
	b.activity = false
	b.cpu.Reset()
}

// Capture resets the board, warms the sound program up until it enables
// interrupts, injects cmd into the latch (asserting the sound IRQ), then records
// every AY register write for the next durMS milliseconds of emulated time.
// Returned writes are time-ordered with timestamps in µs since injection; the
// bool reports whether any AY activity occurred.
func (b *Board) Capture(cmd byte, durMS int) ([]snd.Write, bool, error) {
	b.reset()

	// Warm-up: let the program initialise and reach the point where it enables
	// interrupts (only then will a latch write be serviced). Capped so a bad or
	// empty ROM can't hang the harness.
	const warmupCap = 2_000_000 // cycles (~1.1 s emulated)
	start := b.cpu.Tstates
	for b.cpu.IFF1 == 0 {
		b.step()
		if b.cpu.Tstates-start > warmupCap {
			return nil, false, fmt.Errorf("sound program never enabled interrupts in %d cycles "+
				"(empty/incorrect ROM? see README \"Sound ROMs\") [VALIDATE-ON-ROM]", warmupCap)
		}
	}

	// Inject: latch the command and assert the maskable IRQ. The run loop below
	// services it once and drops the line (modelling the 7474 irq-ack clear).
	b.baseCyc = b.cpu.Tstates
	b.commandLatch = cmd
	b.intAsserted = true
	b.recording = true

	endCyc := b.cpu.Tstates + msToCycles(durMS)
	for b.cpu.Tstates < endCyc {
		if b.intAsserted && b.cpu.IFF1 != 0 {
			b.cpu.Interrupt() // IM1 -> irqVector; ack clears the flip-flop
			b.intAsserted = false
		}
		b.step()
	}
	b.recording = false

	out := make([]snd.Write, len(b.writes))
	copy(out, b.writes)
	return out, b.activity, nil
}

// step executes exactly one Z80 instruction.
func (b *Board) step() { b.cpu.DoOpcode() }

func (b *Board) recordWrite(chip int, reg, val byte) {
	if !b.recording {
		return
	}
	b.activity = true
	b.writes = append(b.writes, snd.Write{
		TimeUS: cyclesToUS(b.cpu.Tstates - b.baseCyc),
		Chip:   uint8(chip),
		Reg:    reg,
		Val:    val,
	})
}

// timerValue reimplements MAME scramble_portB_r from absolute CPU cycles.
func (b *Board) timerValue() byte {
	idx := (b.cpu.Tstates / timerCycleDiv) % len(scrambleTimer)
	if idx < 0 {
		idx += len(scrambleTimer)
	}
	return scrambleTimer[idx]
}

func msToCycles(ms int) int { return int(float64(ms) * CPUClockHz / 1000.0) }

func cyclesToUS(cyc int) uint64 {
	if cyc < 0 {
		cyc = 0
	}
	return uint64(float64(cyc) * 1e6 / CPUClockHz)
}

// ---------------------------------------------------------------------------
// Memory decode
// ---------------------------------------------------------------------------

func (b *Board) readMem(addr uint16) byte {
	switch {
	case addr <= romTop:
		return b.mem[addr]
	case addr >= ramBase && addr <= ramTop:
		return b.mem[ramBase|(addr&ramMask)]
	default:
		return b.mem[addr] // unmapped: 0 (deterministic open bus)
	}
}

func (b *Board) writeMem(addr uint16, v byte) {
	switch {
	case addr <= romTop:
		// ROM: writes ignored.
	case addr >= ramBase && addr <= ramTop:
		b.mem[ramBase|(addr&ramMask)] = v
	default:
		// 0x9000-0x9fff nopw and everything else: ignored.
	}
}

// ---------------------------------------------------------------------------
// z80.MemoryAccessor. Every access charges T-states via contend(); the FUSE
// core accumulates ALL of its timing through these hooks, so getting the counts
// right (M1 fetch 4, operand r/w 3) is what makes cycle counting accurate.
// ---------------------------------------------------------------------------

func (b *Board) contend(t int) { b.cpu.Tstates += t }

func (b *Board) ReadByte(a uint16) byte             { b.contend(3); return b.readMem(a) }
func (b *Board) ReadByteInternal(a uint16) byte     { return b.readMem(a) }
func (b *Board) WriteByte(a uint16, v byte)         { b.contend(3); b.writeMem(a, v) }
func (b *Board) WriteByteInternal(a uint16, v byte) { b.writeMem(a, v) }

func (b *Board) ContendRead(a uint16, t int)        { b.contend(t) }
func (b *Board) ContendReadNoMreq(a uint16, t int)  { b.contend(t) }
func (b *Board) ContendWriteNoMreq(a uint16, t int) { b.contend(t) }

func (b *Board) ContendReadNoMreq_loop(a uint16, t int, n uint) {
	for i := uint(0); i < n; i++ {
		b.contend(t)
	}
}

func (b *Board) ContendWriteNoMreq_loop(a uint16, t int, n uint) {
	for i := uint(0); i < n; i++ {
		b.contend(t)
	}
}

func (b *Board) Read(a uint16) byte { return b.readMem(a) }

func (b *Board) Write(a uint16, v byte, protectROM bool) {
	if protectROM && a <= romTop {
		return
	}
	b.writeMem(a, v)
}

func (b *Board) Data() []byte { return b.mem[:] }

// ---------------------------------------------------------------------------
// z80.PortAccessor. IN/OUT charge Preio(1)+Postio(3)=4 T-states on top of the
// opcode's fetch+operand, giving the correct 11-T-state IN A,(n)/OUT (n),A
// (non-contended arcade bus; the Spectrum ULA contention model does not apply).
// ---------------------------------------------------------------------------

func (b *Board) ContendPortPreio(a uint16)  { b.cpu.Tstates += 1 }
func (b *Board) ContendPortPostio(a uint16) { b.cpu.Tstates += 3 }

func (b *Board) ReadPort(a uint16) byte { return b.ReadPortInternal(a, true) }

func (b *Board) ReadPortInternal(a uint16, contend bool) byte {
	if contend {
		b.ContendPortPreio(a)
	}
	v := b.portIn(byte(a))
	if contend {
		b.ContendPortPostio(a)
	}
	return v
}

func (b *Board) WritePort(a uint16, v byte) { b.WritePortInternal(a, v, true) }

func (b *Board) WritePortInternal(a uint16, v byte, contend bool) {
	if contend {
		b.ContendPortPreio(a)
	}
	b.portOut(byte(a), v)
	if contend {
		b.ContendPortPostio(a)
	}
}

func (b *Board) portOut(port, v byte) {
	switch port {
	case ay0AddrPort:
		b.selReg[0] = v
	case ay0DataPort:
		b.recordWrite(0, b.selReg[0]&0x0f, v)
	case ay1AddrPort:
		b.selReg[1] = v
	case ay1DataPort:
		b.recordWrite(1, b.selReg[1]&0x0f, v)
	}
}

func (b *Board) portIn(port byte) byte {
	switch port {
	case ay0DataPort:
		// Chip 0 has no port-read callbacks wired; the program never reads it.
		return 0xff
	case ay1DataPort:
		switch b.selReg[1] & 0x0f {
		case regCommandLatch:
			return b.commandLatch
		case regTimer:
			return b.timerValue()
		default:
			return 0xff
		}
	}
	return 0xff
}
