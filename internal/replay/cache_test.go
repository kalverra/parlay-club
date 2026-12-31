package replay_test

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/replay"
)

func seedGradedSlipForGroup(
	t *testing.T,
	store *db.Store,
	group db.Group,
	user db.User,
	week db.Week,
	title, gameID string,
	result parlay.Result,
) {
	t.Helper()
	ctx := t.Context()

	slip, err := store.CreateSlip(
		ctx,
		group.ID,
		week.ID,
		nil,
		title,
		db.SlateScopeFullWeek,
		1,
		[]int64{user.ID},
	)
	require.NoError(t, err)

	leg, err := store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     user.ID,
		GameID:     &gameID,
		MarketType: "ANYTIME_TD",
		PlayerName: new("James Cook"),
		Side:       new("YES"),
		Odds:       150,
		Selection:  "James Cook Anytime TD",
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, leg.ID, result, user.Name))
	require.NoError(t, store.SetSlipGrade(ctx, slip.ID, result, db.SlipGraded))
}

func TestCacheGetOrComputeAndInvalidate(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	groupA, userA := seedGroupAndMember(t, store, "ada")
	groupB, userB := seedGroupAndMember(t, store, "sam")

	week1, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:       "g-cache-1",
		WeekID:   week1.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Kickoff:  time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC),
		Status:   db.GameFinal,
	})
	require.NoError(t, err)
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     "g-cache-1",
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "BUF",
			Side:       "TEAM",
			Price:      -110,
			FetchedAt:  time.Date(2025, 9, 7, 16, 0, 0, 0, time.UTC),
		},
		{
			GameID:     "g-cache-1",
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "MIA",
			Side:       "TEAM",
			Price:      -110,
			FetchedAt:  time.Date(2025, 9, 7, 16, 0, 0, 0, time.UTC),
		},
	})
	require.NoError(t, err)

	seedGradedSlipForGroup(t, store, groupA, userA, week1, "Slip A1", "g-cache-1", parlay.Won)
	seedGradedSlipForGroup(t, store, groupB, userB, week1, "Slip B1", "g-cache-1", parlay.Lost)

	cache := replay.NewCache()

	// First compute for group A and group B (grades every settled slip).
	gradesA1, err := cache.GetOrCompute(ctx, store, groupA.ID, 2025)
	require.NoError(t, err)
	require.Len(t, gradesA1.SlipSummaries, 1)
	require.Len(t, gradesA1.Legs, 1)
	assert.NotEmpty(t, gradesA1.SlipSummaries)

	gradesB1, err := cache.GetOrCompute(ctx, store, groupB.ID, 2025)
	require.NoError(t, err)
	require.Len(t, gradesB1.SlipSummaries, 1)

	global1, err := cache.GetOrCompute(ctx, store, 0, 2025)
	require.NoError(t, err)
	require.Len(t, global1.SlipSummaries, 2)
	require.Len(t, global1.Legs, 2)

	// Add another settled slip to both groups in DB without invalidating yet.
	seedGradedSlipForGroup(t, store, groupA, userA, week1, "Slip A2", "g-cache-1", parlay.Won)
	seedGradedSlipForGroup(t, store, groupB, userB, week1, "Slip B2", "g-cache-1", parlay.Won)

	// Cache hits should still return 1 slip for both groups and 2 for global.
	hitA, err := cache.GetOrCompute(ctx, store, groupA.ID, 2025)
	require.NoError(t, err)
	assert.Len(t, hitA.SlipSummaries, 1)

	hitB, err := cache.GetOrCompute(ctx, store, groupB.ID, 2025)
	require.NoError(t, err)
	assert.Len(t, hitB.SlipSummaries, 1)

	hitGlobal, err := cache.GetOrCompute(ctx, store, 0, 2025)
	require.NoError(t, err)
	assert.Len(t, hitGlobal.SlipSummaries, 2)

	// Invalidate only group A: group A recomputes (2 slips), global recomputes
	// (4 slips), group B stays cached (1 slip).
	cache.InvalidateGroup(groupA.ID)

	// GetCached never computes: it is a miss before the cache fills and a hit
	// afterwards, and invalidation clears it again.
	fresh := replay.NewCache()
	_, ok := fresh.GetCached(groupA.ID, 2025)
	assert.False(t, ok, "cold cache should miss without replaying")
	_, err = fresh.GetOrCompute(ctx, store, groupA.ID, 2025)
	require.NoError(t, err)
	got, ok := fresh.GetCached(groupA.ID, 2025)
	assert.True(t, ok)
	assert.Len(t, got.SlipSummaries, 2)
	fresh.InvalidateGroup(groupA.ID)
	_, ok = fresh.GetCached(groupA.ID, 2025)
	assert.False(t, ok)

	gradesA2, err := cache.GetOrCompute(ctx, store, groupA.ID, 2025)
	require.NoError(t, err)
	assert.Len(t, gradesA2.SlipSummaries, 2)

	global2, err := cache.GetOrCompute(ctx, store, 0, 2025)
	require.NoError(t, err)
	assert.Len(t, global2.SlipSummaries, 4)

	stillCachedB, err := cache.GetOrCompute(ctx, store, groupB.ID, 2025)
	require.NoError(t, err)
	assert.Len(t, stillCachedB.SlipSummaries, 1)

	// InvalidateAll clears group B as well.
	cache.InvalidateAll()
	gradesB2, err := cache.GetOrCompute(ctx, store, groupB.ID, 2025)
	require.NoError(t, err)
	assert.Len(t, gradesB2.SlipSummaries, 2)
}

func TestCacheConcurrency(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	group, user := seedGroupAndMember(t, store, "concurrent")
	week1, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:       "g-conc-1",
		WeekID:   week1.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Kickoff:  time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC),
		Status:   db.GameFinal,
	})
	require.NoError(t, err)
	seedGradedSlipForGroup(t, store, group, user, week1, "Conc Slip 1", "g-conc-1", parlay.Won)

	cache := replay.NewCache()

	const workers = 16
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := range workers {
		go func(id int) {
			defer wg.Done()
			for j := range 10 {
				grades, err := cache.GetOrCompute(ctx, store, group.ID, 2025)
				assert.NoError(t, err)
				assert.Len(t, grades.SlipSummaries, 1)
				if (id+j)%5 == 0 {
					cache.InvalidateGroup(group.ID)
				}
				if (id+j)%7 == 0 {
					cache.InvalidateAll()
				}
			}
		}(i)
	}
	wg.Wait()
}
