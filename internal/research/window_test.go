package research

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/market"
)

func TestLoadPlayerWindowSlicesBarsAndCorrelatedRows(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)
	now := time.Date(2026, time.November, 15, 13, 0, 0, 0, time.UTC)

	_, err := store.UpsertWeek(ctx, 2026, 2, 14)
	require.NoError(t, err)
	require.NoError(t, store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{
			AthleteID: "4362628",
			Team:      "CIN",
			FullName:  "Ja'Marr Chase",
			Position:  "WR",
			UpdatedAt: now,
		},
	}))

	const totalWeeks = 12
	recYds := make([]int, 0, totalWeeks)
	games := make([]map[string]any, 0, totalWeeks)
	weeks := make([]db.NFLversePlayerWeek, 0, totalWeeks)
	for week := totalWeeks; week >= 1; week-- {
		recYds = append(recYds, week*10)
		games = append(games, map[string]any{
			"week":     week,
			"opponent": fmt.Sprintf("OPP%d", week),
			"atVs":     "vs",
		})
		weeks = append(weeks, db.NFLversePlayerWeek{
			Season:      2026,
			SeasonType:  2,
			WeekNum:     week,
			ESPNID:      "4362628",
			Team:        "CIN",
			Opponent:    fmt.Sprintf("OPP%d", week),
			PlayerName:  "Ja'Marr Chase",
			Position:    "WR",
			OffensePct:  float64(week) / 100,
			Targets:     week,
			TargetShare: float64(week) / 100,
			RecYds:      week * 10,
			UpdatedAt:   now,
		})
	}
	statsJSON, err := json.Marshal(map[string][]int{"REC_YDS": recYds})
	require.NoError(t, err)
	gamesJSON, err := json.Marshal(games)
	require.NoError(t, err)
	require.NoError(t, store.UpsertPlayerGameLog(ctx, db.PlayerGameLog{
		AthleteID:   "4362628",
		GamesPlayed: totalWeeks,
		StatsJSON:   string(statsJSON),
		GamesJSON:   string(gamesJSON),
		UpdatedAt:   now,
	}))
	_, err = store.UpsertNFLversePlayerWeeks(ctx, weeks)
	require.NoError(t, err)

	svc := New(store, func() time.Time { return now }, zerolog.Nop())
	line := 65.0

	t.Run("l10 slices ten most recent games and aligned correlated rows", func(t *testing.T) {
		t.Parallel()
		report, loadErr := svc.LoadPlayer(ctx, PlayerRequest{
			AthleteID: "4362628",
			Market:    market.RecYds,
			Line:      &line,
			Window:    WindowL10,
		})
		require.NoError(t, loadErr)
		assert.Equal(t, WindowL10, report.Window)
		require.Len(t, report.PlayerChart.Bars, 10)
		assert.InDelta(t, 30, report.PlayerChart.Bars[0].Value, 1e-9, "oldest bar is week 3")
		assert.InDelta(t, 120, report.PlayerChart.Bars[9].Value, 1e-9, "latest bar is week 12")

		require.Len(t, report.CorrelatedStats, 3)
		for _, stat := range report.CorrelatedStats {
			require.Len(t, stat.Values, 10)
		}
		assert.Equal(t, "3%", report.CorrelatedStats[0].Values[0].Display)
		assert.Equal(t, "3", report.CorrelatedStats[1].Values[0].Display)
		assert.Equal(t, "3%", report.CorrelatedStats[2].Values[0].Display)
		assert.Equal(t, "12%", report.CorrelatedStats[0].Values[9].Display)

		// Summary hit counts stay L5 and season scoped regardless of chart window.
		assert.Equal(t, 5, report.L5Hits)
		assert.Equal(t, 5, report.L5Total)
		assert.Equal(t, 6, report.SeasonHits)
		assert.Equal(t, 12, report.SeasonTotal)
		require.NotNil(t, report.L5Median)
		assert.InDelta(t, 100, *report.L5Median, 1e-9)
	})

	t.Run("l5 slices five most recent games and aligned correlated rows", func(t *testing.T) {
		t.Parallel()
		report, loadErr := svc.LoadPlayer(ctx, PlayerRequest{
			AthleteID: "4362628",
			Market:    market.RecYds,
			Line:      &line,
			Window:    WindowL5,
		})
		require.NoError(t, loadErr)
		assert.Equal(t, WindowL5, report.Window)
		require.Len(t, report.PlayerChart.Bars, 5)
		assert.InDelta(t, 80, report.PlayerChart.Bars[0].Value, 1e-9, "oldest bar is week 8")
		assert.InDelta(t, 120, report.PlayerChart.Bars[4].Value, 1e-9, "latest bar is week 12")
		require.Len(t, report.CorrelatedStats, 3)
		require.Len(t, report.CorrelatedStats[0].Values, 5)
		assert.Equal(t, "8%", report.CorrelatedStats[0].Values[0].Display)
		assert.Equal(t, "12%", report.CorrelatedStats[0].Values[4].Display)
	})

	t.Run("season slices all games and aligned correlated rows", func(t *testing.T) {
		t.Parallel()
		report, loadErr := svc.LoadPlayer(ctx, PlayerRequest{
			AthleteID: "4362628",
			Market:    market.RecYds,
			Line:      &line,
			Window:    WindowSeason,
		})
		require.NoError(t, loadErr)
		assert.Equal(t, WindowSeason, report.Window)
		require.Len(t, report.PlayerChart.Bars, totalWeeks)
		assert.InDelta(t, 10, report.PlayerChart.Bars[0].Value, 1e-9, "oldest bar is week 1")
		assert.InDelta(t, 120, report.PlayerChart.Bars[totalWeeks-1].Value, 1e-9)
		require.Len(t, report.CorrelatedStats, 3)
		require.Len(t, report.CorrelatedStats[0].Values, totalWeeks)
		assert.Equal(t, "1%", report.CorrelatedStats[0].Values[0].Display)
		assert.Equal(t, "12%", report.CorrelatedStats[0].Values[totalWeeks-1].Display)
		assert.Equal(t, 5, report.L5Hits)
		assert.Equal(t, 5, report.L5Total)
	})

	t.Run("unknown window defaults to l5", func(t *testing.T) {
		t.Parallel()
		report, loadErr := svc.LoadPlayer(ctx, PlayerRequest{
			AthleteID: "4362628",
			Market:    market.RecYds,
			Window:    "bogus",
		})
		require.NoError(t, loadErr)
		assert.Equal(t, WindowL5, report.Window)
		require.Len(t, report.PlayerChart.Bars, 5)
	})
}
