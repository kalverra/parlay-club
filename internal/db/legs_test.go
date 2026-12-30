package db_test

import (
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// createTestGame inserts the game row a leg's game_id points at.
func createTestGame(t *testing.T, database *sql.DB, week db.Week, id string) string {
	t.Helper()

	_, err := database.ExecContext(t.Context(), `
		INSERT INTO games (
			id, week_id, home_team, away_team, home_name, away_name,
			home_espn_id, away_espn_id, kickoff_utc, status, is_indoor, updated_at
		) VALUES (?, ?, 'BUF', 'MIA', 'Buffalo Bills', 'Miami Dolphins', '2', '15',
			'2026-11-08T18:00:00Z', 'SCHEDULED', 1, '2026-11-07T00:00:00Z')`,
		id, week.ID)
	require.NoError(t, err)
	return id
}

func TestCreateLegStoresEveryField(t *testing.T) {
	t.Parallel()

	store, database := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada)
	gameID := createTestGame(t, database, week, "401772001")

	want := db.Leg{
		SlipID:       slip.ID,
		UserID:       ada.ID,
		GameID:       &gameID,
		MarketType:   "PASS_YDS",
		Selection:    "Josh Allen Over 245.5 Pass Yds",
		Team:         new("BUF"),
		PlayerName:   new("Josh Allen"),
		PlayerID:     new("3918298"),
		Side:         new("OVER"),
		Line:         new(245.5),
		OriginalLine: new(240.5),
		Odds:         -115,
	}
	leg, err := store.CreateLeg(t.Context(), want)
	require.NoError(t, err)

	assert.Positive(t, leg.ID)
	assert.False(t, leg.CreatedAt.IsZero())
	assert.Equal(t, parlay.Pending, leg.Result)
	assert.Nil(t, leg.GradedBy)

	want.ID = leg.ID
	want.Result = parlay.Pending
	want.CreatedAt = leg.CreatedAt
	assert.Equal(t, want, leg)

	stored, err := store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, leg, stored)
}

func TestCreateLegDefaultsThePriceAndResult(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada)

	leg, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID:     slip.ID,
		UserID:     ada.ID,
		MarketType: "OTHER",
		Selection:  "Bills moneyline",
		Odds:       0,
		Result:     parlay.Won,
	})
	require.NoError(t, err)
	assert.Equal(t, db.DefaultLegOdds, leg.Odds, "an unset price takes the form default")
	assert.Equal(t, parlay.Pending, leg.Result, "a new leg starts pending")
}

func TestCreateLegLeavesOptionalFieldsNil(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada)

	leg, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID:     slip.ID,
		UserID:     ada.ID,
		MarketType: "OTHER",
		Selection:  "Bills moneyline",
	})
	require.NoError(t, err)

	assert.Nil(t, leg.GameID)
	assert.Nil(t, leg.Team)
	assert.Nil(t, leg.PlayerName)
	assert.Nil(t, leg.PlayerID)
	assert.Nil(t, leg.Side)
	assert.Nil(t, leg.Line)
	assert.Nil(t, leg.OriginalLine)
	assert.Empty(t, leg.ConvictionTier)
	assert.Nil(t, leg.EstHitPct)
	assert.Nil(t, leg.VegasHitPct)
	assert.Empty(t, leg.ReasonTags)
	assert.Empty(t, leg.RiskTag)
	assert.Empty(t, leg.Take)
}

func TestUpdateLegReasoningStoresEveryField(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada)

	leg, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: ada.ID, MarketType: "ML", Selection: "BUF ML", Odds: -140,
	})
	require.NoError(t, err)

	want := db.LegReasoning{
		ConvictionTier: "custom",
		EstHitPct:      new(64),
		VegasHitPct:    new(52),
		ReasonTags:     "matchup,volume",
		RiskTag:        "blowout",
		Take:           "Riding the matchup mismatch.",
	}
	updated, err := store.UpdateLegReasoning(t.Context(), leg.ID, want)
	require.NoError(t, err)
	assert.Equal(t, want, updated.Reasoning())
	assert.Equal(t, leg.Selection, updated.Selection, "reasoning edits leave the pick alone")
	assert.Equal(t, leg.Odds, updated.Odds)
	assert.Equal(t, leg.Result, updated.Result)

	stored, err := store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, want, stored.Reasoning())

	cleared, err := store.UpdateLegReasoning(t.Context(), leg.ID, db.LegReasoning{})
	require.NoError(t, err)
	assert.Equal(t, db.LegReasoning{}, cleared.Reasoning())

	_, err = store.UpdateLegReasoning(t.Context(), 404, want)
	require.ErrorIs(t, err, db.ErrLegNotFound)
}

