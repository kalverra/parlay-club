package db_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestUpsertOddsRecordsPreKickoffPrimaryHistory(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := openTestStore(t)
	week := createTestWeek(t, store, 9)

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	scheduled := testSlateGame(week)
	scheduled.Kickoff = kickoff
	_, err := store.UpsertGame(ctx, scheduled)
	require.NoError(t, err)

	live := testSlateGame(week)
	live.ID = "live-game"
	live.Status = db.GameLive
	_, err = store.UpsertGame(ctx, live)
	require.NoError(t, err)

	final := testSlateGame(week)
	final.ID = "final-game"
	final.Status = db.GameFinal
	_, err = store.UpsertGame(ctx, final)
	require.NoError(t, err)

	t1 := time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 11, 7, 11, 0, 0, 0, time.UTC)
	t3 := time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)
	t4 := time.Date(2026, 11, 7, 13, 0, 0, 0, time.UTC)
	t5 := time.Date(2026, 11, 7, 14, 0, 0, 0, time.UTC)

	seed := []db.Odds{
		{
			GameID: scheduled.ID, Book: "draftkings", MarketType: "SPREAD", Team: "BUF",
			Side: "TEAM", Line: new(-2.5), Price: -110, FetchedAt: t1,
		},
		{
			GameID: scheduled.ID, Book: "draftkings", MarketType: "SPREAD", Team: "BUF",
			Side: "TEAM", Line: new(-1.5), IsAlt: true, Price: 130, FetchedAt: t1,
		},
		{
			GameID: scheduled.ID, Book: "draftkings", MarketType: "TOTAL",
			Side: "OVER", Line: new(43.5), Price: -110, FetchedAt: t1,
		},
		{
			GameID: scheduled.ID, Book: "draftkings", MarketType: "TEAM_TOTAL", Team: "BUF",
			Side: "OVER", Line: new(21.5), Price: 0, FetchedAt: t1,
		},
		{
			GameID: live.ID, Book: "draftkings", MarketType: "ML", Team: "BUF",
			Side: "TEAM", Price: -150, FetchedAt: t1,
		},
		{
			GameID: final.ID, Book: "draftkings", MarketType: "ML", Team: "BUF",
			Side: "TEAM", Price: -150, FetchedAt: t1,
		},
		{
			GameID: scheduled.ID, Book: "draftkings", MarketType: "ML", Team: "BUF",
			Side: "TEAM", Price: -120, FetchedAt: kickoff,
		},
	}
	_, err = store.UpsertOdds(ctx, seed)
	require.NoError(t, err)

	points, err := store.OddsHistoryForGame(ctx, scheduled.ID)
	require.NoError(t, err)
	require.Len(
		t,
		points,
		2,
		"primary pre-kickoff rows with a price only; alt, zero-price, at-kickoff, live, and final are skipped",
	)
	assert.Equal(t, "SPREAD", points[0].MarketType)
	assert.Equal(t, "-2.5", points[0].LineKey)
	assert.InDelta(t, -2.5, *points[0].Line, 0.001)
	assert.Equal(t, -110, points[0].Price)
	assert.Equal(t, t1, points[0].RecordedAt)
	assert.Equal(t, "TOTAL", points[1].MarketType)

	// Identical line and price at a newer fetch time does not duplicate history.
	repeat := make([]db.Odds, len(seed))
	copy(repeat, seed)
	for i := range repeat {
		if i == len(repeat)-1 {
			continue
		}
		repeat[i].FetchedAt = t2
	}
	_, err = store.UpsertOdds(ctx, repeat)
	require.NoError(t, err)
	points, err = store.OddsHistoryForGame(ctx, scheduled.ID)
	require.NoError(t, err)
	require.Len(t, points, 2)

	// A price change appends a snapshot.
	oldPrice := repeat[0]
	oldPrice.Price = -115
	oldPrice.FetchedAt = t3
	_, err = store.UpsertOdds(ctx, []db.Odds{oldPrice})
	require.NoError(t, err)
	points, err = store.OddsHistoryForGame(ctx, scheduled.ID)
	require.NoError(t, err)
	require.Len(t, points, 3)
	assert.Equal(t, -115, points[2].Price)
	assert.Equal(t, t3, points[2].RecordedAt)

	// A line change appends a snapshot under the new line key.
	movedLine := repeat[0]
	movedLine.Line = new(-3.5)
	movedLine.FetchedAt = t4
	_, err = store.UpsertOdds(ctx, []db.Odds{movedLine})
	require.NoError(t, err)
	points, err = store.OddsHistoryForGame(ctx, scheduled.ID)
	require.NoError(t, err)
	require.Len(t, points, 4)
	assert.Equal(t, "-3.5", points[3].LineKey)
	assert.InDelta(t, -3.5, *points[3].Line, 0.001)
	assert.Equal(t, t4, points[3].RecordedAt)

	// A line that reverts to the opening number still appends a snapshot.
	reverted := repeat[0]
	reverted.Line = new(-2.5)
	reverted.FetchedAt = t5
	_, err = store.UpsertOdds(ctx, []db.Odds{reverted})
	require.NoError(t, err)
	points, err = store.OddsHistoryForGame(ctx, scheduled.ID)
	require.NoError(t, err)
	require.Len(t, points, 5)
	assert.Equal(t, "-2.5", points[4].LineKey)
	assert.InDelta(t, -2.5, *points[4].Line, 0.001)
	assert.Equal(t, t5, points[4].RecordedAt)

	// No history rows exist for live or final games.
	for _, id := range []string{live.ID, final.ID} {
		gamePoints, historyErr := store.OddsHistoryForGame(ctx, id)
		require.NoError(t, historyErr)
		assert.Empty(t, gamePoints)
	}
}

