package refresh

import (
	"context"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

func resultsGame(
	weekID int64,
	id, home, away string,
	kickoff time.Time,
	now time.Time,
) db.Game {
	game := storedGame(weekID, now)
	game.ID = id
	game.Kickoff = kickoff
	game.Status = db.GameScheduled
	game.HomeTeam = home
	game.AwayTeam = away
	game.HomeScore = nil
	game.AwayScore = nil
	return game
}

func TestSyncResultsForcesScoreboardAndGradesOneKickoff(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := novemberTime(8, 20, 0)
	user, week, slip := seedGradeFixture(t, store)
	kickoff1 := novemberTime(8, 13, 0)
	kickoff2 := novemberTime(8, 16, 25)

	_, err := store.UpsertGame(t.Context(),
		resultsGame(week.ID, "G1", "BUF", "MIA", kickoff1, now))
	require.NoError(t, err)
	_, err = store.UpsertGame(t.Context(),
		resultsGame(week.ID, "G2", "KC", "LAC", kickoff2, now))
	require.NoError(t, err)

	g1, g2 := "G1", "G2"
	buf, kc := "BUF", "KC"
	leg1, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: user.ID, GameID: &g1,
		MarketType: "ML", Selection: "BUF ML", Team: &buf,
	})
	require.NoError(t, err)
	leg2, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: user.ID, GameID: &g2,
		MarketType: "ML", Selection: "KC ML", Team: &kc,
	})
	require.NoError(t, err)

	// A fresh scoreboard record must not stop a results check from forcing one.
	require.NoError(t, store.RecordSync(t.Context(), ScoreboardSource, now, nil))

	board := liveScoreboard(now,
		espnLiveGame("G1", "BUF", "MIA", kickoff1, espn.Final, 27, 20),
		espnLiveGame("G2", "KC", "LAC", kickoff2, espn.Final, 24, 17),
		espnLiveGame("G3", "DAL", "PHI", kickoff2.Add(3*time.Hour), espn.Scheduled, 0, 0),
	)
	sb := &liveTestScoreboard{board: board}
	svc := New(Deps{
		Store:      store,
		Scoreboard: sb,
		Slips:      slips.New(store, nil, func() time.Time { return now }),
		Now:        func() time.Time { return now },
		Logger:     zerolog.Nop(),
	})

	require.NoError(t, svc.SyncResults(t.Context(), kickoff1))
	assert.Equal(t, 1, sb.callCount(), "a results check forces the scoreboard even when fresh")

	got1, err := store.LegByID(t.Context(), leg1.ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.Won, got1.Result)

	got2, err := store.LegByID(t.Context(), leg2.ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.Pending, got2.Result, "another kickoff's pending leg is left for its own check")
}

func TestSyncResultsLeavesLegsPendingWhileGameIsLive(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := novemberTime(8, 16, 0)
	user, week, slip := seedGradeFixture(t, store)
	kickoff := novemberTime(8, 13, 0)

	_, err := store.UpsertGame(t.Context(),
		resultsGame(week.ID, "G1", "BUF", "MIA", kickoff, now))
	require.NoError(t, err)
	gameID := "G1"
	buf := "BUF"
	leg, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: user.ID, GameID: &gameID,
		MarketType: "ML", Selection: "BUF ML", Team: &buf,
	})
	require.NoError(t, err)

	board := liveScoreboard(now,
		espnLiveGame("G1", "BUF", "MIA", kickoff, espn.Live, 14, 10),
		espnLiveGame("G2", "DAL", "PHI", kickoff.Add(3*time.Hour), espn.Scheduled, 0, 0),
	)
	svc := New(Deps{
		Store:      store,
		Scoreboard: &liveTestScoreboard{board: board},
		Slips:      slips.New(store, nil, func() time.Time { return now }),
		Now:        func() time.Time { return now },
		Logger:     zerolog.Nop(),
	})

	require.NoError(t, svc.SyncResults(t.Context(), kickoff))
	got, err := store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.Pending, got.Result)

	pending, err := store.HasPendingLegsForKickoff(t.Context(), kickoff)
	require.NoError(t, err)
	assert.True(t, pending)
}

func TestSyncResultsMarksPropNeedsGradingWithoutBoxScoreStats(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := novemberTime(8, 17, 0)
	user, week, slip := seedGradeFixture(t, store)
	kickoff := novemberTime(8, 13, 0)

	_, err := store.UpsertGame(t.Context(),
		resultsGame(week.ID, "G1", "BUF", "MIA", kickoff, now))
	require.NoError(t, err)
	gameID := "G1"
	buf := "BUF"
	leg, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: user.ID, GameID: &gameID,
		MarketType: "PASS_YDS", Selection: "Josh Allen Over 245.5",
		Team: &buf, PlayerID: new("3918298"), PlayerName: new("Josh Allen"),
		Side: new("OVER"), Line: new(245.5),
	})
	require.NoError(t, err)

	box := &fakeBoxScoreClient{
		fn: func(string) (espn.BoxScore, error) {
			return espn.BoxScore{HasStats: false}, nil
		},
	}
	board := liveScoreboard(now,
		espnLiveGame("G1", "BUF", "MIA", kickoff, espn.Final, 27, 20),
		espnLiveGame("G2", "DAL", "PHI", kickoff.Add(3*time.Hour), espn.Scheduled, 0, 0),
	)
	svc := New(Deps{
		Store:      store,
		Scoreboard: &liveTestScoreboard{board: board},
		BoxScore:   box,
		Slips:      slips.New(store, nil, func() time.Time { return now }),
		Now:        func() time.Time { return now },
		Logger:     zerolog.Nop(),
	})

	require.NoError(t, svc.SyncResults(t.Context(), kickoff))
	got, err := store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.NeedsGrading, got.Result)

	pending, err := store.HasPendingLegsForKickoff(t.Context(), kickoff)
	require.NoError(t, err)
	assert.False(t, pending, "NEEDS_GRADING does not count as pending")
}

