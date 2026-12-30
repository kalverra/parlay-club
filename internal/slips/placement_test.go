package slips_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

func seedPlacementOdds(
	t *testing.T,
	store *db.Store,
	gameID string,
	at time.Time,
	rows ...db.Odds,
) {
	t.Helper()
	for i := range rows {
		rows[i].GameID = gameID
		rows[i].FetchedAt = at
	}
	_, err := store.UpsertOdds(t.Context(), rows)
	require.NoError(t, err)
}

func livePlacementLeg(
	t *testing.T,
	store *db.Store,
	slip db.Slip,
	user db.User,
	gameID, team, selection string,
	line float64,
) db.Leg {
	t.Helper()
	leg, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID:     slip.ID,
		UserID:     user.ID,
		GameID:     new(gameID),
		MarketType: "SPREAD",
		Selection:  selection,
		Team:       new(team),
		Side:       new("TEAM"),
		Line:       new(line),
		Odds:       -110,
	})
	require.NoError(t, err)
	return leg
}

func TestSetPlacedCapturesCoOpPlacementSnapshotsPerMember(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()
	book := "draftkings"
	_, err := f.store.SetUserHomeBook(ctx, f.ada.ID, &book)
	require.NoError(t, err)

	adaLeg := livePlacementLeg(t, f.store, f.slip, f.ada, f.upcoming, "BUF", "BUF -2.5", -2.5)
	samLeg := livePlacementLeg(t, f.store, f.slip, f.sam, f.upcoming, "MIA", "MIA +2.5", 2.5)

	t1 := testNow.Add(-2 * time.Hour)
	seedPlacementOdds(t, f.store, f.upcoming, t1,
		db.Odds{Book: "draftkings", MarketType: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-2.5), Price: -115},
		db.Odds{Book: "draftkings", MarketType: "SPREAD", Team: "MIA", Side: "TEAM", Line: new(2.5), Price: -105},
		db.Odds{Book: "fanduel", MarketType: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-2.5), Price: -120},
		db.Odds{Book: "fanduel", MarketType: "SPREAD", Team: "MIA", Side: "TEAM", Line: new(2.5), Price: -100},
	)

	require.NoError(t, f.store.SetSlipStatus(ctx, f.slip.ID, db.SlipLocked))
	require.NoError(t, f.service.SetPlaced(ctx, f.ada.ID, f.slip.ID, true))

	adaSnaps, err := f.store.LegPlacementSnapshotsForSlipUser(ctx, f.slip.ID, f.ada.ID)
	require.NoError(t, err)
	require.Len(t, adaSnaps, 2, "Co-Op snapshots every leg on the slip")
	for _, legID := range []int64{adaLeg.ID, samLeg.ID} {
		snap, ok := adaSnaps[legID]
		require.True(t, ok)
		assert.Equal(t, "draftkings", snap.Book)
		assert.Equal(t, testNow, snap.PlacedAt)
		require.NotNil(t, snap.HitPct)
		assert.GreaterOrEqual(t, *snap.HitPct, 1)
		assert.LessOrEqual(t, *snap.HitPct, 99)
	}
	assert.Equal(t, new(-2.5), adaSnaps[adaLeg.ID].Line)
	assert.Equal(t, -115, adaSnaps[adaLeg.ID].Price)
	assert.Equal(t, new(2.5), adaSnaps[samLeg.ID].Line)
	assert.Equal(t, -105, adaSnaps[samLeg.ID].Price)

	// The market moves before Sam places. Sam's snapshot uses Sam's own quote
	// (FanDuel, since Sam has no home book) while Ada's placement stays put.
	t2 := testNow.Add(-time.Hour)
	seedPlacementOdds(t, f.store, f.upcoming, t2,
		db.Odds{Book: "fanduel", MarketType: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-3.5), Price: -125},
		db.Odds{Book: "fanduel", MarketType: "SPREAD", Team: "MIA", Side: "TEAM", Line: new(3.5), Price: -110},
		db.Odds{Book: "draftkings", MarketType: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-3.5), Price: -110},
		db.Odds{Book: "draftkings", MarketType: "SPREAD", Team: "MIA", Side: "TEAM", Line: new(3.5), Price: -110},
	)
	require.NoError(t, f.service.SetPlaced(ctx, f.sam.ID, f.slip.ID, true))

	samSnaps, err := f.store.LegPlacementSnapshotsForSlipUser(ctx, f.slip.ID, f.sam.ID)
	require.NoError(t, err)
	require.Len(t, samSnaps, 2)
	assert.Equal(t, "fanduel", samSnaps[adaLeg.ID].Book)
	assert.Equal(t, new(-3.5), samSnaps[adaLeg.ID].Line)
	assert.Equal(t, -125, samSnaps[adaLeg.ID].Price)
	assert.Equal(t, new(3.5), samSnaps[samLeg.ID].Line)
	assert.Equal(t, -110, samSnaps[samLeg.ID].Price)

	adaSnaps, err = f.store.LegPlacementSnapshotsForSlipUser(ctx, f.slip.ID, f.ada.ID)
	require.NoError(t, err)
	require.Len(t, adaSnaps, 2)
	assert.Equal(t, -115, adaSnaps[adaLeg.ID].Price, "Sam placing does not rewrite Ada's snapshot")

	// Unmarking placed clears only that member's snapshots.
	require.NoError(t, f.service.SetPlaced(ctx, f.ada.ID, f.slip.ID, false))
	adaSnaps, err = f.store.LegPlacementSnapshotsForSlipUser(ctx, f.slip.ID, f.ada.ID)
	require.NoError(t, err)
	assert.Empty(t, adaSnaps)
	samSnaps, err = f.store.LegPlacementSnapshotsForSlipUser(ctx, f.slip.ID, f.sam.ID)
	require.NoError(t, err)
	assert.Len(t, samSnaps, 2)
}

