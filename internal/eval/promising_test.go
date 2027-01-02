package eval_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/eval"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestScoreLegStatsCuesFixedOrder(t *testing.T) {
	t.Parallel()

	game := analyzer.Game{
		ID:      "g1",
		Home:    "BUF",
		Away:    "MIA",
		HomeEPA: &analyzer.TeamDefenseProfile{PassRateRank: 4},
		AwayEPA: &analyzer.TeamDefenseProfile{DefPassEPAAllowedRank: 28},
		Injuries: map[string][]analyzer.Injury{
			"BUF": {{AthleteID: "wr-out", FullName: "Amari Cooper", Position: "WR", Status: "Out"}},
		},
	}
	stats := analyzer.PlayerStats{
		Games: map[string][]float64{"REC_YDS": {72, 68, 65, 60}},
		EWMA: &analyzer.PlayerEWMAUsage{
			GamesPlayed: 4,
			RecYds:      48,
			ExpRecYds:   64,
		},
	}
	leg := analyzer.Leg{
		GameID:     "g1",
		Market:     "REC_YDS",
		Team:       "BUF",
		PlayerID:   "wr-1",
		PlayerName: "Khalil Shakir",
		Side:       "OVER",
		Line:       new(50.5),
		Position:   "WR",
	}

	cues := eval.ScoreLegStatsCues(leg, game, stats)
	assert.Equal(t, []string{"last_five", "usage", "defense", "vacated", "game_env"}, cues)

	// Red-zone role cue is evaluated for TD props.
	tdLeg := analyzer.Leg{
		GameID:     "g1",
		Market:     "ANYTIME_TD",
		Team:       "BUF",
		PlayerID:   "rb-1",
		PlayerName: "James Cook",
		Side:       "YES",
		Position:   "RB",
	}
	tdStats := analyzer.PlayerStats{
		EWMA: &analyzer.PlayerEWMAUsage{GamesPlayed: 4, RZOpps: 2.3},
	}
	tdGame := analyzer.Game{ID: "g1", Home: "BUF", Away: "MIA"}
	assert.Equal(t, []string{"red_zone"}, eval.ScoreLegStatsCues(tdLeg, tdGame, tdStats))
}

func TestEvaluateSlatePromisingSummary(t *testing.T) {
	t.Parallel()

	makeLeg := func(
		gameID string,
		res parlay.Result,
		prob, odds float64,
		cues []string,
		ripOff bool,
	) eval.EvaluatedLeg {
		tag := analyzer.PriceTagFair
		if ripOff {
			tag = analyzer.PriceTagRipOff
		}
		return eval.EvaluatedLeg{
			GameID:      gameID,
			Season:      2026,
			WeekNum:     5,
			Family:      eval.FamilyYardageReceptions,
			Result:      res,
			DecimalOdds: odds,
			Report: analyzer.LegReport{
				Hit:   analyzer.HitChance{Prob: prob},
				Value: analyzer.ValueGrade{Tag: tag},
			},
			StatsCues:   cues,
			CueCount:    len(cues),
			IsPromising: len(cues) >= 2 && !ripOff,
		}
	}

	legs := []eval.EvaluatedLeg{
		// Baseline (0 cues): 1 win / 2 legs, exp 50%
		makeLeg("g1", parlay.Won, 0.50, 1.91, nil, false),
		makeLeg("g2", parlay.Lost, 0.50, 1.91, nil, false),
		// 1 cue (control): 0 wins / 1 leg, exp 50%
		makeLeg("g1", parlay.Lost, 0.50, 1.91, []string{"last_five"}, false),
		// 2 cues (promising): 2 wins / 2 legs, exp 50% -> +50% edge
		makeLeg("g1", parlay.Won, 0.50, 1.91, []string{"last_five", "vacated"}, false),
		makeLeg("g2", parlay.Won, 0.50, 1.91, []string{"last_five", "defense"}, false),
		// 3+ cues (promising): 1 win / 1 leg, exp 50%
		makeLeg("g3", parlay.Won, 0.50, 1.91, []string{"last_five", "usage", "defense"}, false),
		// Rip Off with 2 cues: NOT promising
		makeLeg("g3", parlay.Lost, 0.50, 1.91, []string{"last_five", "defense"}, true),
	}

	slate := eval.MarketSlate{
		Games: []eval.EvaluatedGame{{Season: 2026, WeekNum: 5, Legs: legs}},
	}
	report := eval.EvaluateSlate(slate)
	require.Len(t, report.Promising.Tiers, 4)
	require.Len(t, report.Promising.Cues, 8)

	tierByKey := make(map[string]eval.PromisingBucketRow, 4)
	for _, row := range report.Promising.Tiers {
		tierByKey[row.Key] = row
	}
	assert.Equal(t, 2, tierByKey["none"].N)
	assert.InDelta(t, 50.0, tierByKey["none"].ActualHitPct, 0.01)
	assert.InDelta(t, 0.0, tierByKey["none"].HitEdgePct, 0.01)
	assert.Equal(t, 1, tierByKey["1"].N)
	assert.Equal(t, 2, tierByKey["2"].N)
	assert.InDelta(t, 100.0, tierByKey["2"].ActualHitPct, 0.01)
	assert.InDelta(t, 50.0, tierByKey["2"].HitEdgePct, 0.01)
	assert.False(t, tierByKey["2"].Enough, "small sample must be flagged sparse")
	assert.Equal(t, 1, tierByKey["3+"].N)

	cueByKey := make(map[string]eval.PromisingBucketRow, 6)
	for _, row := range report.Promising.Cues {
		cueByKey[row.Key] = row
	}
	assert.Equal(t, 5, cueByKey["last_five"].N)
	assert.Equal(t, 1, cueByKey["usage"].N)
	assert.Equal(t, 3, cueByKey["defense"].N)
	assert.Equal(t, 1, cueByKey["vacated"].N)
	assert.Equal(t, 0, cueByKey["game_env"].N)
	assert.Equal(t, 0, cueByKey["red_zone"].N)
	assert.InDelta(t, 60.0, cueByKey["last_five"].ActualHitPct, 0.01)
	assert.InDelta(t, 10.0, cueByKey["last_five"].HitEdgePct, 0.01)
}