func TestSyncResultsGradesLaterLegsOnABustedCoOpSlip(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := novemberTime(8, 20, 0)
	user, week, slip := seedGradeFixture(t, store)
	kickoff := novemberTime(8, 13, 0)

	_, err := store.UpsertGame(t.Context(),
		resultsGame(week.ID, "G1", "BUF", "MIA", kickoff, now))
	require.NoError(t, err)
	require.NoError(t, store.SetSlipGrade(t.Context(), slip.ID, parlay.Lost, db.SlipGraded))

	gameID := "G1"
	buf := "BUF"
	leg, err := store.CreateLeg(t.Context(), db.Leg{
		SlipID: slip.ID, UserID: user.ID, GameID: &gameID,
		MarketType: "ML", Selection: "BUF ML", Team: &buf,
	})
	require.NoError(t, err)

	board := liveScoreboard(now,
		espnLiveGame("G1", "BUF", "MIA", kickoff, espn.Final, 27, 20),
		espnLiveGame("G2", "DAL", "PHI", kickoff.Add(3*time.Hour), espn.Scheduled, 0, 0),
	)
	svc := New(Deps{
		Store:      store,
		Scoreboard: &liveTestScoreboard{board: board},
		Slips:      slips.New(store, nil, func() time.Time { return now }),
		Now:        func() time.Time { return now },
		Logger:     zerolog.Nop(),
	})

	require.NoError(t, svc.SyncResults(t.Context(), kickoff))
	got, err := store.LegByID(t.Context(), leg.ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.Won, got.Result, "a later leg still grades after a Co-Op slip busts")
}

func TestSyncResultsGradesPickEmOnlyForOneKickoff(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := novemberTime(8, 20, 0)
	user, week, slip := seedGradeFixture(t, store)
	kickoff1 := novemberTime(8, 13, 0)
	kickoff2 := novemberTime(8, 16, 25)

	_, err := store.UpsertGame(t.Context(),
		resultsGame(week.ID, "G1", "BUF", "MIA", kickoff1, now))
	require.NoError(t, err)
	_, err = store.UpsertGame(t.Context(),
		resultsGame(week.ID, "G2", "KC", "LAC", kickoff2, now))
	require.NoError(t, err)
	_, err = store.UpsertPickEmPick(
		t.Context(), slip.GroupID, week.ID, "G1", user.ID, "BUF", now.Add(-time.Hour),
	)
	require.NoError(t, err)
	_, err = store.UpsertPickEmPick(
		t.Context(), slip.GroupID, week.ID, "G2", user.ID, "KC", now.Add(-time.Hour),
	)
	require.NoError(t, err)

	board := liveScoreboard(now,
		espnLiveGame("G1", "BUF", "MIA", kickoff1, espn.Final, 27, 20),
		espnLiveGame("G2", "KC", "LAC", kickoff2, espn.Final, 24, 17),
		espnLiveGame("G3", "DAL", "PHI", kickoff1.Add(3*time.Hour), espn.Scheduled, 0, 0),
	)
	svc := New(Deps{
		Store:      store,
		Scoreboard: &liveTestScoreboard{board: board},
		Slips:      slips.New(store, nil, func() time.Time { return now }),
		Now:        func() time.Time { return now },
		Logger:     zerolog.Nop(),
	})

	require.NoError(t, svc.SyncResults(t.Context(), kickoff1))
	picks, err := store.PickEmPicksForGroupWeek(t.Context(), slip.GroupID, week.ID)
	require.NoError(t, err)
	require.Len(t, picks, 2)
	byGame := make(map[string]parlay.Result, len(picks))
	for _, pick := range picks {
		byGame[pick.GameID] = pick.Result
	}
	assert.Equal(t, parlay.Won, byGame["G1"])
	assert.Equal(t, parlay.Pending, byGame["G2"], "another kickoff's pick is left for its own check")
}

func TestGradeSourceUsesAScopedFlightKey(t *testing.T) {
	t.Parallel()

	now := novemberTime(8, 20, 0)
	kickoff1 := novemberTime(8, 13, 0)
	kickoff2 := novemberTime(8, 16, 25)
	svc := New(Deps{
		Store:  openTestStore(t),
		Now:    func() time.Time { return now },
		Logger: zerolog.Nop(),
	})

	global := svc.gradeSource(now, nil)
	scoped1 := svc.gradeSource(now, &kickoff1)
	scoped2 := svc.gradeSource(now, &kickoff2)

	assert.Equal(t, GradeSource, global.key)
	assert.Equal(t, GradeSource, scoped1.key)
	assert.Equal(t, GradeSource, global.flight())
	assert.NotEqual(t, GradeSource, scoped1.flight())
	assert.NotEqual(t, scoped1.flight(), scoped2.flight())
}

func TestSyncResultsHonorsParentDeadline(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	now := novemberTime(8, 20, 0)
	kickoff := novemberTime(8, 13, 0)
	sb := &liveTestScoreboard{gate: make(chan struct{})}
	svc := New(Deps{
		Store:      store,
		Scoreboard: sb,
		Now:        func() time.Time { return now },
		Logger:     zerolog.Nop(),
	})

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	err := svc.SyncResults(ctx, kickoff)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}
