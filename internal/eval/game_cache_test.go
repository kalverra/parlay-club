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

func seedGameCacheFixture(t *testing.T, store *db.Store) time.Time {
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

func TestLoadMarketSlateCachedParity(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, cleanup := openCacheTestStore(t)
	defer cleanup()

	seedGameCacheFixture(t, store)

	uncached, err := LoadMarketSlate(ctx, store, Filter{})
	require.NoError(t, err)
	wantReport := EvaluateSlate(uncached)

	// Cold pass: all 3 final games miss (including zero-odds g2) and populate eval_game_cache.
	var coldStats gameCacheStats
	cold, err := loadMarketSlateCached(ctx, store, Filter{}, SnapshotVersion, &coldStats)
	require.NoError(t, err)
	assert.Equal(t, 0, coldStats.hits)
	assert.Equal(t, 3, coldStats.misses)
	assert.Equal(t, uncached, cold)
	assert.Equal(t, wantReport, EvaluateSlate(cold))

	// Dense sequential Leg.ID / Report.LegID (1..N) across all assembled games.
	var wantID int64 = 1
	for _, eg := range cold.Games {
		for _, el := range eg.Legs {
			assert.Equal(t, wantID, el.Leg.ID)
			assert.Equal(t, wantID, el.Report.LegID)
			wantID++
		}
	}

	// Zero-odds final game g2 is cached with HasEvalGame: false.
	entries, err := store.EvalGameCacheEntries(ctx)
	require.NoError(t, err)
	require.Contains(t, entries, "g2")
	g2Payload, err := decodeCachedGamePayload(entries["g2"].PayloadGzip)
	require.NoError(t, err)
	assert.False(t, g2Payload.HasEvalGame)

	// Sharp, SharpByLine, and Quotes maps are dropped once evaluateFinalGame
	// has graded each leg and captured HoldPct.
	require.NotEmpty(t, cold.Games)
	assert.Empty(t, cold.Games[0].Game.Sharp)
	assert.Empty(t, cold.Games[0].Game.SharpByLine)
	assert.Empty(t, cold.Games[0].Game.Quotes)

	// Warm pass: all 3 final games hit with zero misses and identical report.
	var warmStats gameCacheStats
	warm, err := loadMarketSlateCached(ctx, store, Filter{}, SnapshotVersion, &warmStats)
	require.NoError(t, err)
	assert.Equal(t, 3, warmStats.hits)
	assert.Equal(t, 0, warmStats.misses)
	assert.Equal(t, uncached, warm)
	assert.Equal(t, wantReport, EvaluateSlate(warm))
	assert.Empty(t, warm.Games[0].Game.Sharp)
	assert.Empty(t, warm.Games[0].Game.SharpByLine)
	assert.Empty(t, warm.Games[0].Game.Quotes)
}

func TestLoadMarketSlateCachedIncrementalNewFinalGame(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, cleanup := openCacheTestStore(t)
	defer cleanup()

	kickoff := seedGameCacheFixture(t, store)

	// Warm cache for the 3 initial final games (g1, g2, g4).
	var stats gameCacheStats
	_, err := loadMarketSlateCached(ctx, store, Filter{}, SnapshotVersion, &stats)
	require.NoError(t, err)
	assert.Equal(t, 3, stats.misses)

	// Finalize g3 (previously scheduled).
	week1, err := store.Weeks(ctx)
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:        "g3",
		WeekID:    week1[0].ID,
		HomeTeam:  "PHI",
		AwayTeam:  "DAL",
		HomeName:  "Philadelphia Eagles",
		AwayName:  "Dallas Cowboys",
		Kickoff:   kickoff.Add(3 * time.Hour),
		Status:    db.GameFinal,
		HomeScore: new(28),
		AwayScore: new(14),
	})
	require.NoError(t, err)

	stats = gameCacheStats{}
	cached, err := loadMarketSlateCached(ctx, store, Filter{}, SnapshotVersion, &stats)
	require.NoError(t, err)
	assert.Equal(t, 3, stats.hits)
	assert.Equal(t, 1, stats.misses)

	uncached, err := LoadMarketSlate(ctx, store, Filter{})
	require.NoError(t, err)
	assert.Equal(t, EvaluateSlate(uncached), EvaluateSlate(cached))
}

