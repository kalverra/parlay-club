package research

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
)

func TestBuildLineStoryPlayerProp(t *testing.T) {
	t.Parallel()

	temp := 54.0
	wind := 15.0
	game := db.Game{
		ID:       "game-1",
		HomeTeam: "CIN",
		AwayTeam: "BAL",
		TempF:    &temp,
		WindMPH:  &wind,
	}
	line := 64.5
	median := 68.0
	bet := board.Row{
		GameID:     game.ID,
		Market:     "REC_YDS",
		Team:       "CIN",
		Side:       "OVER",
		PlayerID:   "4362628",
		PlayerName: "Ja'Marr Chase",
		Position:   "WR",
		Line:       &line,
	}
	player := &PlayerReport{
		Name:             "Ja'Marr Chase",
		Team:             "CIN",
		Position:         "WR",
		ActiveMarketName: "Rec Yds",
		ComparisonLine:   &line,
		L5Median:         &median,
		L5Hits:           4,
		L5Total:          5,
		OppPosRank:       29,
	}
	analyzed := analyzer.Game{
		ID:   game.ID,
		Home: "CIN",
		Away: "BAL",
		AwayEPA: &analyzer.TeamDefenseProfile{
			DefPassEPAAllowedRank: 29,
			DefOverallEPARank:     27,
		},
		Injuries: map[string][]analyzer.Injury{
			"CIN": {
				{AthleteID: "4239993", FullName: "Tee Higgins", Position: "WR", Status: "Out"},
			},
		},
	}
	signals := analyzer.PlayerStats{
		Position: "WR",
		Usage: &analyzer.PlayerUsage{
			Last3SnapAvg:     0.92,
			Last3TargetShare: 0.31,
		},
	}

	story := BuildLineStory(game, bet, player, nil, analyzed, signals)
	assert.Equal(t,
		"Line sits near a 68 L5 median against a #29 pass defense with Tee Higgins out.",
		story.Thesis,
	)
	require.Len(t, story.Drivers, 5)
	assert.Equal(t, "Last-5 median", story.Drivers[0].Label)
	assert.Equal(t, "68 vs. 64.5", story.Drivers[0].Value)
	assert.Contains(t, story.Drivers[0].Detail, "4/5 over in L5")
	assert.Equal(t, "Role & usage", story.Drivers[1].Label)
	assert.Contains(t, story.Drivers[1].Value, "92% snaps")
	assert.Contains(t, story.Drivers[1].Value, "31.0% target share")
	assert.Contains(t, story.Drivers[1].Detail, "Tee Higgins (WR) out.")
	assert.Equal(t, "Injury report", story.Drivers[2].Label)
	assert.Equal(t, "No designation", story.Drivers[2].Value)
	assert.Equal(t, "Matchup rank", story.Drivers[3].Label)
	assert.Equal(t, "vs WR #29", story.Drivers[3].Value)
	assert.Equal(t, "Weather", story.Drivers[4].Label)
	assert.Contains(t, story.Drivers[4].Value, "15 mph wind")
}

func TestBuildLineStoryDropsNoDesignationPastFiveDrivers(t *testing.T) {
	t.Parallel()

	temp := 54.0
	wind := 15.0
	game := db.Game{
		ID:       "game-cap",
		HomeTeam: "CIN",
		AwayTeam: "BAL",
		TempF:    &temp,
		WindMPH:  &wind,
	}
	line := 64.5
	median := 68.0
	bet := board.Row{
		GameID:     game.ID,
		Market:     "REC_YDS",
		Team:       "CIN",
		Side:       "OVER",
		PlayerID:   "4362628",
		PlayerName: "Ja'Marr Chase",
		Position:   "WR",
		Line:       &line,
	}
	player := &PlayerReport{
		Name:             "Ja'Marr Chase",
		Team:             "CIN",
		Position:         "WR",
		ActiveMarketName: "Rec Yds",
		ComparisonLine:   &line,
		L5Median:         &median,
		L5Hits:           4,
		L5Total:          5,
		OppPosRank:       29,
	}
	signals := analyzer.PlayerStats{
		Position: "WR",
		Usage: &analyzer.PlayerUsage{
			Last3SnapAvg:     0.92,
			Last3TargetShare: 0.31,
		},
		EWMA: &analyzer.PlayerEWMAUsage{
			GamesPlayed: 4,
			RecYds:      84,
			ExpRecYds:   69,
		},
	}

	story := BuildLineStory(game, bet, player, nil, analyzer.Game{}, signals)
	require.Len(t, story.Drivers, 5)
	for _, d := range story.Drivers {
		assert.NotEqual(t, "Injury report", d.Label)
	}
}