func TestPlacementSnapshotFallsBackToStoredLegQuote(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()
	leg, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID:     f.slip.ID,
		UserID:     f.ada.ID,
		MarketType: "OTHER",
		Selection:  "MVP",
		Line:       new(2.5),
		Odds:       150,
	})
	require.NoError(t, err)

	require.NoError(t, f.store.SetSlipStatus(ctx, f.slip.ID, db.SlipLocked))
	require.NoError(t, f.service.SetPlaced(ctx, f.ada.ID, f.slip.ID, true))

	snaps, err := f.store.LegPlacementSnapshotsForSlipUser(ctx, f.slip.ID, f.ada.ID)
	require.NoError(t, err)
	require.Len(t, snaps, 1)
	snap := snaps[leg.ID]
	assert.Empty(t, snap.Book)
	assert.Equal(t, new(2.5), snap.Line)
	assert.Equal(t, 150, snap.Price)
	require.NotNil(t, snap.HitPct)
	assert.Equal(t, 40, *snap.HitPct, "unquoted OTHER falls back to the stored price's implied chance")
}

func TestSetWagerCapturesPlacementSnapshotsOnNonOpenSlips(t *testing.T) {
	t.Parallel()

	input := slips.WagerInput{Book: "DraftKings", Stake: 25, Odds: 150}

	t.Run("LOCKED slip auto-places and snapshots the live quote", func(t *testing.T) {
		t.Parallel()

		f := newFixture(t)
		ctx := t.Context()
		book := "draftkings"
		_, err := f.store.SetUserHomeBook(ctx, f.ada.ID, &book)
		require.NoError(t, err)
		leg := livePlacementLeg(t, f.store, f.slip, f.ada, f.upcoming, "BUF", "BUF -2.5", -2.5)
		seedPlacementOdds(t, f.store, f.upcoming, testNow.Add(-2*time.Hour),
			db.Odds{Book: "draftkings", MarketType: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-2.5), Price: -115},
		)
		require.NoError(t, f.store.SetSlipStatus(ctx, f.slip.ID, db.SlipLocked))

		_, err = f.service.SetWager(ctx, f.ada.ID, f.slip.ID, input)
		require.NoError(t, err)

		snaps, err := f.store.LegPlacementSnapshotsForSlipUser(ctx, f.slip.ID, f.ada.ID)
		require.NoError(t, err)
		require.Len(t, snaps, 1, "locked Co-Op wager snapshots every leg on the slip")
		snap := snaps[leg.ID]
		assert.Equal(t, "draftkings", snap.Book)
		assert.Equal(t, -115, snap.Price)
		assert.Equal(t, testNow, snap.PlacedAt)

		// Saving an updated wager after placement leaves the placed quote final.
		seedPlacementOdds(t, f.store, f.upcoming, testNow.Add(-time.Hour),
			db.Odds{Book: "draftkings", MarketType: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-2.5), Price: -125},
		)
		_, err = f.service.SetWager(ctx, f.ada.ID, f.slip.ID, input)
		require.NoError(t, err)
		snaps, err = f.store.LegPlacementSnapshotsForSlipUser(ctx, f.slip.ID, f.ada.ID)
		require.NoError(t, err)
		assert.Equal(t, -115, snaps[leg.ID].Price)
		assert.Equal(t, testNow, snaps[leg.ID].PlacedAt)
	})

	t.Run("OPEN slip does not place or snapshot", func(t *testing.T) {
		t.Parallel()

		f := newFixture(t)
		ctx := t.Context()
		livePlacementLeg(t, f.store, f.slip, f.ada, f.upcoming, "BUF", "BUF -2.5", -2.5)

		_, err := f.service.SetWager(ctx, f.ada.ID, f.slip.ID, input)
		require.NoError(t, err)

		snaps, err := f.store.LegPlacementSnapshotsForSlipUser(ctx, f.slip.ID, f.ada.ID)
		require.NoError(t, err)
		assert.Empty(t, snaps)
	})
}

