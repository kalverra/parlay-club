package db_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

//go:fix inline
func intPtr(v int) *int { return new(v) }

func TestSlipModeAndVersusRulesValidation(t *testing.T) {
	t.Parallel()

	assert.True(t, db.SlipModeCoOp.Valid())
	assert.False(t, db.SlipModeCoOp.IsVersus())
	assert.Equal(t, "Co-Op", db.SlipModeCoOp.Label())

	assert.True(t, db.SlipModeVersus.Valid())
	assert.True(t, db.SlipModeVersus.IsVersus())
	assert.Equal(t, "Versus", db.SlipModeVersus.Label())

	assert.False(t, db.SlipMode("solo").Valid())

	assert.True(t, db.ChanceRuleNone.Valid())
	assert.True(t, db.ChanceRulePerLeg.Valid())
	assert.True(t, db.ChanceRuleTicket.Valid())
	assert.False(t, db.ChanceRule("invalid").Valid())

	require.NoError(t, (db.VersusRules{}).Validate())
	require.NoError(t, (db.VersusRules{ChanceRule: db.ChanceRuleNone}).Validate())
	require.NoError(t, (db.VersusRules{ChanceRule: db.ChanceRulePerLeg, MinPct: new(40), MaxPct: new(60)}).Validate())
	require.NoError(t, (db.VersusRules{ChanceRule: db.ChanceRulePerLeg, MaxPct: new(55)}).Validate())
	require.NoError(t, (db.VersusRules{ChanceRule: db.ChanceRuleTicket, MinPct: new(5), MaxPct: new(20)}).Validate())

	require.ErrorIs(t, (db.VersusRules{ChanceRule: "bad"}).Validate(), db.ErrChanceRuleInvalid)
	require.ErrorIs(t, (db.VersusRules{ChanceRule: db.ChanceRulePerLeg}).Validate(), db.ErrChanceBoundsInvalid)
	require.ErrorIs(
		t,
		(db.VersusRules{ChanceRule: db.ChanceRulePerLeg, MinPct: new(0)}).Validate(),
		db.ErrChanceBoundsInvalid,
	)
	require.ErrorIs(
		t,
		(db.VersusRules{ChanceRule: db.ChanceRulePerLeg, MaxPct: new(100)}).Validate(),
		db.ErrChanceBoundsInvalid,
	)
	require.ErrorIs(
		t,
		(db.VersusRules{ChanceRule: db.ChanceRuleTicket, MinPct: new(60), MaxPct: new(40)}).Validate(),
		db.ErrChanceBoundsInvalid,
	)
}

func TestCreateSlipWithOptionsVersusAndCoOpNormalization(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	bob := createUser(t, store, "Bob")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 10)

	// Versus slip with per_leg bounds round-trips across all slip queries.
	vs, err := store.CreateSlipWithOptions(
		t.Context(),
		group.ID,
		week.ID,
		nil,
		"Coin-Flip Duel",
		db.SlateScopeSundayMain,
		3,
		[]int64{ada.ID, bob.ID},
		db.SlipCreateOptions{
			Mode: db.SlipModeVersus,
			Rules: db.VersusRules{
				ChanceRule: db.ChanceRulePerLeg,
				MinPct:     new(40),
				MaxPct:     new(60),
			},
		},
	)
	require.NoError(t, err)
	assert.Equal(t, db.SlipModeVersus, vs.Mode)
	assert.Equal(t, db.ChanceRulePerLeg, vs.Rules.ChanceRule)
	require.NotNil(t, vs.Rules.MinPct)
	require.NotNil(t, vs.Rules.MaxPct)
	assert.Equal(t, 40, *vs.Rules.MinPct)
	assert.Equal(t, 60, *vs.Rules.MaxPct)

	found, err := store.SlipByID(t.Context(), vs.ID)
	require.NoError(t, err)
	assert.Equal(t, vs, found)

	// Co-Op slips always clear any stray rule/bounds.
	coop, err := store.CreateSlipWithOptions(
		t.Context(),
		group.ID,
		week.ID,
		nil,
		"Sunday Co-Op",
		db.SlateScopeSundayMain,
		2,
		[]int64{ada.ID},
		db.SlipCreateOptions{
			Mode: db.SlipModeCoOp,
			Rules: db.VersusRules{
				ChanceRule: db.ChanceRulePerLeg,
				MinPct:     new(40),
				MaxPct:     new(60),
			},
		},
	)
	require.NoError(t, err)
	assert.Equal(t, db.SlipModeCoOp, coop.Mode)
	assert.Equal(t, db.ChanceRuleNone, coop.Rules.ChanceRule)
	assert.Nil(t, coop.Rules.MinPct)
	assert.Nil(t, coop.Rules.MaxPct)

	// Invalid mode / rule / bounds are rejected.
	_, err = store.CreateSlipWithOptions(
		t.Context(), group.ID, week.ID, nil, "Bad Mode",
		db.SlateScopeSundayMain, 2, []int64{ada.ID},
		db.SlipCreateOptions{Mode: db.SlipMode("bad")},
	)
	require.ErrorIs(t, err, db.ErrSlipModeInvalid)

	_, err = store.CreateSlipWithOptions(
		t.Context(), group.ID, week.ID, nil, "Bad Bounds",
		db.SlateScopeSundayMain, 2, []int64{ada.ID},
		db.SlipCreateOptions{
			Mode:  db.SlipModeVersus,
			Rules: db.VersusRules{ChanceRule: db.ChanceRuleTicket, MinPct: new(50), MaxPct: new(20)},
		},
	)
	require.ErrorIs(t, err, db.ErrChanceBoundsInvalid)
}

