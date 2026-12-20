package db_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
)

func TestEvalGameCacheUpsertAndEntries(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := openTestStore(t)

	entries, err := store.EvalGameCacheEntries(ctx)
	require.NoError(t, err)
	assert.Empty(t, entries)

	t1 := time.Date(2025, 9, 10, 14, 0, 0, 0, time.UTC)
	require.NoError(t, store.UpsertEvalGameCache(ctx, db.EvalGameCacheRow{
		GameID:      "g1",
		Version:     "v1",
		Fingerprint: "fp-1",
		PayloadGzip: []byte{0x1f, 0x8b, 0x01},
		UpdatedAt:   t1,
	}))
	require.NoError(t, store.UpsertEvalGameCache(ctx, db.EvalGameCacheRow{
		GameID:      "g2",
		Version:     "v1",
		Fingerprint: "fp-2",
		PayloadGzip: []byte{0x1f, 0x8b, 0x02},
		UpdatedAt:   t1,
	}))

	entries, err = store.EvalGameCacheEntries(ctx)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	assert.Equal(t, "v1", entries["g1"].Version)
	assert.Equal(t, "fp-1", entries["g1"].Fingerprint)
	assert.Equal(t, []byte{0x1f, 0x8b, 0x01}, entries["g1"].PayloadGzip)
	assert.True(t, t1.Equal(entries["g1"].UpdatedAt))

	// Upsert updates existing row without disturbing sibling rows.
	t2 := t1.Add(time.Hour)
	require.NoError(t, store.UpsertEvalGameCache(ctx, db.EvalGameCacheRow{
		GameID:      "g1",
		Version:     "v2",
		Fingerprint: "fp-1b",
		PayloadGzip: []byte{0x1f, 0x8b, 0x03},
		UpdatedAt:   t2,
	}))

	entries, err = store.EvalGameCacheEntries(ctx)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	assert.Equal(t, "v2", entries["g1"].Version)
	assert.Equal(t, "fp-1b", entries["g1"].Fingerprint)
	assert.Equal(t, []byte{0x1f, 0x8b, 0x03}, entries["g1"].PayloadGzip)
	assert.True(t, t2.Equal(entries["g1"].UpdatedAt))
	assert.Equal(t, "fp-2", entries["g2"].Fingerprint)
}

func TestEvalGameInputs(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := openTestStore(t)

	// Empty database still returns the alias fingerprint and a non-nil map.
	inputs, err := store.EvalGameInputs(ctx)
	require.NoError(t, err)
	assert.Equal(t, "0:", inputs.AliasFingerprint)
	assert.NotNil(t, inputs.SummaryIDByGame)
	assert.Empty(t, inputs.SummaryIDByGame)

	week, err := store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	for _, g := range []db.Game{
		{
			ID:       "g-sched",
			WeekID:   week.ID,
			HomeTeam: "BUF",
			AwayTeam: "MIA",
			HomeName: "Buffalo Bills",
			AwayName: "Miami Dolphins",
			Kickoff:  time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC),
			Status:   db.GameScheduled,
		},
		{
			ID:        "g-final-1",
			WeekID:    week.ID,
			HomeTeam:  "KC",
			AwayTeam:  "BAL",
			HomeName:  "Kansas City Chiefs",
			AwayName:  "Baltimore Ravens",
			Kickoff:   time.Date(2025, 9, 7, 20, 20, 0, 0, time.UTC),
			Status:    db.GameFinal,
			HomeScore: new(27),
			AwayScore: new(20),
		},
		{
			ID:        "g-final-2",
			WeekID:    week.ID,
			HomeTeam:  "DET",
			AwayTeam:  "GB",
			HomeName:  "Detroit Lions",
			AwayName:  "Green Bay Packers",
			Kickoff:   time.Date(2025, 9, 8, 0, 15, 0, 0, time.UTC),
			Status:    db.GameFinal,
			HomeScore: new(24),
			AwayScore: new(17),
		},
	} {
		_, err = store.UpsertGame(ctx, g)
		require.NoError(t, err)
	}

	saveSummary := func(gameID, body string) {
		t.Helper()
		require.NoError(t, store.SaveAPIResponse(ctx, archive.Record{
			Source:    "espn",
			Key:       db.ArchiveSummaryKey(gameID),
			Method:    "GET",
			URL:       "https://site.api.espn.com/summary",
			Status:    200,
			FetchedAt: time.Date(2025, 9, 8, 2, 0, 0, 0, time.UTC),
			Body:      []byte(body),
		}))
	}

	saveSummary("g-sched", `{"sched":true}`)
	saveSummary("g-final-1", `{"v":1}`)
	saveSummary("g-final-2", `{"v":1}`)

	changed, err := store.UpsertNFLversePlayerAliases(ctx, []db.NFLversePlayerAlias{
		{
			ESPNID:    "3139477",
			NormName:  "patrick mahomes",
			UpdatedAt: time.Date(2025, 9, 9, 12, 0, 0, 0, time.UTC),
		},
	})
	require.NoError(t, err)
	assert.True(t, changed)

	inputs1, err := store.EvalGameInputs(ctx)
	require.NoError(t, err)
	assert.Equal(t, "1:3139477:patrick mahomes", inputs1.AliasFingerprint)
	assert.NotContains(t, inputs1.SummaryIDByGame, "g-sched")
	assert.Positive(t, inputs1.SummaryIDByGame["g-final-1"])
	assert.Positive(t, inputs1.SummaryIDByGame["g-final-2"])

	// Replacing one final game's summary advances only that game's row id.
	saveSummary("g-final-1", `{"v":2}`)
	inputs2, err := store.EvalGameInputs(ctx)
	require.NoError(t, err)
	assert.Greater(t, inputs2.SummaryIDByGame["g-final-1"], inputs1.SummaryIDByGame["g-final-1"])
	assert.Equal(t, inputs1.SummaryIDByGame["g-final-2"], inputs2.SummaryIDByGame["g-final-2"])
	assert.Equal(t, inputs1.AliasFingerprint, inputs2.AliasFingerprint)
}
