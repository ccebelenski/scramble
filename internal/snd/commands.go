package snd

// Game-event sound command bytes, defined in ONE place (DESIGN.md §8: every
// trigger point is wired from day one; the game posts these opaque bytes through
// the Sink and the sound thread later maps them to captured .ayl scripts). The
// byte values are PLACEHOLDERS — their real meaning is assigned when the capture
// harness (S2) sweeps the sound ROM; only the mapping in internal/snd will change,
// not the game code that posts them.
const (
	CmdNone            Command = 0x00 // no-op / silence
	CmdLaser           Command = 0x01 // ship fires laser (M3)
	CmdRocketLaunch    Command = 0x02 // a ground rocket ignites and rises (M3)
	CmdAirExplosion    Command = 0x03 // an in-flight target (flying rocket) is destroyed (M3)
	CmdBomb            Command = 0x04 // ship drops bomb (M3)
	CmdGroundExplosion Command = 0x05 // a ground target (rocket/fuel) is destroyed (M3)
	CmdFuelHit         Command = 0x06 // fuel tank bombed: points now, refill effect in M4 (M3)
	CmdExtraLife       Command = 0x07 // bonus rocket awarded at 10,000 pts (M3)
	CmdShipDeath       Command = 0x10 // ship explosion on death/collision (M2)
	CmdRespawn         Command = 0x11 // ship respawn at checkpoint (M2)
)
