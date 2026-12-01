package replay_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/replay"
)

type replayLeg struct {
	gameID string
	market string
	team   string
	odds   int
}

func seedSlipForGrades(
	t *testing.T,
	store *db.Store,
	group db.Group,
	user db.User,
	week db.Week,
	title string,
	result parlay.Result,
	legs []replayLeg,
) int64 {
	t.Helper()
	ctx := t.Context()

	slip, err := store.CreateSlip(ctx, group.ID, week.ID, nil, title, db.SlateScopeFullWeek, 1, []int64{user.ID})
	require.NoError(t, err)
	for i, leg := range legs {
		var gameID *string
		if leg.gameID != "" {
			gameID = &leg.gameID
		}
		row, err := store.CreateLeg(ctx, db.Leg{
			SlipID:     slip.ID,
			UserID:     user.ID,
			GameID:     gameID,
			MarketType: leg.market,
			Team:       &leg.team,
			Side:       new("TEAM"),
			Odds:       leg.odds,
			Selection:  title + " leg " + string(rune('A'+i)),
		})
		require.NoError(t, err)
		legResult := parlay.Won
		if i > 0 {
			legResult = parlay.Lost
		}
		require.NoError(t, store.SetLegResult(ctx, row.ID, legResult, user.Name))
	}
	require.NoError(t, store.SetSlipGrade(ctx, slip.ID, result, db.SlipGraded))
	return slip.ID
}

func TestBuildRecordGradesReadsReviewSlip(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	group, user := seedGroupAndMember(t, store, "record")
	week, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 4)
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:       "g-record-1",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Kickoff:  time.Date(2025, 10, 5, 17, 0, 0, 0, time.UTC),
		Status:   db.GameFinal,
	})
	require.NoError(t, err)

	cleanID := seedSlipForGrades(t, store, group, user, week, "Clean", parlay.Won, []replayLeg{
		{gameID: "g-record-1", market: "ML", team: "BUF", odds: -110},
	})
	chalkID := seedSlipForGrades(t, store, group, user, week, "Chalk", parlay.Lost, []replayLeg{
		{gameID: "g-record-1", market: "ML", team: "BUF", odds: -800},
	})
	conflictID := seedSlipForGrades(t, store, group, user, week, "Conflict", parlay.Lost, []replayLeg{
		{gameID: "g-record-1", market: "ML", team: "BUF", odds: -110},
		{gameID: "g-record-1", market: "ML", team: "MIA", odds: -110},
	})
	noGameID := seedSlipForGrades(t, store, group, user, week, "No game", parlay.Lost, []replayLeg{
		{market: "ML", team: "BUF", odds: -110},
	})

	dataset, err := replay.LoadDataset(ctx, store, replay.ReplayFilter{GroupID: group.ID, Season: 2025})
	require.NoError(t, err)
	grades := replay.BuildRecordGrades(dataset)

	// A fair price grades A (Good Price leg); heavy chalk loses enough points to fall to D (Rip Off leg).
	assert.Equal(t, "A", grades.Slips[cleanID])
	assert.Equal(t, "D", grades.Slips[chalkID])
	require.Len(t, dataset.Weeks, 1)
	assert.Equal(t, string(analyzer.PriceTagGood), grades.Legs[dataset.Weeks[0].Slips[0].Legs[0].Leg.ID])
	assert.Equal(t, string(analyzer.PriceTagRipOff), grades.Legs[dataset.Weeks[0].Slips[1].Legs[0].Leg.ID])

	// The conflict slip's legs still get Good Price, but the Red finding makes
	// the Parlay letter B, so the Record Book reads the slip build, not a leg.
	assert.Equal(t, "B", grades.Slips[conflictID])
	conflictLegs := dataset.Weeks[0].Slips[2].Legs
	require.Len(t, conflictLegs, 2)
	assert.Equal(t, string(analyzer.PriceTagGood), grades.Legs[conflictLegs[0].Leg.ID])
	assert.Equal(t, string(analyzer.PriceTagGood), grades.Legs[conflictLegs[1].Leg.ID])

	// A leg with no replayed game has no Value grade and no Parlay letter.
	assert.NotContains(t, grades.Slips, noGameID)
	assert.NotContains(t, grades.Legs, dataset.Weeks[0].Slips[3].Legs[0].Leg.ID)
}

func TestCacheGradesMatchBuildRecordGrades(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	group, user := seedGroupAndMember(t, store, "matches")
	week, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 2)
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:       "g-match-1",
		WeekID:   week.ID,
		HomeTeam: "KC",
		AwayTeam: "BAL",
		Kickoff:  time.Date(2025, 9, 14, 17, 0, 0, 0, time.UTC),
		Status:   db.GameFinal,
	})
	require.NoError(t, err)
	slipID := seedSlipForGrades(t, store, group, user, week, "Match", parlay.Won, []replayLeg{
		{gameID: "g-match-1", market: "ML", team: "KC", odds: -150},
	})

	dataset, err := replay.LoadDataset(ctx, store, replay.ReplayFilter{GroupID: group.ID, Season: 2025})
	require.NoError(t, err)
	want := replay.BuildRecordGrades(dataset)

	got, err := replay.NewCache().GetOrCompute(ctx, store, group.ID, 2025)
	require.NoError(t, err)
	assert.Equal(t, want, got)
	assert.NotEmpty(t, got.Slips[slipID])
}
