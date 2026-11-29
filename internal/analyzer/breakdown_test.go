package analyzer_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
)

func sumPoints(components []analyzer.GradeComponent) int {
	total := 0
	for _, c := range components {
		total += c.Points
	}
	return total
}

// assertBreakdownSums checks the sum invariant and the row order the drawer
// relies on.
func assertBreakdownSums(t *testing.T, label string, components []analyzer.GradeComponent, score int) {
	t.Helper()
	require.NotEmpty(t, components, "%s carries a breakdown", label)
	assert.Equal(t, score, sumPoints(components), "%s breakdown must sum to its score", label)

	wantOrder := []string{
		analyzer.ComponentKeyPriceEfficiency,
		analyzer.ComponentKeyScript,
		analyzer.ComponentKeyReach,
		analyzer.ComponentKeyCap,
	}
	last := -1
	for _, c := range components {
		pos := -1
		for i, key := range wantOrder {
			if c.Key == key {
				pos = i
				break
			}
		}
		require.GreaterOrEqual(t, pos, 0, "%s has a known component key %q", label, c.Key)
		assert.Greater(t, pos, last, "%s keeps components in key order", label)
		last = pos

		assert.NotEmpty(t, c.Label, "%s component %q has a label", label, c.Key)
		assert.NotEmpty(t, c.Line, "%s component %q has a line", label, c.Key)
		assert.NotEmpty(t, c.Anchor, "%s component %q has an anchor", label, c.Key)
		if c.Key != analyzer.ComponentKeyPriceEfficiency && c.Key != analyzer.ComponentKeyReach {
			assert.NotZero(t, c.Points, "%s drops a zero row for %q", label, c.Key)
		}
		if c.Key == analyzer.ComponentKeyReach {
			assert.Equal(t, analyzer.ComponentAnchorHitRate, c.Anchor)
		}
	}
}

// TestBreakdownsSumToScore walks every fixture slip through the real engine and
// checks that price, script, and cap add up to Score for the slip and each leg.
func TestBreakdownsSumToScore(t *testing.T) {
	t.Parallel()

	stackLegs, stackGames, stackStats := shootoutStackFixture()

	// A chalk ticket with no retail spread: odds far past fair value trip the
	// severe-vig cap.
	chalkLegs, chalkGames := crossGameSpreadSlip(4)
	for i := range chalkLegs {
		chalkLegs[i].Odds = -1000
	}

	// Two graded legs plus a thin one: the slip has no letter, but the legs do.
	thinGame := analyzer.Game{ID: "no-ref", Home: "SEA", Away: "SF"}
	thinLegs, thinGames := crossGameSpreadSlip(2)
	thinLegs = append(thinLegs, analyzer.Leg{
		ID: 9, GameID: "no-ref", Market: "TOTAL", Side: "UNDER", Line: new(44.5), Odds: -110,
	})
	thinGames["no-ref"] = thinGame

	// A single leg with an unpriced danger sits at the danger cap.
	unpricedGame := richV2Game()
	unpricedKey := analyzer.SharpKey{MarketType: "PASS_YDS", Team: "BUF", PlayerName: "josh allen", Side: "OVER"}
	unpricedGame.Sharp[unpricedKey] = analyzer.SharpQuote{
		Line: new(255.5), FairProb: 0.55, PowerFairProb: 0.55, VigPct: 0.04, Source: "Pinnacle", Tier: 1,
	}
	unpricedGame.ContextSignals = []analyzer.ContextSignal{{
		Kind:       "news",
		PlayerID:   "allen",
		Label:      "Late scratch rumor",
		Detail:     "Unpriced late scratch report.",
		Severity:   analyzer.Danger,
		ScoreDelta: -20,
		Unpriced:   true,
	}}
	unpricedLegs := []analyzer.Leg{
		withPlayerID(leg(1, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(255.5), +100), "allen"),
	}

	plusLegs, plusGames := crossGameSpreadSlip(2)
	for i := range plusLegs {
		plusLegs[i].Odds = 150
	}

	conflictLegs := []analyzer.Leg{
		withPlayerID(leg(1, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(255.5), -110), "allen"),
		leg(2, "Sam", "buf-mia", "TOTAL", "", "", "UNDER", new(49.5), -110),
	}

	tests := []struct {
		name  string
		legs  []analyzer.Leg
		games map[string]analyzer.Game
		stats map[string]analyzer.PlayerStats
	}{
		{name: "eight cross-game -110", legs: mustSpreadSlip(t, 8), games: mustSpreadGames(t, 8)},
		{name: "two cross-game +150", legs: plusLegs, games: plusGames},
		{name: "single leg", legs: mustSpreadSlip(t, 1), games: mustSpreadGames(t, 1)},
		{name: "same-game stack", legs: stackLegs, games: stackGames, stats: stackStats},
		{
			name:  "danger conflict",
			legs:  conflictLegs,
			games: map[string]analyzer.Game{"buf-mia": richV2Game()},
			stats: richV2Stats(),
		},
		{name: "thin leg beside graded legs", legs: thinLegs, games: thinGames},
		{name: "chalk ticket", legs: chalkLegs, games: chalkGames},
		{
			name:  "unpriced danger",
			legs:  unpricedLegs,
			games: map[string]analyzer.Game{"buf-mia": unpricedGame},
			stats: richV2Stats(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			eval := analyzer.EvaluateSlip(tc.legs, tc.games, tc.stats)
			if len(eval.Grade.Breakdown) > 0 {
				assertBreakdownSums(t, "the slip", eval.Grade.Breakdown, eval.Grade.Score)
			}
			graded := 0
			for i, legGrade := range eval.Grade.LegGrades {
				if legGrade.Letter == "" {
					assert.Empty(t, legGrade.Breakdown, "leg %d is ungraded, so it has no rows", i)
					continue
				}
				graded++
				assertBreakdownSums(t, fmt.Sprintf("leg %d", i), legGrade.Breakdown, legGrade.Score)
			}
			require.Positive(t, graded, "the fixture should grade at least one leg")
		})
	}
}

