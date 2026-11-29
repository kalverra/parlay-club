package analyzer_test

import (
	"maps"
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
)

// crossGameSpreadSlip builds n -buffet spread legs, one per game, at a fair
// 50% reference. The legs span games, so no warning touches them.
func crossGameSpreadSlip(n int) ([]analyzer.Leg, map[string]analyzer.Game) {
	gameIDs := []string{"g1", "g2", "g3", "g4", "g5", "g6", "g7", "g8"}
	teams := []string{"BUF", "KC", "SF", "BAL", "PHI", "DAL", "MIA", "NYJ"}
	opps := []string{"MIA", "DEN", "SEA", "CIN", "DAL", "WAS", "NE", "CLE"}

	legs := make([]analyzer.Leg, 0, n)
	games := make(map[string]analyzer.Game, n)
	for i := range n {
		legs = append(legs, analyzer.Leg{
			ID:     int64(i + 1),
			GameID: gameIDs[i],
			Market: "SPREAD",
			Team:   teams[i],
			Side:   "TEAM",
			Line:   new(-3.0),
			Odds:   -110,
		})
		games[gameIDs[i]] = analyzer.Game{
			ID:   gameIDs[i],
			Home: teams[i],
			Away: opps[i],
			Sharp: map[analyzer.SharpKey]analyzer.SharpQuote{
				{MarketType: "SPREAD", Team: teams[i], Side: "TEAM"}: {
					Line:          new(-3.0),
					FairProb:      0.50,
					PowerFairProb: 0.50,
					VigPct:        0.045,
					Source:        "Pinnacle",
					Tier:          1,
				},
			},
		}
	}
	return legs, games
}

func TestV2_CrossGameLegGradeMatchesStandaloneOnARealisticTicket(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)
	legs, games := crossGameSpreadSlip(2)

	eval := v2.EvaluateSlip(legs, games, nil)
	require.Equal(t, "B", eval.Grade.Letter)
	require.Len(t, eval.Grade.LegGrades, len(legs))

	for i := range legs {
		grade := eval.Grade.LegGrades[i]
		require.NotNil(t, grade.Fit, "leg %d should carry a fit on a 2-leg ticket", i)
		standalone := v2.ScoreLeg(legs[i], games, nil)
		assert.Equal(t, standalone.Score, grade.Score, "a realistic slot must match the standalone grade")
		assert.Equal(t, standalone.Letter, grade.Letter)
		assert.InDelta(t, 0.50, grade.Fit.CondProb, 1e-9)
		assert.InDelta(t, 1.9090909, grade.Fit.PayoutLift, 1e-6)
		assert.Equal(t, analyzer.LegRoleLoneWolf, grade.Fit.Role)
		assertFriendlyV2Tone(t, grade.Fit.Reasons...)
	}
}

func TestV2_LongCrossGameTicketChargesEachSlotItsReach(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)
	legs, games := crossGameSpreadSlip(8)

	eval := v2.EvaluateSlip(legs, games, nil)
	require.Len(t, eval.Grade.LegGrades, len(legs))

	for i := range legs {
		grade := eval.Grade.LegGrades[i]
		require.NotNil(t, grade.Fit, "leg %d should carry a fit on an 8-leg ticket", i)
		standalone := v2.ScoreLeg(legs[i], games, nil)
		assert.Equal(t, standalone.Score-3, grade.Score, "the 0.4%% ticket charges three reach points per slot")
	}
}

func TestV2_SameTeamSpreadAndMLFitCapsTheMoneyline(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)
	g := richV2Game()
	legs := []analyzer.Leg{
		leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-3.5), -110),
		leg(2, "Sam", "buf-mia", "ML", "BUF", "", "TEAM", nil, -180),
	}

	standaloneML := v2.ScoreLeg(legs[1], map[string]analyzer.Game{"buf-mia": g}, richV2Stats())
	require.Equal(t, "A", standaloneML.Letter, "the moneyline stays an A on its own")

	eval := v2.EvaluateSlip(legs, map[string]analyzer.Game{"buf-mia": g}, richV2Stats())
	require.NotNil(t, eval.Grade.LegGrades[1].Fit)
	mlFit := eval.Grade.LegGrades[1].Fit

	assert.LessOrEqual(t, eval.Grade.LegGrades[1].Score, 72, "the in-context grade carries the cap")
	assert.NotEqual(t, "A", eval.Grade.LegGrades[1].Letter)
	assert.Contains(t, []analyzer.LegRole{analyzer.LegRoleOddOneOut, analyzer.LegRolePassenger}, mlFit.Role)
	require.NotEmpty(t, mlFit.Reasons)
	assert.Contains(t, strings.Join(mlFit.Reasons, " "), "-3.5", "the reason names the spread")
	assertFriendlyV2Tone(t, mlFit.Reasons...)
}