func TestSchedulesWithOptionsVersus(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)

	sched, err := store.CreateGroupSlipScheduleWithOptions(
		t.Context(),
		group.ID,
		"Weekly Duel",
		db.SlateScopeSundayMain,
		3,
		db.SlipModeVersus,
		db.VersusRules{ChanceRule: db.ChanceRuleTicket, MinPct: new(5), MaxPct: new(20)},
	)
	require.NoError(t, err)
	assert.Equal(t, db.SlipModeVersus, sched.Mode)
	assert.Equal(t, db.ChanceRuleTicket, sched.Rules.ChanceRule)
	require.NotNil(t, sched.Rules.MinPct)
	require.NotNil(t, sched.Rules.MaxPct)
	assert.Equal(t, 5, *sched.Rules.MinPct)
	assert.Equal(t, 20, *sched.Rules.MaxPct)

	updated, err := store.UpdateGroupSlipScheduleWithOptions(
		t.Context(),
		sched.ID,
		"Weekly No Chalk",
		db.SlateScopeWeekend,
		2,
		db.SlipModeVersus,
		db.VersusRules{ChanceRule: db.ChanceRulePerLeg, MaxPct: new(55)},
	)
	require.NoError(t, err)
	assert.Equal(t, "Weekly No Chalk", updated.Name)
	assert.Equal(t, db.SlateScopeWeekend, updated.SlateScope)
	assert.Equal(t, db.ChanceRulePerLeg, updated.Rules.ChanceRule)
	assert.Nil(t, updated.Rules.MinPct)
	require.NotNil(t, updated.Rules.MaxPct)
	assert.Equal(t, 55, *updated.Rules.MaxPct)

	// Switching back to Co-Op clears Versus rules.
	coop, err := store.UpdateGroupSlipScheduleWithOptions(
		t.Context(),
		sched.ID,
		"Weekly Co-Op",
		db.SlateScopeSundayMain,
		2,
		db.SlipModeCoOp,
		db.VersusRules{ChanceRule: db.ChanceRulePerLeg, MaxPct: new(55)},
	)
	require.NoError(t, err)
	assert.Equal(t, db.SlipModeCoOp, coop.Mode)
	assert.Equal(t, db.ChanceRuleNone, coop.Rules.ChanceRule)
	assert.Nil(t, coop.Rules.MinPct)
	assert.Nil(t, coop.Rules.MaxPct)

	// Invalid mode / bounds rejected.
	_, err = store.CreateGroupSlipScheduleWithOptions(
		t.Context(), group.ID, "Bad", db.SlateScopeSundayMain, 2, db.SlipMode("bad"), db.VersusRules{},
	)
	require.ErrorIs(t, err, db.ErrSlipModeInvalid)
	_, err = store.UpdateGroupSlipScheduleWithOptions(
		t.Context(), sched.ID, "Bad", db.SlateScopeSundayMain, 2, db.SlipModeVersus,
		db.VersusRules{ChanceRule: db.ChanceRulePerLeg},
	)
	require.ErrorIs(t, err, db.ErrChanceBoundsInvalid)
}

