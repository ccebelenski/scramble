// Package ay implements the two AY-3-8910 PSGs of the Konami Scramble sound
// board (DESIGN.md §7.1/§7.2) plus the dual-chip mono mixer and resampler.
//
// The synthesis behaviour — the 17-bit noise LFSR taps, the non-linear 16-step
// volume DAC table, the envelope-shape state machine, and the internal counter
// timing — is a behavioural port of ayumi (https://github.com/true-grue/ayumi,
// author Peter Sovietov, MIT licence). Register/DAC values and the segment logic
// were transcribed from ayumi.c; only independently written Go lands here (no
// ayumi module dependency; DESIGN.md §10, §12). MAME's ay8910.cpp was read for
// understanding only.
//
// Determinism: sample output is a pure function of the register-write history.
// The chip is seeded identically every reset, no randomness or wall-clock is
// used, and all arithmetic is fixed-order, so the same writes always produce the
// same samples (verified by TestDeterministic).
package ay

// AYDACTable is the AY-3-8910 non-linear volume DAC, 32 entries indexed by the
// mixer output level 0..31. Entries come in equal pairs because the AY (unlike
// the YM2149) has only 16 distinct amplitude steps; a 4-bit fixed volume maps to
// index volume*2+1, while a running envelope indexes 0..31 directly. Values are
// the measured amplitudes taken verbatim from ayumi's AY_dac_table.
var AYDACTable = [32]float64{
	0.0, 0.0,
	0.00999465934234, 0.00999465934234,
	0.0144502937362, 0.0144502937362,
	0.0210574502174, 0.0210574502174,
	0.0307011520562, 0.0307011520562,
	0.0455481803616, 0.0455481803616,
	0.0644998855573, 0.0644998855573,
	0.107362478065, 0.107362478065,
	0.126588845655, 0.126588845655,
	0.20498970016, 0.20498970016,
	0.292210269322, 0.292210269322,
	0.372838941024, 0.372838941024,
	0.492530708782, 0.492530708782,
	0.635324635691, 0.635324635691,
	0.805584802014, 0.805584802014,
	1.0, 1.0,
}

// Envelope segment operations. An envelope shape (R13) selects a pair of these:
// the chip runs segment 0 until the ramp saturates, flips to segment 1, and
// repeats. This mirrors ayumi's slide_up/slide_down/hold_top/hold_bottom.
type envOp uint8

const (
	slideUp    envOp = iota // ramp 0 -> 31
	slideDown               // ramp 31 -> 0
	holdTop                 // stay at 31
	holdBottom              // stay at 0
)

// envelopes maps the 4-bit R13 shape to its two segment operations. The 16 codes
// collapse to 10 distinct CONT/ATT/ALT/HOLD behaviours (0..3 alias 9, 4..7 alias
// 15). Transcribed from ayumi's Envelopes[][2] table.
var envelopes = [16][2]envOp{
	{slideDown, holdBottom}, // 0x0  \___
	{slideDown, holdBottom}, // 0x1  \___
	{slideDown, holdBottom}, // 0x2  \___
	{slideDown, holdBottom}, // 0x3  \___
	{slideUp, holdBottom},   // 0x4  /___
	{slideUp, holdBottom},   // 0x5  /___
	{slideUp, holdBottom},   // 0x6  /___
	{slideUp, holdBottom},   // 0x7  /___
	{slideDown, slideDown},  // 0x8  \\\\  (repeating decay)
	{slideDown, holdBottom}, // 0x9  \___
	{slideDown, slideUp},    // 0xA  \/\/  (triangle)
	{slideDown, holdTop},    // 0xB  \~~~  (decay, hold high)
	{slideUp, slideUp},      // 0xC  ////  (repeating attack)
	{slideUp, holdTop},      // 0xD  /~~~  (attack, hold high)
	{slideUp, slideDown},    // 0xE  /\/\  (triangle)
	{slideUp, holdBottom},   // 0xF  /___
}

// Chip is a single AY-3-8910 PSG: 16 write-only registers plus the derived
// tone/noise/envelope generator state.
type Chip struct {
	regs [16]byte // raw register storage (R14/R15 are storage-only I/O ports)

	// Tone generators A/B/C.
	tonePeriod  [3]int
	toneCounter [3]int
	tone        [3]int // 0/1 output

	// Per-channel mixer + amplitude control.
	tOff   [3]int // R7 tone-disable bit (active-low: 1 => tone bypassed)
	nOff   [3]int // R7 noise-disable bit
	eOn    [3]int // volume-register bit 4: 1 => use envelope, 0 => fixed volume
	volume [3]int // 4-bit fixed volume

	// Noise generator: 17-bit LFSR.
	noisePeriod  int
	noiseCounter int
	noise        int

	// Envelope generator.
	envPeriod  int
	envCounter int
	envShape   int
	envSegment int
	envelope   int
}

// NewChip returns a Chip in the AY power-on state (all periods act as 1, noise
// LFSR seeded to 1, matching ayumi_configure).
func NewChip() *Chip {
	c := &Chip{}
	c.reset()
	return c
}