func TestLegsForSlipReturnsThemInAddedOrder(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada)

	first, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: ada.ID, MarketType: "ML", Selection: "BUF ML", Odds: -140,
	})
	require.NoError(t, err)
	second, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: ada.ID, MarketType: "TOTAL", Selection: "BUF@MIA Over 47.5", Odds: -110,
	})
	require.NoError(t, err)

	legs, err := store.LegsForSlip(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Equal(t, []db.Leg{first, second}, legs)
}

func TestLegsForSlipsBatchesAndPreservesOrder(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	s1 := createTestSlip(t, store, group, week, "Slip 1", 2, ada)
	s2 := createTestSlip(t, store, group, week, "Slip 2", 2, ada)
	s3 := createTestSlip(t, store, group, week, "Slip 3", 2, ada)

	l1a, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: s1.ID, UserID: ada.ID, MarketType: "ML", Selection: "BUF ML", Odds: -140,
	})
	require.NoError(t, err)
	l1b, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: s1.ID, UserID: ada.ID, MarketType: "TOTAL", Selection: "Over 47.5", Odds: -110,
	})
	require.NoError(t, err)
	l2a, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: s2.ID, UserID: ada.ID, MarketType: "SPREAD", Selection: "KC -3.5", Odds: -110,
	})
	require.NoError(t, err)

	empty, err := store.LegsForSlips(t.Context(), nil)
	require.NoError(t, err)
	assert.Empty(t, empty)

	bySlip, err := store.LegsForSlips(t.Context(), []int64{s1.ID, s2.ID, s3.ID})
	require.NoError(t, err)
	assert.Equal(t, []db.Leg{l1a, l1b}, bySlip[s1.ID])
	assert.Equal(t, []db.Leg{l2a}, bySlip[s2.ID])
	assert.Empty(t, bySlip[s3.ID])
}

func TestUpdateLegChangesOnlyThePick(t *testing.T) {
	t.Parallel()

	store, database := openTestStore(t)
	ada := createUser(t, store, "Ada")
	bob := createUser(t, store, "Bob")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada, bob)
	gameID := createTestGame(t, database, week, "401772001")

	leg, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: ada.ID, MarketType: "ML", Selection: "BUF ML", Odds: -140,
	})
	require.NoError(t, err)
	_, err = database.ExecContext(t.Context(),
		"UPDATE legs SET result = 'WON', graded_by = 'auto', original_line = 42.5 WHERE id = ?", leg.ID)
	require.NoError(t, err)

	updated, err := store.UpdateLeg(t.Context(), db.Leg{
		ID:         leg.ID,
		SlipID:     slip.ID,
		UserID:     bob.ID,
		GameID:     &gameID,
		MarketType: "SPREAD",
		Selection:  "BUF -3.5",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-3.5),
		Odds:       -105,
		Result:     parlay.Lost,
	})
	require.NoError(t, err)

	assert.Equal(t, ada.ID, updated.UserID, "the owner stays put")
	assert.Equal(t, slip.ID, updated.SlipID)
	assert.Equal(t, "SPREAD", updated.MarketType)
	assert.Equal(t, "BUF -3.5", updated.Selection)
	assert.Equal(t, -105, updated.Odds)
	assert.Equal(t, parlay.Won, updated.Result, "the result and grader stay put")
	assert.Nil(t, updated.OriginalLine, "editing a pick clears any synced original_line")
	require.NotNil(t, updated.GradedBy)
	assert.Equal(t, "auto", *updated.GradedBy)

	_, err = store.UpdateLeg(t.Context(), db.Leg{ID: 404, MarketType: "ML", Selection: "X"})
	require.ErrorIs(t, err, db.ErrLegNotFound)
}

