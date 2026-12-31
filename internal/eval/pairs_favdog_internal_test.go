package eval

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestGameFavDogTeams(t *testing.T) {
	t.Parallel()

	spread := func(market, team string, line float64, odds int, chance float64) PairLeg {
		return PairLeg{
			Leg:    analyzer.Leg{Market: market, Team: team, Line: new(line), Odds: odds},
			Chance: chance,
		}
	}
	moneyline := func(team string, odds int, chance float64) PairLeg {
		return PairLeg{
			Leg:    analyzer.Leg{Market: "ML", Team: team, Odds: odds},
			Chance: chance,
		}
	}

	tests := []struct {
		name             string
		legs             []PairLeg
		home, away       string
		wantFav, wantDog string
	}{
		{
			name:    "spread board",
			legs:    []PairLeg{spread("SPREAD", "buf", -3.5, -110, 0.5), spread("SPREAD", "mia", 3.5, -110, 0.5)},
			home:    "BUF",
			away:    "MIA",
			wantFav: "BUF",
			wantDog: "MIA",
		},
		{
			name:    "only favorite spread line fills dog from teams",
			legs:    []PairLeg{spread("SPREAD", "MIA", -2.5, -110, 0.5)},
			home:    "BUF",
			away:    "MIA",
			wantFav: "MIA",
			wantDog: "BUF",
		},
		{
			name:    "only dog spread line fills favorite from teams",
			legs:    []PairLeg{spread("SPREAD", "BUF", 2.5, -110, 0.5)},
			home:    "BUF",
			away:    "MIA",
			wantFav: "MIA",
			wantDog: "BUF",
		},
		{
			name:    "moneyline sign fallback",
			legs:    []PairLeg{moneyline("buf", -150, 0.6), moneyline("mia", 130, 0.4)},
			home:    "BUF",
			away:    "MIA",
			wantFav: "BUF",
			wantDog: "MIA",
		},
		{
			name:    "moneyline fallback infers favorite from dog",
			legs:    []PairLeg{moneyline("mia", -120, 0.45), moneyline("buf", 100, 0.55)},
			home:    "BUF",
			away:    "MIA",
			wantFav: "MIA",
			wantDog: "BUF",
		},
		{
			name: "no spread or moneyline",
			legs: []PairLeg{spread("TOTAL", "", 44.5, -110, 0.5)},
			home: "BUF",
			away: "MIA",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fav, dog := gameFavDogTeams(tt.legs, tt.home, tt.away)
			assert.Equal(t, tt.wantFav, fav)
			assert.Equal(t, tt.wantDog, dog)
		})
	}
}

func TestPairDiscoveryOutputWithSpreadAndMoneylineFallback(t *testing.T) {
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
		underResult := parlay.Won
		if i%3 == 0 {
			underResult = parlay.Lost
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
				Result: underResult,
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

	archetypes := make([]string, len(summary.Estimates))
	for i, estimate := range summary.Estimates {
		archetypes[i] = estimate.Archetype
	}
	assert.Equal(t, []string{
		"(dog_ml, opp_pass_yds_over)",
		"(dog_ml, opp_rec_yds_over)",
		"(dog_ml, total_under)",
		"(dog_spread, opp_pass_yds_over)",
		"(dog_spread, opp_rec_yds_over)",
		"(dog_spread, total_under)",
		"(fav_ml, same_team_pass_yds_over)",
		"(fav_ml, same_team_rec_yds_over)",
		"(fav_ml, total_under)",
		"(fav_spread, same_team_pass_yds_over)",
		"(fav_spread, same_team_rec_yds_over)",
		"(fav_spread, total_under)",
		"(pass_yds_over, same_team_rec_yds_over)",
		"(pass_yds_over, total_under)",
		"(rec_yds_over, total_under)",
	}, archetypes)
	assert.Equal(t, 15, summary.EvaluatedArchetypes)
	assert.Equal(t, 15, summary.SeenArchetypes)

	byArchetype := make(map[string]PairEstimate, len(summary.Estimates))
	for _, estimate := range summary.Estimates {
		byArchetype[estimate.Archetype] = estimate
	}
	favSpreadUnder := byArchetype["(fav_spread, total_under)"]
	assert.Equal(t, "game", favSpreadUnder.Relationship)
	assert.Equal(t, 15, favSpreadUnder.Pairs)
	assert.Equal(t, 15, favSpreadUnder.Games)
	assert.Equal(t, 5, favSpreadUnder.JointHits)
	assert.InDelta(t, -2.2222222222222214, favSpreadUnder.LiftPct, 1e-9)

	dogMLPass := byArchetype["(dog_ml, opp_pass_yds_over)"]
	assert.Equal(t, "opp", dogMLPass.Relationship)
	assert.Equal(t, 15, dogMLPass.Pairs)
	assert.Equal(t, 0, dogMLPass.JointHits)
	assert.InDelta(t, 40, dogMLPass.ChanceA.LowPct, 1e-9)
	assert.InDelta(t, 50, dogMLPass.ChanceB.LowPct, 1e-9)

	favMLRec := byArchetype["(fav_ml, same_team_rec_yds_over)"]
	assert.Equal(t, "same_team", favMLRec.Relationship)
	assert.Equal(t, 8, favMLRec.JointHits)

	stack := byArchetype["(pass_yds_over, same_team_rec_yds_over)"]
	assert.Equal(t, 30, stack.Pairs)
	assert.Equal(t, 16, stack.JointHits)
}
