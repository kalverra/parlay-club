package analyzer

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestReachDescriptorYieldsToADeeperCap covers the long-shot and lottery
// builds where a cap costs more than Reach. A deeper cap carries the fault, so
// the descriptor must not say the ticket is a Wishful Build or a Scratch-Off.
func TestReachDescriptorYieldsToADeeperCap(t *testing.T) {
	t.Parallel()

	reachCases := []struct {
		name  string
		reach Reach
	}{
		{name: "long shot", reach: Reach{Key: ReachLongShot, Label: "Long shot", Pct: 0.05}},
		{name: "lottery ticket", reach: Reach{Key: ReachLottery, Label: "Lottery ticket", Pct: 0.01}},
	}
	for _, tc := range reachCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			components := []GradeComponent{
				{Key: ComponentKeyPriceEfficiency, Points: 88},
				{Key: ComponentKeyReach, Points: -2},
				{Key: ComponentKeyCap, Points: -15},
			}
			assert.Empty(t, reachDescriptor(components, tc.reach),
				"a cap deeper than Reach owns the fault")
		})
	}
}

// TestReachDescriptorNamesReachWhenItIsTheDeepest keeps the positive case: a
// Reach row at least as deep as every other non-price row still names the
// build.
func TestReachDescriptorNamesReachWhenItIsTheDeepest(t *testing.T) {
	t.Parallel()

	components := []GradeComponent{
		{Key: ComponentKeyPriceEfficiency, Points: 78},
		{Key: ComponentKeyReach, Points: -15},
		{Key: ComponentKeyCap, Points: -2},
	}
	assert.Equal(
		t,
		ReachDescriptorLongShot,
		reachDescriptor(components, Reach{Key: ReachLongShot, Label: "Long shot", Pct: 0.04}),
	)
}