func (c *Chip) reset() {
	*c = Chip{}
	c.noise = 1
	for i := 0; i < 3; i++ {
		c.tonePeriod[i] = 1
	}
	c.noisePeriod = 1
	c.envPeriod = 1
	c.resetSegment()
}

// WriteReg applies a register write, updating derived generator state exactly as
// the ayumi setters do. reg is masked to 0..15.
func (c *Chip) WriteReg(reg int, val byte) {
	reg &= 0xf
	c.regs[reg] = val
	switch reg {
	case 0, 1:
		c.setTone(0)
	case 2, 3:
		c.setTone(1)
	case 4, 5:
		c.setTone(2)
	case 6:
		c.setNoise()
	case 7:
		c.setMixer()
	case 8:
		c.setVolume(0)
	case 9:
		c.setVolume(1)
	case 10:
		c.setVolume(2)
	case 11, 12:
		c.setEnvelopePeriod()
	case 13:
		c.setEnvelopeShape(val)
		// case 14, 15: I/O ports — storage only.
	}
}

// ReadReg returns the last value written to reg (0..15).
func (c *Chip) ReadReg(reg int) byte { return c.regs[reg&0xf] }

func (c *Chip) setTone(i int) {
	period := int(c.regs[2*i]) | (int(c.regs[2*i+1]&0x0f) << 8)
	if period == 0 {
		period = 1 // period 0 acts as 1
	}
	c.tonePeriod[i] = period
}

func (c *Chip) setNoise() {
	period := int(c.regs[6] & 0x1f)
	if period == 0 {
		period = 1
	}
	c.noisePeriod = period
}

func (c *Chip) setMixer() {
	r7 := int(c.regs[7])
	for i := 0; i < 3; i++ {
		c.tOff[i] = (r7 >> i) & 1
		c.nOff[i] = (r7 >> (i + 3)) & 1
	}
}

func (c *Chip) setVolume(i int) {
	v := int(c.regs[8+i])
	c.volume[i] = v & 0x0f
	c.eOn[i] = (v >> 4) & 1
}

func (c *Chip) setEnvelopePeriod() {
	period := int(c.regs[11]) | (int(c.regs[12]) << 8)
	if period == 0 {
		period = 1
	}
	c.envPeriod = period
}

// setEnvelopeShape restarts the envelope generator. Writing R13 always restarts,
// even with an unchanged value (matches the hardware and ayumi).
func (c *Chip) setEnvelopeShape(val byte) {
	c.envShape = int(val & 0x0f)
	c.envCounter = 0
	c.envSegment = 0
	c.resetSegment()
}

func (c *Chip) resetSegment() {
	op := envelopes[c.envShape][c.envSegment]
	if op == slideDown || op == holdTop {
		c.envelope = 31
		return
	}
	c.envelope = 0
}

func (c *Chip) updateTone(i int) int {
	c.toneCounter[i]++
	if c.toneCounter[i] >= c.tonePeriod[i] {
		c.toneCounter[i] = 0
		c.tone[i] ^= 1
	}
	return c.tone[i]
}

func (c *Chip) updateNoise() int {
	c.noiseCounter++
	if c.noiseCounter >= c.noisePeriod<<1 {
		c.noiseCounter = 0
		bit0x3 := (c.noise ^ (c.noise >> 3)) & 1
		c.noise = (c.noise >> 1) | (bit0x3 << 16)
	}
	return c.noise & 1
}

func (c *Chip) updateEnvelope() int {
	c.envCounter++
	if c.envCounter >= c.envPeriod {
		c.envCounter = 0
		c.applyEnvOp(envelopes[c.envShape][c.envSegment])
	}
	return c.envelope
}

func (c *Chip) applyEnvOp(op envOp) {
	switch op {
	case slideUp:
		c.envelope++
		if c.envelope > 31 {
			c.envSegment ^= 1
			c.resetSegment()
		}
	case slideDown:
		c.envelope--
		if c.envelope < 0 {
			c.envSegment ^= 1
			c.resetSegment()
		}
	case holdTop, holdBottom:
		// no change
	}
}

// step advances the chip by one internal update (rate = chip clock / 8) and
// returns the summed DAC amplitude of the three channels. Equivalent to ayumi's
// update_mixer without panning (the cabinet is mono).
func (c *Chip) step() float64 {
	noise := c.updateNoise()
	env := c.updateEnvelope()
	var sum float64
	for i := 0; i < 3; i++ {
		tone := c.updateTone(i)
		// Active-low mixer: an "off" bit forces the gate high so that generator
		// stops modulating (out stays 1); both gates ANDed select the channel.
		out := (tone | c.tOff[i]) & (noise | c.nOff[i])
		var level int
		if c.eOn[i] == 1 {
			level = env
		} else {
			level = c.volume[i]*2 + 1
		}
		out *= level
		sum += AYDACTable[out]
	}
	return sum
}
