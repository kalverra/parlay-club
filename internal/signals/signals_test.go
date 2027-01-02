package signals_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/market"
	"github.com/kalverra/parlay-club/internal/signals"
)

func TestOpportunityMinRelGap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		side     string
		actual   float64
		expected float64
		wantFav  bool
	}{
		{name: "over 9.9% gap not favorable", side: "OVER", actual: 90.1, expected: 100.0, wantFav: false},
		{name: "over 10.0% gap favorable", side: "OVER", actual: 90.0, expected: 100.0, wantFav: true},
		{name: "over 15% gap favorable", side: "OVER", actual: 85.0, expected: 100.0, wantFav: true},
		{name: "over negative gap not favorable", side: "OVER", actual: 110.0, expected: 100.0, wantFav: false},
		{name: "under 9.9% gap not favorable", side: "UNDER", actual: 109.9, expected: 100.0, wantFav: false},
		{name: "under 10.0% gap favorable", side: "UNDER", actual: 110.0, expected: 100.0, wantFav: true},
		{name: "under 15% gap favorable", side: "UNDER", actual: 115.0, expected: 100.0, wantFav: true},
		{name: "under negative gap not favorable", side: "UNDER", actual: 85.0, expected: 100.0, wantFav: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			stats := analyzer.PlayerStats{
				EWMA: &analyzer.PlayerEWMAUsage{
					GamesPlayed: 3,
					RecYds:      tc.actual,
					ExpRecYds:   tc.expected,
				},
			}
			got, ok := signals.Opportunity(market.RecYds, tc.side, stats)
			require.True(t, ok)
			assert.Equal(t, tc.wantFav, got.Favorable)
		})
	}

	// Tiny TD deltas (e.g. 0.01 vs 0.03) must not fire as favorable usage.
	tinyTD := analyzer.PlayerStats{
		EWMA: &analyzer.PlayerEWMAUsage{
			GamesPlayed: 4,
			RushTDs:     0.01,
			ExpRushTDs:  0.03,
		},
	}
	tdGot, ok := signals.Opportunity(market.AnytimeTD, "YES", tinyTD)
	require.True(t, ok)
	assert.False(t, tdGot.Favorable, "tiny TD gap must not round to USAGE 0->0")

	realTD := analyzer.PlayerStats{
		EWMA: &analyzer.PlayerEWMAUsage{
			GamesPlayed: 4,
			RushTDs:     0.3,
			ExpRushTDs:  0.6,
		},
	}
	realTDGot, ok := signals.Opportunity(market.AnytimeTD, "YES", realTD)
	require.True(t, ok)
	assert.True(t, realTDGot.Favorable)
}

func TestIsHotL5(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		l5   signals.L5Signal
		want bool
	}{
		{name: "3 of 5 not hot", l5: signals.L5Signal{Total: 5, Hits: 3}, want: false},
		{name: "4 of 5 is hot", l5: signals.L5Signal{Total: 5, Hits: 4}, want: true},
		{name: "5 of 5 is hot", l5: signals.L5Signal{Total: 5, Hits: 5}, want: true},
		{name: "4 of 4 not hot", l5: signals.L5Signal{Total: 4, Hits: 4}, want: false},
		{name: "3 of 3 not hot", l5: signals.L5Signal{Total: 3, Hits: 3}, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, signals.IsHotL5(tc.l5))
		})
	}
}

func TestIsPromisingGate(t *testing.T) {
	t.Parallel()

	hotL5 := signals.L5Signal{Total: 5, Hits: 4}
	coolL5 := signals.L5Signal{Total: 5, Hits: 3}

	tests := []struct {
		name     string
		cueCount int
		ripOff   bool
		l5       signals.L5Signal
		l5OK     bool
		want     bool
	}{
		{name: "0 cues rejected", cueCount: 0, want: false},
		{name: "1 cue rejected", cueCount: 1, want: false},
		{name: "2 cues accepted without l5", cueCount: 2, want: true},
		{name: "3 cues accepted with cool l5", cueCount: 3, l5: coolL5, l5OK: true, want: true},
		{name: "2 cues rejected when rip off", cueCount: 2, ripOff: true, want: false},
		{name: "2 cues rejected on hot l5", cueCount: 2, l5: hotL5, l5OK: true, want: false},
		{name: "3 cues rejected on hot l5", cueCount: 3, l5: hotL5, l5OK: true, want: false},
		{name: "hot l5 ignored when l5OK false", cueCount: 2, l5: hotL5, l5OK: false, want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, signals.IsPromisingGate(tc.cueCount, tc.ripOff, tc.l5, tc.l5OK))
		})
	}
}

