package eval

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func pairReadGames() []db.Game {
	return []db.Game{{ID: "g1", HomeTeam: "BUF", AwayTeam: "MIA"}}
}

func pairReadLeg(
	id int64, marketType, team, side, playerID, playerName string,
	line, chance float64,
) PairLeg {
	return PairLeg{
		Leg: analyzer.Leg{
			ID: id, GameID: "g1", Market: marketType, Team: team,
			Side: side, PlayerID: playerID, PlayerName: playerName,
			Line: new(line), Odds: -110,
		},
		Chance: chance,
	}
}

func baseReadLegs() []PairLeg {
	return []PairLeg{
		pairReadLeg(1, "REC_YDS", "BUF", "OVER", "wr1", "Khalil Shakir", 55.5, 0.50),
		pairReadLeg(2, "RECEPTIONS", "BUF", "OVER", "wr1", "Khalil Shakir", 4.5, 0.60),
	}
}

func basePairEstimate(archetype string) PairEstimate {
	return PairEstimate{
		Archetype:        archetype,
		ExpectedJointPct: 20,
		ShrunkLiftPct:    3,
		LiftCILowPct:     0.5,
		LiftCIHighPct:    5.5,
		ChanceA:          ChanceRange{LowPct: 40, HighPct: 60},
		ChanceB:          ChanceRange{LowPct: 40, HighPct: 60},
		Pairs:            1268,
		Games:            98,
	}
}

