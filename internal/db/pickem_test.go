package db_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func seedPickEmFixtures(
	t *testing.T,
	store *db.Store,
) (g1, g2 db.Group, u1, u2 db.User, wk2025, wk2026a, wk2026b db.Week) {
	t.Helper()
	ctx := t.Context()

	var err error
	u1, err = store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "sub-ada", "")
	require.NoError(t, err)
	u2, err = store.CreateUserWithIdentity(ctx, "Ben", "ben@example.com", "sub-ben", "")
	require.NoError(t, err)

	g1, err = store.Create(ctx, u1.ID, "Sunday Club")
	require.NoError(t, err)
	g2, err = store.Create(ctx, u1.ID, "Office Pool")
	require.NoError(t, err)

	wk2025, err = store.UpsertWeek(ctx, 2025, 2, 18)
	require.NoError(t, err)
	wk2026a, err = store.UpsertWeek(ctx, 2026, 2, 1)
	require.NoError(t, err)
	wk2026b, err = store.UpsertWeek(ctx, 2026, 2, 2)
	require.NoError(t, err)

	now := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	intPtr := func(v int) *int { return &v }
	for _, g := range []db.Game{
		{
			ID: "g-2025-1", WeekID: wk2025.ID,
			HomeTeam: "KC", AwayTeam: "DEN", HomeName: "Chiefs", AwayName: "Broncos",
			Kickoff: now.Add(-24 * time.Hour), Status: db.GameFinal,
			HomeScore: intPtr(24), AwayScore: intPtr(17),
		},
		{
			ID: "g-2026-1a", WeekID: wk2026a.ID,
			HomeTeam: "BUF", AwayTeam: "MIA", HomeName: "Bills", AwayName: "Dolphins",
			Kickoff: now.Add(24 * time.Hour), Status: db.GameScheduled,
		},
		{
			ID: "g-2026-1b", WeekID: wk2026a.ID,
			HomeTeam: "SF", AwayTeam: "SEA", HomeName: "49ers", AwayName: "Seahawks",
			Kickoff: now.Add(-2 * time.Hour), Status: db.GameFinal,
			HomeScore: intPtr(20), AwayScore: intPtr(20),
		},
		{
			ID: "g-2026-2a", WeekID: wk2026b.ID,
			HomeTeam: "BAL", AwayTeam: "CIN", HomeName: "Ravens", AwayName: "Bengals",
			Kickoff: now.Add(48 * time.Hour), Status: db.GameLive,
		},
	} {
		_, err = store.UpsertGame(ctx, g)
		require.NoError(t, err)
	}

	return g1, g2, u1, u2, wk2025, wk2026a, wk2026b
}

func TestPickEmUpsertSwitchDeleteAndWeekScope(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := openTestStore(t)
	g1, g2, u1, u2, _, wk2026a, _ := seedPickEmFixtures(t, store)

	t1 := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	pick, err := store.UpsertPickEmPick(ctx, g1.ID, wk2026a.ID, "g-2026-1a", u1.ID, "BUF", t1)
	require.NoError(t, err)
	assert.Equal(t, g1.ID, pick.GroupID)
	assert.Equal(t, wk2026a.ID, pick.WeekID)
	assert.Equal(t, "g-2026-1a", pick.GameID)
	assert.Equal(t, u1.ID, pick.UserID)
	assert.Equal(t, "BUF", pick.PickedTeam)
	assert.Equal(t, parlay.Pending, pick.Result)
	assert.True(t, t1.Equal(pick.CreatedAt))
	assert.True(t, t1.Equal(pick.UpdatedAt))

	// Switching team updates in place and preserves id and created_at.
	t2 := t1.Add(10 * time.Minute)
	switched, err := store.UpsertPickEmPick(ctx, g1.ID, wk2026a.ID, "g-2026-1a", u1.ID, "MIA", t2)
	require.NoError(t, err)
	assert.Equal(t, pick.ID, switched.ID)
	assert.Equal(t, "MIA", switched.PickedTeam)
	assert.True(t, t1.Equal(switched.CreatedAt))
	assert.True(t, t2.Equal(switched.UpdatedAt))

	// Another user and another group stay isolated.
	_, err = store.UpsertPickEmPick(ctx, g1.ID, wk2026a.ID, "g-2026-1a", u2.ID, "BUF", t2)
	require.NoError(t, err)
	_, err = store.UpsertPickEmPick(ctx, g2.ID, wk2026a.ID, "g-2026-1a", u1.ID, "BUF", t2)
	require.NoError(t, err)

	g1Picks, err := store.PickEmPicksForGroupWeek(ctx, g1.ID, wk2026a.ID)
	require.NoError(t, err)
	require.Len(t, g1Picks, 2)
	assert.Equal(t, u1.ID, g1Picks[0].UserID)
	assert.Equal(t, "MIA", g1Picks[0].PickedTeam)
	assert.Equal(t, u2.ID, g1Picks[1].UserID)
	assert.Equal(t, "BUF", g1Picks[1].PickedTeam)

	// Delete removes only the matching row.
	deleted, err := store.DeletePickEmPick(ctx, g1.ID, "g-2026-1a", u1.ID)
	require.NoError(t, err)
	assert.True(t, deleted)

	deleted, err = store.DeletePickEmPick(ctx, g1.ID, "g-2026-1a", u1.ID)
	require.NoError(t, err)
	assert.False(t, deleted)

	g1Picks, err = store.PickEmPicksForGroupWeek(ctx, g1.ID, wk2026a.ID)
	require.NoError(t, err)
	require.Len(t, g1Picks, 1)
	assert.Equal(t, u2.ID, g1Picks[0].UserID)

	g2Picks, err := store.PickEmPicksForGroupWeek(ctx, g2.ID, wk2026a.ID)
	require.NoError(t, err)
	require.Len(t, g2Picks, 1)
}

