package eval

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
)

func openCacheTestStore(t *testing.T) (*db.Store, func()) {
	t.Helper()
	database, err := db.Open(":memory:")
	require.NoError(t, err)
	require.NoError(t, db.Migrate(t.Context(), database))
	store := db.NewStore(database)
	return store, func() {
		_ = store.Close()
		_ = database.Close()
	}
}

func seedEvalFixture(t *testing.T, store *db.Store) time.Time {
	t.Helper()
	ctx := t.Context()

	week1, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)
	week2, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 2)
	require.NoError(t, err)

	kickoff := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)

	// g1: Final with lines, props, sharp benchmarks, market quotes, Push, Void, and boxscore.
	_, err = store.UpsertGame(ctx, db.Game{
		ID:          "g1",
		WeekID:      week1.ID,
		OddsEventID: new("evt-buf-mia"),
		HomeTeam:    "BUF",
		AwayTeam:    "MIA",
		HomeName:    "Buffalo Bills",
		AwayName:    "Miami Dolphins",
		HomeESPNID:  "2",
		AwayESPNID:  "15",
		Kickoff:     kickoff,
		Status:      db.GameFinal,
		HomeScore:   new(27),
		AwayScore:   new(20),
	})
	require.NoError(t, err)

	// g2: Final with zero pre-kickoff odds (only post-kickoff poison).
	_, err = store.UpsertGame(ctx, db.Game{
		ID:          "g2",
		WeekID:      week1.ID,
		OddsEventID: new("evt-kc-bal"),
		HomeTeam:    "KC",
		AwayTeam:    "BAL",
		HomeName:    "Kansas City Chiefs",
		AwayName:    "Baltimore Ravens",
		HomeESPNID:  "12",
		AwayESPNID:  "33",
		Kickoff:     kickoff,
		Status:      db.GameFinal,
		HomeScore:   new(24),
		AwayScore:   new(21),
	})
	require.NoError(t, err)

	// g3: Scheduled (non-final).
	_, err = store.UpsertGame(ctx, db.Game{
		ID:       "g3",
		WeekID:   week1.ID,
		HomeTeam: "PHI",
		AwayTeam: "DAL",
		HomeName: "Philadelphia Eagles",
		AwayName: "Dallas Cowboys",
		Kickoff:  kickoff.Add(3 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	// g4: Week 2 final game with spread + ML so multi-week parlay grading runs.
	kickoff2 := kickoff.Add(7 * 24 * time.Hour)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:          "g4",
		WeekID:      week2.ID,
		OddsEventID: new("evt-sf-sea"),
		HomeTeam:    "SF",
		AwayTeam:    "SEA",
		HomeName:    "San Francisco 49ers",
		AwayName:    "Seattle Seahawks",
		HomeESPNID:  "25",
		AwayESPNID:  "26",
		Kickoff:     kickoff2,
		Status:      db.GameFinal,
		HomeScore:   new(31),
		AwayScore:   new(17),
	})
	require.NoError(t, err)

	bufRoster := `{"athletes":[{"items":[
		{"id":"espn-allen","fullName":"Josh Allen","position":{"abbreviation":"QB"},"injuries":[]},
		{"id":"espn-shakir","fullName":"Khalil Shakir","position":{"abbreviation":"WR"},"injuries":[]},
		{"id":"espn-dnp","fullName":"Inactive Player","position":{"abbreviation":"WR"},"injuries":[]}
	]}]}`
	archiveGameResp(t, store, "espn", db.ArchiveRosterKey("2"), kickoff.Add(-2*time.Hour), bufRoster)

	preLinesW1 := `[
		{
			"id": "evt-buf-mia",
			"commence_time": "2025-09-07T17:00:00Z",
			"home_team": "Buffalo Bills",
			"away_team": "Miami Dolphins",
			"bookmakers": [
				{
					"key": "pinnacle",
					"markets": [
						{"key": "spreads", "outcomes": [
							{"name": "Buffalo Bills", "price": -105, "point": -3.5},
							{"name": "Miami Dolphins", "price": -115, "point": 3.5}
						]},
						{"key": "h2h", "outcomes": [
							{"name": "Buffalo Bills", "price": -180},
							{"name": "Miami Dolphins", "price": 155}
						]},
						{"key": "totals", "outcomes": [
							{"name": "Over", "price": -110, "point": 47.0},
							{"name": "Under", "price": -110, "point": 47.0}
						]}
					]
				},
				{
					"key": "draftkings",
					"markets": [
						{"key": "spreads", "outcomes": [
							{"name": "Buffalo Bills", "price": -110, "point": -3.5},
							{"name": "Miami Dolphins", "price": -110, "point": 3.5}
						]}
					]
				},
				{
					"key": "fanduel",
					"markets": [
						{"key": "spreads", "outcomes": [
							{"name": "Buffalo Bills", "price": -115, "point": -3.5},
							{"name": "Miami Dolphins", "price": -105, "point": 3.5}
						]}
					]
				}
			]
		}
	]`
	archiveGameResp(t, store, "odds", db.ArchiveOddsLinesKey, kickoff.Add(-30*time.Minute), preLinesW1)

	preLinesW2 := `[
		{
			"id": "evt-sf-sea",
			"commence_time": "2025-09-14T17:00:00Z",
			"home_team": "San Francisco 49ers",
			"away_team": "Seattle Seahawks",
			"bookmakers": [
				{
					"key": "pinnacle",
					"markets": [
						{"key": "spreads", "outcomes": [
							{"name": "San Francisco 49ers", "price": -110, "point": -6.5},
							{"name": "Seattle Seahawks", "price": -110, "point": 6.5}
						]},
						{"key": "h2h", "outcomes": [
							{"name": "San Francisco 49ers", "price": -260},
							{"name": "Seattle Seahawks", "price": 215}
						]}
					]
				}
			]
		}
	]`
	archiveGameResp(t, store, "odds", db.ArchiveOddsLinesKey, kickoff2.Add(-30*time.Minute), preLinesW2)

	postLines := `[
		{
			"id": "evt-kc-bal",
			"commence_time": "2025-09-07T17:00:00Z",
			"home_team": "Kansas City Chiefs",
			"away_team": "Baltimore Ravens",
			"bookmakers": [{"key": "pinnacle", "markets": [{"key": "h2h", "outcomes": [
				{"name": "Kansas City Chiefs", "price": -150},
				{"name": "Baltimore Ravens", "price": 130}
			]}]}]
		}
	]`
	archiveGameResp(t, store, "odds", db.ArchiveOddsLinesKey, kickoff, postLines)

	preProps := `{
		"id": "evt-buf-mia",
		"bookmakers": [{
			"key": "pinnacle",
			"markets": [{
				"key": "player_reception_yds",
				"outcomes": [
					{"name": "Over", "description": "Khalil Shakir", "price": -115, "point": 54.5},
					{"name": "Under", "description": "Khalil Shakir", "price": -105, "point": 54.5},
					{"name": "Over", "description": "Inactive Player", "price": -110, "point": 24.5}
				]
			}]
		}]
	}`
	archiveGameResp(t, store, "odds", db.ArchiveOddsPropsKey("g1"), kickoff.Add(-20*time.Minute), preProps)

	boxJSON := `{
		"header": {"competitions": [{"status": {"type": {"completed": true}}}]},
		"boxscore": {"players": [{
			"team": {"abbreviation": "BUF"},
			"statistics": [{
				"name": "receiving",
				"keys": ["receptions", "receivingYards", "receivingTouchdowns"],
				"athletes": [{
					"athlete": {"id": "espn-shakir", "displayName": "Khalil Shakir"},
					"stats": ["6", "72", "1"]
				}]
			}]
		}]}
	}`
	archiveGameResp(t, store, "espn", db.ArchiveSummaryKey("g1"), kickoff.Add(4*time.Hour), boxJSON)

	return kickoff
}

func archiveGameResp(t *testing.T, store *db.Store, source, key string, fetchedAt time.Time, body string) {
	t.Helper()
	require.NoError(t, store.SaveAPIResponse(t.Context(), archive.Record{
		Source:    source,
		Key:       key,
		Method:    "GET",
		URL:       "https://example.test/" + key,
		Status:    200,
		FetchedAt: fetchedAt,
		Body:      []byte(body),
	}))
}

func TestEvaluateSlateWithContextCancellation(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, cleanup := openCacheTestStore(t)
	defer cleanup()

	seedEvalFixture(t, store)

	slate, err := LoadMarketSlate(ctx, store, Filter{})
	require.NoError(t, err)
	require.NotEmpty(t, slate.Games)

	got, err := EvaluateSlateWithContext(ctx, slate, Options{MinPairSamples: DefaultMinPairSamples})
	require.NoError(t, err)
	assert.Equal(t, EvaluateSlate(slate), got)

	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()

	_, err = EvaluateSlateWithContext(canceledCtx, slate, Options{MinPairSamples: DefaultMinPairSamples})
	require.ErrorIs(t, err, context.Canceled)
}
