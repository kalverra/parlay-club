package analyzer

import (
	"fmt"
	"math"

	"github.com/kalverra/parlay-club/internal/parlay"
)

// On pace copy. Like the reach cap, it roasts the bet, not the person.
const (
	onPaceJokeRealistic = "Responsible. Boring, but responsible."
	onPaceJokeLongShot  = "Bring snacks."
	onPaceJokeLottery   = "Somebody grab a favorite."
)

// OnPace projects where a short slip is headed once every member adds their
// legs. It sits beside the finished grade and never moves the letter, score, or
// reach cap.
type OnPace struct {
	Reach  Reach  // band and projected chance at Target
	Target int    // full slip size: every member's quota
	Line   string // "On pace for a Lottery ticket: about 0.5% at 6 legs. Somebody grab a favorite."
}

// OnPaceFor projects the slip's per-leg chance out to target legs. It returns
// false when there is no Reach, when the slip already has the target number of
// legs (or more), or when nothing on it is graded.
//
// The per-leg chance is the geometric mean of the calibrated joint,
// CalibratedProb^(1/n), so the projection already carries any same-game
// correlation in the slip. An arithmetic mean of leg chances would overstate it.
func OnPaceFor(g SlipGrade, legsOnSlip, target int) (OnPace, bool) {
	if g.Reach.Key == "" || target <= legsOnSlip || legsOnSlip <= 0 {
		return OnPace{}, false
	}
	if !(g.CalibratedProb > 0 && g.CalibratedProb < 1) || math.IsNaN(g.CalibratedProb) {
		return OnPace{}, false
	}
	graded := 0
	for _, lg := range g.LegGrades {
		if lg.Letter != "" && !lg.ThinData {
			graded++
		}
	}
	if graded == 0 {
		return OnPace{}, false
	}

	perLeg := math.Pow(g.CalibratedProb, 1/float64(graded))
	projected := g.CalibratedProb * math.Pow(perLeg, float64(target-legsOnSlip))
	reach := ReachFor(projected)
	if reach.Key == "" {
		return OnPace{}, false
	}

	return OnPace{
		Reach:  reach,
		Target: target,
		Line: fmt.Sprintf(
			"On pace for %s: about %s at %d %s.%s",
			onPaceBandPhrase(reach),
			parlay.FormatChance(projected),
			target,
			pluralLegs(target),
			onPaceJoke(reach.Key),
		),
	}, true
}

// onPaceBandPhrase returns the band label with the article the line needs:
// "Realistic" takes none, the other three take "a".
func onPaceBandPhrase(reach Reach) string {
	if reach.Key == ReachRealistic {
		return reach.Label
	}
	return "a " + reach.Label
}

// onPaceJoke returns the punchline for a projected band. Realistic and Fun shot
// get the plain line.
func onPaceJoke(key string) string {
	switch key {
	case ReachRealistic:
		return " " + onPaceJokeRealistic
	case ReachLongShot:
		return " " + onPaceJokeLongShot
	case ReachLottery:
		return " " + onPaceJokeLottery
	default:
		return ""
	}
}

func pluralLegs(n int) string {
	if n == 1 {
		return "leg"
	}
	return "legs"
}