func TestBuildLineStoryGameLine(t *testing.T) {
	t.Parallel()

	game := db.Game{
		ID:       "game-2",
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Indoor:   true,
	}
	line := -3.5
	bet := board.Row{
		GameID: game.ID,
		Market: "SPREAD",
		Team:   "BUF",
		Side:   "TEAM",
		Line:   &line,
	}
	team := &TeamBetContext{
		BetTeam: "BUF",
		Teams: []TeamEPAContext{
			{Team: "MIA", HasEPA: true, OffPass: "#8", OffRush: "#14", DefOverall: "#29"},
			{Team: "BUF", HasEPA: true, OffPass: "#3", OffRush: "#7", DefOverall: "#6"},
		},
		Injuries: []TeamInjuries{
			{
				Abbreviation: "BUF",
				Injuries: []Injury{
					{FullName: "Josh Allen", Status: "Questionable"},
				},
			},
		},
	}
	analyzed := analyzer.Game{
		ID:   game.ID,
		Home: "BUF",
		Away: "MIA",
		AwayEPA: &analyzer.TeamDefenseProfile{
			DefPassEPAAllowedRank: 26,
			DefRushEPAAllowedRank: 28,
			DefOverallEPARank:     29,
		},
	}

	story := BuildLineStory(game, bet, nil, team, analyzed, analyzer.PlayerStats{})
	assert.Equal(t,
		"Line pairs BUF (#3 pass / #7 rush off) against MIA #29 defense.",
		story.Thesis,
	)
	require.Len(t, story.Drivers, 4)
	assert.Equal(t, "Team offense", story.Drivers[0].Label)
	assert.Equal(t, "Pass #3 · Rush #7", story.Drivers[0].Value)
	assert.Equal(t, DriverTonePositive, story.Drivers[0].Tone)
	assert.Equal(t, "Injury report", story.Drivers[1].Label)
	assert.Contains(t, story.Drivers[1].Value, "Josh Allen (BUF Questionable)")
	assert.Equal(t, DriverToneWarning, story.Drivers[1].Tone)
	assert.Equal(t, "Matchup rank", story.Drivers[2].Label)
	assert.Equal(t, "MIA defense #29", story.Drivers[2].Value)
	assert.Equal(t, "Weather", story.Drivers[3].Label)
	assert.Equal(t, "Indoor", story.Drivers[3].Value)
}

func TestBuildLineStoryPlayerUsageOnlyThesis(t *testing.T) {
	t.Parallel()

	game := db.Game{
		ID:       "game-usage-only",
		HomeTeam: "CIN",
		AwayTeam: "BAL",
		Indoor:   true,
	}
	line := 64.5
	bet := board.Row{
		GameID:     game.ID,
		Market:     "REC_YDS",
		Team:       "CIN",
		PlayerID:   "p1",
		PlayerName: "Ja'Marr Chase",
		Side:       "OVER",
		Line:       &line,
	}
	player := &PlayerReport{
		Position: "WR",
		Team:     "CIN",
	}
	signals := analyzer.PlayerStats{
		Usage: &analyzer.PlayerUsage{
			Last3SnapAvg:     0.92,
			Last3TargetShare: 0.31,
		},
	}

	story := BuildLineStory(game, bet, player, nil, analyzer.Game{}, signals)
	assert.Equal(t, "Line reflects 92% snaps.", story.Thesis)
}