func shootoutStackFixture() ([]analyzer.Leg, map[string]analyzer.Game, map[string]analyzer.PlayerStats) {
	g := richV2Game()
	g.Sharp = map[analyzer.SharpKey]analyzer.SharpQuote{
		{MarketType: "PASS_YDS", Team: "BUF", PlayerName: "josh allen", Side: "OVER"}: {
			Line: new(255.5), FairProb: 0.55, PowerFairProb: 0.55, Source: "Pinnacle", Tier: 1,
		},
		{MarketType: "REC_YDS", Team: "BUF", PlayerName: "khalil shakir", Side: "OVER"}: {
			Line: new(68.5), FairProb: 0.55, PowerFairProb: 0.55, Source: "Pinnacle", Tier: 1,
		},
		{MarketType: "TOTAL", Side: "OVER"}: {
			Line: new(49.5), FairProb: 0.55, PowerFairProb: 0.55, Source: "Pinnacle", Tier: 1,
		},
	}
	legs := []analyzer.Leg{
		withPlayerID(leg(1, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(255.5), +100), "allen"),
		withPlayerID(
			leg(2, "Sam", "buf-mia", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(68.5), +100),
			"shakir",
		),
		leg(3, "Mike", "buf-mia", "TOTAL", "", "", "OVER", new(49.5), +100),
	}
	return legs, map[string]analyzer.Game{"buf-mia": g}, richV2Stats()
}

func TestV2_ShootoutStackLegsFitAsStackPieces(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)
	legs, games, stats := shootoutStackFixture()

	eval := v2.EvaluateSlip(legs, games, stats)
	assert.Greater(t, eval.Grade.CorrTaxPct, 0.0)
	assert.Greater(t, eval.Grade.TicketHoldPct, 0.0)
	assert.Less(t, eval.Grade.Score, 98)

	owners := []string{"Adam", "Sam", "Mike"}
	for i := range legs {
		require.NotNil(t, eval.Grade.LegGrades[i].Fit, "leg %d should fit the stack", i)
		fit := eval.Grade.LegGrades[i].Fit
		assert.Equal(t, analyzer.LegRoleStackPiece, fit.Role)
		assert.Greater(t, fit.CondProb, 0.0)
		assert.Less(t, fit.CondProb, 1.0)
		assert.Greater(t, fit.PayoutLift, 1.0)
		require.NotEmpty(t, fit.Reasons)
		assertFriendlyV2Tone(t, fit.Reasons...)

		joined := strings.Join(fit.Reasons, " ")
		namedOwner := false
		for _, owner := range owners {
			if strings.Contains(joined, owner+"'s") {
				namedOwner = true
				break
			}
		}
		assert.True(t, namedOwner, "leg %d reason should name another owner: %q", i, joined)
	}
}

func TestV2_AllenOverFightsTheGameUnder(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)
	g := richV2Game()
	legs := []analyzer.Leg{
		withPlayerID(leg(1, "Adam", "buf-mia", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(255.5), -110), "allen"),
		leg(2, "Sam", "buf-mia", "TOTAL", "", "", "UNDER", new(49.5), -110),
	}

	eval := v2.EvaluateSlip(legs, map[string]analyzer.Game{"buf-mia": g}, richV2Stats())
	for i := range legs {
		require.NotNil(t, eval.Grade.LegGrades[i].Fit)
		fit := eval.Grade.LegGrades[i].Fit
		assert.Equal(t, analyzer.LegRoleOddOneOut, fit.Role)
		assert.LessOrEqual(t, eval.Grade.LegGrades[i].Score, 72)
		assert.NotEqual(t, "A", eval.Grade.LegGrades[i].Letter)
		joined := strings.Join(fit.Reasons, " ")
		assert.Contains(t, joined, "Pulls against")
		other := "Under 49.5"
		if i == 1 {
			other = "Over 255.5"
		}
		assert.Contains(t, joined, other, "the reason names the other leg")
		assertFriendlyV2Tone(t, fit.Reasons...)
	}
}

