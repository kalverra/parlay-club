package refresh

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

func TestReplaceSelectionLine(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		selection  string
		marketType string
		oldLine    float64
		newLine    float64
		want       string
	}{
		{
			name:       "total",
			selection:  "Over 42.5",
			marketType: "TOTAL",
			oldLine:    42.5,
			newLine:    41.5,
			want:       "Over 41.5",
		},
		{
			name:       "spread negative to integer",
			selection:  "BUF -3.5",
			marketType: "SPREAD",
			oldLine:    -3.5,
			newLine:    -3,
			want:       "BUF -3",
		},
		{
			name:       "spread positive to negative",
			selection:  "MIA +3",
			marketType: "SPREAD",
			oldLine:    3,
			newLine:    -1.5,
			want:       "MIA -1.5",
		},
		{
			name:       "spread negative to positive",
			selection:  "BUF -1.5",
			marketType: "SPREAD",
			oldLine:    -1.5,
			newLine:    2.5,
			want:       "BUF +2.5",
		},
		{
			name:       "player prop",
			selection:  "Josh Allen Over 240.5 Pass Yds",
			marketType: "PASS_YDS",
			oldLine:    240.5,
			newLine:    245.5,
			want:       "Josh Allen Over 245.5 Pass Yds",
		},
		{
			name:       "preserves number in player name",
			selection:  "Player 42 Over 42 Rush Yds",
			marketType: "RUSH_YDS",
			oldLine:    42,
			newLine:    43.5,
			want:       "Player 42 Over 43.5 Rush Yds",
		},
		{
			name:       "does not match partial decimal token",
			selection:  "Over 42.5",
			marketType: "TOTAL",
			oldLine:    42,
			newLine:    43,
			want:       "Over 42.5",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := replaceSelectionLine(tc.selection, tc.marketType, tc.oldLine, tc.newLine)
			assert.Equal(t, tc.want, got)
		})
	}
}

func seedLockedLegTestFixture(
	t *testing.T,
	now time.Time,
	kickoff time.Time,
) (*db.Store, db.User, db.Week, db.Game, db.Slip) {
	t.Helper()
	ctx := t.Context()

	store := openTestStore(t)
	user, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "google", "google-ada")
	require.NoError(t, err)
	group, err := store.Create(ctx, user.ID, "Sunday Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(ctx, 2026, 2, 9)
	require.NoError(t, err)

	game := storedGame(week.ID, kickoff)
	game.Kickoff = kickoff
	game.Status = db.GameScheduled
	game, err = store.UpsertGame(ctx, game)
	require.NoError(t, err)

	slip, err := store.CreateSlip(ctx, group.ID, week.ID, nil, "Week 9", db.SlateScopeFullWeek, 1, []int64{user.ID})
	require.NoError(t, err)
	require.NoError(t, store.SetSlipStatus(ctx, slip.ID, db.SlipLocked))

	_ = now
	return store, user, week, game, slip
}