func TestBuildPropBarFavorabilityAndMissing(t *testing.T) {
	t.Parallel()

	line := 64.5
	median := 72.0
	assert.Nil(t, BuildPropBar(board.Row{Side: "OVER"}, nil))
	assert.Nil(t, BuildPropBar(board.Row{Side: "OVER"}, &PlayerReport{L5Median: &median}))

	overBar := BuildPropBar(board.Row{Side: "OVER"}, &PlayerReport{
		L5Median:       &median,
		ComparisonLine: &line,
		L5Hits:         4,
		L5Total:        5,
	})
	require.NotNil(t, overBar)
	assert.True(t, overBar.Favorable)
	assert.Equal(t, "4/5", overBar.HitRate)
	assert.Greater(t, overBar.MedianPct, overBar.LinePct)

	underBar := BuildPropBar(board.Row{Side: "UNDER"}, &PlayerReport{
		L5Median:       &median,
		ComparisonLine: &line,
	})
	require.NotNil(t, underBar)
	assert.False(t, underBar.Favorable)
}

func TestLineContextSignalVsNoise(t *testing.T) {
	t.Parallel()

	const (
		hotYardCopy  = "Running above expected opportunity—recent box scores ran hot."
		coldYardCopy = "Trailing expected opportunity—volume sits ahead of recent box scores."
		evenYardCopy = "Tracking expected opportunity closely."
		hotTDCopy    = "Scoring above expected TD rate—short-term touchdown variance ran hot."
		coldTDCopy   = "Scoring below expected TD rate—red-zone volume sits ahead of box scores."
		evenTDCopy   = "Tracking expected TD opportunity closely."
	)

	cases := []struct {
		name       string
		market     string
		ewma       *analyzer.PlayerEWMAUsage
		wantOK     bool
		wantValue  string
		wantDetail string
	}{
		{name: "nil EWMA fails soft", market: "REC_YDS", ewma: nil, wantOK: false},
		{
			name:   "fewer than 3 games fails soft",
			market: "REC_YDS",
			ewma:   &analyzer.PlayerEWMAUsage{GamesPlayed: 2, RecYds: 90, ExpRecYds: 60},
			wantOK: false,
		},
		{
			name:   "zero expected yards fails soft",
			market: "REC_YDS",
			ewma:   &analyzer.PlayerEWMAUsage{GamesPlayed: 4, RecYds: 55, ExpRecYds: 0},
			wantOK: false,
		},
		{
			name:   "zero combined expected rush+rec yards fails soft",
			market: "RUSH_REC_YDS",
			ewma:   &analyzer.PlayerEWMAUsage{GamesPlayed: 4, RushYds: 60, RecYds: 25},
			wantOK: false,
		},
		{
			name:   "zero expected TDs fails soft",
			market: "ANYTIME_TD",
			ewma:   &analyzer.PlayerEWMAUsage{GamesPlayed: 4, RushTDs: 1.0},
			wantOK: false,
		},
		{
			name:       "PASS_YDS hot with positive CPOE",
			market:     "PASS_YDS",
			ewma:       &analyzer.PlayerEWMAUsage{GamesPlayed: 5, PassYds: 268, ExpPassYds: 220, CPOE: 3.4},
			wantOK:     true,
			wantValue:  "268 vs 220 exp yds/g · +3.4% CPOE",
			wantDetail: hotYardCopy,
		},
		{
			name:       "PASS_YDS cold with negative CPOE",
			market:     "PASS_YDS",
			ewma:       &analyzer.PlayerEWMAUsage{GamesPlayed: 5, PassYds: 190, ExpPassYds: 240, CPOE: -2.1},
			wantOK:     true,
			wantValue:  "190 vs 240 exp yds/g · -2.1% CPOE",
			wantDetail: coldYardCopy,
		},
		{
			name:       "PASS_YDS in-line without CPOE when zero",
			market:     "PASS_YDS",
			ewma:       &analyzer.PlayerEWMAUsage{GamesPlayed: 5, PassYds: 245, ExpPassYds: 240},
			wantOK:     true,
			wantValue:  "245 vs 240 exp yds/g",
			wantDetail: evenYardCopy,
		},
		{
			name:       "RUSH_YDS hot at exact threshold",
			market:     "RUSH_YDS",
			ewma:       &analyzer.PlayerEWMAUsage{GamesPlayed: 3, RushYds: 92, ExpRushYds: 80},
			wantOK:     true,
			wantValue:  "92 vs 80 exp rush yds/g",
			wantDetail: hotYardCopy,
		},
		{
			name:       "REC_YDS hot",
			market:     "REC_YDS",
			ewma:       &analyzer.PlayerEWMAUsage{GamesPlayed: 4, RecYds: 84, ExpRecYds: 69},
			wantOK:     true,
			wantValue:  "84 vs 69 exp rec yds/g",
			wantDetail: hotYardCopy,
		},
		{
			name:   "RUSH_REC_YDS cold at exact threshold",
			market: "RUSH_REC_YDS",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 4,
				RushYds:     51,
				RecYds:      34,
				ExpRushYds:  60,
				ExpRecYds:   40,
			},
			wantOK:     true,
			wantValue:  "85 vs 100 exp yds/g",
			wantDetail: coldYardCopy,
		},
		{
			name:       "RECEPTIONS in-line",
			market:     "RECEPTIONS",
			ewma:       &analyzer.PlayerEWMAUsage{GamesPlayed: 4, Receptions: 6.2, ExpReceptions: 5.8},
			wantOK:     true,
			wantValue:  "6.2 vs 5.8 exp rec/g",
			wantDetail: evenYardCopy,
		},
		{
			name:       "PASS_TDS hot with CPOE",
			market:     "PASS_TDS",
			ewma:       &analyzer.PlayerEWMAUsage{GamesPlayed: 5, PassTDs: 2.2, ExpPassTDs: 1.5, CPOE: 4.0},
			wantOK:     true,
			wantValue:  "2.2 vs 1.5 exp TD/g · +4.0% CPOE",
			wantDetail: hotTDCopy,
		},
		{
			name:       "PASS_TDS cold without CPOE when zero",
			market:     "PASS_TDS",
			ewma:       &analyzer.PlayerEWMAUsage{GamesPlayed: 5, PassTDs: 1.0, ExpPassTDs: 1.5},
			wantOK:     true,
			wantValue:  "1.0 vs 1.5 exp TD/g",
			wantDetail: coldTDCopy,
		},
		{
			name:       "RUSH_TDS in-line",
			market:     "RUSH_TDS",
			ewma:       &analyzer.PlayerEWMAUsage{GamesPlayed: 4, RushTDs: 0.8, ExpRushTDs: 0.6},
			wantOK:     true,
			wantValue:  "0.8 vs 0.6 exp TD/g",
			wantDetail: evenTDCopy,
		},
		{
			name:       "REC_TDS hot at exact threshold",
			market:     "REC_TDS",
			ewma:       &analyzer.PlayerEWMAUsage{GamesPlayed: 4, RecTDs: 0.85, ExpRecTDs: 0.50},
			wantOK:     true,
			wantValue:  "0.8 vs 0.5 exp TD/g",
			wantDetail: hotTDCopy,
		},
		{
			name:   "ANYTIME_TD hot combines rush and rec TDs",
			market: "ANYTIME_TD",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 5,
				RushTDs:     0.8,
				RecTDs:      0.4,
				ExpRushTDs:  0.4,
				ExpRecTDs:   0.2,
			},
			wantOK:     true,
			wantValue:  "1.2 vs 0.6 exp TD/g",
			wantDetail: hotTDCopy,
		},
		{
			name:   "ANYTIME_TD cold",
			market: "ANYTIME_TD",
			ewma: &analyzer.PlayerEWMAUsage{
				GamesPlayed: 5,
				RushTDs:     0.1,
				RecTDs:      0.1,
				ExpRushTDs:  0.4,
				ExpRecTDs:   0.2,
			},
			wantOK:     true,
			wantValue:  "0.2 vs 0.6 exp TD/g",
			wantDetail: coldTDCopy,
		},
		{
			name:   "unsupported KICKER_PTS omitted",
			market: "KICKER_PTS",
			ewma:   &analyzer.PlayerEWMAUsage{GamesPlayed: 5, RecYds: 80, ExpRecYds: 60},
			wantOK: false,
		},
		{
			name:   "unsupported SACKS omitted",
			market: "SACKS",
			ewma:   &analyzer.PlayerEWMAUsage{GamesPlayed: 5, PassYds: 250, ExpPassYds: 220},
			wantOK: false,
		},
		{
			name:   "unsupported SPREAD omitted",
			market: "SPREAD",
			ewma:   &analyzer.PlayerEWMAUsage{GamesPlayed: 5, PassYds: 250, ExpPassYds: 220},
			wantOK: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := lineContextSignalVsNoise(board.Row{Market: tc.market}, analyzer.PlayerStats{EWMA: tc.ewma})
			assert.Equal(t, tc.wantOK, ok)
			if !tc.wantOK {
				assert.Equal(t, Driver{}, got)
				return
			}
			assert.Equal(t, "Signal vs. noise", got.Label)
			assert.Equal(t, tc.wantValue, got.Value)
			assert.Equal(t, tc.wantDetail, got.Detail)
			assert.Equal(t, DriverToneNeutral, got.Tone)
		})
	}
}

