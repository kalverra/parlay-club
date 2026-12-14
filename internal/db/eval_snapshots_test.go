package db_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
)

func TestEvalWatermarkChangesOnSettledInputs(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := openTestStore(t)

	wm0, err := store.EvalWatermark(ctx)
	require.NoError(t, err)
	assert.NotEmpty(t, wm0)

	week, err := store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)

	// A scheduled game should not change the settled watermark.
	_, err = store.UpsertGame(ctx, db.Game{
		ID:       "g-sched",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		HomeName: "Buffalo Bills",
		AwayName: "Miami Dolphins",
		Kickoff:  time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	wmSched, err := store.EvalWatermark(ctx)
	require.NoError(t, err)
	assert.Equal(t, wm0, wmSched)

	// Archiving an espn:summary:* response for a scheduled (non-final) game
	// must NOT change the settled watermark.
	require.NoError(t, store.SaveAPIResponse(ctx, archive.Record{
		Source:    "espn",
		Key:       "espn:summary:g-sched",
		Method:    "GET",
		URL:       "https://site.api.espn.com/summary",
		Status:    200,
		FetchedAt: time.Date(2025, 9, 7, 15, 0, 0, 0, time.UTC),
		Body:      []byte(`{"upcoming":true}`),
	}))
	wmSchedSummary, err := store.EvalWatermark(ctx)
	require.NoError(t, err)
	assert.Equal(t, wm0, wmSchedSummary)

	// Transitioning or adding a FINAL game must change the watermark.
	_, err = store.UpsertGame(ctx, db.Game{
		ID:        "g-final",
		WeekID:    week.ID,
		HomeTeam:  "KC",
		AwayTeam:  "BAL",
		HomeName:  "Kansas City Chiefs",
		AwayName:  "Baltimore Ravens",
		Kickoff:   time.Date(2025, 9, 7, 20, 20, 0, 0, time.UTC),
		Status:    db.GameFinal,
		HomeScore: new(27),
		AwayScore: new(20),
	})
	require.NoError(t, err)

	wmFinal, err := store.EvalWatermark(ctx)
	require.NoError(t, err)
	assert.NotEqual(t, wm0, wmFinal)

	// Recording an nflverse season sync without alias changes must NOT change
	// the watermark, even when fetched_at advances.
	require.NoError(t, store.RecordSync(ctx, "nflverse:season:2025", time.Date(2025, 9, 9, 12, 0, 0, 0, time.UTC), nil))
	wmNflverseSync, err := store.EvalWatermark(ctx)
	require.NoError(t, err)
	assert.Equal(t, wmFinal, wmNflverseSync)

	require.NoError(
		t,
		store.RecordSync(ctx, "nflverse:season:2025", time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC), nil),
	)
	wmNflverseSync2, err := store.EvalWatermark(ctx)
	require.NoError(t, err)
	assert.Equal(t, wmFinal, wmNflverseSync2)

	// Adding a new player alias must change the watermark; re-upserting the
	// same alias must leave it unchanged.
	changed, err := store.UpsertNFLversePlayerAliases(ctx, []db.NFLversePlayerAlias{
		{
			ESPNID:    "3139477",
			NormName:  "patrick mahomes",
			UpdatedAt: time.Date(2025, 9, 9, 12, 0, 0, 0, time.UTC),
		},
	})
	require.NoError(t, err)
	assert.True(t, changed)
	wmAlias, err := store.EvalWatermark(ctx)
	require.NoError(t, err)
	assert.NotEqual(t, wmFinal, wmAlias)

	changed, err = store.UpsertNFLversePlayerAliases(ctx, []db.NFLversePlayerAlias{
		{
			ESPNID:    "3139477",
			NormName:  "patrick mahomes",
			UpdatedAt: time.Date(2025, 9, 10, 12, 0, 0, 0, time.UTC),
		},
	})
	require.NoError(t, err)
	assert.False(t, changed)
	wmAliasRepeat, err := store.EvalWatermark(ctx)
	require.NoError(t, err)
	assert.Equal(t, wmAlias, wmAliasRepeat)

	// Archiving an espn:summary:* response must change the watermark.
	require.NoError(t, store.SaveAPIResponse(ctx, archive.Record{
		Source:    "espn",
		Key:       "espn:summary:g-final",
		Method:    "GET",
		URL:       "https://site.api.espn.com/summary",
		Status:    200,
		FetchedAt: time.Date(2025, 9, 8, 2, 0, 0, 0, time.UTC),
		Body:      []byte(`{}`),
	}))
	wmEspn, err := store.EvalWatermark(ctx)
	require.NoError(t, err)
	assert.NotEqual(t, wmAlias, wmEspn)
}