func TestIsColdL5(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		l5   signals.L5Signal
		want bool
	}{
		{name: "0 of 5 cold", l5: signals.L5Signal{Total: 5, Hits: 0}, want: true},
		{name: "1 of 5 cold", l5: signals.L5Signal{Total: 5, Hits: 1}, want: true},
		{name: "1 of 3 cold", l5: signals.L5Signal{Total: 3, Hits: 1}, want: true},
		{name: "2 of 5 not cold", l5: signals.L5Signal{Total: 5, Hits: 2}, want: false},
		{name: "0 of 2 too thin", l5: signals.L5Signal{Total: 2, Hits: 0}, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, signals.IsColdL5(tc.l5))
		})
	}
}

func TestGameEnvironment(t *testing.T) {
	t.Parallel()

	fastGame := analyzer.Game{
		Home:    "BUF",
		Away:    "MIA",
		HomeEPA: &analyzer.TeamDefenseProfile{PassRateRank: 6, PlaysPerGameRank: 8},
		AwayEPA: &analyzer.TeamDefenseProfile{PlaysPerGameRank: 5},
	}
	windyGame := analyzer.Game{
		Home:    "BUF",
		Away:    "MIA",
		Indoor:  false,
		Weather: &analyzer.Weather{WindMPH: 18},
	}
	indoorWindy := analyzer.Game{
		Home:    "DET",
		Away:    "MIN",
		Indoor:  true,
		Weather: &analyzer.Weather{WindMPH: 22},
	}

	env, ok := signals.GameEnvironment(market.RecYds, "BUF", "OVER", fastGame)
	require.True(t, ok)
	assert.Equal(t, "pass_rate", env.Kind)
	assert.Equal(t, "Pass #6", env.Label)

	env, ok = signals.GameEnvironment(market.RushYds, "BUF", "OVER", fastGame)
	require.True(t, ok)
	assert.Equal(t, "pace", env.Kind)
	assert.Equal(t, "Pace #8", env.Label)

	env, ok = signals.GameEnvironment(market.Total, "BUF", "OVER", fastGame)
	require.True(t, ok)
	assert.Equal(t, "pace", env.Kind)

	env, ok = signals.GameEnvironment(market.PassYds, "BUF", "UNDER", windyGame)
	require.True(t, ok)
	assert.Equal(t, "weather", env.Kind)
	assert.Equal(t, "18 mph", env.Label)

	_, ok = signals.GameEnvironment(market.PassYds, "DET", "UNDER", indoorWindy)
	assert.False(t, ok, "indoor game ignores wind")
}

func TestRedZoneRole(t *testing.T) {
	t.Parallel()

	highRZ := analyzer.PlayerStats{EWMA: &analyzer.PlayerEWMAUsage{GamesPlayed: 4, RZOpps: 2.1}}
	lowRZ := analyzer.PlayerStats{EWMA: &analyzer.PlayerEWMAUsage{GamesPlayed: 4, RZOpps: 0.8}}

	rz, ok := signals.RedZoneRole(market.AnytimeTD, "YES", highRZ)
	require.True(t, ok)
	assert.InDelta(t, 2.1, rz.RZOpps, 1e-9)

	_, ok = signals.RedZoneRole(market.AnytimeTD, "YES", lowRZ)
	assert.False(t, ok)

	_, ok = signals.RedZoneRole(market.RecYds, "OVER", highRZ)
	assert.False(t, ok, "non-TD market should not trigger red-zone cue")

	_, ok = signals.RedZoneRole(market.RushTDs, "UNDER", highRZ)
	assert.False(t, ok, "UNDER never gets red-zone cue")
}

