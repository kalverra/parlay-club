package analyzer

import "math"

// Reach keys. A slip's reach names the shot it is taking from its fair joint
// hit chance; it never moves the build grade or caps slip size.
const (
	ReachRealistic = "realistic"
	ReachFunShot   = "fun_shot"
	ReachLongShot  = "long_shot"
	ReachLottery   = "lottery"
)

// Reach bands a slip by its fair chance to hit.
type Reach struct {
	Key   string  // realistic | fun_shot | long_shot | lottery
	Label string  // "Realistic", "Fun shot", "Long shot", "Lottery ticket"
	Pct   float64 // fair joint hit chance (0..1)
}

// ReachFor bands a fair joint hit chance. Zero, one, and NaN return an empty
// Reach because there is no shot to name.
func ReachFor(prob float64) Reach {
	if prob <= 0 || prob >= 1 || math.IsNaN(prob) {
		return Reach{}
	}
	switch {
	case prob >= 0.25:
		return Reach{Key: ReachRealistic, Label: "Realistic", Pct: prob}
	case prob >= 0.10:
		return Reach{Key: ReachFunShot, Label: "Fun shot", Pct: prob}
	case prob >= 0.02:
		return Reach{Key: ReachLongShot, Label: "Long shot", Pct: prob}
	default:
		return Reach{Key: ReachLottery, Label: "Lottery ticket", Pct: prob}
	}
}