func TestSetPlacedVersusIsolatesMemberSnapshots(t *testing.T) {
	t.Parallel()

	f := newVersusServiceFixture(t)
	ctx := t.Context()
	slip := f.createVersusSlip(t, 1, db.VersusRules{ChanceRule: db.ChanceRuleNone}, f.ada, f.ben)

	adaLeg, err := f.svc.AddLeg(ctx, f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		GameID:     new(f.game.ID),
		MarketType: "SPREAD",
		Selection:  "KC -2.5",
		Team:       new("KC"),
		Side:       new("TEAM"),
		Line:       new(-2.5),
		Odds:       -110,
	})
	require.NoError(t, err)
	benLeg, err := f.svc.AddLeg(ctx, f.ben.ID, db.Leg{
		SlipID:     slip.ID,
		GameID:     new(f.game2.ID),
		MarketType: "SPREAD",
		Selection:  "SF -3.5",
		Team:       new("SF"),
		Side:       new("TEAM"),
		Line:       new(-3.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	// Saving a wager on an OPEN Versus slip does not mark placed or snapshot.
	_, err = f.svc.SetWager(ctx, f.ada.ID, slip.ID, slips.WagerInput{Stake: 10, Odds: 150})
	require.NoError(t, err)
	snaps, err := f.store.LegPlacementSnapshotsForSlipUser(ctx, slip.ID, f.ada.ID)
	require.NoError(t, err)
	assert.Empty(t, snaps)

	require.NoError(t, f.svc.SetPlaced(ctx, f.ada.ID, slip.ID, true))
	require.NoError(t, f.svc.SetPlaced(ctx, f.ben.ID, slip.ID, true))

	adaSnaps, err := f.store.LegPlacementSnapshotsForSlipUser(ctx, slip.ID, f.ada.ID)
	require.NoError(t, err)
	require.Len(t, adaSnaps, 1, "Ada snapshots only her own leg")
	assert.Contains(t, adaSnaps, adaLeg.ID)
	assert.NotContains(t, adaSnaps, benLeg.ID)

	benSnaps, err := f.store.LegPlacementSnapshotsForSlipUser(ctx, slip.ID, f.ben.ID)
	require.NoError(t, err)
	require.Len(t, benSnaps, 1, "Ben snapshots only his own leg")
	assert.Contains(t, benSnaps, benLeg.ID)
	assert.NotContains(t, benSnaps, adaLeg.ID)

	// Changing Ada's pick clears only Ada's placement snapshot while the leg row
	// stays put, so the clear cannot pass through the leg foreign-key cascade.
	changed := adaLeg
	changed.Selection = "SF -3.5"
	changed.Team = new("SF")
	changed.Line = new(-3.5)
	_, err = f.svc.UpdateLeg(ctx, f.ada.ID, changed)
	require.NoError(t, err)
	adaSnaps, err = f.store.LegPlacementSnapshotsForSlipUser(ctx, slip.ID, f.ada.ID)
	require.NoError(t, err)
	assert.Empty(t, adaSnaps)
	benSnaps, err = f.store.LegPlacementSnapshotsForSlipUser(ctx, slip.ID, f.ben.ID)
	require.NoError(t, err)
	assert.Len(t, benSnaps, 1, "Ada's edit leaves Ben's snapshot intact")
}

func TestRemoveMemberClearsTheirPlacementSnapshots(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()
	adaLeg := livePlacementLeg(t, f.store, f.slip, f.ada, f.upcoming, "BUF", "BUF -2.5", -2.5)

	hit := 52
	for _, user := range []db.User{f.ada, f.sam} {
		require.NoError(t, f.store.SetSlipMemberPlaced(ctx, f.slip.ID, user.ID, &testNow))
		require.NoError(t, f.store.UpsertLegPlacementSnapshots(ctx, f.slip.ID, user.ID, []db.LegPlacementSnapshot{{
			LegID: adaLeg.ID, Book: "draftkings", Line: new(-2.5), Price: -115, HitPct: &hit, PlacedAt: testNow,
		}}))
	}

	// Sam owns no legs, so only the explicit cleanup removes his rows for Ada's leg.
	require.NoError(t, f.service.RemoveMember(ctx, f.ada.ID, f.slip.ID, f.sam.ID))

	samSnaps, err := f.store.LegPlacementSnapshotsForSlipUser(ctx, f.slip.ID, f.sam.ID)
	require.NoError(t, err)
	assert.Empty(t, samSnaps)
	adaSnaps, err := f.store.LegPlacementSnapshotsForSlipUser(ctx, f.slip.ID, f.ada.ID)
	require.NoError(t, err)
	assert.Len(t, adaSnaps, 1, "the departing member's cleanup leaves other members' snapshots intact")
}

func TestCoOpLegEditClearsPlacementSnapshotsForEveryone(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()
	adaLeg, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: f.slip.ID, UserID: f.ada.ID, GameID: new(f.upcoming),
		MarketType: "ML", Selection: "BUF ML", Team: new("BUF"), Side: new("TEAM"), Odds: -110,
	})
	require.NoError(t, err)
	_, err = f.store.CreateLeg(ctx, db.Leg{
		SlipID: f.slip.ID, UserID: f.sam.ID, GameID: new(f.upcoming),
		MarketType: "ML", Selection: "MIA ML", Team: new("MIA"), Side: new("TEAM"), Odds: -110,
	})
	require.NoError(t, err)

	require.NoError(t, f.store.SetSlipStatus(ctx, f.slip.ID, db.SlipLocked))
	require.NoError(t, f.service.SetPlaced(ctx, f.ada.ID, f.slip.ID, true))
	require.NoError(t, f.service.SetPlaced(ctx, f.sam.ID, f.slip.ID, true))
	for _, user := range []db.User{f.ada, f.sam} {
		snaps, err := f.store.LegPlacementSnapshotsForSlipUser(ctx, f.slip.ID, user.ID)
		require.NoError(t, err)
		assert.Len(t, snaps, 2)
	}

	require.NoError(t, f.service.Reopen(ctx, f.ada.ID, f.slip.ID))
	_, err = f.service.UpdateLeg(ctx, f.ada.ID, db.Leg{
		ID: adaLeg.ID, GameID: new(f.upcoming), MarketType: "ML",
		Selection: "MIA ML", Team: new("MIA"), Side: new("TEAM"), Odds: -110,
	})
	require.NoError(t, err)

	members, err := f.store.SlipMembers(ctx, f.slip.ID)
	require.NoError(t, err)
	for _, member := range members {
		assert.Nil(t, member.PlacedAt)
	}
	for _, user := range []db.User{f.ada, f.sam} {
		snaps, err := f.store.LegPlacementSnapshotsForSlipUser(ctx, f.slip.ID, user.ID)
		require.NoError(t, err)
		assert.Empty(t, snaps)
	}
}

