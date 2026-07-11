package game

import "github.com/ccebelenski/scramble/internal/snd"

// Target enumerates the scoreable things M3 can destroy. Point values are the
// arcade's, read from the SCORE TABLE attract screen and War_Doc's FAQ
// (NOTES.md §5). Encoded as a table (DESIGN.md §6.2 asks for exactly this) so
// M4's UFO/base/mystery values slot in without touching the award code.
type Target int

const (
	TargetRocketGround Target = iota // idle ground missile
	TargetRocketAir                  // in-flight (launched) missile
	TargetFuel                       // fuel tank
	TargetUFO                        // weaving saucer (M4)
	TargetBase                       // the Main Base at the end of section 6 (M4)
)

// scoreTable maps a destroyed Target to its point value (NOTES.md §5). Mystery
// bases (100/200/300) are intentionally omitted — the section reference frames do
// not show them, so M4 skips mystery popups (see PROGRESS/task notes).
var scoreTable = map[Target]int{
	TargetRocketGround: 50,
	TargetRocketAir:    80,
	TargetFuel:         150,
	TargetUFO:          100,
	TargetBase:         800,
}

// Points returns the score for destroying t (0 for an unknown target).
func (t Target) Points() int { return scoreTable[t] }

// ExtraLifeScore is the one-shot bonus-life threshold (NOTES.md §5: a single
// extra rocket at 10,000 points, none thereafter).
const ExtraLifeScore = 10000

// addScore adds points to the score and awards the one-time extra life the first
// time the total reaches ExtraLifeScore (NOTES.md §5). All scoring — kills and
// the survival trickle — funnels through here so the threshold is checked once,
// consistently.
func (g *Game) addScore(points int) {
	g.score += points
	if !g.extraLifeAwarded && g.score >= ExtraLifeScore {
		g.extraLifeAwarded = true
		g.lives++
		g.sink.Post(snd.CmdExtraLife)
	}
}