func TestReadPairsStates(t *testing.T) {
	t.Parallel()

	type testCase struct {
		name         string
		legs         func() []PairLeg
		estimate     func(archetype string) (PairEstimate, bool)
		wantNone     bool
		wantState    PairState
		wantMetrics  bool
		wantExpected float64
		wantObserved float64
		wantLow      float64
		wantHigh     float64
		wantPairs    int
		wantGames    int
	}

	base := func(archetype string) (PairEstimate, bool) {
		return basePairEstimate(archetype), true
	}
	withEstimate := func(mutate func(*PairEstimate)) func(string) (PairEstimate, bool) {
		return func(archetype string) (PairEstimate, bool) {
			est := basePairEstimate(archetype)
			mutate(&est)
			return est, true
		}
	}
	withLegs := func(mutate func([]PairLeg)) func() []PairLeg {
		return func() []PairLeg {
			legs := baseReadLegs()
			mutate(legs)
			return legs
		}
	}

	tests := []testCase{
		{
			name: "linked up", legs: baseReadLegs, estimate: base,
			wantState: PairLinked, wantMetrics: true,
			wantExpected: 20, wantObserved: 23, wantLow: 20.5, wantHigh: 25.5,
			wantPairs: 1268, wantGames: 98,
		},
		{
			name: "linked down", legs: baseReadLegs,
			estimate: withEstimate(func(est *PairEstimate) {
				est.ExpectedJointPct = 30
				est.ShrunkLiftPct = -7
				est.LiftCILowPct = -9.5
				est.LiftCIHighPct = -0.5
			}),
			wantState: PairLinked, wantMetrics: true,
			wantExpected: 30, wantObserved: 23, wantLow: 20.5, wantHigh: 29.5,
			wantPairs: 1268, wantGames: 98,
		},
		{
			name: "lift below two points", legs: baseReadLegs,
			estimate: withEstimate(func(est *PairEstimate) {
				est.ShrunkLiftPct = 1.9
				est.LiftCILowPct = 0.1
				est.LiftCIHighPct = 3.7
			}),
			wantState: PairNoLink, wantMetrics: true,
		},
		{
			name: "lift above two points", legs: baseReadLegs,
			estimate: withEstimate(func(est *PairEstimate) {
				est.ShrunkLiftPct = 2.1
				est.LiftCILowPct = 0.1
				est.LiftCIHighPct = 4.1
			}),
			wantState: PairLinked, wantMetrics: true,
		},
		{
			name: "interval low touches zero", legs: baseReadLegs,
			estimate: withEstimate(func(est *PairEstimate) {
				est.ShrunkLiftPct = 2.5
				est.LiftCILowPct = 0
				est.LiftCIHighPct = 5
			}),
			wantState: PairNoLink, wantMetrics: true,
		},
		{
			name: "interval high touches zero", legs: baseReadLegs,
			estimate: withEstimate(func(est *PairEstimate) {
				est.ShrunkLiftPct = -2.5
				est.LiftCILowPct = -5
				est.LiftCIHighPct = 0
			}),
			wantState: PairNoLink, wantMetrics: true,
		},
		{
			name: "interval straddles zero", legs: baseReadLegs,
			estimate: withEstimate(func(est *PairEstimate) {
				est.ShrunkLiftPct = 2.5
				est.LiftCILowPct = -0.1
				est.LiftCIHighPct = 5.1
			}),
			wantState: PairNoLink, wantMetrics: true,
		},
		{
			name: "chances just inside range", legs: withLegs(func(legs []PairLeg) {
				legs[0].Chance = 0.40
				legs[1].Chance = 0.60
			}),
			estimate: base, wantState: PairLinked, wantMetrics: true,
		},
		{
			name: "chance just below range", legs: withLegs(func(legs []PairLeg) {
				legs[0].Chance = 0.399
			}),
			estimate: base, wantState: PairNotMeasured,
		},
		{
			name: "chance just above range", legs: withLegs(func(legs []PairLeg) {
				legs[1].Chance = 0.6001
			}),
			estimate: base, wantState: PairNotMeasured,
		},
		{
			name: "other market", legs: withLegs(func(legs []PairLeg) {
				legs[0].Leg.Market = "OTHER"
			}),
			estimate: base, wantState: PairNotMeasured,
		},
		{
			name: "non-total without team", legs: withLegs(func(legs []PairLeg) {
				legs[0].Leg.Team = ""
			}),
			estimate: base, wantState: PairNotMeasured,
		},
		{
			name: "total without team is allowed", legs: withLegs(func(legs []PairLeg) {
				legs[0] = pairReadLeg(1, "TOTAL", "", "OVER", "", "", 44.5, 0.50)
			}),
			estimate: base, wantState: PairLinked, wantMetrics: true,
		},
		{
			name: "leg without chance", legs: withLegs(func(legs []PairLeg) {
				legs[0].Chance = 0
			}),
			estimate: base, wantState: PairNotMeasured,
		},
		{
			name: "alternate spread", legs: withLegs(func(legs []PairLeg) {
				legs[0] = pairReadLeg(1, "SPREAD", "BUF", "TEAM", "", "", -3.5, 0.50)
				legs[0].Alt = true
			}),
			estimate: base, wantState: PairNotMeasured,
		},
		{
			name: "missing estimate", legs: baseReadLegs,
			estimate:  func(string) (PairEstimate, bool) { return PairEstimate{}, false },
			wantState: PairNotMeasured,
		},
		{
			name: "book refuses pair is skipped", legs: func() []PairLeg {
				return []PairLeg{
					pairReadLeg(1, "TOTAL", "", "UNDER", "", "", 44.5, 0.50),
					pairReadLeg(2, "TOTAL", "", "UNDER", "", "", 47.5, 0.50),
				}
			},
			estimate: base, wantNone: true,
		},
		{
			name: "cross-game pair is omitted", legs: withLegs(func(legs []PairLeg) {
				legs[1].Leg.GameID = "g2"
			}),
			estimate: base, wantNone: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			legs := tt.legs()
			fav, dog := slipFavDogTeams(legs, "BUF", "MIA")
			archetype, _, _ := pairArchetype(legs[0].Leg, legs[1].Leg, fav, dog)
			estimate, ok := tt.estimate(archetype)
			var estimates []PairEstimate
			if ok {
				estimates = []PairEstimate{estimate}
			}

			reads := ReadPairs(legs, pairReadGames(), estimates)
			if tt.wantNone {
				assert.Empty(t, reads)
				return
			}
			require.Len(t, reads, 1)
			read := reads[0]
			assert.Equal(t, legs[0].Leg.ID, read.A)
			assert.Equal(t, legs[1].Leg.ID, read.B)
			assert.Equal(t, tt.wantState, read.State)
			if !tt.wantMetrics {
				assert.Zero(t, read.ExpectedPct)
				assert.Zero(t, read.ObservedPct)
				assert.Zero(t, read.Pairs)
				return
			}
			if tt.wantExpected != 0 || tt.wantObserved != 0 {
				assert.InDelta(t, tt.wantExpected, read.ExpectedPct, 1e-9)
				assert.InDelta(t, tt.wantObserved, read.ObservedPct, 1e-9)
			}
			if tt.wantLow != 0 || tt.wantHigh != 0 {
				assert.InDelta(t, tt.wantLow, read.LowPct, 1e-9)
				assert.InDelta(t, tt.wantHigh, read.HighPct, 1e-9)
				assert.Equal(t, tt.wantPairs, read.Pairs)
				assert.Equal(t, tt.wantGames, read.Games)
			}
		})
	}
}

