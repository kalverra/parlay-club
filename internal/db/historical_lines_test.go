package db_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
)

func TestPruneSettledWeeksSnapshotsHistoricalLines(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ctx := t.Context()

	w7, err := store.UpsertWeek(ctx, 2026, 2, 7)
	require.NoError(t, err)
	w8, err := store.UpsertWeek(ctx, 2026, 2, 8)
	require.NoError(t, err)

	settled, err := store.UpsertGame(ctx, db.Game{
		ID: "settled-game", WeekID: w7.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		HomeName: "Buffalo Bills", AwayName: "Miami Dolphins",
		Kickoff: time.Date(2026, 11, 1, 18, 0, 0, 0, time.UTC), Status: db.GameFinal,
	})
	require.NoError(t, err)
	current, err := store.UpsertGame(ctx, db.Game{
		ID: "current-game", WeekID: w8.ID, HomeTeam: "KC", AwayTeam: "BAL",
		HomeName: "Kansas City Chiefs", AwayName: "Baltimore Ravens",
		Kickoff: time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC), Status: db.GameScheduled,
	})
	require.NoError(t, err)

	require.NoError(t, store.UpsertPlayerMatches(ctx, []db.PlayerMatch{{
		OddsName: "josh allen", Team: "BUF", ESPNAthleteID: "espn-17",
	}}))

	early := time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
	late := time.Date(2026, 11, 1, 17, 0, 0, 0, time.UTC)
	_, err = store.UpsertOdds(ctx, []db.Odds{
		// An older DK spread is superseded by the later quote.
		{
			GameID:     settled.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.0),
			Price:      -110,
			FetchedAt:  early,
		},
		// An alternate line must be ignored.
		{
			GameID:     settled.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-2.5),
			IsAlt:      true,
			Price:      140,
			FetchedAt:  late,
		},
		{
			GameID:     settled.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -110,
			FetchedAt:  late,
		},
		{
			GameID:     settled.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.0),
			Price:      -110,
			FetchedAt:  late,
		},
		{
			GameID:     settled.ID,
			Book:       "betmgm",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-4.0),
			Price:      -110,
			FetchedAt:  late,
		},
		// Totals carry both sides but collapse to one row.
		{
			GameID:     settled.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(47.5),
			Price:      -110,
			FetchedAt:  late,
		},
		{
			GameID:     settled.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "UNDER",
			Line:       new(47.5),
			Price:      -110,
			FetchedAt:  late,
		},
		{
			GameID:     settled.ID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(48.0),
			Price:      -110,
			FetchedAt:  late,
		},
		// Moneylines have NULL lines and are not stored.
		{
			GameID:     settled.ID,
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "BUF",
			Side:       "TEAM",
			Price:      -150,
			FetchedAt:  late,
		},
		// The primary player prop records DK, FD, and consensus while ignoring alts.
		{
			GameID:     settled.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(245.5),
			Price:      -110,
			FetchedAt:  late,
		},
		{
			GameID:     settled.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "UNDER",
			Line:       new(245.5),
			Price:      -110,
			FetchedAt:  late,
		},
		{
			GameID:     settled.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(300.5),
			IsAlt:      true,
			Price:      300,
			FetchedAt:  late,
		},
		{
			GameID:     settled.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(246.5),
			Price:      -110,
			FetchedAt:  late,
		},
		// No DK/FD quote falls back to the median across books.
		{
			GameID:     settled.ID,
			Book:       "betmgm",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Player Two",
			Side:       "OVER",
			Line:       new(55.5),
			Price:      -110,
			FetchedAt:  late,
		},
		{
			GameID:     settled.ID,
			Book:       "caesars",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Player Two",
			Side:       "OVER",
			Line:       new(60.5),
			Price:      -110,
			FetchedAt:  late,
		},
		// Current-week odds must stay untouched.
		{
			GameID:     current.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "KC",
			Side:       "TEAM",
			Line:       new(-1.5),
			Price:      -110,
			FetchedAt:  late,
		},
	})
	require.NoError(t, err)

	changed, err := store.PruneSettledWeeks(ctx, w8.ID)
	require.NoError(t, err)
	assert.True(t, changed)

	oddsRows, err := store.OddsForGame(ctx, settled.ID)
	require.NoError(t, err)
	assert.Empty(t, oddsRows, "settled odds are deleted after the snapshot")
	oddsRows, err = store.OddsForGame(ctx, current.ID)
	require.NoError(t, err)
	assert.Len(t, oddsRows, 1, "current-week odds stay")

	lines, err := store.HistoricalLinesForGamesMarket(ctx, []string{settled.ID}, "")
	require.NoError(t, err)
	byKey := make(map[string]db.HistoricalLine, len(lines))
	for _, line := range lines {
		byKey[line.MarketType+"|"+line.Team+"|"+line.PlayerName] = line
	}
	require.Len(t, byKey, 4, "alt lines, moneylines, and duplicate sides collapse")

	spread := byKey["SPREAD|BUF|"]
	assert.InDelta(t, -3.5, *spread.DKLine, 0.001)
	assert.InDelta(t, -3.0, *spread.FDLine, 0.001)
	assert.InDelta(t, -3.25, spread.Line, 0.001)
	assert.Equal(t, late, spread.CapturedAt)

	total := byKey["TOTAL||"]
	assert.InDelta(t, 47.5, *total.DKLine, 0.001)
	assert.InDelta(t, 48.0, *total.FDLine, 0.001)
	assert.InDelta(t, 47.75, total.Line, 0.001)

	pass := byKey["PASS_YDS|BUF|Josh Allen"]
	assert.InDelta(t, 245.5, *pass.DKLine, 0.001)
	assert.InDelta(t, 246.5, *pass.FDLine, 0.001)
	assert.InDelta(t, 246.0, pass.Line, 0.001)
	assert.Equal(t, "espn-17", pass.PlayerID)

	rec := byKey["REC_YDS|BUF|Player Two"]
	assert.Nil(t, rec.DKLine)
	assert.Nil(t, rec.FDLine)
	assert.InDelta(t, 58.0, rec.Line, 0.001)

	filtered, err := store.HistoricalLinesForGamesMarket(ctx, []string{settled.ID}, "SPREAD")
	require.NoError(t, err)
	require.Len(t, filtered, 1)
	assert.Equal(t, "SPREAD", filtered[0].MarketType)

	empty, err := store.HistoricalLinesForGamesMarket(ctx, []string{current.ID, "", "missing"}, "SPREAD")
	require.NoError(t, err)
	assert.Empty(t, empty)

	// A repeated prune leaves the stored historical lines intact.
	changed, err = store.PruneSettledWeeks(ctx, w8.ID)
	require.NoError(t, err)
	assert.False(t, changed)
	again, err := store.HistoricalLinesForGamesMarket(ctx, []string{settled.ID}, "")
	require.NoError(t, err)
	assert.Equal(t, lines, again)
}