func TestLoadViewExposesOnlyViewerPlacementSnapshots(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	ctx := t.Context()
	adaLeg := livePlacementLeg(t, f.store, f.slip, f.ada, f.upcoming, "BUF", "BUF -2.5", -2.5)
	require.NoError(t, f.store.SetSlipStatus(ctx, f.slip.ID, db.SlipLocked))

	hit := 52
	require.NoError(t, f.store.UpsertLegPlacementSnapshots(ctx, f.slip.ID, f.ada.ID, []db.LegPlacementSnapshot{{
		LegID: adaLeg.ID, Book: "draftkings", Line: new(-2.5), Price: -115, HitPct: &hit, PlacedAt: testNow,
	}}))
	require.NoError(t, f.store.UpsertLegPlacementSnapshots(ctx, f.slip.ID, f.sam.ID, []db.LegPlacementSnapshot{{
		LegID: adaLeg.ID, Book: "fanduel", Line: new(-3.5), Price: -125, HitPct: &hit, PlacedAt: testNow,
	}}))

	adaView, err := slips.LoadView(ctx, f.store, f.slip, f.ada.ID, testNow)
	require.NoError(t, err)
	require.Len(t, adaView.PlacementSnapshots, 1)
	assert.Equal(t, -115, adaView.PlacementSnapshots[adaLeg.ID].Price)
	assert.Equal(t, "draftkings", adaView.PlacementSnapshots[adaLeg.ID].Book)

	samView, err := slips.LoadView(ctx, f.store, f.slip, f.sam.ID, testNow)
	require.NoError(t, err)
	require.Len(t, samView.PlacementSnapshots, 1)
	assert.Equal(t, -125, samView.PlacementSnapshots[adaLeg.ID].Price)
	assert.Equal(t, "fanduel", samView.PlacementSnapshots[adaLeg.ID].Book)

	signedOut, err := slips.LoadView(ctx, f.store, f.slip, 0, testNow)
	require.NoError(t, err)
	assert.Nil(t, signedOut.PlacementSnapshots, "public share views never receive placement snapshots")
}