func TestSyncUnplacedLegLinesConsensusRevertAndAutoGrade(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	kickoff := now.Add(2 * time.Hour)
	store, ada, week, game, slip := seedLockedLegTestFixture(t, now, kickoff)

	leg, err := store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     ada.ID,
		GameID:     &game.ID,
		MarketType: "TOTAL",
		Selection:  "Over 42.5",
		Side:       new("OVER"),
		Line:       new(42.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	pub := &fakePublisher{}
	nowFn := func() time.Time { return now }
	svc := New(Deps{
		Store:     store,
		Slips:     slips.New(store, pub, nowFn),
		Publisher: pub,
		Now:       nowFn,
		Logger:    zerolog.Nop(),
	})

	// Consensus FD + DK move from 42.5 to 41.5.
	changed, err := publishTestOdds(ctx, svc, week.ID, []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(41.5),
			Price:      -105,
			Link:       new("https://sportsbook.draftkings.com/o/1"),
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(41.5),
			Price:      -108,
			Link:       new("https://sportsbook.fanduel.com/o/1"),
			FetchedAt:  now,
		},
	}, nil, now, false)
	require.NoError(t, err)
	require.True(t, changed)
	assert.Contains(t, pub.topics, fmt.Sprintf("slip:%d", slip.ID))

	got, err := store.LegByID(ctx, leg.ID)
	require.NoError(t, err)
	require.NotNil(t, got.Line)
	assert.InDelta(t, 41.5, *got.Line, 1e-9)
	assert.Equal(t, "Over 41.5", got.Selection)
	assert.Equal(t, -105, got.Odds)
	require.NotNil(t, got.OriginalLine)
	assert.InDelta(t, 42.5, *got.OriginalLine, 1e-9)

	// Consensus move back to 42.5 clears original_line to NULL.
	changed, err = publishTestOdds(ctx, svc, week.ID, []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(42.5),
			Price:      -110,
			Link:       new("https://sportsbook.draftkings.com/o/2"),
			FetchedAt:  now.Add(time.Minute),
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(42.5),
			Price:      -110,
			Link:       new("https://sportsbook.fanduel.com/o/2"),
			FetchedAt:  now.Add(time.Minute),
		},
	}, nil, now.Add(time.Minute), false)
	require.NoError(t, err)
	require.True(t, changed)

	reverted, err := store.LegByID(ctx, leg.ID)
	require.NoError(t, err)
	require.NotNil(t, reverted.Line)
	assert.InDelta(t, 42.5, *reverted.Line, 1e-9)
	assert.Equal(t, "Over 42.5", reverted.Selection)
	assert.Nil(t, reverted.OriginalLine)

	// Move back to 41.5, then finish the game 21-21 (42 total) and auto-grade.
	// Against the original 42.5 line, 42 would lose; against the synced 41.5 line, it wins.
	_, err = publishTestOdds(ctx, svc, week.ID, []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(41.5),
			Price:      -105,
			Link:       new("https://sportsbook.draftkings.com/o/3"),
			FetchedAt:  now.Add(2 * time.Minute),
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(41.5),
			Price:      -105,
			Link:       new("https://sportsbook.fanduel.com/o/3"),
			FetchedAt:  now.Add(2 * time.Minute),
		},
	}, nil, now.Add(2*time.Minute), false)
	require.NoError(t, err)

	game.Status = db.GameFinal
	game.HomeScore = new(21)
	game.AwayScore = new(21)
	_, err = store.UpsertGame(ctx, game)
	require.NoError(t, err)

	graded, err := svc.syncGrade(ctx, kickoff.Add(4*time.Hour), nil)
	require.NoError(t, err)
	assert.True(t, graded)

	finalLeg, err := store.LegByID(ctx, leg.ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.Won, finalLeg.Result)
}

func TestSyncUnplacedLegLinesSingleBookProp(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	kickoff := now.Add(2 * time.Hour)
	store, ada, _, game, slip := seedLockedLegTestFixture(t, now, kickoff)

	leg, err := store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     ada.ID,
		GameID:     &game.ID,
		MarketType: "RUSH_YDS",
		Selection:  "James Cook Over 70.5 Rush Yds",
		PlayerName: new("James Cook"),
		Side:       new("OVER"),
		Line:       new(70.5),
		Odds:       -115,
	})
	require.NoError(t, err)

	svc := New(Deps{
		Store:  store,
		Now:    func() time.Time { return now },
		Logger: zerolog.Nop(),
	})

	changed, err := writeTestOddsProps(ctx, svc, game, []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "RUSH_YDS",
			PlayerName: "James Cook",
			Side:       "OVER",
			Line:       new(73.5),
			Price:      -120,
			Link:       new("https://sportsbook.draftkings.com/p/1"),
			FetchedAt:  now,
		},
	}, now, false)
	require.NoError(t, err)
	require.True(t, changed)

	got, err := store.LegByID(ctx, leg.ID)
	require.NoError(t, err)
	require.NotNil(t, got.Line)
	assert.InDelta(t, 73.5, *got.Line, 1e-9)
	assert.Equal(t, "James Cook Over 73.5 Rush Yds", got.Selection)
	assert.Equal(t, -120, got.Odds)
	require.NotNil(t, got.OriginalLine)
	assert.InDelta(t, 70.5, *got.OriginalLine, 1e-9)
}