func TestClassifyStoryPriorityAndScore(t *testing.T) {
	t.Parallel()

	cold := signals.L5Signal{Total: 5, Hits: 1}
	neutral := signals.L5Signal{Total: 5, Hits: 3}

	bounce := signals.ClassifyStory(2, cold, true, true, false, false, false, false)
	assert.Equal(t, signals.StoryBounceBack, bounce.Kind)
	assert.Equal(t, "Bounce-back", bounce.Label)

	nextMan := signals.ClassifyStory(2, neutral, true, false, true, true, false, false)
	assert.Equal(t, signals.StoryNextManUp, nextMan.Kind)
	assert.Greater(t, bounce.Score, nextMan.Score)

	due := signals.ClassifyStory(2, neutral, true, true, true, false, false, false)
	assert.Equal(t, signals.StoryDueVolume, due.Kind)
	assert.Greater(t, nextMan.Score, due.Score)

	rz := signals.ClassifyStory(2, neutral, true, false, false, false, false, true)
	assert.Equal(t, signals.StoryRedZone, rz.Kind)

	env := signals.ClassifyStory(2, neutral, true, false, false, false, true, false)
	assert.Equal(t, signals.StoryEnvFunnel, env.Kind)

	rich := signals.ClassifyStory(4, neutral, true, true, true, false, true, false)
	assert.Greater(t, rich.Score, due.Score, "more cues boost score")
}

func TestClassifyStoryForSideUsesUnderLabels(t *testing.T) {
	t.Parallel()

	cold := signals.L5Signal{Total: 5, Hits: 1}
	neutral := signals.L5Signal{Total: 5, Hits: 3}

	cases := []struct {
		name      string
		side      string
		l5        signals.L5Signal
		hasOpp    bool
		hasDef    bool
		wantKind  signals.StoryKind
		wantLabel string
	}{
		{
			name: "over cold L5 with opp is Bounce-back", side: "OVER",
			l5: cold, hasOpp: true, wantKind: signals.StoryBounceBack, wantLabel: "Bounce-back",
		},
		{
			name: "under cold L5 with opp is Cool-off", side: "UNDER",
			l5: cold, hasOpp: true, wantKind: signals.StoryCoolOff, wantLabel: "Cool-off",
		},
		{
			name: "over opp+def is Due for volume", side: "OVER",
			l5: neutral, hasOpp: true, hasDef: true, wantKind: signals.StoryDueVolume, wantLabel: "Due for volume",
		},
		{
			name: "under opp+def is Tough spot", side: "UNDER",
			l5: neutral, hasOpp: true, hasDef: true, wantKind: signals.StoryToughSpot, wantLabel: "Tough spot",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := signals.ClassifyStoryForSide(tc.side, 2, tc.l5, true, tc.hasOpp, tc.hasDef, false, false, false)
			assert.Equal(t, tc.wantKind, got.Kind)
			assert.Equal(t, tc.wantLabel, got.Label)
			assert.Equal(t, tc.wantKind, signals.ParseStoryKind(string(tc.wantKind)))
			assert.Equal(t, tc.wantLabel, signals.StoryLabel(tc.wantKind))
		})
	}

	// EvaluatePromising qualifies an UNDER Cool-off leg (1 cue + cold L5) with Cool-off story.
	toughDefGame := analyzer.Game{
		ID:      "g1",
		Home:    "BUF",
		Away:    "MIA",
		AwayEPA: &analyzer.TeamDefenseProfile{DefPassEPAAllowedRank: 5},
	}
	hotOverStats := analyzer.PlayerStats{
		Games: map[string][]float64{"REC_YDS": {80, 75, 70, 65, 35}}, // 1/5 UNDER hits (ran hot OVER 4/5)
	}
	ev := signals.EvaluatePromising(signals.LegInput{
		Market: "REC_YDS", Team: "BUF", Side: "UNDER", Position: "WR",
		PlayerName: "Khalil Shakir", Line: new(50.5),
	}, toughDefGame, hotOverStats, false)
	assert.True(t, ev.Promising, "Cool-off qualifies on 1 cue + cold UNDER L5")
	assert.Equal(t, signals.StoryCoolOff, ev.Story.Kind)
	assert.Equal(t, "Cool-off", ev.Story.Label)
}