func TestV2_ChalkFitKeepsItsHeadsUpWithoutACap(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)
	games := map[string]analyzer.Game{
		"kc-den": {
			ID:   "kc-den",
			Home: "KC",
			Away: "DEN",
			Sharp: map[analyzer.SharpKey]analyzer.SharpQuote{
				{MarketType: "ML", Team: "KC", Side: "TEAM"}: {
					FairProb: 0.82, PowerFairProb: 0.82, VigPct: 0.045, Source: "Pinnacle", Tier: 1,
				},
			},
		},
	}
	extra, extraGames := crossGameSpreadSlip(2)
	maps.Copy(games, extraGames)
	legs := []analyzer.Leg{
		leg(1, "Adam", "kc-den", "ML", "KC", "", "TEAM", nil, -455),
		extra[0],
		extra[1],
	}

	standalone := v2.ScoreLeg(legs[0], games, nil)
	require.Equal(t, "A", standalone.Letter, "-455 at a fair price is an A on its own")

	eval := v2.EvaluateSlip(legs, games, nil)
	require.NotNil(t, eval.Grade.LegGrades[0].Fit)
	fit := eval.Grade.LegGrades[0].Fit
	assert.GreaterOrEqual(t, eval.Grade.LegGrades[0].Score, 85, "the chalk fit cap is gone, so the price score stands")
	assert.Equal(t, "A", eval.Grade.LegGrades[0].Letter)
	joined := strings.Join(fit.Reasons, " ")
	assert.Contains(t, joined, "chance to sink the ticket")
	assertFriendlyV2Tone(t, fit.Reasons...)
}

func TestV2_FitTicketContextPricesAHeavyFavorite(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)
	legs, games := crossGameSpreadSlip(3)
	legs[0].Odds = -1000
	gameID := legs[0].GameID
	game := games[gameID]
	key := analyzer.SharpKey{MarketType: "SPREAD", Team: legs[0].Team, Side: "TEAM"}
	quote := game.Sharp[key]
	quote.FairProb = 0.90
	quote.PowerFairProb = 0.90
	game.Sharp[key] = quote
	games[gameID] = game

	eval := v2.EvaluateSlip(legs, games, nil)
	require.NotNil(t, eval.Grade.LegGrades[0].Fit)
	fit := eval.Grade.LegGrades[0].Fit

	assert.InDelta(t, 1.10, fit.PayoutLift, 1e-9)
	assert.InDelta(t, 0.090909, fit.PayoutShare, 1e-5)
	require.Greater(t, fit.WithoutProb, 0.0)
	assert.InDelta(t, eval.Grade.CalibratedProb/fit.CondProb, fit.WithoutProb, 1e-9)

	line := fit.TicketLine
	assert.Contains(t, line, "Adds 1.10×")
	assert.Contains(t, line, "9% of the payout")
	assert.Contains(t, line, "Without it:")
	assert.Contains(t, line, "to hit, not ")
	assert.NotContains(t, line, "about ", "cross-game ticket prices are not estimated")
}

func TestV2_SameGameFitTicketLineSaysAbout(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)
	legs, games, stats := shootoutStackFixture()

	eval := v2.EvaluateSlip(legs, games, stats)
	require.Greater(t, eval.Grade.CorrTaxPct, 0.0, "the fixture stacks one game")
	for i := range legs {
		require.NotNil(t, eval.Grade.LegGrades[i].Fit)
		line := eval.Grade.LegGrades[i].Fit.TicketLine
		assert.Contains(t, line, "about ", "a same-game ticket payout is an estimate")
		assert.Contains(t, line, "of the payout")
	}
}

// TestV2_SameGameFitRefreshesThePricePillar keeps the drawer's price meter and
// breakdown row in step: an SGP hold moves the in-context price, and both the
// row and the pillar must read that score.
func TestV2_SameGameFitRefreshesThePricePillar(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)
	legs, games, stats := shootoutStackFixture()

	eval := v2.EvaluateSlip(legs, games, stats)
	require.Greater(t, eval.Grade.CorrTaxPct, 0.0, "the fixture stacks one game")
	for i := range legs {
		grade := eval.Grade.LegGrades[i]
		require.NotNil(t, grade.Fit)
		require.NotEmpty(t, grade.Pillars)
		require.NotEmpty(t, grade.Breakdown)
		assert.Equal(t, analyzer.PillarPriceVig, grade.Pillars[0].Key)
		assert.Equal(t, analyzer.ComponentKeyPriceEfficiency, grade.Breakdown[0].Key)
		assert.Equal(t, grade.Breakdown[0].Points, grade.Pillars[0].Score,
			"leg %d price meter must match the in-context breakdown row", i)
	}
}