func TestPairLinkedStateRejectsEqualRoundedPercents(t *testing.T) {
	t.Parallel()

	assert.Equal(t, PairNoLink, pairLinkedState(2.2, 1, 3.4, 20.2, 20.4))
	assert.Equal(t, PairLinked, pairLinkedState(2.2, 1, 3.4, 20.4, 22.6))
}

func TestReadPairsChanceRangeFollowsArchetypeSides(t *testing.T) {
	t.Parallel()

	legs := []PairLeg{
		pairReadLeg(1, "RECEPTIONS", "BUF", "OVER", "wr1", "Khalil Shakir", 4.5, 0.85),
		pairReadLeg(2, "REC_YDS", "BUF", "OVER", "wr1", "Khalil Shakir", 55.5, 0.15),
	}
	archetype, _, swapped := pairArchetype(legs[0].Leg, legs[1].Leg, "", "")
	require.True(t, swapped)
	estimates := []PairEstimate{{
		Archetype:        archetype,
		ExpectedJointPct: 20,
		ShrunkLiftPct:    3,
		LiftCILowPct:     0.5,
		LiftCIHighPct:    5.5,
		ChanceA:          ChanceRange{LowPct: 10, HighPct: 20},
		ChanceB:          ChanceRange{LowPct: 80, HighPct: 90},
		Pairs:            30,
		Games:            30,
	}}

	reads := ReadPairs(legs, pairReadGames(), estimates)
	require.Len(t, reads, 1)
	assert.Equal(t, PairLinked, reads[0].State)

	legs[1].Chance = 0.25
	reads = ReadPairs(legs, pairReadGames(), estimates)
	require.Len(t, reads, 1)
	assert.Equal(t, PairNotMeasured, reads[0].State)
}

func TestReadPairsOrdering(t *testing.T) {
	t.Parallel()

	legs := []PairLeg{
		pairReadLeg(1, "REC_YDS", "BUF", "OVER", "wr1", "Khalil Shakir", 55.5, 0.50),
		pairReadLeg(2, "RECEPTIONS", "BUF", "OVER", "wr1", "Khalil Shakir", 4.5, 0.50),
		pairReadLeg(3, "RUSH_YDS", "BUF", "OVER", "rb1", "James Cook", 60.5, 0.50),
		pairReadLeg(4, "PASS_YDS", "BUF", "OVER", "qb1", "Josh Allen", 250.5, 0.50),
	}

	estimateFor := func(archetype string, expected, shrunk, low, high float64) PairEstimate {
		return PairEstimate{
			Archetype:        archetype,
			ExpectedJointPct: expected,
			ShrunkLiftPct:    shrunk,
			LiftCILowPct:     low,
			LiftCIHighPct:    high,
			ChanceA:          ChanceRange{LowPct: 0, HighPct: 100},
			ChanceB:          ChanceRange{LowPct: 0, HighPct: 100},
			Pairs:            50,
			Games:            25,
		}
	}
	archOf := func(i, j int) string {
		archetype, _, _ := pairArchetype(legs[i].Leg, legs[j].Leg, "", "")
		return archetype
	}

	estimates := []PairEstimate{
		estimateFor(archOf(0, 1), 30, -10, -12, -8),
		estimateFor(archOf(0, 2), 20, 5, 2, 8),
		estimateFor(archOf(0, 3), 20, 1, -1, 3),
		estimateFor(archOf(1, 3), 20, 0, -2, 2),
	}

	reads := ReadPairs(legs, pairReadGames(), estimates)
	require.Len(t, reads, 6)

	type pairKey struct{ a, b int64 }
	got := make([]pairKey, len(reads))
	for i, read := range reads {
		got[i] = pairKey{read.A, read.B}
	}
	assert.Equal(t, []pairKey{
		{1, 2},
		{1, 3},
		{1, 4},
		{2, 4},
		{2, 3},
		{3, 4},
	}, got)
	assert.Equal(t, PairLinked, reads[0].State)
	assert.Equal(t, PairLinked, reads[1].State)
	assert.Equal(t, PairNoLink, reads[2].State)
	assert.Equal(t, PairNoLink, reads[3].State)
	assert.Equal(t, PairNotMeasured, reads[4].State)
	assert.Equal(t, PairNotMeasured, reads[5].State)
}