func TestSyncUnplacedLegLinesSplitBookDoesNotMutate(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	kickoff := now.Add(2 * time.Hour)
	store, ada, week, game, slip := seedLockedLegTestFixture(t, now, kickoff)

	leg, err := store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     ada.ID,
		GameID:     &game.ID,
		MarketType: "TOTAL",
		Selection:  "Over 42.5",
		Side:       new("OVER"),
		Line:       new(42.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	svc := New(Deps{
		Store:  store,
		Now:    func() time.Time { return now },
		Logger: zerolog.Nop(),
	})

	_, err = publishTestOdds(ctx, svc, week.ID, []db.Odds{
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(41.5),
			Price:      -110,
			Link:       new("https://sportsbook.fanduel.com/o/split"),
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(42.5),
			Price:      -110,
			Link:       new("https://sportsbook.draftkings.com/o/split"),
			FetchedAt:  now,
		},
	}, nil, now, false)
	require.NoError(t, err)

	got, err := store.LegByID(ctx, leg.ID)
	require.NoError(t, err)
	require.NotNil(t, got.Line)
	assert.InDelta(t, 42.5, *got.Line, 1e-9)
	assert.Equal(t, "Over 42.5", got.Selection)
	assert.Nil(t, got.OriginalLine)
}

func TestSyncUnplacedLegLinesPlacedAndKickoffFreeze(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	t.Run("freezes once any member marks placed", func(t *testing.T) {
		t.Parallel()
		now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
		kickoff := now.Add(2 * time.Hour)
		store, ada, week, game, slip := seedLockedLegTestFixture(t, now, kickoff)

		leg, err := store.CreateLeg(ctx, db.Leg{
			SlipID:     slip.ID,
			UserID:     ada.ID,
			GameID:     &game.ID,
			MarketType: "TOTAL",
			Selection:  "Over 42.5",
			Side:       new("OVER"),
			Line:       new(42.5),
			Odds:       -110,
		})
		require.NoError(t, err)
		require.NoError(t, store.SetSlipMemberPlaced(ctx, slip.ID, ada.ID, &now))

		svc := New(Deps{
			Store:  store,
			Now:    func() time.Time { return now },
			Logger: zerolog.Nop(),
		})

		_, err = publishTestOdds(ctx, svc, week.ID, []db.Odds{
			{
				GameID:     game.ID,
				Book:       "draftkings",
				MarketType: "TOTAL",
				Side:       "OVER",
				Line:       new(41.5),
				Price:      -105,
				Link:       new("https://sportsbook.draftkings.com/o/placed"),
				FetchedAt:  now,
			},
			{
				GameID:     game.ID,
				Book:       "fanduel",
				MarketType: "TOTAL",
				Side:       "OVER",
				Line:       new(41.5),
				Price:      -105,
				Link:       new("https://sportsbook.fanduel.com/o/placed"),
				FetchedAt:  now,
			},
		}, nil, now, false)
		require.NoError(t, err)

		got, err := store.LegByID(ctx, leg.ID)
		require.NoError(t, err)
		require.NotNil(t, got.Line)
		assert.InDelta(t, 42.5, *got.Line, 1e-9)
		assert.Equal(t, "Over 42.5", got.Selection)
		assert.Nil(t, got.OriginalLine)
	})

	t.Run("freezes at kickoff", func(t *testing.T) {
		t.Parallel()
		kickoff := time.Date(2026, 11, 8, 13, 0, 0, 0, time.UTC)
		now := kickoff
		store, ada, week, game, slip := seedLockedLegTestFixture(t, now, kickoff)

		leg, err := store.CreateLeg(ctx, db.Leg{
			SlipID:     slip.ID,
			UserID:     ada.ID,
			GameID:     &game.ID,
			MarketType: "TOTAL",
			Selection:  "Over 42.5",
			Side:       new("OVER"),
			Line:       new(42.5),
			Odds:       -110,
		})
		require.NoError(t, err)

		svc := New(Deps{
			Store:  store,
			Now:    func() time.Time { return now },
			Logger: zerolog.Nop(),
		})

		_, err = publishTestOdds(ctx, svc, week.ID, []db.Odds{
			{
				GameID:     game.ID,
				Book:       "draftkings",
				MarketType: "TOTAL",
				Side:       "OVER",
				Line:       new(41.5),
				Price:      -105,
				Link:       new("https://sportsbook.draftkings.com/o/kickoff"),
				FetchedAt:  now,
			},
			{
				GameID:     game.ID,
				Book:       "fanduel",
				MarketType: "TOTAL",
				Side:       "OVER",
				Line:       new(41.5),
				Price:      -105,
				Link:       new("https://sportsbook.fanduel.com/o/kickoff"),
				FetchedAt:  now,
			},
		}, nil, now, false)
		require.NoError(t, err)

		got, err := store.LegByID(ctx, leg.ID)
		require.NoError(t, err)
		require.NotNil(t, got.Line)
		assert.InDelta(t, 42.5, *got.Line, 1e-9)
		assert.Equal(t, "Over 42.5", got.Selection)
		assert.Nil(t, got.OriginalLine)
	})

	t.Run("skips is_alt legs while syncing primary legs", func(t *testing.T) {
		t.Parallel()
		now := time.Date(2026, 11, 8, 11, 0, 0, 0, time.UTC)
		kickoff := now.Add(2 * time.Hour)
		store, ada, week, game, slip := seedLockedLegTestFixture(t, now, kickoff)
		require.NoError(t, store.SetSlipStatus(ctx, slip.ID, db.SlipOpen))

		primaryLeg, err := store.CreateLeg(ctx, db.Leg{
			SlipID:     slip.ID,
			UserID:     ada.ID,
			GameID:     &game.ID,
			MarketType: "TOTAL",
			Selection:  "Over 42.5",
			Side:       new("OVER"),
			Line:       new(42.5),
			Odds:       -110,
		})
		require.NoError(t, err)

		altLeg, err := store.CreateLeg(ctx, db.Leg{
			SlipID:     slip.ID,
			UserID:     ada.ID,
			GameID:     &game.ID,
			MarketType: "PASS_YDS",
			Selection:  "Josh Allen Over 199.5 Pass Yds",
			Team:       new("BUF"),
			PlayerName: new("Josh Allen"),
			Side:       new("OVER"),
			Line:       new(199.5),
			IsAlt:      true,
			Odds:       -240,
		})
		require.NoError(t, err)

		multiTDLeg, err := store.CreateLeg(ctx, db.Leg{
			SlipID:     slip.ID,
			UserID:     ada.ID,
			GameID:     &game.ID,
			MarketType: "ANYTIME_TD",
			Selection:  "Josh Allen 2+ TDs",
			Team:       new("BUF"),
			PlayerName: new("Josh Allen"),
			Side:       new("YES"),
			Line:       new(1.5),
			IsAlt:      true,
			Odds:       350,
		})
		require.NoError(t, err)

		svc := New(Deps{
			Store:  store,
			Now:    func() time.Time { return now },
			Logger: zerolog.Nop(),
		})

		_, err = publishTestOdds(ctx, svc, week.ID, []db.Odds{
			{
				GameID:     game.ID,
				Book:       "draftkings",
				MarketType: "TOTAL",
				Side:       "OVER",
				Line:       new(44.5),
				Price:      -108,
				Link:       new("https://sportsbook.draftkings.com/o/total"),
				FetchedAt:  now,
			},
			{
				GameID:     game.ID,
				Book:       "fanduel",
				MarketType: "TOTAL",
				Side:       "OVER",
				Line:       new(44.5),
				Price:      -108,
				Link:       new("https://sportsbook.fanduel.com/o/total"),
				FetchedAt:  now,
			},
			{
				GameID:     game.ID,
				Book:       "draftkings",
				MarketType: "PASS_YDS",
				Team:       "BUF",
				PlayerName: "Josh Allen",
				Side:       "OVER",
				Line:       new(255.5),
				Price:      -110,
				Link:       new("https://sportsbook.draftkings.com/o/pass"),
				FetchedAt:  now,
			},
			{
				GameID:     game.ID,
				Book:       "fanduel",
				MarketType: "PASS_YDS",
				Team:       "BUF",
				PlayerName: "Josh Allen",
				Side:       "OVER",
				Line:       new(255.5),
				Price:      -110,
				Link:       new("https://sportsbook.fanduel.com/o/pass"),
				FetchedAt:  now,
			},
			{
				GameID:     game.ID,
				Book:       "draftkings",
				MarketType: "ANYTIME_TD",
				Team:       "BUF",
				PlayerName: "Josh Allen",
				Side:       "YES",
				Line:       nil,
				Price:      115,
				Link:       new("https://sportsbook.draftkings.com/o/atd"),
				FetchedAt:  now,
			},
			{
				GameID:     game.ID,
				Book:       "fanduel",
				MarketType: "ANYTIME_TD",
				Team:       "BUF",
				PlayerName: "Josh Allen",
				Side:       "YES",
				Line:       nil,
				Price:      115,
				Link:       new("https://sportsbook.fanduel.com/o/atd"),
				FetchedAt:  now,
			},
		}, nil, now, false)
		require.NoError(t, err)

		gotPrimary, err := store.LegByID(ctx, primaryLeg.ID)
		require.NoError(t, err)
		require.NotNil(t, gotPrimary.Line)
		assert.InDelta(t, 44.5, *gotPrimary.Line, 1e-9)
		assert.Equal(t, "Over 44.5", gotPrimary.Selection)

		gotAlt, err := store.LegByID(ctx, altLeg.ID)
		require.NoError(t, err)
		require.NotNil(t, gotAlt.Line)
		assert.InDelta(t, 199.5, *gotAlt.Line, 1e-9)
		assert.Equal(t, "Josh Allen Over 199.5 Pass Yds", gotAlt.Selection)
		assert.True(t, gotAlt.IsAlt)

		gotMultiTD, err := store.LegByID(ctx, multiTDLeg.ID)
		require.NoError(t, err)
		require.NotNil(t, gotMultiTD.Line)
		assert.InDelta(t, 1.5, *gotMultiTD.Line, 1e-9)
		assert.Equal(t, "Josh Allen 2+ TDs", gotMultiTD.Selection)
		assert.True(t, gotMultiTD.IsAlt)
	})
}

