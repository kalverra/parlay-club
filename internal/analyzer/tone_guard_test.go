package analyzer

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// bannedRoastPhrases are the lecture words the roast copy must never use. The
// tone is a sharp friend who roasts the bet, not an explainer who tells the
// group how to bet.
var bannedRoastPhrases = []string{"+ev", "expected value", "fewer legs", "bet less", "bankroll"}

func assertRoastCopy(t *testing.T, label, text string) {
	t.Helper()
	require.NotEmpty(t, text, "%s should carry copy", label)
	lower := strings.ToLower(text)
	for _, phrase := range bannedRoastPhrases {
		assert.NotContains(t, lower, phrase, "%s must not lecture: %q", label, text)
	}
}

// TestRoastCopyNeverLectures guards every surface that roasts a role, a reach
// cap, or an on-pace projection. Copy can sting; it can never turn into advice.
func TestRoastCopyNeverLectures(t *testing.T) {
	t.Parallel()

	t.Run("role reasons", func(t *testing.T) {
		t.Parallel()

		roles := []LegRole{
			LegRoleOddOneOut,
			LegRolePassenger,
			LegRoleStackPiece,
			LegRoleAnchor,
			LegRolePayoutKicker,
			LegRoleLoneWolf,
		}
		lifts := []struct {
			name    string
			hasLift bool
			lift    float64
		}{
			{name: "small lift", hasLift: true, lift: 1.04},
			{name: "big lift", hasLift: true, lift: 3.10},
			{name: "no lift", hasLift: false},
		}
		for _, role := range roles {
			assertRoastCopy(t, string(role)+" label", role.Label())
			for _, lift := range lifts {
				text := fitRoleReason(role, 0.95, lift.hasLift, lift.lift)
				assertRoastCopy(t, string(role)+" "+lift.name, text)
			}
		}
	})

	t.Run("reach lines and descriptors", func(t *testing.T) {
		t.Parallel()

		for _, prob := range []float64{0.31, 0.048, 0.004} {
			points := reachPointsFor(prob, DefaultV2Config)
			assertRoastCopy(t, "leg reach line", reachLine(points, prob, false))
			assertRoastCopy(t, "slip reach line", reachLine(points, prob, true))
			assertRoastCopy(t, "marginal reach line", marginalReachLine(points, prob))
		}
		assertRoastCopy(t, "long shot descriptor", ReachDescriptorLongShot)
		assertRoastCopy(t, "lottery descriptor", ReachDescriptorLottery)
	})

	t.Run("breakdown lines", func(t *testing.T) {
		t.Parallel()

		cfg := DefaultV2Config
		prices := []priceEval{
			{Points: 82, EV: 0.02, Doublings: 1, Decimal: 2.0, HasPrice: true},
			{Points: 70, EV: -0.10, Doublings: 1.5, Decimal: 2.8, HasPrice: true},
			{Points: 86, EV: 0, Doublings: 1, Decimal: 2.0, HasPrice: true},
		}
		for _, p := range prices {
			assertRoastCopy(t, "leg price line", priceComponentLine(p, false))
			assertRoastCopy(t, "slip price line", priceComponentLine(p, true))
		}
		missing := priceComponent(priceEval{}, true, "Missing retail odds on one or more legs.")
		assertRoastCopy(t, "missing price line", missing.Line)

		slipRows := buildSlipBreakdown(
			priceEval{Points: 80, EV: -0.04, Doublings: 2, Decimal: 3.7, HasPrice: true},
			3,
			slipScriptLine(nil, 1.1),
			-7,
			reachLine(-7, 0.03, true),
			76,
			80,
			"a severe script conflict",
			cfg,
		)
		for _, row := range slipRows {
			assertRoastCopy(t, "slip "+row.Key+" line", row.Line)
		}

		legRows := buildLegBreakdown(
			priceEval{Points: 80, EV: -0.04, Doublings: 1.5, Decimal: 2.8, HasPrice: true},
			3,
			"",
			-4,
			marginalReachLine(-4, 0.12),
			75,
			79,
			"a heads-up on this ticket caps the slot.",
			cfg,
		)
		for _, row := range legRows {
			assertRoastCopy(t, "leg "+row.Key+" line", row.Line)
		}
	})

	t.Run("on-pace lines", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name   string
			grade  SlipGrade
			legs   int
			target int
		}{
			{name: "realistic", grade: roastSlip(0.8, 1), legs: 1, target: 2},
			{name: "fun shot", grade: roastSlip(0.32, 3), legs: 3, target: 6},
			{name: "long shot", grade: roastSlip(0.07, 3), legs: 3, target: 4},
			{name: "lottery", grade: roastSlip(0.07, 3), legs: 3, target: 6},
		}
		for _, tc := range tests {
			onPace, ok := OnPaceFor(tc.grade, tc.legs, tc.target)
			require.True(t, ok, "%s should project", tc.name)
			assertRoastCopy(t, "on-pace "+tc.name, onPace.Line)
		}
	})
}

// TestFitRoleReasonCopy pins the fallback roast line for each role and branch.
func TestFitRoleReasonCopy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		role    LegRole
		cond    float64
		hasLift bool
		lift    float64
		want    string
	}{
		{
			name: "saboteur",
			role: LegRoleOddOneOut,
			cond: 0.5,
			want: "Fights another leg on this ticket. One of you is wrong.",
		},
		{
			name:    "dead weight by lift",
			role:    LegRolePassenger,
			cond:    0.5,
			hasLift: true,
			lift:    1.04,
			want:    "Adds only 1.04× to the payout. Along for the ride.",
		},
		{
			name: "dead weight by chance",
			role: LegRolePassenger,
			cond: 0.95,
			want: "Lands about 95% of the time, so the payout barely notices.",
		},
		{
			name: "stack piece",
			role: LegRoleStackPiece,
			cond: 0.5,
			want: "Moves with another leg, so the same script cashes both.",
		},
		{
			name: "anchor",
			role: LegRoleAnchor,
			cond: 0.7,
			want: "Lands about 70% of the time and holds the ticket together.",
		},
		{
			name:    "hail mary by lift",
			role:    LegRolePayoutKicker,
			cond:    0.3,
			hasLift: true,
			lift:    3.10,
			want:    "Adds 3.10× to the payout. Somebody's feeling brave.",
		},
		{
			name: "hail mary without a lift",
			role: LegRolePayoutKicker,
			cond: 0.3,
			want: "Adds a long price to the ticket. Somebody's feeling brave.",
		},
		{
			name: "lone wolf",
			role: LegRoleLoneWolf,
			cond: 0.5,
			want: "Adds its price and minds its own business.",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, fitRoleReason(tc.role, tc.cond, tc.hasLift, tc.lift))
		})
	}
}

// roastSlip builds a graded slip for the copy guard without importing web.
func roastSlip(prob float64, n int) SlipGrade {
	legs := make([]LegGrade, n)
	for i := range legs {
		legs[i] = LegGrade{LegID: int64(i + 1), Letter: "B", Score: 75}
	}
	return SlipGrade{
		Letter:         "B",
		Score:          75,
		CalibratedProb: prob,
		Reach:          ReachFor(prob),
		LegGrades:      legs,
	}
}
