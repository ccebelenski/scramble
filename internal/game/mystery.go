package game

import "github.com/ccebelenski/scramble/internal/snd"

// Mystery ground targets (NOTES.md §5; stage_area1_owner.jpg) — bombable/shootable
// ground structures worth a random 100/200/300, popping a floating score sprite on
// death. The value is chosen deterministically from the spawn column so replays and
// tests stay exact (DESIGN.md §3, no RNG in game logic).

const (
	// scorePopTicks: how long a floating 100/200/300 popup lingers.
	scorePopTicks = 45
	// scorePopRiseDiv: the popup drifts up 1px every this many ticks.
	scorePopRiseDiv = 3
)

// mystery is a bombable/shootable ground target. Lethal to touch like the other
// ground structures (arcade behaviour); killing it awards value and pops a score.
type mystery struct {
	worldX int
	y      int
	w, h   int
	value  int // 100, 200 or 300
	alive  bool
}

// scorePop is a short-lived floating score number at a fixed-ish screen position.
type scorePop struct {
	x, y  int
	value int // 100/200/300 -> selects the score sprite
	timer int
}

// mysteryValue picks the deterministic payout for a mystery at world column x.
func mysteryValue(x int) int {
	return 100 * (1 + (x/37)%3) // 100 / 200 / 300, stable per column
}

// spawnScorePop queues a floating score number centred on a kill at screen (x,y).
func (g *Game) spawnScorePop(x, y, value int) {
	g.scorePops = append(g.scorePops, scorePop{x: x, y: y, value: value, timer: scorePopTicks})
}

// killMystery destroys a mystery target: award its value, pop the score number,
// spawn a ground burst and post a hit sound.
func (g *Game) killMystery(m *mystery) {
	m.alive = false
	sx := m.worldX - g.cameraX
	g.addScore(m.value)
	g.spawnScorePop(sx, m.y, m.value)
	g.spawnExplosion(sx, m.y, explGround)
	g.sink.Post(snd.CmdGroundExplosion)
	g.kills++
}

// updateMysteries retires mysteries scrolled off the left; advances score popups.
func (g *Game) updateMysteries() {
	for i := range g.mysteries {
		m := &g.mysteries[i]
		if m.alive && m.worldX-g.cameraX+m.w < 0 {
			m.alive = false
		}
	}
	for i := range g.scorePops {
		p := &g.scorePops[i]
		p.timer--
		if p.timer%scorePopRiseDiv == 0 {
			p.y--
		}
	}
}

// compactMysteries / compactScorePops drop dead entries in place.
func compactMysteries(s []mystery) []mystery {
	n := 0
	for _, v := range s {
		if v.alive {
			s[n] = v
			n++
		}
	}
	return s[:n]
}

func compactScorePops(s []scorePop) []scorePop {
	n := 0
	for _, v := range s {
		if v.timer > 0 {
			s[n] = v
			n++
		}
	}
	return s[:n]
}