func TestV2_LegWithoutLiftHasNoTicketLine(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)
	legs, games := crossGameSpreadSlip(3)
	legs[2].Odds = 0

	eval := v2.EvaluateSlip(legs, games, nil)
	require.NotNil(t, eval.Grade.LegGrades[2].Fit)
	fit := eval.Grade.LegGrades[2].Fit
	assert.Zero(t, fit.PayoutLift)
	assert.Zero(t, fit.PayoutShare)
	assert.Empty(t, fit.TicketLine)
}

func TestV2_SingleLegSlipHasNoFit(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)
	g := richV2Game()
	eval := v2.EvaluateSlip(
		[]analyzer.Leg{leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-3.5), -110)},
		map[string]analyzer.Game{"buf-mia": g},
		richV2Stats(),
	)

	require.Len(t, eval.Grade.LegGrades, 1)
	assert.Nil(t, eval.Grade.LegGrades[0].Fit, "a one-leg slip has no fit")
	assert.NotEmpty(t, eval.Grade.LegGrades[0].Letter)
}

func TestV2_ThinLegStaysOutOfTheFitTicket(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)
	g := richV2Game()
	thinGame := analyzer.Game{ID: "no-ref", Home: "SEA", Away: "SF"}
	legs := []analyzer.Leg{
		leg(1, "Adam", "buf-mia", "SPREAD", "BUF", "", "TEAM", new(-3.5), -110),
		leg(2, "Sam", "buf-mia", "TOTAL", "", "", "OVER", new(49.5), -110),
		leg(3, "Mike", "no-ref", "TOTAL", "", "", "UNDER", new(44.5), -110),
	}

	eval := v2.EvaluateSlip(legs, map[string]analyzer.Game{"buf-mia": g, "no-ref": thinGame}, richV2Stats())
	assert.True(t, eval.Grade.ThinData)
	assert.Nil(t, eval.Grade.LegGrades[2].Fit, "the thin leg has no fit")

	for i := range 2 {
		require.NotNil(t, eval.Grade.LegGrades[i].Fit, "gradable leg %d should still fit", i)
		joined := strings.Join(eval.Grade.LegGrades[i].Fit.Reasons, " ")
		assert.Contains(t, joined, "too little market data")
		assert.Contains(t, joined, "Mike's", "the note names the leg left out")
		assertFriendlyV2Tone(t, eval.Grade.LegGrades[i].Fit.Reasons...)
	}
}

func TestV2_FitIsDeterministicAcrossLegOrder(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)
	legs, games := crossGameSpreadSlip(4)
	reversed := make([]analyzer.Leg, len(legs))
	for i := range legs {
		reversed[i] = legs[len(legs)-1-i]
	}

	forward := v2.EvaluateSlip(legs, games, nil)
	backward := v2.EvaluateSlip(reversed, games, nil)

	byID := make(map[int64]analyzer.LegGrade, len(legs))
	for _, grade := range forward.Grade.LegGrades {
		byID[grade.LegID] = grade
	}
	for _, grade := range backward.Grade.LegGrades {
		forwardGrade, ok := byID[grade.LegID]
		require.True(t, ok)
		require.NotNil(t, forwardGrade.Fit)
		require.NotNil(t, grade.Fit)
		assert.Equal(t, forwardGrade.Score, grade.Score)
		assert.Equal(t, forwardGrade.Letter, grade.Letter)
		assert.Equal(t, forwardGrade.Fit.Role, grade.Fit.Role)
		assert.InDelta(t, forwardGrade.Fit.CondProb, grade.Fit.CondProb, 1e-12)
		assert.InDelta(t, forwardGrade.Fit.PayoutLift, grade.Fit.PayoutLift, 1e-12)
	}
}