func TestSyncSlipLegLinesVersusPerMemberPlacedPreservesPickHitPct(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	now := time.Date(2026, 11, 8, 15, 0, 0, 0, time.UTC)
	kickoff := now.Add(3 * time.Hour)

	store := openTestStore(t)
	ada, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	bob, err := store.CreateUserWithIdentity(ctx, "Bob", "bob@example.com", "google-bob", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, ada.ID, "Versus Club")
	require.NoError(t, err)
	_, err = store.JoinByToken(ctx, bob.ID, group.InviteToken)
	require.NoError(t, err)
	week, err := store.UpsertWeek(ctx, 2026, 2, 12)
	require.NoError(t, err)

	game := storedGame(week.ID, kickoff)
	game.Kickoff = kickoff
	game.Status = db.GameScheduled
	game, err = store.UpsertGame(ctx, game)
	require.NoError(t, err)

	slip, err := store.CreateSlipWithOptions(
		ctx,
		group.ID,
		week.ID,
		nil,
		"Versus Line Sync",
		db.SlateScopeFullWeek,
		1,
		[]int64{ada.ID, bob.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)

	adaPct := 52
	bobPct := 51
	adaLeg, err := store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     ada.ID,
		GameID:     &game.ID,
		MarketType: "TOTAL",
		Selection:  "Over 42.5",
		Side:       new("OVER"),
		Line:       new(42.5),
		Odds:       -110,
		PickHitPct: &adaPct,
	})
	require.NoError(t, err)
	bobLeg, err := store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     bob.ID,
		GameID:     &game.ID,
		MarketType: "TOTAL",
		Selection:  "Over 42.5",
		Side:       new("OVER"),
		Line:       new(42.5),
		Odds:       -110,
		PickHitPct: &bobPct,
	})
	require.NoError(t, err)

	// Ada has already placed her ticket; Bob has not.
	require.NoError(t, store.SetSlipMemberPlaced(ctx, slip.ID, ada.ID, &now))

	svc := New(Deps{Store: store, Now: func() time.Time { return now }, Logger: zerolog.Nop()})
	_, err = publishTestOdds(ctx, svc, week.ID, []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(44.5),
			Price:      -108,
			Link:       new("https://sportsbook.draftkings.com/o/1"),
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "TOTAL",
			Side:       "OVER",
			Line:       new(44.5),
			Price:      -108,
			Link:       new("https://sportsbook.fanduel.com/o/1"),
			FetchedAt:  now,
		},
	}, nil, now, false)
	require.NoError(t, err)

	gotAda, err := store.LegByID(ctx, adaLeg.ID)
	require.NoError(t, err)
	require.NotNil(t, gotAda.Line)
	assert.InDelta(t, 42.5, *gotAda.Line, 1e-9, "placed member's leg must stay frozen")
	require.NotNil(t, gotAda.PickHitPct)
	assert.Equal(t, 52, *gotAda.PickHitPct)

	gotBob, err := store.LegByID(ctx, bobLeg.ID)
	require.NoError(t, err)
	require.NotNil(t, gotBob.Line)
	assert.InDelta(t, 44.5, *gotBob.Line, 1e-9, "unplaced member's leg should sync")
	assert.Equal(t, "Over 44.5", gotBob.Selection)
	require.NotNil(t, gotBob.PickHitPct)
	assert.Equal(t, 51, *gotBob.PickHitPct, "pick_hit_pct must be preserved across line sync")
}

func publishTestOdds(
	ctx context.Context,
	svc *Service,
	weekID int64,
	rows []db.Odds,
	_ *int,
	now time.Time,
	_ bool,
) (bool, error) {
	changed, err := svc.store.UpsertOdds(ctx, rows)
	if err != nil {
		return changed, err
	}
	if err := svc.store.RecordSync(ctx, OddsLinesSource, now, nil); err != nil {
		return changed, err
	}
	if changed {
		svc.afterOddsChange(ctx, weekID)
	}
	return changed, nil
}

func writeTestOddsProps(
	ctx context.Context,
	svc *Service,
	game db.Game,
	rows []db.Odds,
	now time.Time,
	_ bool,
) (bool, error) {
	changed, err := svc.store.UpsertOdds(ctx, rows)
	if err != nil {
		return changed, err
	}
	if err := svc.store.RecordSync(ctx, OddsPropsSource(game.ID), now, nil); err != nil {
		return changed, err
	}
	if changed {
		svc.afterOddsChange(ctx, game.WeekID)
	}
	return changed, nil
}