func mustSpreadSlip(t *testing.T, n int) []analyzer.Leg {
	t.Helper()
	legs, _ := crossGameSpreadSlip(n)
	return legs
}

func mustSpreadGames(t *testing.T, n int) map[string]analyzer.Game {
	t.Helper()
	_, games := crossGameSpreadSlip(n)
	return games
}

// TestBreakdownRowsCarryScriptReachAndCap proves the optional rows land when
// their points do and that Reach always shows.
func TestBreakdownRowsCarryScriptReachAndCap(t *testing.T) {
	t.Parallel()

	hasComponent := func(components []analyzer.GradeComponent, key string) bool {
		for _, c := range components {
			if c.Key == key {
				return true
			}
		}
		return false
	}

	stackLegs, stackGames, stackStats := shootoutStackFixture()
	stack := analyzer.EvaluateSlip(stackLegs, stackGames, stackStats).Grade
	require.True(t, hasComponent(stack.Breakdown, analyzer.ComponentKeyScript), "a coherent stack earns a script row")
	require.True(t, hasComponent(stack.Breakdown, analyzer.ComponentKeyReach), "every grade carries a reach row")
	for _, c := range stack.Breakdown {
		if c.Key == analyzer.ComponentKeyScript {
			assert.Equal(t, 3, c.Points)
			assert.Equal(t, analyzer.ComponentAnchorSynergy, c.Anchor)
		}
	}

	cappedGame := richV2Game()
	cappedKey := analyzer.SharpKey{MarketType: "PASS_YDS", Team: "BUF", PlayerName: "josh allen", Side: "OVER"}
	cappedGame.Sharp[cappedKey] = analyzer.SharpQuote{
		Line: new(255.5), FairProb: 0.55, PowerFairProb: 0.55, VigPct: 0.04, Source: "Pinnacle", Tier: 1,
	}
	cappedGame.ContextSignals = []analyzer.ContextSignal{{
		Kind:       "news",
		PlayerID:   "allen",
		Label:      "Late scratch rumor",
		Detail:     "Unpriced late scratch report.",
		Severity:   analyzer.Danger,
		ScoreDelta: -20,
		Unpriced:   true,
	}}
	cappedLeg := withPlayerID(
		leg(1, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(255.5), +100),
		"allen",
	)
	capped := analyzer.EvaluateSlip(
		[]analyzer.Leg{cappedLeg},
		map[string]analyzer.Game{"buf-mia": cappedGame},
		richV2Stats(),
	).Grade
	require.True(t, hasComponent(capped.Breakdown, analyzer.ComponentKeyCap), "an unpriced danger earns a cap row")
	for _, c := range capped.Breakdown {
		if c.Key == analyzer.ComponentKeyCap {
			assert.Negative(t, c.Points)
			assert.Equal(t, analyzer.ComponentAnchorContext, c.Anchor)
		}
	}
}

// TestBreakdownLinesStayRoastSafe keeps the new rows inside the same tone as
// the rest of the grade copy.
func TestBreakdownLinesStayRoastSafe(t *testing.T) {
	t.Parallel()

	legs, games := crossGameSpreadSlip(8)
	eval := analyzer.EvaluateSlip(legs, games, nil)
	require.NotEmpty(t, eval.Grade.Breakdown)
	for _, c := range eval.Grade.Breakdown {
		assertFriendlyV2Tone(t, c.Line)
		for _, banned := range []string{"+ev", "expected value", "fewer legs", "bet less", "bankroll"} {
			assert.NotContains(t, strings.ToLower(c.Line), banned)
		}
	}
}