func TestEvaluateSlatePromisingSummaryExcludesSingleBookLegs(t *testing.T) {
	t.Parallel()

	legs := []eval.EvaluatedLeg{
		// Single-book outlier with 2 cues: must be excluded from PromisingSummary.
		{
			GameID:      "g1",
			Season:      2026,
			WeekNum:     5,
			Result:      parlay.Won,
			DecimalOdds: 1.91,
			BookCount:   1,
			Report:      analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
			StatsCues:   []string{"last_five", "defense"},
			CueCount:    2,
			IsPromising: true,
		},
		// Consensus line (2 books) with 2 cues: must be included.
		{
			GameID:      "g2",
			Season:      2026,
			WeekNum:     5,
			Result:      parlay.Lost,
			DecimalOdds: 1.91,
			BookCount:   2,
			Report:      analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
			StatsCues:   []string{"usage", "defense"},
			CueCount:    2,
			IsPromising: true,
		},
	}

	report := eval.EvaluateSlate(eval.MarketSlate{
		Games: []eval.EvaluatedGame{{Season: 2026, WeekNum: 5, Legs: legs}},
	})

	tierByKey := make(map[string]eval.PromisingBucketRow, 4)
	for _, row := range report.Promising.Tiers {
		tierByKey[row.Key] = row
	}
	assert.Equal(t, 1, tierByKey["2"].N, "only the 2-book consensus leg should count")
	assert.Equal(t, 1, tierByKey["2"].Lost)

	cueByKey := make(map[string]eval.PromisingBucketRow, 4)
	for _, row := range report.Promising.Cues {
		cueByKey[row.Key] = row
	}
	assert.Equal(t, 0, cueByKey["last_five"].N, "single-book cue must be excluded")
	assert.Equal(t, 1, cueByKey["usage"].N)
	assert.Equal(t, 1, cueByKey["defense"].N)
}