func TestSetLegResult(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada)

	leg, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: ada.ID, MarketType: "ML", Selection: "BUF ML",
	})
	require.NoError(t, err)

	require.NoError(t, store.SetLegResult(t.Context(), leg.ID, parlay.Won, "Ada"))
	stored, err := store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.Won, stored.Result)
	require.NotNil(t, stored.GradedBy)
	assert.Equal(t, "Ada", *stored.GradedBy)

	require.ErrorIs(t,
		store.SetLegResult(t.Context(), leg.ID, parlay.Result("MAYBE"), "Ada"),
		db.ErrLegResultInvalid)
	require.ErrorIs(t,
		store.SetLegResult(t.Context(), 404, parlay.Won, "Ada"), db.ErrLegNotFound)
}

func TestDeleteLeg(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada)

	leg, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: ada.ID, MarketType: "ML", Selection: "BUF ML",
	})
	require.NoError(t, err)

	require.NoError(t, store.DeleteLeg(t.Context(), leg.ID))
	_, err = store.LegByID(t.Context(), leg.ID)
	require.ErrorIs(t, err, db.ErrLegNotFound)

	require.ErrorIs(t, store.DeleteLeg(t.Context(), leg.ID), db.ErrLegNotFound)
}

func TestPendingLegsOnFinalGames(t *testing.T) {
	t.Parallel()

	store, database := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 4, ada)

	finalGameID := createTestGame(t, database, week, "401772001")
	_, err := database.ExecContext(t.Context(), `
		UPDATE games SET status = 'FINAL', home_score = 27, away_score = 20 WHERE id = ?`,
		finalGameID)
	require.NoError(t, err)

	schedGameID := createTestGame(t, database, week, "401772002")

	pendingFinal, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: ada.ID, GameID: &finalGameID,
		MarketType: "ML", Selection: "BUF ML", Team: new("BUF"),
	})
	require.NoError(t, err)
	reasoning := db.LegReasoning{
		ConvictionTier: "strong",
		EstHitPct:      new(62),
		VegasHitPct:    new(52),
		ReasonTags:     "matchup",
		RiskTag:        "blowout",
		Take:           "Best look of the week.",
	}
	_, err = store.UpdateLegReasoning(t.Context(), pendingFinal.ID, reasoning)
	require.NoError(t, err)

	alreadyGraded, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: ada.ID, GameID: &finalGameID,
		MarketType: "SPREAD", Selection: "BUF -3.5", Team: new("BUF"), Line: new(-3.5),
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(t.Context(), alreadyGraded.ID, parlay.Won, "Ada"))

	_, err = store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: ada.ID, GameID: &schedGameID,
		MarketType: "ML", Selection: "BUF ML (sched)", Team: new("BUF"),
	})
	require.NoError(t, err)

	_, err = store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: ada.ID,
		MarketType: "OTHER", Selection: "Coin toss",
	})
	require.NoError(t, err)

	got, err := store.PendingLegsOnFinalGames(t.Context())
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, pendingFinal.ID, got[0].Leg.ID)
	assert.Equal(t, reasoning, got[0].Leg.Reasoning())
	assert.Equal(t, finalGameID, got[0].GameID)
	assert.Equal(t, "BUF", got[0].HomeTeam)
	assert.Equal(t, "MIA", got[0].AwayTeam)
	require.NotNil(t, got[0].HomeScore)
	require.NotNil(t, got[0].AwayScore)
	assert.Equal(t, 27, *got[0].HomeScore)
	assert.Equal(t, 20, *got[0].AwayScore)
}

func TestSetLegResultIfPendingDoesNotOverwrite(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada)

	leg, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: ada.ID, MarketType: "ML", Selection: "BUF ML",
	})
	require.NoError(t, err)

	updated, err := store.SetLegResultIfPending(t.Context(), leg.ID, parlay.Won, "auto")
	require.NoError(t, err)
	assert.True(t, updated)

	// A second attempt must not overwrite the already-graded leg.
	updated, err = store.SetLegResultIfPending(t.Context(), leg.ID, parlay.Lost, "other")
	require.NoError(t, err)
	assert.False(t, updated)

	stored, err := store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.Won, stored.Result)
	require.NotNil(t, stored.GradedBy)
	assert.Equal(t, "auto", *stored.GradedBy)
}