func TestLoadViewSkipsPlacementSnapshotQueryWhenSignedOut(t *testing.T) {
	t.Parallel()

	slip := db.Slip{ID: 42, WeekID: 10, Status: db.SlipLocked, Mode: db.SlipModeCoOp}
	store := &countingViewStore{
		legsBySlip:    map[int64][]db.Leg{42: {viewLeg(101, 42, 1, "g1")}},
		membersBySlip: map[int64][]db.SlipMember{42: {{User: db.User{ID: 1, Name: "Ada"}}}},
		gamesByWeek:   map[int64][]db.Game{10: viewGames()},
		snapshots: map[int64]map[int64]db.LegPlacementSnapshot{
			42: {101: {LegID: 101, UserID: 1, Price: -115}},
		},
	}

	view, err := slips.LoadView(t.Context(), store, slip, 1, viewBeforeReveal)
	require.NoError(t, err)
	assert.Equal(t, 1, store.placementSnapshotCalls)
	assert.Equal(t, []int64{1}, store.gotSnapshotUser)
	assert.Equal(t, -115, view.PlacementSnapshots[101].Price)

	store.placementSnapshotCalls = 0
	store.gotSnapshotUser = nil
	signedOut, err := slips.LoadView(t.Context(), store, slip, 0, viewBeforeReveal)
	require.NoError(t, err)
	assert.Zero(t, store.placementSnapshotCalls, "viewer 0 never reads placement snapshots")
	assert.Nil(t, signedOut.PlacementSnapshots)
}
