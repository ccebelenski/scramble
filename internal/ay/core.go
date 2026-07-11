package ay

// Clock is the AY-3-8910 master clock on the Scramble sound board: 14.318 MHz / 8
// = 1789750 Hz (NOTES.md §1, MAME scramble.cpp). Both chips run at this rate.
const Clock = 1789750.0

// OutRate is the synthesiser's output sample rate (DESIGN.md §7.2/§7.5).
const OutRate = 48000

// updateRate is the internal generator step rate. The AY divides the master
// clock by 8 to clock its counters (the datasheet's ÷16 prescaler expressed as a
// toggle every `period` steps, so tone f = clock/(16·period)); this matches
// ayumi's update_mixer rate (clock / (sr·8·DECIMATE_FACTOR) integrated over one
// output sample = clock/8).
const updateRate = Clock / 8.0

// dcPole is the one-pole DC-blocking high-pass coefficient. cutoff ≈
// (1-dcPole)·OutRate/2π ≈ 7.6 Hz, well below the lowest audible tone.
const dcPole = 0.999

// masterGain scales the summed float DAC output (0..~6 for six full channels)
// into int16 range with headroom; a single full-volume square lands near
// -16 dBFS, and the rare six-channel fortissimo is caught by clamping.
const masterGain = 10000.0

// ToneFrequency returns the tone frequency in Hz for a 12-bit period register
// value at the Scramble AY clock: f = clock / (16 · period), period 0 acting as
// 1. Used for documentation and to validate measured pitch in tests.
func ToneFrequency(period int) float64 {
	period &= 0xfff
	if period == 0 {
		period = 1
	}
	return Clock / float64(16*period)
}

// Core is the dual-AY mono synthesiser: two chips summed, DC-blocked, and
// box-filter decimated from the internal update rate to OutRate. It is the unit
// of deterministic synthesis; a scheduler (internal/snd) applies timestamped
// register writes between Tick calls.
type Core struct {
	chips [2]Chip

	// Fractional box-filter decimator state.
	outPhase float64
	acc      float64
	accN     int

	// One-pole DC blocker.
	dcX float64
	dcY float64
}

// NewCore returns a Core with both chips in their power-on state.
func NewCore() *Core {
	c := &Core{}
	c.Reset()
	return c
}

// Reset returns the Core to its deterministic power-on state.
func (c *Core) Reset() {
	c.chips[0].reset()
	c.chips[1].reset()
	c.outPhase = 0
	c.acc = 0
	c.accN = 0
	c.dcX = 0
	c.dcY = 0
}

// WriteReg applies a register write to chip 0 or 1 (other indices ignored).
func (c *Core) WriteReg(chip, reg int, val byte) {
	if chip == 0 || chip == 1 {
		c.chips[chip].WriteReg(reg, val)
	}
}

// Chip returns the underlying chip (0 or 1) for inspection/testing.
func (c *Core) Chip(i int) *Chip { return &c.chips[i] }

// Tick advances both chips by one internal update and feeds the box-filter
// decimator. When the decimator crosses an output-sample boundary it returns the
// next 48 kHz sample and ok=true; otherwise it returns (0, false). Roughly one
// output sample is produced every updateRate/OutRate ≈ 4.66 ticks.
func (c *Core) Tick() (int16, bool) {
	v := c.chips[0].step() + c.chips[1].step()
	c.acc += v
	c.accN++

	c.outPhase += OutRate
	if c.outPhase < updateRate {
		return 0, false
	}
	c.outPhase -= updateRate

	avg := c.acc / float64(c.accN)
	c.acc = 0
	c.accN = 0

	// One-pole DC blocker: y[n] = x[n] - x[n-1] + pole·y[n-1].
	y := avg - c.dcX + dcPole*c.dcY
	c.dcX = avg
	c.dcY = y

	return clampInt16(y * masterGain), true
}

func clampInt16(v float64) int16 {
	if v >= 32767 {
		return 32767
	}
	if v <= -32768 {
		return -32768
	}
	// Round to nearest.
	if v >= 0 {
		return int16(v + 0.5)
	}
	return int16(v - 0.5)
}