func TestOpportunityMinAbsGaps(t *testing.T) {
	t.Parallel()

	assert.InDelta(t, 4.0, signals.MinOpportunityYdsGap, 1e-9)
	assert.InDelta(t, 0.15, signals.MinOpportunityTDGap, 1e-9)
	assert.InDelta(t, 0.4, signals.MinOpportunityRecGap, 1e-9)

	// Yards gap >= 10% but < 4.0 yds/g must not fire.
	lowYds := analyzer.PlayerStats{
		EWMA: &analyzer.PlayerEWMAUsage{
			GamesPlayed: 4,
			RecYds:      27.0,
			ExpRecYds:   30.5, // 3.5 gap, 11.5% rel
		},
	}
	got, ok := signals.Opportunity(market.RecYds, "OVER", lowYds)
	require.True(t, ok)
	assert.False(t, got.Favorable)

	// Receptions gap >= 10% and >= 0.4 rec/g fires; < 0.4 does not.
	lowRec := analyzer.PlayerStats{
		EWMA: &analyzer.PlayerEWMAUsage{
			GamesPlayed:   4,
			Receptions:    2.0,
			ExpReceptions: 2.3, // 0.3 gap, 13% rel
		},
	}
	recGot, ok := signals.Opportunity(market.Receptions, "OVER", lowRec)
	require.True(t, ok)
	assert.False(t, recGot.Favorable)

	goodRec := analyzer.PlayerStats{
		EWMA: &analyzer.PlayerEWMAUsage{
			GamesPlayed:   4,
			Receptions:    2.0,
			ExpReceptions: 2.5, // 0.5 gap, 20% rel
		},
	}
	recGot, ok = signals.Opportunity(market.Receptions, "OVER", goodRec)
	require.True(t, ok)
	assert.True(t, recGot.Favorable)
}