func TestBackfillHistoricalLinesFromArchive(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ctx := t.Context()

	w7, err := store.UpsertWeek(ctx, 2026, 2, 7)
	require.NoError(t, err)
	w8, err := store.UpsertWeek(ctx, 2026, 2, 8)
	require.NoError(t, err)

	kickoff := time.Date(2026, 11, 1, 18, 0, 0, 0, time.UTC)
	settled, err := store.UpsertGame(ctx, db.Game{
		ID: "settled-game", WeekID: w7.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		HomeName: "Buffalo Bills", AwayName: "Miami Dolphins",
		Kickoff: kickoff, Status: db.GameFinal,
	})
	require.NoError(t, err)
	current, err := store.UpsertGame(ctx, db.Game{
		ID: "current-game", WeekID: w8.ID, HomeTeam: "KC", AwayTeam: "BAL",
		HomeName: "Kansas City Chiefs", AwayName: "Baltimore Ravens",
		Kickoff: kickoff.AddDate(0, 0, 7), Status: db.GameScheduled,
	})
	require.NoError(t, err)

	save := func(key string, fetchedAt time.Time, body string) {
		t.Helper()
		require.NoError(t, store.SaveAPIResponse(ctx, archive.Record{
			Source:    "odds",
			Key:       key,
			Method:    "GET",
			URL:       "https://parlay-api.com/v1/odds",
			Status:    200,
			FetchedAt: fetchedAt,
			Body:      []byte(body),
		}))
	}

	save("odds:lines", time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC), `[{
		"id": "evt-1",
		"commence_time": "2026-11-01T18:00:00Z",
		"home_team": "Buffalo Bills",
		"away_team": "Miami Dolphins",
		"bookmakers": [
			{"key": "draftkings", "markets": [
				{"key": "spreads", "outcomes": [
					{"name": "Buffalo Bills", "price": -110, "point": -3.5},
					{"name": "Miami Dolphins", "price": -110, "point": 3.5}
				]},
				{"key": "totals", "outcomes": [
					{"name": "Over", "price": -110, "point": 47.5},
					{"name": "Under", "price": -110, "point": 47.5}
				]}
			]},
			{"key": "fanduel", "markets": [
				{"key": "spreads", "outcomes": [
					{"name": "Buffalo Bills", "price": -110, "point": -3.0}
				]},
				{"key": "totals", "outcomes": [
					{"name": "Over", "price": -110, "point": 48.0}
				]}
			]}
		]
	}]`)
	// A post-kickoff snapshot must not replace the closing line.
	save("odds:lines", kickoff.Add(time.Hour), `[{
		"id": "evt-1",
		"commence_time": "2026-11-01T18:00:00Z",
		"home_team": "Buffalo Bills",
		"away_team": "Miami Dolphins",
		"bookmakers": [
			{"key": "draftkings", "markets": [
				{"key": "spreads", "outcomes": [
					{"name": "Buffalo Bills", "price": -110, "point": -9.5}
				]}
			]}
		]
	}]`)
	save("odds:props:"+settled.ID, time.Date(2026, 10, 31, 13, 0, 0, 0, time.UTC), `[
		{"event_id": "evt-1", "bookmaker": "draftkings", "player": "Josh Allen",
		 "market_key": "player_pass_yds", "line": 245.5,
		 "over_price": -110, "under_price": -110},
		{"event_id": "evt-1", "bookmaker": "fanduel", "player": "Josh Allen",
		 "market_key": "player_pass_yds", "line": 246.5,
		 "over_price": -110, "under_price": -110}
	]`)
	save("odds:props:"+current.ID, time.Date(2026, 11, 7, 13, 0, 0, 0, time.UTC), `[
		{"event_id": "evt-2", "bookmaker": "draftkings", "player": "Patrick Mahomes",
		 "market_key": "player_pass_yds", "line": 290.5,
		 "over_price": -110, "under_price": -110}
	]`)

	written, err := store.BackfillHistoricalLinesFromArchive(ctx)
	require.NoError(t, err)
	assert.Positive(t, written)

	lines, err := store.HistoricalLinesForGamesMarket(ctx, []string{settled.ID}, "")
	require.NoError(t, err)
	byKey := make(map[string]db.HistoricalLine, len(lines))
	for _, line := range lines {
		byKey[line.MarketType+"|"+line.Team+"|"+line.PlayerName] = line
	}
	spread, ok := byKey["SPREAD|BUF|"]
	require.True(t, ok)
	assert.InDelta(t, -3.5, *spread.DKLine, 0.001)
	assert.InDelta(t, -3.0, *spread.FDLine, 0.001)
	assert.InDelta(t, -3.25, spread.Line, 0.001)
	total, ok := byKey["TOTAL||"]
	require.True(t, ok)
	assert.InDelta(t, 47.75, total.Line, 0.001)
	pass, ok := byKey["PASS_YDS||Josh Allen"]
	require.True(t, ok)
	assert.InDelta(t, 245.5, *pass.DKLine, 0.001)
	assert.InDelta(t, 246.5, *pass.FDLine, 0.001)
	assert.InDelta(t, 246.0, pass.Line, 0.001)

	currentLines, err := store.HistoricalLinesForGamesMarket(ctx, []string{current.ID}, "")
	require.NoError(t, err)
	assert.Empty(t, currentLines, "current or unsettled weeks are not backfilled")

	again, err := store.BackfillHistoricalLinesFromArchive(ctx)
	require.NoError(t, err)
	assert.Zero(t, again, "backfill is idempotent")
	after, err := store.HistoricalLinesForGamesMarket(ctx, []string{settled.ID}, "")
	require.NoError(t, err)
	assert.Equal(t, lines, after)
}