func TestEvaluateSlatePromisingSummaryStories(t *testing.T) {
	t.Parallel()

	legs := []eval.EvaluatedLeg{
		// Promising Bounce-back (1 cue exception): counted in bounce_back story.
		{
			GameID:      "g1",
			Season:      2026,
			WeekNum:     5,
			Result:      parlay.Won,
			DecimalOdds: 1.91,
			BookCount:   2,
			Report:      analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
			StatsCues:   []string{"usage"},
			CueCount:    1,
			StoryKind:   "bounce_back",
			IsPromising: true,
		},
		// Second Bounce-back in same game: N=2, Games=1 => LegsPerGame=2.0.
		{
			GameID:      "g1",
			Season:      2026,
			WeekNum:     5,
			Result:      parlay.Lost,
			DecimalOdds: 1.91,
			BookCount:   2,
			Report:      analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
			StatsCues:   []string{"defense"},
			CueCount:    1,
			StoryKind:   "bounce_back",
			IsPromising: true,
		},
		// Promising Due for volume in g2.
		{
			GameID:      "g2",
			Season:      2026,
			WeekNum:     5,
			Result:      parlay.Won,
			DecimalOdds: 1.91,
			BookCount:   3,
			Report:      analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
			StatsCues:   []string{"usage", "defense"},
			CueCount:    2,
			StoryKind:   "due_volume",
			IsPromising: true,
		},
		// Non-promising leg with a story tag (e.g. Rip Off): must NOT count in Stories.
		{
			GameID:      "g2",
			Season:      2026,
			WeekNum:     5,
			Result:      parlay.Lost,
			DecimalOdds: 1.91,
			BookCount:   2,
			Report:      analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
			StatsCues:   []string{"usage", "defense"},
			CueCount:    2,
			StoryKind:   "due_volume",
			IsPromising: false,
		},
		// Single-book promising leg: must NOT count in Stories.
		{
			GameID:      "g3",
			Season:      2026,
			WeekNum:     5,
			Result:      parlay.Won,
			DecimalOdds: 1.91,
			BookCount:   1,
			Report:      analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
			StatsCues:   []string{"red_zone", "defense"},
			CueCount:    2,
			StoryKind:   "red_zone",
			IsPromising: true,
		},
	}

	report := eval.EvaluateSlate(eval.MarketSlate{
		Games: []eval.EvaluatedGame{{Season: 2026, WeekNum: 5, Legs: legs}},
	})

	require.Len(t, report.Promising.Stories, 5)
	storyByKey := make(map[string]eval.PromisingBucketRow, 5)
	for _, row := range report.Promising.Stories {
		storyByKey[row.Key] = row
	}
	assert.Equal(t, 2, storyByKey["bounce_back"].N)
	assert.Equal(t, 1, storyByKey["bounce_back"].Games)
	assert.InDelta(t, 2.0, storyByKey["bounce_back"].LegsPerGame, 0.01)
	assert.InDelta(t, 50.0, storyByKey["bounce_back"].ActualHitPct, 0.01)
	assert.Equal(t, 1, storyByKey["due_volume"].N)
	assert.InDelta(t, 100.0, storyByKey["due_volume"].ActualHitPct, 0.01)
	assert.Equal(t, 0, storyByKey["red_zone"].N)
	assert.Equal(t, 0, storyByKey["next_man_up"].N)
	assert.Equal(t, 0, storyByKey["env_funnel"].N)
}

func TestEvaluateSlatePromisingSummaryClusteredCI(t *testing.T) {
	t.Parallel()

	// 20 distinct games, 3 legs per game = 60 legs (>= 50 samples, >= 15 games).
	// Vary win counts across games (1, 2, or 3 wins) so jackknife SE > 0.
	legs := make([]eval.EvaluatedLeg, 0, 60)
	for g := range 20 {
		gameID := string(rune('a'+g)) + "-game"
		winsInGame := 1 + (g % 3) // 1, 2, 3, 1, 2, 3...
		for i := range 3 {
			res := parlay.Lost
			if i < winsInGame {
				res = parlay.Won
			}
			legs = append(legs, eval.EvaluatedLeg{
				GameID:      gameID,
				Season:      2026,
				WeekNum:     5 + (g / 4),
				Result:      res,
				DecimalOdds: 1.91,
				BookCount:   2,
				Report:      analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
				StatsCues:   []string{"usage", "defense"},
				CueCount:    2,
				StoryKind:   "due_volume",
				IsPromising: true,
			})
		}
	}

	report := eval.EvaluateSlate(eval.MarketSlate{
		Games: []eval.EvaluatedGame{{Season: 2026, WeekNum: 5, Legs: legs}},
	})

	var due eval.PromisingBucketRow
	for _, row := range report.Promising.Stories {
		if row.Key == "due_volume" {
			due = row
			break
		}
	}
	require.True(t, due.Enough)
	assert.Equal(t, 60, due.N)
	assert.Equal(t, 20, due.Games)
	assert.InDelta(t, 3.0, due.LegsPerGame, 0.01)
	assert.Less(t, due.HitEdgeLowPct, due.HitEdgePct, "CI low should be strictly below point estimate")
	assert.Greater(t, due.HitEdgeHighPct, due.HitEdgePct, "CI high should be strictly above point estimate")
}