func TestEvaluatePromisingSinglePassAndOrder(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []signals.StoryKind{
		signals.StoryBounceBack,
		signals.StoryCoolOff,
		signals.StoryNextManUp,
		signals.StoryDueVolume,
		signals.StoryToughSpot,
		signals.StoryRedZone,
		signals.StoryEnvFunnel,
	}, signals.StoryOrder)

	// Early return for empty or OTHER market.
	assert.Equal(t, signals.PromisingEval{}, signals.EvaluatePromising(
		signals.LegInput{Market: ""}, analyzer.Game{}, analyzer.PlayerStats{}, false,
	))
	assert.Equal(t, signals.PromisingEval{}, signals.EvaluatePromising(
		signals.LegInput{Market: market.Other}, analyzer.Game{}, analyzer.PlayerStats{}, false,
	))

	// All 6 cues in fixed order on a TD prop.
	fullGame := analyzer.Game{
		ID:      "g1",
		Home:    "BUF",
		Away:    "MIA",
		HomeEPA: &analyzer.TeamDefenseProfile{PlaysPerGameRank: 5},
		AwayEPA: &analyzer.TeamDefenseProfile{DefRushEPAAllowedRank: 26},
		Injuries: map[string][]analyzer.Injury{
			"BUF": {{AthleteID: "rb-out", FullName: "Backup RB", Position: "RB", Status: "Out"}},
		},
	}
	fullStats := analyzer.PlayerStats{
		Games: map[string][]float64{market.RushTDs: {1, 1, 0, 1, 0}},
		EWMA: &analyzer.PlayerEWMAUsage{
			GamesPlayed: 5,
			RushTDs:     0.2,
			ExpRushTDs:  0.8,
			RZOpps:      2.5,
		},
	}
	in := signals.LegInput{
		Market:     market.RushTDs,
		Team:       "BUF",
		Side:       "OVER",
		Position:   "RB",
		PlayerID:   "rb-1",
		PlayerName: "James Cook",
		Line:       new(0.5),
	}
	ev := signals.EvaluatePromising(in, fullGame, fullStats, false)
	require.True(t, ev.L5OK)
	assert.Equal(t, 3, ev.L5.Hits)
	assert.True(t, ev.Promising)
	var kinds []signals.CueKind
	for _, cue := range ev.Cues {
		kinds = append(kinds, cue.Kind)
	}
	assert.Equal(t, []signals.CueKind{
		signals.CueLastFive,
		signals.CueUsage,
		signals.CueDefense,
		signals.CueVacated,
		signals.CueGameEnv,
		signals.CueRedZone,
	}, kinds)
	assert.Equal(t, signals.StoryNextManUp, ev.Story.Kind)

	// Rip Off vetoes even with all 6 cues.
	ripOffEv := signals.EvaluatePromising(in, fullGame, fullStats, true)
	assert.False(t, ripOffEv.Promising)
	assert.Len(t, ripOffEv.Cues, 6)

	// Cold L5 + 1 defense cue qualifies as Bounce-back unless Rip Off.
	coldGame := analyzer.Game{
		ID:      "g2",
		Home:    "BUF",
		Away:    "MIA",
		AwayEPA: &analyzer.TeamDefenseProfile{DefPassEPAAllowedRank: 25},
	}
	coldStats := analyzer.PlayerStats{
		Games: map[string][]float64{market.RecYds: {60, 40, 35, 30, 25}},
	}
	coldIn := signals.LegInput{
		Market:     market.RecYds,
		Team:       "BUF",
		Side:       "OVER",
		Position:   "WR",
		PlayerName: "Khalil Shakir",
		Line:       new(50.5),
	}
	bounce := signals.EvaluatePromising(coldIn, coldGame, coldStats, false)
	assert.Len(t, bounce.Cues, 1)
	assert.Equal(t, signals.StoryBounceBack, bounce.Story.Kind)
	assert.True(t, bounce.Promising)

	bounceRipOff := signals.EvaluatePromising(coldIn, coldGame, coldStats, true)
	assert.False(t, bounceRipOff.Promising)

	// Hot L5 (4/5) vetoes 2+ cues.
	hotStats := analyzer.PlayerStats{
		Games: map[string][]float64{market.RecYds: {60, 55, 52, 51, 38}},
	}
	hot := signals.EvaluatePromising(coldIn, coldGame, hotStats, false)
	assert.Len(t, hot.Cues, 2)
	assert.False(t, hot.Promising)
}

func TestIsQualifyingCue(t *testing.T) {
	t.Parallel()

	tests := []struct {
		kind signals.CueKind
		want bool
	}{
		{signals.CueUsage, true},
		{signals.CueDefense, true},
		{signals.CueVacated, true},
		{signals.CueRedZone, true},
		{signals.CueLastFive, false},
		{signals.CueGameEnv, false},
		{signals.CueSeparation, false},
		{signals.CueRevenge, false},
	}

	for _, tc := range tests {
		t.Run(string(tc.kind), func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, signals.IsQualifyingCue(tc.kind))
		})
	}
}

func TestSeparation(t *testing.T) {
	t.Parallel()

	highSep := analyzer.PlayerStats{AvgSeparation: 3.4, SeparationGames: 4}
	lowSep := analyzer.PlayerStats{AvgSeparation: 2.9, SeparationGames: 4}
	thinSep := analyzer.PlayerStats{AvgSeparation: 3.8, SeparationGames: 2}

	tests := []struct {
		name   string
		market string
		side   string
		stats  analyzer.PlayerStats
		wantOK bool
	}{
		{
			name:   "rec yds over clears threshold",
			market: market.RecYds,
			side:   "OVER",
			stats:  highSep,
			wantOK: true,
		},
		{
			name:   "receptions over clears threshold",
			market: market.Receptions,
			side:   "OVER",
			stats:  highSep,
			wantOK: true,
		},
		{
			name:   "rec tds over clears threshold",
			market: market.RecTDs,
			side:   "OVER",
			stats:  highSep,
			wantOK: true,
		},
		{name: "under never qualifies", market: market.RecYds, side: "UNDER", stats: highSep, wantOK: false},
		{name: "below 3.2 threshold", market: market.RecYds, side: "OVER", stats: lowSep, wantOK: false},
		{name: "fewer than 3 games", market: market.RecYds, side: "OVER", stats: thinSep, wantOK: false},
		{name: "non-receiving market", market: market.RushYds, side: "OVER", stats: highSep, wantOK: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := signals.Separation(tc.market, tc.side, tc.stats)
			assert.Equal(t, tc.wantOK, ok)
			if ok {
				assert.InDelta(t, tc.stats.AvgSeparation, got.AvgYards, 0.001)
			}
		})
	}
}