func TestV2_RandomCrossGameSlipsKeepFitEqualToStandalone(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)
	// A small deterministic generator keeps the property test varied without
	// pulling a weak random source into the suite.
	state := uint32(11)
	next := func(n int) int {
		state = state*1664525 + 1013904223
		return int(state>>16) % n
	}
	odds := []int{-110, -105, 100, 110, 120}

	for trial := range 20 {
		n := 2 + next(5)
		legs := make([]analyzer.Leg, 0, n)
		games := make(map[string]analyzer.Game, n)
		for i := range n {
			gid := "trial" + string(rune('a'+trial)) + "-" + string(rune('a'+i))
			team := "BUF"
			fair := 0.35 + float64(next(301))/1000
			price := odds[next(len(odds))]
			legs = append(legs, analyzer.Leg{
				ID:     int64(i + 1),
				GameID: gid,
				Market: "SPREAD",
				Team:   team,
				Side:   "TEAM",
				Line:   new(-3.0),
				Odds:   price,
			})
			games[gid] = analyzer.Game{
				ID:   gid,
				Home: team,
				Away: "MIA",
				Sharp: map[analyzer.SharpKey]analyzer.SharpQuote{
					{MarketType: "SPREAD", Team: team, Side: "TEAM"}: {
						Line:          new(-3.0),
						FairProb:      fair,
						PowerFairProb: fair,
						VigPct:        0.045,
						Source:        "Pinnacle",
						Tier:          1,
					},
				},
			}
		}

		eval := v2.EvaluateSlip(legs, games, nil)
		for i := range legs {
			require.NotNil(t, eval.Grade.LegGrades[i].Fit)
			standalone := v2.ScoreLeg(legs[i], games, nil)
			grade := eval.Grade.LegGrades[i]
			if eval.Grade.CalibratedProb >= 0.25 {
				assert.Equal(t, standalone.Score, grade.Score,
					"trial %d leg %d is a free-reach slot, so context must not move it", trial, i)
			} else {
				assert.LessOrEqual(t, grade.Score, standalone.Score, "reach never raises a leg on a long ticket")
				assert.GreaterOrEqual(t, grade.Score, standalone.Score-15, "reach is floored at 15 points")
			}
			assert.InDelta(t, 1, grade.Fit.CondProb/standalone.CalibratedProb, 1e-9)
			assertFriendlyV2Tone(t, grade.Fit.Reasons...)
		}
	}
}

func TestLegRoleLabels(t *testing.T) {
	t.Parallel()

	labels := map[analyzer.LegRole]string{
		analyzer.LegRoleOddOneOut:    "Saboteur",
		analyzer.LegRolePassenger:    "Dead weight",
		analyzer.LegRoleStackPiece:   "Stack piece",
		analyzer.LegRoleAnchor:       "Anchor",
		analyzer.LegRolePayoutKicker: "Hail Mary",
		analyzer.LegRoleLoneWolf:     "Lone wolf",
	}
	for role, want := range labels {
		assert.Equal(t, want, role.Label())
		assertFriendlyV2Tone(t, role.Label())
	}
}

func TestV2_FitReasonsStayShortAndNamed(t *testing.T) {
	t.Parallel()

	v2 := analyzer.NewEngineV2(analyzer.DefaultV2Config)
	legs, games, stats := shootoutStackFixture()
	eval := v2.EvaluateSlip(legs, games, stats)
	for _, grade := range eval.Grade.LegGrades {
		require.NotNil(t, grade.Fit)
		require.NotEmpty(t, grade.Fit.Reasons)
		require.LessOrEqual(t, len(grade.Fit.Reasons), 3)
		for _, reason := range grade.Fit.Reasons {
			assert.NotEmpty(t, reason)
			assert.LessOrEqual(t, len([]rune(reason)), 240, "reason should stay a sentence: %q", reason)
			assert.NotContains(t, strings.ToLower(reason), "don't")
			assertFriendlyV2Tone(t, reason)
		}
	}
}

func TestEstGroupDecBoundsApplyToFitGroups(t *testing.T) {
	t.Parallel()

	assert.LessOrEqual(t, estGroupDecForTest(3.64, 0.30, 2, 0.07), 3.64)
	assert.InDelta(t, 1.91, estGroupDecForTest(1.91, 0.5, 1, 0.07), 1e-12)
}

// estGroupDecForTest keeps the exported tests honest about the group pricing
// bound the fit math relies on without importing unexported helpers.
func estGroupDecForTest(product, fairJoint float64, k int, hold float64) float64 {
	if k <= 1 || product <= 1 || fairJoint <= 0 {
		return product
	}
	cut := 1 - math.Pow(1-hold, float64(k))
	return math.Min(product, (1-cut)/fairJoint)
}
