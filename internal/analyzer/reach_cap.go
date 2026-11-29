package analyzer

import (
	"fmt"
	"math"
)

// Reach cap copy. The cap roasts the bet, not the person who picked it.
const (
	reachCapDescriptorLongShot = "Wishful Build"
	reachCapDescriptorLottery  = "Scratch-Off"

	reachCapJokeLongShot = "Pretty build, long walk home."
	reachCapJokeLottery  = "A scratch-off with extra steps."
)

// ReachCap is the letter a slip shows once its Reach caps the build grade.
// Nil when Reach did not lower the score.
type ReachCap struct {
	Letter       string // "B" or lower
	Score        int    // squeezed score
	DisplayGrade string // e.g. "B-"
	Descriptor   string // roast descriptor when the letter dropped, else the build descriptor
	Line         string // "Capped at B: 4.8% to hit. Pretty build, long walk home."
}

// ShownLetter returns the letter a slip displays: the reach-capped letter when
// Reach lowered the build grade, otherwise the build letter.
func (g SlipGrade) ShownLetter() string {
	if g.Capped != nil {
		return g.Capped.Letter
	}
	return g.Letter
}

// applyReachCap squeezes a slip's build score into its Reach band's ceiling and
// records the letter the slip shows. It runs after every other cap, so a Long
// shot can never show above a B and a Lottery ticket can never show above a C.
// Letter, Score, and Diagnostics keep describing the build grade.
func applyReachCap(g SlipGrade, cfg V2Config) SlipGrade {
	floor, ceiling, descriptor, joke := reachCapBand(g.Reach.Key, cfg)
	if floor == 0 {
		return g
	}
	if g.Score <= floor {
		return g
	}
	squeezed := squeezeReachScore(g.Score, floor, ceiling)
	if squeezed >= g.Score {
		return g
	}

	shownLetter := letterForScore(squeezed, cfg)
	shownDescriptor := g.Diagnostics.Descriptor
	if shownLetter != g.Letter {
		shownDescriptor = descriptor
	}
	g.Capped = &ReachCap{
		Letter:       shownLetter,
		Score:        squeezed,
		DisplayGrade: displayGradeForScore(squeezed, cfg),
		Descriptor:   shownDescriptor,
		Line: fmt.Sprintf(
			"Capped at %s: %s to hit. %s",
			shownLetter,
			formatCapChance(g.Reach.Pct),
			joke,
		),
	}
	return g
}

// reachCapBand returns the floor, ceiling, roast descriptor, and joke for a
// Reach key. A floor of zero means the band does not cap the shown letter.
func reachCapBand(key string, cfg V2Config) (floor, ceiling int, descriptor, joke string) {
	switch key {
	case ReachLongShot:
		return cfg.BandB, cfg.BandA - 1, reachCapDescriptorLongShot, reachCapJokeLongShot
	case ReachLottery:
		return cfg.BandC, cfg.BandB - 1, reachCapDescriptorLottery, reachCapJokeLottery
	default:
		return 0, 0, "", ""
	}
}

// squeezeReachScore maps a build score linearly from floor..100 onto
// floor..ceiling. It keeps order: a higher build score never shows lower.
func squeezeReachScore(score, floor, ceiling int) int {
	span := ceiling - floor
	if span <= 0 {
		return floor
	}
	squeezed := floor + int(math.Round(float64(score-floor)*float64(span)/float64(100-floor)))
	return min(squeezed, ceiling)
}

// formatCapChance prints a reach chance the way the Reach chip does.
func formatCapChance(prob float64) string {
	if prob <= 0 || prob >= 1 || math.IsNaN(prob) || math.IsInf(prob, 0) {
		return ""
	}
	pct := prob * 100
	switch {
	case pct < 0.1:
		return "<0.1%"
	case math.Round(pct*10) < 100:
		return fmt.Sprintf("%.1f%%", pct)
	case math.Round(pct) >= 100:
		return ">99%"
	default:
		return fmt.Sprintf("%.0f%%", pct)
	}
}