func TestRevenge(t *testing.T) {
	t.Parallel()

	game := analyzer.Game{Home: "BUF", Away: "MIA"}
	stats := analyzer.PlayerStats{
		FormerTeams: map[string]int{"MIA": 12, "NYJ": 2, "BUF": 8},
	}

	tests := []struct {
		name   string
		market string
		team   string
		side   string
		wantOK bool
	}{
		{name: "rec yds over vs former team", market: market.RecYds, team: "BUF", side: "OVER", wantOK: true},
		{name: "anytime td yes vs former team", market: market.AnytimeTD, team: "BUF", side: "YES", wantOK: true},
		{name: "under never qualifies", market: market.RecYds, team: "BUF", side: "UNDER", wantOK: false},
		{name: "team market ignored", market: market.Spread, team: "BUF", side: "TEAM", wantOK: false},
		{name: "too few games with opponent", market: market.RecYds, team: "BUF", side: "OVER", wantOK: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := signals.Revenge(tc.market, tc.team, tc.side, game, stats)
			assert.Equal(t, tc.wantOK, ok)
			if ok {
				assert.Equal(t, "MIA", got.Opponent)
				assert.Equal(t, 12, got.PriorGames)
			}
		})
	}

	// Fewer than 3 prior games against opponent does not qualify.
	nyjGame := analyzer.Game{Home: "BUF", Away: "NYJ"}
	_, ok := signals.Revenge(market.RecYds, "BUF", "OVER", nyjGame, stats)
	assert.False(t, ok)
}

func TestEvaluatePromisingQualifyingGateAndFlavorCues(t *testing.T) {
	t.Parallel()

	game := analyzer.Game{
		ID:      "g1",
		Home:    "BUF",
		Away:    "MIA",
		HomeEPA: &analyzer.TeamDefenseProfile{PassRateRank: 4, PlaysPerGameRank: 5},
		AwayEPA: &analyzer.TeamDefenseProfile{DefPassEPAAllowedRank: 28},
	}
	in := signals.LegInput{
		Market:     market.RecYds,
		Team:       "BUF",
		Side:       "OVER",
		Position:   "WR",
		PlayerName: "Khalil Shakir",
		Line:       new(50.5),
	}

	// L5 + GameEnv + Defense + Separation + Revenge = 5 cues, but only 1 qualifying cue (Defense):
	// must NOT qualify for Promising Picks.
	oneQualStats := analyzer.PlayerStats{
		Games:           map[string][]float64{market.RecYds: {60, 55, 52, 40, 38}}, // 3/5 favorable L5
		AvgSeparation:   3.5,
		SeparationGames: 4,
		FormerTeams:     map[string]int{"MIA": 10},
	}
	ev := signals.EvaluatePromising(in, game, oneQualStats, false)
	assert.False(
		t,
		ev.Promising,
		"context-only cues (L5, GameEnv, Separation, Revenge) must not satisfy the 2-cue gate",
	)
	var kinds []signals.CueKind
	for _, c := range ev.Cues {
		kinds = append(kinds, c.Kind)
	}
	assert.Contains(t, kinds, signals.CueSeparation)
	assert.Contains(t, kinds, signals.CueRevenge)

	// Adding Usage gives 2 qualifying cues (Usage + Defense): now qualifies and carries flavor chips.
	twoQualStats := oneQualStats
	twoQualStats.EWMA = &analyzer.PlayerEWMAUsage{
		GamesPlayed: 5,
		RecYds:      48,
		ExpRecYds:   64,
	}
	ev2 := signals.EvaluatePromising(in, game, twoQualStats, false)
	assert.True(t, ev2.Promising)
	assert.Equal(t, signals.StoryDueVolume, ev2.Story.Kind)
}