func TestReadPairsAgreesWithEstimatorNames(t *testing.T) {
	t.Parallel()

	const numGames = 30
	games := make([]EvaluatedGame, 0, numGames)
	for i := range numGames {
		gid := fmt.Sprintf("g-%02d", i)
		favResult := parlay.Lost
		if i%4 == 0 {
			favResult = parlay.Won
		}
		dogResult := parlay.Lost
		if i%4 == 2 {
			dogResult = parlay.Won
		}
		homeResult := parlay.Lost
		if i%4 == 1 {
			homeResult = parlay.Won
		}
		awayResult := parlay.Lost
		if i%4 == 3 {
			awayResult = parlay.Won
		}
		totalResult := parlay.Won
		if i%3 == 0 {
			totalResult = parlay.Lost
		}
		propResult := parlay.Won
		if i%4 >= 2 {
			propResult = parlay.Lost
		}
		legs := []EvaluatedLeg{
			{
				GameID: gid,
				Leg: analyzer.Leg{
					ID: int64(i*10 + 1), GameID: gid, Market: "TOTAL",
					Side: "UNDER", Line: new(44.5), Odds: -110,
				},
				Result: totalResult,
				Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
			},
			{
				GameID: gid,
				Leg: analyzer.Leg{
					ID: int64(i*10 + 2), GameID: gid, Market: "PASS_YDS",
					Team: "BUF", PlayerID: "qb1", PlayerName: "Josh Allen", Position: "QB",
					Side: "OVER", Line: new(250.5), Odds: -110,
				},
				Result: propResult,
				Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
			},
			{
				GameID: gid,
				Leg: analyzer.Leg{
					ID: int64(i*10 + 3), GameID: gid, Market: "REC_YDS",
					Team: "BUF", PlayerID: "wr1", PlayerName: "Khalil Shakir", Position: "WR",
					Side: "OVER", Line: new(55.5), Odds: -110,
				},
				Result: propResult,
				Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
			},
			{
				GameID: gid,
				Leg: analyzer.Leg{
					ID: int64(i*10 + 6), GameID: gid, Market: "RECEPTIONS",
					Team: "BUF", PlayerID: "wr1", PlayerName: "Khalil Shakir", Position: "WR",
					Side: "OVER", Line: new(4.5), Odds: -110,
				},
				Result: propResult,
				Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
			},
			{
				GameID: gid,
				Leg: analyzer.Leg{
					ID: int64(i*10 + 7), GameID: gid, Market: "REC_YDS",
					Team: "MIA", PlayerID: "wr2", PlayerName: "Jaylen Waddle", Position: "WR",
					Side: "OVER", Line: new(65.5), Odds: -110,
				},
				Result: propResult,
				Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
			},
		}
		if i%2 == 0 {
			legs = append(legs,
				EvaluatedLeg{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 4), GameID: gid, Market: "SPREAD",
						Team: "BUF", Side: "TEAM", Line: new(-3.5), Odds: -110,
					},
					Result: favResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				EvaluatedLeg{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 5), GameID: gid, Market: "SPREAD",
						Team: "MIA", Side: "TEAM", Line: new(3.5), Odds: -110,
					},
					Result: dogResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
				// Cross-team spread plus moneyline: the spread names the
				// favorite and only the game's teams can name the dog side of
				// the moneyline.
				EvaluatedLeg{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 8), GameID: gid, Market: "ML",
						Team: "MIA", Odds: 130,
					},
					Result: dogResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.40}},
				},
			)
		} else {
			legs = append(legs,
				EvaluatedLeg{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 4), GameID: gid, Market: "ML",
						Team: "BUF", Odds: -150,
					},
					Result: homeResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.60}},
				},
				EvaluatedLeg{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 5), GameID: gid, Market: "ML",
						Team: "MIA", Odds: 130,
					},
					Result: awayResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.40}},
				},
				// Cross-team spread plus moneyline: the spread names the dog
				// and only the game's teams can name the favorite side of the
				// moneyline.
				EvaluatedLeg{
					GameID: gid,
					Leg: analyzer.Leg{
						ID: int64(i*10 + 8), GameID: gid, Market: "SPREAD",
						Team: "MIA", Side: "TEAM", Line: new(3.5), Odds: -110,
					},
					Result: awayResult,
					Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				},
			)
		}
		games = append(games, EvaluatedGame{
			Game:    analyzer.Game{ID: gid, Home: "BUF", Away: "MIA"},
			Season:  2025,
			WeekNum: 1 + i%16,
			Legs:    legs,
		})
	}

	summary, err := buildPairDiscoveryCtx(
		context.Background(),
		MarketSlate{Games: games},
		Options{MinPairSamples: 5, MinPairGames: 3},
	)
	require.NoError(t, err)
	estimatesByArch := make(map[string]PairEstimate, len(summary.Estimates))
	for _, estimate := range summary.Estimates {
		estimatesByArch[estimate.Archetype] = estimate
	}

	fixtureGames := make([]db.Game, 0, len(games))
	for _, g := range games {
		fixtureGames = append(fixtureGames, db.Game{
			ID:       g.Game.ID,
			HomeTeam: g.Game.Home,
			AwayTeam: g.Game.Away,
		})
	}

	seen := map[string]bool{}
	for _, g := range games {
		primary := filterPairLegs(primaryMarketLegs(g.Legs, nil))
		boardLegs := pairLegsFrom(g.Legs)
		estFav, estDog := gameFavDogTeams(boardLegs, g.Game.Home, g.Game.Away)
		readerFav, readerDog := slipFavDogTeams(boardLegs, g.Game.Home, g.Game.Away)
		gameMap := map[string]analyzer.Game{g.Game.ID: g.Game}

		for i := range primary {
			for j := i + 1; j < len(primary); j++ {
				a, b := primary[i], primary[j]
				estArch, rel, _ := pairArchetype(a.Leg, b.Leg, estFav, estDog)
				seen[rel] = true

				readerArch, readerRel, _ := pairArchetype(a.Leg, b.Leg, readerFav, readerDog)
				assert.Equal(t, estArch, readerArch)
				assert.Equal(t, rel, readerRel)
				reverseArch, reverseRel, _ := pairArchetype(b.Leg, a.Leg, readerFav, readerDog)
				assert.Equal(t, estArch, reverseArch)
				assert.Equal(t, rel, reverseRel)

				single := []PairLeg{
					{Leg: a.Leg, Chance: a.Report.Hit.Prob},
					{Leg: b.Leg, Chance: b.Report.Hit.Prob},
				}
				singleFav, singleDog := slipFavDogTeams(single, g.Game.Home, g.Game.Away)
				singleArch, _, _ := pairArchetype(a.Leg, b.Leg, singleFav, singleDog)
				assert.Equal(t, estArch, singleArch, "pair %d/%d", a.Leg.ID, b.Leg.ID)
				reverseSingleArch, _, _ := pairArchetype(b.Leg, a.Leg, singleFav, singleDog)
				assert.Equal(t, estArch, reverseSingleArch, "reversed pair %d/%d", a.Leg.ID, b.Leg.ID)

				findings := analyzer.Lint([]analyzer.Leg{a.Leg, b.Leg}, gameMap)
				if hasBookRefuses(findings) {
					continue
				}
				_, ok := estimatesByArch[estArch]
				require.True(t, ok, "estimator missing archetype %s", estArch)

				for _, pairLegs := range [][]PairLeg{single, {single[1], single[0]}} {
					reads := ReadPairs(pairLegs, fixtureGames, summary.Estimates)
					require.Len(t, reads, 1, "pair %d/%d", a.Leg.ID, b.Leg.ID)
					assert.NotEqual(t, PairNotMeasured, reads[0].State, "pair %d/%d", a.Leg.ID, b.Leg.ID)
				}
			}
		}
	}
	assert.True(t, seen["same_player"])
	assert.True(t, seen["same_team"])
	assert.True(t, seen["opp"])
	assert.True(t, seen["game"])
}
