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
	"github.com/kalverra/parlay-club/internal/slips"
)

func TestLoadPlayerLinesStandaloneAndSlipScoping(t *testing.T) {
	t.Parallel()
	store, _ := dbtest.OpenStore(t)
	ctx := t.Context()

	now := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)
	week, err := store.UpsertWeek(ctx, 2026, 2, 10)
	require.NoError(t, err)

	sunGame, err := store.UpsertGame(ctx, db.Game{
		ID:       "game-sun",
		WeekID:   week.ID,
		HomeTeam: "KC",
		AwayTeam: "BUF",
		Kickoff:  now.Add(6 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)
	mnfGame, err := store.UpsertGame(ctx, db.Game{
		ID:       "game-mnf",
		WeekID:   week.ID,
		HomeTeam: "DET",
		AwayTeam: "GB",
		Kickoff:  now.Add(30 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	require.NoError(t, store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{Team: "KC", AthleteID: "kc-qb", FullName: "Patrick Mahomes", Position: "QB"},
		{Team: "DET", AthleteID: "det-wr", FullName: "Amon-Ra St. Brown", Position: "WR"},
	}))

	passLine := 265.5
	recLine := 72.5
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     sunGame.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "OVER",
			Line:       &passLine,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     sunGame.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "KC",
			PlayerName: "Patrick Mahomes",
			Side:       "OVER",
			Line:       &passLine,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     mnfGame.ID,
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "DET",
			PlayerName: "Amon-Ra St. Brown",
			Side:       "OVER",
			Line:       &recLine,
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     mnfGame.ID,
			Book:       "fanduel",
			MarketType: "REC_YDS",
			Team:       "DET",
			PlayerName: "Amon-Ra St. Brown",
			Side:       "OVER",
			Line:       &recLine,
			Price:      -110,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	svc := research.New(store, func() time.Time { return now }, zerolog.Nop())

	standalone, err := svc.LoadPlayerLines(ctx, research.PlayerLinesRequest{
		WeekID:    week.ID,
		PlayerID:  "det-wr",
		HomeBook:  "draftkings",
		ScoreRows: true,
	})
	require.NoError(t, err)
	assert.False(t, standalone.NotFound)
	assert.Equal(t, "Amon-Ra St. Brown", standalone.Model.Name)
	assert.Equal(t, mnfGame.ID, standalone.Model.Game.ID)
	assert.Len(t, standalone.AllGames, 2)
	assert.NotEmpty(t, standalone.Rows)

	sunOnlySlip := db.Slip{
		WeekID:     week.ID,
		SlateScope: db.SlateScopeCustom,
		GameIDs:    []string{sunGame.ID},
	}
	sunPicks, err := slips.LoadPicks(ctx, store, sunOnlySlip, 0, now, slips.GamesAlways)
	require.NoError(t, err)

	excluded, err := svc.LoadPlayerLines(ctx, research.PlayerLinesRequest{
		WeekID:    week.ID,
		PlayerID:  "det-wr",
		Picks:     &sunPicks,
		ScoreRows: true,
	})
	require.NoError(t, err)
	assert.True(t, excluded.NotFound)

	included, err := svc.LoadPlayerLines(ctx, research.PlayerLinesRequest{
		WeekID:    week.ID,
		PlayerID:  "kc-qb",
		Picks:     &sunPicks,
		HomeBook:  "draftkings",
		ScoreRows: false,
	})
	require.NoError(t, err)
	assert.False(t, included.NotFound)
	assert.Equal(t, "Patrick Mahomes", included.Model.Name)
	assert.Equal(t, sunGame.ID, included.Model.Game.ID)
	assert.Len(t, included.AllGames, 2)
	assert.NotEmpty(t, included.Rows)

	missing, err := svc.LoadPlayerLines(ctx, research.PlayerLinesRequest{
		WeekID:   week.ID,
		PlayerID: "does-not-exist",
	})
	require.NoError(t, err)
	assert.True(t, missing.NotFound)
}

func TestProbePlayerGame(t *testing.T) {
	t.Parallel()
	store, _ := dbtest.OpenStore(t)
	ctx := t.Context()

	now := time.Date(2026, time.November, 8, 18, 0, 0, 0, time.UTC)
	week, err := store.UpsertWeek(ctx, 2026, 2, 10)
	require.NoError(t, err)

	futureGame, err := store.UpsertGame(ctx, db.Game{
		ID:       "game-future",
		WeekID:   week.ID,
		HomeTeam: "KC",
		AwayTeam: "BUF",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)
	startedGame, err := store.UpsertGame(ctx, db.Game{
		ID:       "game-started",
		WeekID:   week.ID,
		HomeTeam: "DET",
		AwayTeam: "GB",
		Kickoff:  now.Add(-30 * time.Minute),
		Status:   db.GameLive,
	})
	require.NoError(t, err)

	require.NoError(t, store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{Team: "KC", AthleteID: "kc-qb", FullName: "Patrick Mahomes", Position: "QB"},
		{Team: "DET", AthleteID: "det-wr", FullName: "Amon-Ra St. Brown", Position: "WR"},
	}))

	svc := research.New(store, func() time.Time { return now }, zerolog.Nop())

	futureProbe, err := svc.ProbePlayerGame(ctx, week.ID, nil, "kc-qb")
	require.NoError(t, err)
	assert.False(t, futureProbe.NotFound)
	assert.False(t, futureProbe.GameStarted)
	assert.Equal(t, futureGame.ID, futureProbe.Game.ID)

	startedProbe, err := svc.ProbePlayerGame(ctx, week.ID, nil, "det-wr")
	require.NoError(t, err)
	assert.False(t, startedProbe.NotFound)
	assert.True(t, startedProbe.GameStarted)
	assert.Equal(t, startedGame.ID, startedProbe.Game.ID)

	slip := &db.Slip{
		WeekID:     week.ID,
		SlateScope: db.SlateScopeCustom,
		GameIDs:    []string{futureGame.ID},
	}
	scopedProbe, err := svc.ProbePlayerGame(ctx, week.ID, slip, "det-wr")
	require.NoError(t, err)
	assert.True(t, scopedProbe.NotFound)
}