func TestFirstSeenOddsForWeekReturnsOpeningQuotes(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := openTestStore(t)

	week := createTestWeek(t, store, 9)
	otherWeek := createTestWeek(t, store, 10)
	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)

	game := testSlateGame(week)
	game.Kickoff = kickoff
	_, err := store.UpsertGame(ctx, game)
	require.NoError(t, err)

	otherGame := testSlateGame(otherWeek)
	otherGame.ID = "other-game"
	otherGame.Kickoff = kickoff.AddDate(0, 0, 7)
	_, err = store.UpsertGame(ctx, otherGame)
	require.NoError(t, err)

	t1 := time.Date(2026, 11, 7, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 11, 7, 11, 0, 0, 0, time.UTC)

	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID: game.ID, Book: "draftkings", MarketType: "SPREAD", Team: "BUF",
			Side: "TEAM", Line: new(-2.5), Price: -110, FetchedAt: t1,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "TOTAL",
			Side: "OVER", Line: new(43.5), Price: -110, FetchedAt: t1,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "ML", Team: "BUF",
			Side: "TEAM", Price: -120, FetchedAt: t1,
		},
		{
			GameID: game.ID, Book: "fanduel", MarketType: "ML", Team: "BUF",
			Side: "TEAM", Price: -125, FetchedAt: t1,
		},
		{
			GameID: otherGame.ID, Book: "draftkings", MarketType: "SPREAD", Team: "KC",
			Side: "TEAM", Line: new(-1.5), Price: -110, FetchedAt: t1,
		},
	})
	require.NoError(t, err)

	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID: game.ID, Book: "draftkings", MarketType: "SPREAD", Team: "BUF",
			Side: "TEAM", Line: new(-3.5), Price: -115, FetchedAt: t2,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "TOTAL",
			Side: "OVER", Line: new(45.5), Price: -120, FetchedAt: t2,
		},
		{
			GameID: game.ID, Book: "draftkings", MarketType: "ML", Team: "BUF",
			Side: "TEAM", Price: -140, FetchedAt: t2,
		},
	})
	require.NoError(t, err)

	firstSeen, err := store.FirstSeenOddsForWeek(ctx, week.ID)
	require.NoError(t, err)
	require.Len(t, firstSeen, 4)

	byKey := make(map[string]db.Odds, len(firstSeen))
	for _, row := range firstSeen {
		byKey[row.Book+"|"+row.MarketType+"|"+row.Team+"|"+row.Side] = row
	}
	spread := byKey["draftkings|SPREAD|BUF|TEAM"]
	assert.Equal(t, new(-2.5), spread.Line, "the first-seen line survives later movement")
	assert.Equal(t, -110, spread.Price)
	assert.Equal(t, t1, spread.FetchedAt)

	total := byKey["draftkings|TOTAL||OVER"]
	assert.Equal(t, new(43.5), total.Line)
	assert.Equal(t, -110, total.Price)

	dkML := byKey["draftkings|ML|BUF|TEAM"]
	assert.Equal(t, -120, dkML.Price)
	fdML := byKey["fanduel|ML|BUF|TEAM"]
	assert.Equal(t, -125, fdML.Price)

	empty, err := store.FirstSeenOddsForWeek(ctx, 999999)
	require.NoError(t, err)
	assert.Empty(t, empty)
}