func TestEvalWatermarkAdvancesOnSummaryReplacement(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, database := openTestStore(t)

	week, err := store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:        "401",
		WeekID:    week.ID,
		HomeTeam:  "KC",
		AwayTeam:  "BAL",
		HomeName:  "Kansas City Chiefs",
		AwayName:  "Baltimore Ravens",
		Kickoff:   time.Date(2025, 9, 7, 20, 20, 0, 0, time.UTC),
		Status:    db.GameFinal,
		HomeScore: new(27),
		AwayScore: new(20),
	})
	require.NoError(t, err)

	save := func(body string) string {
		t.Helper()
		require.NoError(t, store.SaveAPIResponse(ctx, archive.Record{
			Source:    "espn",
			Key:       db.ArchiveSummaryKey("401"),
			Method:    "GET",
			URL:       "https://site.api.espn.com/summary",
			Status:    200,
			FetchedAt: time.Date(2025, 9, 8, 2, 0, 0, 0, time.UTC),
			Body:      []byte(body),
		}))
		watermark, err := store.EvalWatermark(ctx)
		require.NoError(t, err)
		return watermark
	}

	first := save(`{"v":1}`)
	second := save(`{"v":2}`)
	third := save(`{"v":3}`)

	assert.NotEqual(t, first, second, "a replaced summary row advances the watermark")
	assert.NotEqual(t, second, third)
	assert.Equal(t, 1, archiveRowCount(t, database, "SELECT count(*) FROM api_responses"),
		"the watermark moves even though one row survives")
}

func TestEvalSnapshotUpsertAndGet(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := openTestStore(t)

	_, err := store.EvalSnapshot(ctx, "market:all")
	require.ErrorIs(t, err, db.ErrEvalSnapshotNotFound)

	t1 := time.Date(2025, 9, 10, 14, 0, 0, 0, time.UTC)
	require.NoError(t, store.UpsertEvalSnapshot(ctx, db.EvalSnapshotRow{
		ScopeKey:    "market:all",
		Watermark:   "wm-1",
		Version:     "v1",
		PayloadJSON: `{"coverage":{"final_games":1}}`,
		ComputedAt:  t1,
	}))

	got, err := store.EvalSnapshot(ctx, "market:all")
	require.NoError(t, err)
	assert.Equal(t, "market:all", got.ScopeKey)
	assert.Equal(t, "wm-1", got.Watermark)
	assert.Equal(t, "v1", got.Version)
	assert.JSONEq(t, `{"coverage":{"final_games":1}}`, got.PayloadJSON)
	assert.True(t, t1.Equal(got.ComputedAt))

	// Upsert updates existing row.
	t2 := t1.Add(time.Hour)
	require.NoError(t, store.UpsertEvalSnapshot(ctx, db.EvalSnapshotRow{
		ScopeKey:    "market:all",
		Watermark:   "wm-2",
		Version:     "v2",
		PayloadJSON: `{"coverage":{"final_games":2}}`,
		ComputedAt:  t2,
	}))

	updated, err := store.EvalSnapshot(ctx, "market:all")
	require.NoError(t, err)
	assert.Equal(t, "wm-2", updated.Watermark)
	assert.Equal(t, "v2", updated.Version)
	assert.JSONEq(t, `{"coverage":{"final_games":2}}`, updated.PayloadJSON)
	assert.True(t, t2.Equal(updated.ComputedAt))
}
