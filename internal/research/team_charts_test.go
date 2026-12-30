package research_test

import (
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/research"
)

func TestTeamContextEPAMatchupsAndFormChart(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)
	now := time.Date(2026, time.November, 15, 12, 0, 0, 0, time.UTC)

	weeks := make(map[int]db.Week)
	for wk := 1; wk <= 6; wk++ {
		week, err := store.UpsertWeek(ctx, 2026, 2, wk)
		require.NoError(t, err)
		weeks[wk] = week
	}
	weekKickoff := func(wk, hour int) time.Time {
		return time.Date(2026, time.November, 15, hour, 0, 0, 0, time.UTC).
			AddDate(0, 0, -7*(6-wk))
	}
	addFinal := func(id string, wk int, home, away string, homeScore, awayScore, hour int) {
		t.Helper()
		_, err := store.UpsertGame(ctx, db.Game{
			ID:        id,
			WeekID:    weeks[wk].ID,
			HomeTeam:  home,
			AwayTeam:  away,
			Kickoff:   weekKickoff(wk, hour),
			Status:    db.GameFinal,
			HomeScore: new(homeScore),
			AwayScore: new(awayScore),
		})
		require.NoError(t, err)
	}

	// Focus team CIN games, weeks 1-5.
	addFinal("cin-w1", 1, "CIN", "CLE", 24, 17, 18)
	addFinal("cin-w2", 2, "PIT", "CIN", 27, 20, 18)
	addFinal("cin-w3", 3, "CIN", "BAL", 31, 24, 18)
	addFinal("cin-w4", 4, "LV", "CIN", 10, 17, 18)
	addFinal("cin-w5", 5, "CIN", "KC", 28, 31, 18)

	// Opponent BAL games, weeks 1-5 (week 3 shares the CIN-BAL game).
	addFinal("bal-w1", 1, "BAL", "MIA", 17, 14, 13)
	addFinal("bal-w2", 2, "BAL", "NE", 20, 10, 13)
	addFinal("bal-w4", 4, "NYJ", "BAL", 17, 24, 13)
	addFinal("bal-w5", 5, "BAL", "BUF", 14, 28, 13)

	kickoff := now.Add(2 * time.Hour)
	current, err := store.UpsertGame(ctx, db.Game{
		ID:       "current-game",
		WeekID:   weeks[6].ID,
		HomeTeam: "CIN",
		AwayTeam: "BAL",
		Kickoff:  kickoff,
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	spread := -3.5
	otherSpread := 3.5
	total := 47.5
	currentOdds := func(book, marketType, team, side string, line float64, price int) db.Odds {
		v := line
		return db.Odds{
			GameID:     current.ID,
			Book:       book,
			MarketType: marketType,
			Team:       team,
			Side:       side,
			Line:       &v,
			Price:      price,
			FetchedAt:  now,
		}
	}
	_, err = store.UpsertOdds(ctx, []db.Odds{
		currentOdds("draftkings", "SPREAD", "CIN", "TEAM", spread, -110),
		currentOdds("draftkings", "SPREAD", "BAL", "TEAM", otherSpread, -110),
		currentOdds("fanduel", "SPREAD", "CIN", "TEAM", spread, -108),
		currentOdds("fanduel", "SPREAD", "BAL", "TEAM", otherSpread, -112),
		currentOdds("draftkings", "TOTAL", "", "OVER", total, -110),
		currentOdds("draftkings", "TOTAL", "", "UNDER", total, -110),
		currentOdds("fanduel", "TOTAL", "", "OVER", total, -110),
		currentOdds("fanduel", "TOTAL", "", "UNDER", total, -110),
	})
	require.NoError(t, err)

	historical := func(gameID, marketType, team string, line float64) db.HistoricalLine {
		return db.HistoricalLine{
			GameID:     gameID,
			MarketType: marketType,
			Team:       team,
			Line:       line,
			CapturedAt: now,
		}
	}
	_, err = store.UpsertHistoricalLines(ctx, []db.HistoricalLine{
		historical("cin-w1", "SPREAD", "CIN", -4.5),
		historical("cin-w1", "TOTAL", "", 44.5),
		historical("cin-w2", "SPREAD", "CIN", 3.5),
		historical("cin-w2", "TOTAL", "", 45.5),
		historical("cin-w3", "SPREAD", "CIN", -2.5),
		historical("cin-w3", "TOTAL", "", 50.5),
		historical("cin-w4", "SPREAD", "CIN", -8.0),
		historical("cin-w4", "TOTAL", "", 41.5),
		historical("cin-w5", "SPREAD", "CIN", 1.5),
		historical("cin-w5", "TOTAL", "", 52.5),
		historical("bal-w1", "SPREAD", "BAL", -3.5),
		historical("bal-w1", "TOTAL", "", 34.5),
		historical("bal-w2", "SPREAD", "BAL", -7.0),
		historical("bal-w2", "TOTAL", "", 33.5),
		historical("cin-w3", "SPREAD", "BAL", 7.0),
		historical("bal-w4", "SPREAD", "BAL", -3.0),
		historical("bal-w4", "TOTAL", "", 43.5),
		historical("bal-w5", "SPREAD", "BAL", -2.5),
		historical("bal-w5", "TOTAL", "", 45.5),
	})
	require.NoError(t, err)

	require.NoError(t, store.RecordSync(ctx, "nflverse:season:2026", now, nil))
	_, err = store.UpsertNFLverseTeamWeeks(ctx, []db.NFLverseTeamWeek{
		{
			Season: 2026, SeasonType: 2, WeekNum: 1, Team: "CIN",
			OffPassEPA: 0.20, OffRushEPA: 0.05,
			DefPassEPAAllowed: 0.15, DefRushEPAAllowed: 0.10,
			UpdatedAt: now,
		},
		{
			Season: 2026, SeasonType: 2, WeekNum: 1, Team: "BAL",
			OffPassEPA: 0.10, OffRushEPA: 0.02,
			DefPassEPAAllowed: 0.05, DefRushEPAAllowed: 0.04,
			UpdatedAt: now,
		},
	})
	require.NoError(t, err)

	svc := research.New(store, func() time.Time { return now }, zerolog.Nop())

	spreadReport := svc.LoadBet(ctx, research.BetRequest{
		Selection: db.SelectionKey{
			GameID:     current.ID,
			MarketType: "SPREAD",
			Team:       "CIN",
			Side:       "TEAM",
		},
		HomeBook:         "FanDuel",
		IncludeFormChart: true,
	})
	require.False(t, spreadReport.Missing)
	tc := spreadReport.TeamContext
	require.NotNil(t, tc)
	require.Len(t, tc.Teams, 2)
	require.Len(t, tc.EPAMatchups, 4)

	assert.Equal(t, "away_off_pass_vs_home_def_pass", tc.EPAMatchups[0].Key)
	assert.Equal(t, "BAL", tc.EPAMatchups[0].Offense.Team)
	assert.Equal(t, 2, tc.EPAMatchups[0].Offense.Rank)
	assert.Equal(t, 97, tc.EPAMatchups[0].Offense.BarPct)
	assert.Equal(t, research.RankTierTough, tc.EPAMatchups[0].Offense.Tier)
	assert.Equal(t, "CIN", tc.EPAMatchups[0].Defense.Team)
	assert.Equal(t, 2, tc.EPAMatchups[0].Defense.Rank)
	assert.Equal(t, research.RankTierTough, tc.EPAMatchups[0].Defense.Tier)

	assert.Equal(t, "home_off_pass_vs_away_def_pass", tc.EPAMatchups[2].Key)
	assert.Equal(t, "CIN", tc.EPAMatchups[2].Offense.Team)
	assert.Equal(t, 1, tc.EPAMatchups[2].Offense.Rank)
	assert.Equal(t, 100, tc.EPAMatchups[2].Offense.BarPct)
	assert.Equal(t, "BAL", tc.EPAMatchups[2].Defense.Team)
	assert.Equal(t, 1, tc.EPAMatchups[2].Defense.Rank)

	chart := tc.FormChart
	require.NotNil(t, chart)
	assert.Equal(t, research.TeamFormModeMargin, chart.DefaultMode)
	assert.Equal(t, "Game totals", chart.TotalHeading)
	assert.Equal(t, "CIN", chart.Team)
	assert.Equal(t, "BAL", chart.Opponent)
	assert.Equal(t, "-3.5", chart.TargetLine)
	assert.True(t, chart.HasTargetLine)
	require.NotNil(t, chart.TargetLineValue)
	assert.InDelta(t, -3.5, *chart.TargetLineValue, 0.001)
	require.Len(t, chart.MarginBars, 5)
	require.Len(t, chart.TotalBars, 5)

	wantMargins := []int{7, -7, 7, 7, -3}
	wantTotals := []int{41, 47, 55, 27, 59}
	wantATSLabels := []string{"Cover", "No cover", "Cover", "No cover", "No cover"}
	wantOULabels := []string{"Under", "Over", "Over", "Under", "Over"}
	wantMarginOutcomes := []research.BarOutcome{
		research.BarOutcomeOver,
		research.BarOutcomeUnder,
		research.BarOutcomeOver,
		research.BarOutcomeOver,
		research.BarOutcomeUnder,
	}
	for i := range chart.MarginBars {
		bar := chart.MarginBars[i]
		assert.Equal(t, i+1, bar.Index)
		assert.Equal(t, wantMargins[i], bar.Margin)
		assert.Equal(t, wantTotals[i], bar.Total)
		assert.Equal(t, wantMarginOutcomes[i], bar.MarginOutcome)
		assert.Equal(t, bar.ATSOutcome, outcomeForTest(wantATSLabels[i]))
		assert.Equal(t, wantATSLabels[i], bar.ATSLabel)
		assert.Equal(t, wantOULabels[i], bar.OULabel)
		assert.Equal(t, research.BarOutcomeNeutral, bar.TotalOutcome)
		require.NotNil(t, bar.ClosingSpread)
		require.NotNil(t, bar.ClosingTotal)
		assert.Equal(t, bar.Total, chart.TotalBars[i].Total)
	}
	assert.Equal(t, 100, chart.MarginBars[0].MarginPct)
	assert.Equal(t, 43, chart.MarginBars[4].MarginPct)
	assert.Equal(t, 100, chart.TotalBars[4].TotalPct)
	assert.Equal(t, "3-2 vs -3.5 · avg +2.2", chart.MarginSummary)
	assert.Equal(t, "L5 avg 45.8", chart.TotalSummary)
	assert.Equal(t, "BAL 2-2-1 ATS L5", chart.OpponentATSSummary)

	totalReport := svc.LoadBet(ctx, research.BetRequest{
		Selection: db.SelectionKey{
			GameID:     current.ID,
			MarketType: "TOTAL",
			Side:       "OVER",
		},
		HomeBook:         "FanDuel",
		IncludeFormChart: true,
	})
	require.False(t, totalReport.Missing)
	require.NotNil(t, totalReport.TeamContext)
	totalChart := totalReport.TeamContext.FormChart
	require.NotNil(t, totalChart)
	assert.Equal(t, research.TeamFormModeTotal, totalChart.DefaultMode)
	assert.Equal(t, "Game totals", totalChart.TotalHeading)
	assert.Equal(t, "47.5", totalChart.TargetLine)
	assert.True(t, totalChart.HasTargetLine)
	require.Len(t, totalChart.TotalBars, 5)
	assert.Equal(t, []int{55, 41, 27, 42, 59}, []int{
		totalChart.TotalBars[0].Total,
		totalChart.TotalBars[1].Total,
		totalChart.TotalBars[2].Total,
		totalChart.TotalBars[3].Total,
		totalChart.TotalBars[4].Total,
	})
	assert.Equal(t, "2-3 O/U 47.5 · avg 44.8", totalChart.TotalSummary)
	assert.Equal(t, research.BarOutcomeOver, totalChart.TotalBars[0].TotalOutcome)
	assert.Equal(t, research.BarOutcomeUnder, totalChart.TotalBars[1].TotalOutcome)

	// Inline previews skip the form-chart query.
	previewReport := svc.LoadBet(ctx, research.BetRequest{
		Selection: db.SelectionKey{
			GameID:     current.ID,
			MarketType: "SPREAD",
			Team:       "CIN",
			Side:       "TEAM",
		},
		HomeBook: "FanDuel",
	})
	require.NotNil(t, previewReport.TeamContext)
	assert.Nil(t, previewReport.TeamContext.FormChart, "previews do not load the form chart")

	teamTotalLine := 23.5
	teamTotalContext, err := svc.LoadTeamContext(
		ctx, current.ID, "TEAM_TOTAL", "CIN", "OVER", &teamTotalLine, -110, true,
	)
	require.NoError(t, err)
	require.NotNil(t, teamTotalContext)
	teamTotalChart := teamTotalContext.FormChart
	require.NotNil(t, teamTotalChart)
	assert.Equal(t, research.TeamFormModeTotal, teamTotalChart.DefaultMode)
	assert.Equal(t, "Team totals", teamTotalChart.TotalHeading)
	assert.Equal(t, "23.5", teamTotalChart.TargetLine)
	assert.True(t, teamTotalChart.HasTargetLine)
	assert.Len(t, teamTotalChart.TotalBars, 5)
	assert.Equal(t, []int{24, 20, 31, 17, 28}, []int{
		teamTotalChart.TotalBars[0].Total,
		teamTotalChart.TotalBars[1].Total,
		teamTotalChart.TotalBars[2].Total,
		teamTotalChart.TotalBars[3].Total,
		teamTotalChart.TotalBars[4].Total,
	}, "team total bars plot and label the focus team's own score")
	assert.Equal(t, "3-2 O/U 23.5 · avg 24.0", teamTotalChart.TotalSummary,
		"team totals compare the focus team's own score against the line")
	assert.Equal(t, 100, teamTotalChart.TotalBars[2].TotalPct,
		"team total bar heights scale on the focus team's scores")
	assert.Equal(t, 55, teamTotalChart.TotalBars[3].TotalPct)
	assert.Equal(t, []research.BarOutcome{
		research.BarOutcomeOver,
		research.BarOutcomeUnder,
		research.BarOutcomeOver,
		research.BarOutcomeUnder,
		research.BarOutcomeOver,
	}, []research.BarOutcome{
		teamTotalChart.TotalBars[0].TotalOutcome,
		teamTotalChart.TotalBars[1].TotalOutcome,
		teamTotalChart.TotalBars[2].TotalOutcome,
		teamTotalChart.TotalBars[3].TotalOutcome,
		teamTotalChart.TotalBars[4].TotalOutcome,
	})
	assert.Nil(t, teamTotalChart.TotalBars[0].ClosingTotal,
		"cached combined game totals are dropped from team-total bars")
	assert.Equal(t, research.BarOutcomeNeutral, teamTotalChart.TotalBars[0].OUOutcome)
	assert.Empty(t, teamTotalChart.TotalBars[0].OULabel)
}

func TestTeamFormChartWeekOneFallback(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)
	now := time.Date(2026, time.September, 10, 12, 0, 0, 0, time.UTC)

	week, err := store.UpsertWeek(ctx, 2026, 2, 1)
	require.NoError(t, err)
	game, err := store.UpsertGame(ctx, db.Game{
		ID:       "week-one-game",
		WeekID:   week.ID,
		HomeTeam: "CIN",
		AwayTeam: "BAL",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	require.NoError(t, store.RecordSync(ctx, "nflverse:season:2026", now, nil))
	_, err = store.UpsertNFLverseTeamWeeks(ctx, []db.NFLverseTeamWeek{
		{
			Season: 2026, SeasonType: 2, WeekNum: 1, Team: "CIN",
			OffPassEPA: 0.20, OffRushEPA: 0.05,
			DefPassEPAAllowed: 0.15, DefRushEPAAllowed: 0.10,
			UpdatedAt: now,
		},
		{
			Season: 2026, SeasonType: 2, WeekNum: 1, Team: "BAL",
			OffPassEPA: 0.10, OffRushEPA: 0.02,
			DefPassEPAAllowed: 0.05, DefRushEPAAllowed: 0.04,
			UpdatedAt: now,
		},
	})
	require.NoError(t, err)

	svc := research.New(store, func() time.Time { return now }, zerolog.Nop())
	line := -3.5
	tc, err := svc.LoadTeamContext(ctx, game.ID, "SPREAD", "CIN", "TEAM", &line, -110, true)
	require.NoError(t, err)
	require.NotNil(t, tc)
	assert.Nil(t, tc.FormChart, "no settled history means no form chart")
	require.Len(t, tc.EPAMatchups, 4, "EPA matchup pairings still render")
	assert.True(t, tc.EPAMatchups[0].Offense.HasEPA)
}

func outcomeForTest(label string) research.BarOutcome {
	switch label {
	case "Cover":
		return research.BarOutcomeOver
	case "No cover":
		return research.BarOutcomeUnder
	case "Push":
		return research.BarOutcomePush
	default:
		return research.BarOutcomeNeutral
	}
}

func TestTeamFormOpponentATSRequiresAllLinedGames(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)
	now := time.Date(2026, time.November, 15, 12, 0, 0, 0, time.UTC)

	weeks := make(map[int]db.Week)
	for wk := 1; wk <= 4; wk++ {
		week, err := store.UpsertWeek(ctx, 2026, 2, wk)
		require.NoError(t, err)
		weeks[wk] = week
	}
	addFinal := func(id string, wk int, home, away string, homeScore, awayScore int) {
		t.Helper()
		_, err := store.UpsertGame(ctx, db.Game{
			ID:        id,
			WeekID:    weeks[wk].ID,
			HomeTeam:  home,
			AwayTeam:  away,
			Kickoff:   now.AddDate(0, 0, -7*(4-wk)),
			Status:    db.GameFinal,
			HomeScore: new(homeScore),
			AwayScore: new(awayScore),
		})
		require.NoError(t, err)
	}
	addFinal("cin-w1", 1, "CIN", "BAL", 24, 17)
	addFinal("cin-w2", 2, "CIN", "CLE", 20, 10)
	addFinal("bal-w3", 3, "BAL", "PIT", 28, 14)

	current, err := store.UpsertGame(ctx, db.Game{
		ID:       "current-game",
		WeekID:   weeks[4].ID,
		HomeTeam: "CIN",
		AwayTeam: "BAL",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)
	_, err = store.UpsertHistoricalLines(ctx, []db.HistoricalLine{
		{
			GameID:     "cin-w1",
			MarketType: "SPREAD",
			Team:       "BAL",
			Line:       3.5,
			CapturedAt: now,
		},
	})
	require.NoError(t, err)

	svc := research.New(store, func() time.Time { return now }, zerolog.Nop())
	line := -3.5
	tc, err := svc.LoadTeamContext(ctx, current.ID, "SPREAD", "CIN", "TEAM", &line, -110, true)
	require.NoError(t, err)
	require.NotNil(t, tc)
	require.NotNil(t, tc.FormChart)
	assert.Empty(t, tc.FormChart.OpponentATSSummary,
		"a partial ATS archive cannot be labeled as the last five games")
}