func TestSyncLegLine(t *testing.T) {
	t.Parallel()

	store, database := openTestStore(t)
	ada := createUser(t, store, "Ada")
	bob := createUser(t, store, "Bob")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada, bob)
	gameID := createTestGame(t, database, week, "401772001")

	leg, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID:     slip.ID,
		UserID:     ada.ID,
		GameID:     &gameID,
		MarketType: "TOTAL",
		Selection:  "MIA @ BUF Over 42.5",
		Side:       new("OVER"),
		Line:       new(42.5),
		Odds:       -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegVote(t.Context(), leg.ID, bob.ID, 1, time.Now().UTC()))
	_, err = database.ExecContext(t.Context(),
		"UPDATE legs SET result = 'WON', graded_by = 'auto', original_line = 42.5 WHERE id = ?", leg.ID)
	require.NoError(t, err)

	orig := 42.5
	require.NoError(t, store.SyncLegLine(t.Context(), leg.ID, 41.5, "MIA @ BUF Over 41.5", -105, &orig))

	updated, err := store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	require.NotNil(t, updated.Line)
	assert.InDelta(t, 41.5, *updated.Line, 1e-9)
	assert.Equal(t, "MIA @ BUF Over 41.5", updated.Selection)
	assert.Equal(t, -105, updated.Odds)
	require.NotNil(t, updated.OriginalLine)
	assert.InDelta(t, 42.5, *updated.OriginalLine, 1e-9)
	assert.Equal(t, parlay.Won, updated.Result, "result stays put")
	require.NotNil(t, updated.GradedBy)
	assert.Equal(t, "auto", *updated.GradedBy, "grader stays put")

	votes, err := store.VotesForSlip(t.Context(), slip.ID)
	require.NoError(t, err)
	require.Len(t, votes, 1)
	assert.Equal(t, 1, votes[0].Value, "votes stay put")

	// Clearing original_line back to NULL when the line returns to its original value.
	require.NoError(t, store.SyncLegLine(t.Context(), leg.ID, 42.5, "MIA @ BUF Over 42.5", -110, nil))
	reverted, err := store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	require.NotNil(t, reverted.Line)
	assert.InDelta(t, 42.5, *reverted.Line, 1e-9)
	assert.Equal(t, "MIA @ BUF Over 42.5", reverted.Selection)
	assert.Equal(t, -110, reverted.Odds)
	assert.Nil(t, reverted.OriginalLine)

	err = store.SyncLegLine(t.Context(), 404, 41.5, "MIA @ BUF Over 41.5", -110, &orig)
	require.ErrorIs(t, err, db.ErrLegNotFound)
}

func TestLegIsAltRoundTrip(t *testing.T) {
	t.Parallel()
	store, database := openTestStore(t)

	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 9)
	slip := createTestSlip(t, store, group, week, "Week 9", 2, ada)
	gameID := createTestGame(t, database, week, "401772009")

	created, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID:     slip.ID,
		UserID:     ada.ID,
		GameID:     &gameID,
		MarketType: "ANYTIME_TD",
		Selection:  db.BuildLegSelection("ANYTIME_TD", "BUF", "Josh Allen", "YES", new(1.5)),
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("YES"),
		Line:       new(1.5),
		IsAlt:      true,
		Odds:       650,
	})
	require.NoError(t, err)
	assert.True(t, created.IsAlt)
	assert.Equal(t, "Josh Allen 2+ TDs", created.Selection)

	byID, err := store.LegByID(t.Context(), created.ID)
	require.NoError(t, err)
	assert.True(t, byID.IsAlt)

	// Switching back to primary clears IsAlt.
	byID.IsAlt = false
	byID.Line = nil
	byID.Selection = db.BuildLegSelection("ANYTIME_TD", "BUF", "Josh Allen", "YES", nil)
	byID.Odds = 120
	updated, err := store.UpdateLeg(t.Context(), byID)
	require.NoError(t, err)
	assert.False(t, updated.IsAlt)
	assert.Equal(t, "Josh Allen Anytime TD", updated.Selection)
}
