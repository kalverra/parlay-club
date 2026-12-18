package board

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/analyzer"
)

func TestCountLintStacksAndYellowsRecognizesNewGreenStacks(t *testing.T) {
	t.Parallel()

	findings := []analyzer.LintFinding{
		{Code: "quiet_game_stack", Severity: analyzer.LintGreen},
		{Code: "dog_passing_stack", Severity: analyzer.LintGreen},
		{Code: "other_green", Severity: analyzer.LintGreen},
		{Code: "injured_player", Severity: analyzer.LintYellow},
		{Code: "weather_over", Severity: analyzer.LintYellow},
	}

	greenStacks, yellowCount := countLintStacksAndYellows(findings)
	assert.Equal(t, 2, greenStacks)
	assert.Equal(t, 2, yellowCount)
}

func TestOptSearchStateTracksSingleLegYellowsOncePerLeg(t *testing.T) {
	t.Parallel()

	games := map[string]analyzer.Game{
		"g1": {
			ID:      "g1",
			Home:    "BUF",
			Away:    "MIA",
			Weather: &analyzer.Weather{WindMPH: 22},
			Injuries: map[string][]analyzer.Injury{
				"BUF": {{AthleteID: "p1", FullName: "Keon Coleman", Position: "WR", Status: "Out"}},
			},
		},
		"g2": {
			ID:   "g2",
			Home: "PHI",
			Away: "DAL",
		},
	}
	pool := []LegHighlight{
		{
			Row: Row{
				GameID: "g1", Market: "REC_YDS", Team: "BUF",
				PlayerID: "p1", PlayerName: "Keon Coleman", Side: "OVER", Line: new(45.5), Odds: -110,
			},
		},
		{
			Row: Row{
				GameID: "g2", Market: "REC_YDS", Team: "PHI",
				PlayerID: "p2", PlayerName: "A.J. Brown", Side: "OVER", Line: new(72.5), Odds: -110,
			},
		},
	}

	state := newOptSearchState(pool, games, nil, 2)
	assert.Equal(t, []int{2, 0}, state.itemYellow)
	assert.Zero(t, state.pairYellow[0][1])

	chosen := [maxOptTargetLegs]int{0, 1}
	greenStacks, yellowCount := state.leafPairCounts(&chosen, 2)
	assert.Zero(t, greenStacks)
	assert.Equal(t, 2, yellowCount)
}