func TestLegPlacementSnapshotCRUD(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := openTestStore(t)

	ada := createUser(t, store, "Ada")
	ben := createUser(t, store, "Ben")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Sunday", 1, ada, ben)

	legFor := func(user db.User, selection string) db.Leg {
		leg, err := store.CreateLeg(ctx, db.Leg{
			SlipID: slip.ID, UserID: user.ID, MarketType: "SPREAD",
			Selection: selection, Team: new("BUF"), Side: new("TEAM"),
			Line: new(-2.5), Odds: -110,
		})
		require.NoError(t, err)
		return leg
	}
	adaLeg := legFor(ada, "BUF -2.5")
	benLeg := legFor(ben, "MIA +2.5")

	t1 := time.Date(2026, 11, 7, 16, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 11, 7, 17, 0, 0, 0, time.UTC)
	hit := 52

	require.NoError(t, store.UpsertLegPlacementSnapshots(ctx, slip.ID, ada.ID, []db.LegPlacementSnapshot{{
		LegID: adaLeg.ID, Book: "draftkings", Line: new(-2.5), Price: -110, HitPct: &hit, PlacedAt: t1,
	}}))
	require.NoError(t, store.UpsertLegPlacementSnapshots(ctx, slip.ID, ben.ID, []db.LegPlacementSnapshot{{
		LegID: benLeg.ID, Book: "fanduel", Line: new(2.5), Price: -105, PlacedAt: t1,
	}}))

	adaSnaps, err := store.LegPlacementSnapshotsForSlipUser(ctx, slip.ID, ada.ID)
	require.NoError(t, err)
	require.Len(t, adaSnaps, 1)
	adaSnap := adaSnaps[adaLeg.ID]
	assert.Equal(t, slip.ID, adaSnap.SlipID)
	assert.Equal(t, ada.ID, adaSnap.UserID)
	assert.Equal(t, "draftkings", adaSnap.Book)
	assert.Equal(t, new(-2.5), adaSnap.Line)
	assert.Equal(t, -110, adaSnap.Price)
	assert.Equal(t, &hit, adaSnap.HitPct)
	assert.Equal(t, t1, adaSnap.PlacedAt)

	benSnaps, err := store.LegPlacementSnapshotsForSlipUser(ctx, slip.ID, ben.ID)
	require.NoError(t, err)
	require.Len(t, benSnaps, 1)
	assert.ElementsMatch(t, []int64{benLeg.ID}, keysOf(benSnaps))

	// Upsert replaces the same (slip, user, leg) snapshot.
	updatedHit := 49
	require.NoError(t, store.UpsertLegPlacementSnapshots(ctx, slip.ID, ada.ID, []db.LegPlacementSnapshot{{
		LegID: adaLeg.ID, Book: "fanduel", Line: new(-3.5), Price: -120, HitPct: &updatedHit, PlacedAt: t2,
	}}))
	adaSnaps, err = store.LegPlacementSnapshotsForSlipUser(ctx, slip.ID, ada.ID)
	require.NoError(t, err)
	require.Len(t, adaSnaps, 1)
	adaSnap = adaSnaps[adaLeg.ID]
	assert.Equal(t, "fanduel", adaSnap.Book)
	assert.Equal(t, new(-3.5), adaSnap.Line)
	assert.Equal(t, -120, adaSnap.Price)
	assert.Equal(t, &updatedHit, adaSnap.HitPct)
	assert.Equal(t, t2, adaSnap.PlacedAt)

	// Deleting one member leaves the other member's snapshot intact.
	require.NoError(t, store.DeleteLegPlacementSnapshots(ctx, slip.ID, ada.ID))
	adaSnaps, err = store.LegPlacementSnapshotsForSlipUser(ctx, slip.ID, ada.ID)
	require.NoError(t, err)
	assert.Empty(t, adaSnaps)
	benSnaps, err = store.LegPlacementSnapshotsForSlipUser(ctx, slip.ID, ben.ID)
	require.NoError(t, err)
	require.Len(t, benSnaps, 1)

	// Deleting a leg cascades to its placement snapshot.
	require.NoError(t, store.DeleteLeg(ctx, benLeg.ID))
	benSnaps, err = store.LegPlacementSnapshotsForSlipUser(ctx, slip.ID, ben.ID)
	require.NoError(t, err)
	assert.Empty(t, benSnaps)

	// DeleteLegPlacementSnapshotsForSlip clears every member row on the slip.
	require.NoError(t, store.UpsertLegPlacementSnapshots(ctx, slip.ID, ada.ID, []db.LegPlacementSnapshot{{
		LegID: adaLeg.ID, Book: "draftkings", Line: new(-3.5), Price: -120, PlacedAt: t2,
	}}))
	require.NoError(t, store.UpsertLegPlacementSnapshots(ctx, slip.ID, ben.ID, []db.LegPlacementSnapshot{{
		LegID: adaLeg.ID, Book: "draftkings", Line: new(-3.5), Price: -120, PlacedAt: t2,
	}}))
	require.NoError(t, store.DeleteLegPlacementSnapshotsForSlip(ctx, slip.ID))
	for _, userID := range []int64{ada.ID, ben.ID} {
		snaps, readErr := store.LegPlacementSnapshotsForSlipUser(ctx, slip.ID, userID)
		require.NoError(t, readErr)
		assert.Empty(t, snaps)
	}

	// Deleting the slip cascades any remaining placement snapshot.
	require.NoError(t, store.UpsertLegPlacementSnapshots(ctx, slip.ID, ada.ID, []db.LegPlacementSnapshot{{
		LegID: adaLeg.ID, Book: "draftkings", Line: new(-3.5), Price: -120, PlacedAt: t2,
	}}))
	require.NoError(t, store.DeleteSlip(ctx, slip.ID))
	adaSnaps, err = store.LegPlacementSnapshotsForSlipUser(ctx, slip.ID, ada.ID)
	require.NoError(t, err)
	assert.Empty(t, adaSnaps)
}