func TestPickEmSeasonsAndSeasonQuery(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := openTestStore(t)
	g1, g2, u1, u2, wk2025, wk2026a, wk2026b := seedPickEmFixtures(t, store)

	now := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	_, err := store.UpsertPickEmPick(ctx, g1.ID, wk2025.ID, "g-2025-1", u1.ID, "KC", now)
	require.NoError(t, err)
	_, err = store.UpsertPickEmPick(ctx, g1.ID, wk2026b.ID, "g-2026-2a", u1.ID, "BAL", now)
	require.NoError(t, err)
	_, err = store.UpsertPickEmPick(ctx, g1.ID, wk2026a.ID, "g-2026-1a", u2.ID, "MIA", now)
	require.NoError(t, err)
	_, err = store.UpsertPickEmPick(ctx, g2.ID, wk2026a.ID, "g-2026-1a", u1.ID, "BUF", now)
	require.NoError(t, err)

	seasons, err := store.PickEmSeasonsForGroup(ctx, g1.ID)
	require.NoError(t, err)
	assert.Equal(t, []int{2026, 2025}, seasons)

	g2Seasons, err := store.PickEmSeasonsForGroup(ctx, g2.ID)
	require.NoError(t, err)
	assert.Equal(t, []int{2026}, g2Seasons)

	seasonPicks, err := store.PickEmPicksForGroupPeriod(ctx, g1.ID, db.Period{Season: 2026})
	require.NoError(t, err)
	require.Len(t, seasonPicks, 2)
	assert.Equal(t, 1, seasonPicks[0].Week.WeekNum)
	assert.Equal(t, "g-2026-1a", seasonPicks[0].Pick.GameID)
	assert.Equal(t, 2, seasonPicks[1].Week.WeekNum)
	assert.Equal(t, "g-2026-2a", seasonPicks[1].Pick.GameID)
}

func TestPickEmPendingFinalAndGrade(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := openTestStore(t)
	g1, _, u1, u2, wk2025, wk2026a, wk2026b := seedPickEmFixtures(t, store)

	now := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	pFinalWin, err := store.UpsertPickEmPick(ctx, g1.ID, wk2025.ID, "g-2025-1", u1.ID, "KC", now)
	require.NoError(t, err)
	pFinalPush, err := store.UpsertPickEmPick(ctx, g1.ID, wk2026a.ID, "g-2026-1b", u2.ID, "SF", now)
	require.NoError(t, err)
	_, err = store.UpsertPickEmPick(ctx, g1.ID, wk2026a.ID, "g-2026-1a", u1.ID, "BUF", now)
	require.NoError(t, err)
	_, err = store.UpsertPickEmPick(ctx, g1.ID, wk2026b.ID, "g-2026-2a", u1.ID, "BAL", now)
	require.NoError(t, err)

	pending, err := store.PendingPickEmOnFinalGames(ctx)
	require.NoError(t, err)
	require.Len(t, pending, 2)
	assert.Equal(t, pFinalWin.ID, pending[0].Pick.ID)
	assert.Equal(t, "KC", pending[0].HomeTeam)
	assert.Equal(t, "DEN", pending[0].AwayTeam)
	require.NotNil(t, pending[0].HomeScore)
	require.NotNil(t, pending[0].AwayScore)
	assert.Equal(t, 24, *pending[0].HomeScore)
	assert.Equal(t, 17, *pending[0].AwayScore)

	assert.Equal(t, pFinalPush.ID, pending[1].Pick.ID)
	assert.Equal(t, 20, *pending[1].HomeScore)
	assert.Equal(t, 20, *pending[1].AwayScore)

	// Invalid result is rejected before mutating any row.
	graded, err := store.GradePickEmPicks(ctx, []db.PickEmGradeUpdate{
		{ID: pFinalWin.ID, Result: parlay.Won},
		{ID: pFinalPush.ID, Result: parlay.Pending},
	})
	require.ErrorIs(t, err, db.ErrPickEmResultInvalid)
	assert.Zero(t, graded)

	// Valid batch grades both rows.
	graded, err = store.GradePickEmPicks(ctx, []db.PickEmGradeUpdate{
		{ID: pFinalWin.ID, Result: parlay.Won},
		{ID: pFinalPush.ID, Result: parlay.Push},
	})
	require.NoError(t, err)
	assert.Equal(t, 2, graded)

	// Re-grading already graded rows is a no-op.
	graded, err = store.GradePickEmPicks(ctx, []db.PickEmGradeUpdate{
		{ID: pFinalWin.ID, Result: parlay.Lost},
	})
	require.NoError(t, err)
	assert.Zero(t, graded)

	pending, err = store.PendingPickEmOnFinalGames(ctx)
	require.NoError(t, err)
	assert.Empty(t, pending)

	wk2025Picks, err := store.PickEmPicksForGroupWeek(ctx, g1.ID, wk2025.ID)
	require.NoError(t, err)
	require.Len(t, wk2025Picks, 1)
	assert.Equal(t, parlay.Won, wk2025Picks[0].Result)
}