func TestBuildPassIntExpectationRequiresThreeWeeks(t *testing.T) {
	t.Parallel()

	two := []db.NFLversePlayerWeek{
		{PassInts: 1, ExpPassInts: 0.8},
		{PassInts: 0, ExpPassInts: 0.9},
		{PassInts: 2, ExpPassInts: 0},
	}
	assert.Nil(t, buildPassIntExpectation(two))

	three := append([]db.NFLversePlayerWeek{}, two...)
	three = append(three, db.NFLversePlayerWeek{PassInts: 1, ExpPassInts: 1.3})
	got := buildPassIntExpectation(three)
	require.NotNil(t, got)
	assert.Equal(t, 2, got.Actual)
	assert.InDelta(t, 3.0, got.Expected, 1e-9)
	assert.Equal(t, 3, got.Weeks)
}

func TestLineContextPassIntActualVsExpected(t *testing.T) {
	t.Parallel()

	player := &PlayerReport{
		PassIntExpectation: &PassIntExpectation{Actual: 6, Expected: 2.4, Weeks: 4},
	}
	got, ok := lineContextPassIntExpected(board.Row{Market: "PASS_INT"}, player)
	require.True(t, ok)
	assert.Equal(t, DriverKeySignalVsNoise, got.Key)
	assert.Equal(t, DriverToneNeutral, got.Tone)
	assert.Equal(t, "1.5 vs 0.6 exp INTs/g", got.Value)
	assert.Contains(t, got.Detail, "above expected")

	_, ok = lineContextPassIntExpected(board.Row{Market: "PASS_YDS"}, player)
	assert.False(t, ok, "only the PASS_INT market shows interception context")

	near, ok := lineContextPassIntExpected(board.Row{Market: "PASS_INT"}, &PlayerReport{
		PassIntExpectation: &PassIntExpectation{Actual: 3, Expected: 3.0, Weeks: 4},
	})
	require.True(t, ok)
	assert.Equal(t, "0.8 vs 0.8 exp INTs/g", near.Value)
	assert.Contains(t, near.Detail, "Tracking expected interception opportunity closely")

	_, ok = lineContextPassIntExpected(board.Row{Market: "PASS_INT"}, &PlayerReport{})
	assert.False(t, ok)
}

func TestBuildLineStoryPassIntAddsExpectedContext(t *testing.T) {
	t.Parallel()

	game := db.Game{ID: "game-int", HomeTeam: "CIN", AwayTeam: "BAL", Indoor: true}
	line := 1.5
	bet := board.Row{
		GameID: game.ID, Market: "PASS_INT", Team: "CIN", Side: "OVER",
		PlayerID: "p1", PlayerName: "Joe Burrow", Position: "QB", Line: &line,
	}
	player := &PlayerReport{
		Name: "Joe Burrow", Position: "QB", Team: "CIN",
		PassIntExpectation: &PassIntExpectation{Actual: 1, Expected: 2.8, Weeks: 4},
	}
	story := BuildLineStory(game, bet, player, nil, analyzer.Game{}, analyzer.PlayerStats{})
	var found bool
	for _, d := range story.Drivers {
		if d.Key == DriverKeySignalVsNoise {
			found = true
			assert.Equal(t, "0.2 vs 0.7 exp INTs/g", d.Value)
			assert.Contains(t, d.Detail, "below expected")
			assert.Equal(t, DriverToneNeutral, d.Tone)
		}
	}
	assert.True(t, found)
}
