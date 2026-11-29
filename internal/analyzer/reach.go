package analyzer

import (
	"fmt"
	"math"

	"github.com/kalverra/parlay-club/internal/parlay"
)

// Reach keys. A slip's reach names the shot it is taking from its fair joint
// hit chance; it never caps slip size.
const (
	ReachRealistic = "realistic"
	ReachFunShot   = "fun_shot"
	ReachLongShot  = "long_shot"
	ReachLottery   = "lottery"
)

// Reach descriptors. When Reach is the largest negative component, it names
// the build: a long shot is a Wishful Build, a lottery ticket is a Scratch-Off.
const (
	ReachDescriptorLongShot = "Wishful Build"
	ReachDescriptorLottery  = "Scratch-Off"
)

// Reach band defaults. Reach charges points as the chance to hit falls below
// the free threshold, so a lottery ticket cannot fake its way into the A band.
const (
	v2ReachPointsPerHalving = -3.0
	v2ReachFreeProb         = 0.25
	v2ReachFloor            = -15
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

// reachBounds returns the configured cost per halving, free threshold, and
// floor, falling back to the defaults when a config leaves them unset.
func (cfg V2Config) reachBounds() (perHalving, free float64, floor int) {
	perHalving = cfg.ReachPointsPerHalving
	if perHalving == 0 {
		perHalving = v2ReachPointsPerHalving
	}
	free = cfg.ReachFreeProb
	if free <= 0 || free >= 1 {
		free = v2ReachFreeProb
	}
	floor = cfg.ReachFloor
	if floor == 0 {
		floor = v2ReachFloor
	}
	return perHalving, free, floor
}

// reachRawCost is the unfloored Reach charge at one hit chance. It is zero at
// or above the free threshold and falls three points per halving below it.
func reachRawCost(prob float64, cfg V2Config) float64 {
	perHalving, free, _ := cfg.reachBounds()
	if !(prob > 0 && prob < free) {
		return 0
	}
	return perHalving * math.Log2(free/prob)
}

// reachPointsFor is the Reach component for a leg or slip: the raw charge,
// rounded and floored so one long ticket cannot sink the whole scale.
func reachPointsFor(prob float64, cfg V2Config) int {
	raw := reachRawCost(prob, cfg)
	_, _, floor := cfg.reachBounds()
	return clampInt(int(math.Round(max(float64(floor), raw))), floor, 0)
}

// reachMarginalPointsFor is the Reach cost a leg adds to a ticket: the ticket's
// raw charge with the leg minus the charge without it. The marginal uses the
// unfloored curve, so a fixed slot on a lottery ticket still shows its cost,
// and it is clamped to the configured floor and zero.
func reachMarginalPointsFor(joint, condProb float64, cfg V2Config) int {
	if !(joint > 0 && joint < 1) || !(condProb > 0 && condProb <= 1) {
		return 0
	}
	without := clampProb(joint/condProb, 0, 1)
	raw := reachRawCost(joint, cfg) - reachRawCost(without, cfg)
	_, _, floor := cfg.reachBounds()
	return clampInt(int(math.Round(raw)), floor, 0)
}

// reachDescriptor returns the reach build descriptor when its row is the
// largest negative component, and "" when another row carries the fault.
func reachDescriptor(components []GradeComponent, reach Reach) string {
	if reach.Key != ReachLongShot && reach.Key != ReachLottery {
		return ""
	}
	largest := 0
	reachPoints := 0
	found := false
	for _, c := range components {
		if c.Key == ComponentKeyPriceEfficiency {
			continue
		}
		if c.Points < largest {
			largest = c.Points
		}
		if c.Key == ComponentKeyReach {
			reachPoints = c.Points
			found = c.Points < 0
		}
	}
	if !found || reachPoints < largest {
		return ""
	}
	if reach.Key == ReachLottery {
		return ReachDescriptorLottery
	}
	return ReachDescriptorLongShot
}

// reachLine writes the one-sentence Reach row for a leg or slip.
func reachLine(points int, prob float64, ticket bool) string {
	subject := "This leg"
	if ticket {
		subject = "The ticket"
	}
	chance := parlay.FormatChance(prob)
	if chance == "" {
		return subject + " has no fair chance to charge reach against."
	}
	if points == 0 {
		return fmt.Sprintf("%s hits about %s of the time, so reach costs nothing.", subject, chance)
	}
	return fmt.Sprintf(
		"%s hits about %s of the time, costing %d reach %s.",
		subject,
		chance,
		-points,
		reachPointsWord(-points),
	)
}

// marginalReachLine writes the Reach row for a leg on a slip, where the charge
// is the leg's marginal effect on the ticket's reach.
func marginalReachLine(points int, joint float64) string {
	chance := parlay.FormatChance(joint)
	if chance == "" {
		return "No ticket chance to charge reach against."
	}
	if points == 0 {
		return fmt.Sprintf("Fills a slot on a %s ticket at no reach cost.", chance)
	}
	return fmt.Sprintf(
		"Fills a slot on a %s ticket, costing %d reach %s.",
		chance,
		-points,
		reachPointsWord(-points),
	)
}

func reachPointsWord(points int) string {
	if points == 1 {
		return "point"
	}
	return "points"
}