func TestPickEmGroupCascadeDelete(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, database := openTestStore(t)
	g1, _, u1, _, _, wk2026a, _ := seedPickEmFixtures(t, store)

	_, err := store.UpsertPickEmPick(ctx, g1.ID, wk2026a.ID, "g-2026-1a", u1.ID, "BUF",
		time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC))
	require.NoError(t, err)

	_, err = database.ExecContext(ctx, "DELETE FROM groups WHERE id = ?", g1.ID)
	require.NoError(t, err)

	var count int
	require.NoError(t, database.QueryRowContext(ctx, "SELECT count(*) FROM pickem_picks").Scan(&count))
	assert.Zero(t, count)
}

func TestPickEmUsersForGroupSeason(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := openTestStore(t)
	g1, g2, u1, u2, wk2025, wk2026a, _ := seedPickEmFixtures(t, store)

	u3, err := store.CreateUserWithIdentity(ctx, "Cam", "cam@example.com", "sub-cam", "")
	require.NoError(t, err)
	u4, err := store.CreateUserWithIdentity(ctx, "Dee", "dee@example.com", "sub-dee", "")
	require.NoError(t, err)

	// u1 is creator of g1 (active member, no 2026 pick in g1).
	// u2 joins g1, picks in 2026, then leaves (departed 2026 picker).
	_, err = store.JoinByToken(ctx, u2.ID, g1.InviteToken)
	require.NoError(t, err)
	// u3 joins g1, picks in 2025 only, then leaves (cross-season isolation).
	_, err = store.JoinByToken(ctx, u3.ID, g1.InviteToken)
	require.NoError(t, err)
	// u4 joins g2 only and picks in 2026 (cross-group isolation).
	_, err = store.JoinByToken(ctx, u4.ID, g2.InviteToken)
	require.NoError(t, err)

	now := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	_, err = store.UpsertPickEmPick(ctx, g1.ID, wk2026a.ID, "g-2026-1a", u2.ID, "BUF", now)
	require.NoError(t, err)
	_, err = store.UpsertPickEmPick(ctx, g1.ID, wk2026a.ID, "g-2026-1b", u2.ID, "SF", now)
	require.NoError(t, err)
	_, err = store.UpsertPickEmPick(ctx, g1.ID, wk2025.ID, "g-2025-1", u3.ID, "KC", now)
	require.NoError(t, err)
	_, err = store.UpsertPickEmPick(ctx, g2.ID, wk2026a.ID, "g-2026-1a", u4.ID, "MIA", now)
	require.NoError(t, err)

	// Users must belong to another group before leaving g1.
	_, err = store.JoinByToken(ctx, u2.ID, g2.InviteToken)
	require.NoError(t, err)
	_, err = store.JoinByToken(ctx, u3.ID, g2.InviteToken)
	require.NoError(t, err)
	require.NoError(t, store.Leave(ctx, g1.ID, u2.ID))
	require.NoError(t, store.Leave(ctx, g1.ID, u3.ID))

	users2026, err := store.PickEmUsersForGroupSeason(ctx, g1.ID, 2026)
	require.NoError(t, err)
	require.Len(t, users2026, 2)
	assert.Equal(t, []int64{u1.ID, u2.ID}, []int64{users2026[0].ID, users2026[1].ID})

	users2025, err := store.PickEmUsersForGroupSeason(ctx, g1.ID, 2025)
	require.NoError(t, err)
	require.Len(t, users2025, 2)
	assert.Equal(t, []int64{u1.ID, u3.ID}, []int64{users2025[0].ID, users2025[1].ID})

	// g2 has u1 (creator), u2, u3, and u4 (all active members).
	g2Users2026, err := store.PickEmUsersForGroupSeason(ctx, g2.ID, 2026)
	require.NoError(t, err)
	require.Len(t, g2Users2026, 4)
	assert.Equal(t, []int64{u1.ID, u2.ID, u3.ID, u4.ID}, []int64{
		g2Users2026[0].ID, g2Users2026[1].ID, g2Users2026[2].ID, g2Users2026[3].ID,
	})
}