func TestPlacementSnapshotWritesReuseOuterTransaction(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := openTestStore(t)

	ada := createUser(t, store, "Ada")
	ben := createUser(t, store, "Ben")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Sunday", 1, ada, ben)

	adaLeg, err := store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: ada.ID, MarketType: "SPREAD",
		Selection: "BUF -2.5", Team: new("BUF"), Side: new("TEAM"),
		Line: new(-2.5), Odds: -110,
	})
	require.NoError(t, err)
	benLeg, err := store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: ben.ID, MarketType: "SPREAD",
		Selection: "MIA +2.5", Team: new("MIA"), Side: new("TEAM"),
		Line: new(2.5), Odds: -110,
	})
	require.NoError(t, err)

	placedAt := time.Date(2026, 11, 7, 16, 0, 0, 0, time.UTC)
	require.NoError(t, store.UpsertLegPlacementSnapshots(ctx, slip.ID, ben.ID, []db.LegPlacementSnapshot{{
		LegID: benLeg.ID, Book: "draftkings", Line: new(2.5), Price: -110, PlacedAt: placedAt,
	}}))

	// Both the upsert and the delete must run on the outer transaction and roll
	// back with it.
	rollbackErr := errors.New("roll back placement writes")
	err = store.Tx(ctx, func(tx *db.Store) error {
		if err := tx.UpsertLegPlacementSnapshots(ctx, slip.ID, ada.ID, []db.LegPlacementSnapshot{{
			LegID: adaLeg.ID, Book: "draftkings", Line: new(-2.5), Price: -110, PlacedAt: placedAt,
		}}); err != nil {
			return err
		}
		if err := tx.DeleteLegPlacementSnapshots(ctx, slip.ID, ben.ID); err != nil {
			return err
		}
		return rollbackErr
	})
	require.ErrorIs(t, err, rollbackErr)

	adaSnaps, err := store.LegPlacementSnapshotsForSlipUser(ctx, slip.ID, ada.ID)
	require.NoError(t, err)
	assert.Empty(t, adaSnaps, "rolled-back upsert leaves no snapshot")
	benSnaps, err := store.LegPlacementSnapshotsForSlipUser(ctx, slip.ID, ben.ID)
	require.NoError(t, err)
	assert.Len(t, benSnaps, 1, "rolled-back delete leaves the original snapshot")
}

func TestPruneSettledWeeksDeletesOddsHistory(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := openTestStore(t)

	w7 := createTestWeek(t, store, 7)
	w8 := createTestWeek(t, store, 8)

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

	early := time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID: settled.ID, Book: "draftkings", MarketType: "SPREAD", Team: "BUF",
			Side: "TEAM", Line: new(-3.0), Price: -110, FetchedAt: early,
		},
		{
			GameID: current.ID, Book: "draftkings", MarketType: "SPREAD", Team: "KC",
			Side: "TEAM", Line: new(-1.5), Price: -110, FetchedAt: early,
		},
	})
	require.NoError(t, err)

	changed, err := store.PruneSettledWeeks(ctx, w8.ID)
	require.NoError(t, err)
	assert.True(t, changed)

	settledHistory, err := store.OddsHistoryForGame(ctx, settled.ID)
	require.NoError(t, err)
	assert.Empty(t, settledHistory, "settled-week odds history is pruned with odds")
	currentHistory, err := store.OddsHistoryForGame(ctx, current.ID)
	require.NoError(t, err)
	require.Len(t, currentHistory, 1, "current-week history stays")

	settledFirst, err := store.FirstSeenOddsForWeek(ctx, w7.ID)
	require.NoError(t, err)
	assert.Empty(t, settledFirst)
	currentFirst, err := store.FirstSeenOddsForWeek(ctx, w8.ID)
	require.NoError(t, err)
	require.Len(t, currentFirst, 1)

	changed, err = store.PruneSettledWeeks(ctx, w8.ID)
	require.NoError(t, err)
	assert.False(t, changed, "a repeated prune changes nothing")
}

func keysOf(snapshots map[int64]db.LegPlacementSnapshot) []int64 {
	keys := make([]int64, 0, len(snapshots))
	for id := range snapshots {
		keys = append(keys, id)
	}
	return keys
}