func TestSetSlipMemberReadyAndClearSlipMemberPlaced(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	ada := createUser(t, store, "Ada")
	bob := createUser(t, store, "Bob")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 10)
	slip := createTestSlip(t, store, group, week, "Versus Duel", 2, ada, bob)

	readyAt := time.Date(2026, 11, 8, 17, 45, 0, 0, time.UTC)
	require.NoError(t, store.SetSlipMemberReady(t.Context(), slip.ID, ada.ID, &readyAt))

	placedAt := time.Date(2026, 11, 8, 17, 50, 0, 0, time.UTC)
	require.NoError(t, store.SetSlipMemberPlaced(t.Context(), slip.ID, ada.ID, &placedAt))
	require.NoError(t, store.SetSlipMemberPlaced(t.Context(), slip.ID, bob.ID, &placedAt))

	members, err := store.SlipMembers(t.Context(), slip.ID)
	require.NoError(t, err)
	require.Len(t, members, 2)
	require.NotNil(t, members[0].ReadyAt)
	assert.Equal(t, readyAt, *members[0].ReadyAt)
	assert.Nil(t, members[1].ReadyAt)

	// Clearing Ada's placed_at leaves Bob's untouched.
	cleared, err := store.ClearSlipMemberPlaced(t.Context(), slip.ID, ada.ID)
	require.NoError(t, err)
	assert.True(t, cleared)

	clearedAgain, err := store.ClearSlipMemberPlaced(t.Context(), slip.ID, ada.ID)
	require.NoError(t, err)
	assert.False(t, clearedAgain)

	members, err = store.SlipMembers(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Nil(t, members[0].PlacedAt)
	require.NotNil(t, members[1].PlacedAt)

	// Clearing ready_at sets it back to nil.
	require.NoError(t, store.SetSlipMemberReady(t.Context(), slip.ID, ada.ID, nil))
	members, err = store.SlipMembers(t.Context(), slip.ID)
	require.NoError(t, err)
	assert.Nil(t, members[0].ReadyAt)

	// Non-member returns ErrSlipMemberNotFound.
	require.ErrorIs(t, store.SetSlipMemberReady(t.Context(), slip.ID, 99999, &readyAt), db.ErrSlipMemberNotFound)
}

func TestLegPickHitPctRoundTrip(t *testing.T) {
	t.Parallel()

	store, database := openTestStore(t)
	ada := createUser(t, store, "Ada")
	group := createTestGroup(t, store, ada)
	week := createTestWeek(t, store, 10)
	slip := createTestSlip(t, store, group, week, "Versus Duel", 2, ada)
	gameID := createTestGame(t, database, week, "g-hit-1")

	leg, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID:     slip.ID,
		UserID:     ada.ID,
		GameID:     &gameID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Odds:       -110,
		PickHitPct: new(52),
	})
	require.NoError(t, err)
	require.NotNil(t, leg.PickHitPct)
	assert.Equal(t, 52, *leg.PickHitPct)

	leg.PickHitPct = new(48)
	leg.Odds = 105
	updated, err := store.UpdateLeg(t.Context(), leg)
	require.NoError(t, err)
	require.NotNil(t, updated.PickHitPct)
	assert.Equal(t, 48, *updated.PickHitPct)

	// PendingLegsOnFinalGames scans pick_hit_pct as well.
	_, err = database.ExecContext(
		t.Context(),
		`UPDATE games SET status = 'FINAL', home_score = 24, away_score = 17 WHERE id = ?`,
		gameID,
	)
	require.NoError(t, err)
	pending, err := store.PendingLegsOnFinalGames(t.Context())
	require.NoError(t, err)
	require.Len(t, pending, 1)
	require.NotNil(t, pending[0].Leg.PickHitPct)
	assert.Equal(t, 48, *pending[0].Leg.PickHitPct)
}