func TestLoadMarketSlateCachedInvalidationMatrix(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, cleanup := openCacheTestStore(t)
	defer cleanup()

	kickoff := seedGameCacheFixture(t, store)

	// Initial warm pass: 3 final games (g1, g2, g4).
	_, err := loadMarketSlateCached(ctx, store, Filter{}, SnapshotVersion, nil)
	require.NoError(t, err)

	// 1. Score correction on g1 invalidates only g1.
	weeks, err := store.Weeks(ctx)
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:          "g1",
		WeekID:      weeks[0].ID,
		OddsEventID: new("evt-buf-mia"),
		HomeTeam:    "BUF",
		AwayTeam:    "MIA",
		HomeName:    "Buffalo Bills",
		AwayName:    "Miami Dolphins",
		HomeESPNID:  "2",
		AwayESPNID:  "15",
		Kickoff:     kickoff,
		Status:      db.GameFinal,
		HomeScore:   new(28),
		AwayScore:   new(20),
	})
	require.NoError(t, err)

	var stats gameCacheStats
	_, err = loadMarketSlateCached(ctx, store, Filter{}, SnapshotVersion, &stats)
	require.NoError(t, err)
	assert.Equal(t, 2, stats.hits)
	assert.Equal(t, 1, stats.misses)

	// 2. Replacing espn:summary:g1 invalidates only g1.
	boxJSON := `{"header":{"competitions":[{"status":{"type":{"completed":true}}}]}}`
	archiveGameResp(t, store, "espn", db.ArchiveSummaryKey("g1"), kickoff.Add(5*time.Hour), boxJSON)

	stats = gameCacheStats{}
	_, err = loadMarketSlateCached(ctx, store, Filter{}, SnapshotVersion, &stats)
	require.NoError(t, err)
	assert.Equal(t, 2, stats.hits)
	assert.Equal(t, 1, stats.misses)

	// 3. Player alias change invalidates all final games.
	_, err = store.UpsertNFLversePlayerAliases(ctx, []db.NFLversePlayerAlias{
		{
			ESPNID:    "espn-shakir",
			NormName:  db.NormalizePlayerName("Khalil Shakir"),
			UpdatedAt: kickoff,
		},
	})
	require.NoError(t, err)

	stats = gameCacheStats{}
	_, err = loadMarketSlateCached(ctx, store, Filter{}, SnapshotVersion, &stats)
	require.NoError(t, err)
	assert.Equal(t, 0, stats.hits)
	assert.Equal(t, 3, stats.misses)

	// 4. SnapshotVersion mismatch invalidates all final games.
	stats = gameCacheStats{}
	_, err = loadMarketSlateCached(ctx, store, Filter{}, SnapshotVersion+"-next", &stats)
	require.NoError(t, err)
	assert.Equal(t, 0, stats.hits)
	assert.Equal(t, 3, stats.misses)
}

func TestLoadMarketSlateCachedCorruptRowSelfHeals(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, cleanup := openCacheTestStore(t)
	defer cleanup()

	seedGameCacheFixture(t, store)

	// Warm cache.
	_, err := loadMarketSlateCached(ctx, store, Filter{}, SnapshotVersion, nil)
	require.NoError(t, err)

	// Corrupt g1 payload_gzip while leaving its version and fingerprint valid.
	entries, err := store.EvalGameCacheEntries(ctx)
	require.NoError(t, err)
	bad := entries["g1"]
	bad.PayloadGzip = []byte("not-gzip-data")
	require.NoError(t, store.UpsertEvalGameCache(ctx, bad))

	var stats gameCacheStats
	healed, err := loadMarketSlateCached(ctx, store, Filter{}, SnapshotVersion, &stats)
	require.NoError(t, err)
	assert.Equal(t, 2, stats.hits)
	assert.Equal(t, 1, stats.misses)

	uncached, err := LoadMarketSlate(ctx, store, Filter{})
	require.NoError(t, err)
	assert.Equal(t, EvaluateSlate(uncached), EvaluateSlate(healed))

	// Next pass hits all 3 games because g1 was rewritten.
	stats = gameCacheStats{}
	_, err = loadMarketSlateCached(ctx, store, Filter{}, SnapshotVersion, &stats)
	require.NoError(t, err)
	assert.Equal(t, 3, stats.hits)
	assert.Equal(t, 0, stats.misses)
}

func TestLoadMarketSlateCachedInterruptedRebuildResumes(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, cleanup := openCacheTestStore(t)
	defer cleanup()

	seedGameCacheFixture(t, store)

	// Interrupt during the first GamePace sleep (after g1 finishes and persists).
	shortCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()

	var firstStats gameCacheStats
	_, err := loadMarketSlateCached(
		shortCtx,
		store,
		Filter{GamePace: 10 * time.Second},
		SnapshotVersion,
		&firstStats,
	)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Equal(t, 1, firstStats.misses)

	entries, err := store.EvalGameCacheEntries(ctx)
	require.NoError(t, err)
	assert.Len(t, entries, 1)
	assert.Contains(t, entries, "g1")

	// Resume with a fresh context: g1 hits, only g2 and g4 replay.
	var resumeStats gameCacheStats
	resumed, err := loadMarketSlateCached(ctx, store, Filter{}, SnapshotVersion, &resumeStats)
	require.NoError(t, err)
	assert.Equal(t, 1, resumeStats.hits)
	assert.Equal(t, 2, resumeStats.misses)

	uncached, err := LoadMarketSlate(ctx, store, Filter{})
	require.NoError(t, err)
	assert.Equal(t, EvaluateSlate(uncached), EvaluateSlate(resumed))
}
