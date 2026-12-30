package slips_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

var (
	viewFirstKickoff      = time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	viewLateKickoff       = viewFirstKickoff.Add(3 * time.Hour)
	viewOutOfScopeKickoff = time.Date(2026, 11, 5, 18, 0, 0, 0, time.UTC)
	viewBeforeReveal      = viewFirstKickoff.Add(-time.Hour)
)

type countingViewStore struct {
	legsBySlip    map[int64][]db.Leg
	membersBySlip map[int64][]db.SlipMember
	gamesByWeek   map[int64][]db.Game
	snapshots     map[int64]map[int64]db.LegPlacementSnapshot

	gamesForWeekCalls      int
	gamesForWeeksCalls     int
	legsForSlipCalls       int
	legsForSlipsCalls      int
	slipMembersCalls       int
	placementSnapshotCalls int

	gotSingleWeeks   []int64
	gotBatchedWeeks  []int64
	gotLegSlipIDs    []int64
	gotMemberSlipIDs []int64
	gotSnapshotUser  []int64
}

func (s *countingViewStore) GamesForWeek(_ context.Context, weekID int64) ([]db.Game, error) {
	s.gamesForWeekCalls++
	s.gotSingleWeeks = append(s.gotSingleWeeks, weekID)
	return s.gamesByWeek[weekID], nil
}

func (s *countingViewStore) GamesForWeeks(_ context.Context, weekIDs []int64) ([]db.Game, error) {
	s.gamesForWeeksCalls++
	s.gotBatchedWeeks = append(s.gotBatchedWeeks, weekIDs...)
	var out []db.Game
	for _, weekID := range weekIDs {
		out = append(out, s.gamesByWeek[weekID]...)
	}
	return out, nil
}

func (s *countingViewStore) LegsForSlip(_ context.Context, slipID int64) ([]db.Leg, error) {
	s.legsForSlipCalls++
	return s.legsBySlip[slipID], nil
}

func (s *countingViewStore) LegsForSlips(
	_ context.Context,
	slipIDs []int64,
) (map[int64][]db.Leg, error) {
	s.legsForSlipsCalls++
	s.gotLegSlipIDs = append(s.gotLegSlipIDs, slipIDs...)
	out := make(map[int64][]db.Leg, len(slipIDs))
	for _, slipID := range slipIDs {
		out[slipID] = s.legsBySlip[slipID]
	}
	return out, nil
}

func (s *countingViewStore) SlipMembers(_ context.Context, slipID int64) ([]db.SlipMember, error) {
	s.slipMembersCalls++
	s.gotMemberSlipIDs = append(s.gotMemberSlipIDs, slipID)
	return s.membersBySlip[slipID], nil
}

func (s *countingViewStore) LegPlacementSnapshotsForSlipUser(
	_ context.Context,
	slipID, userID int64,
) (map[int64]db.LegPlacementSnapshot, error) {
	s.placementSnapshotCalls++
	s.gotSnapshotUser = append(s.gotSnapshotUser, userID)
	return s.snapshots[slipID], nil
}

func viewGames() []db.Game {
	return []db.Game{
		{ID: "g1", WeekID: 10, Kickoff: viewFirstKickoff, Status: db.GameScheduled},
		{ID: "g2", WeekID: 10, Kickoff: viewLateKickoff, Status: db.GameScheduled},
		{ID: "g-other", WeekID: 10, Kickoff: viewOutOfScopeKickoff, Status: db.GameScheduled},
	}
}

func viewLeg(id, slipID, userID int64, gameID string) db.Leg {
	return db.Leg{
		ID:         id,
		SlipID:     slipID,
		UserID:     userID,
		GameID:     new(gameID),
		MarketType: "MONEYLINE",
		Selection:  fmt.Sprintf("pick-%d", id),
		Odds:       -110,
	}
}

func legIDs(legs []db.Leg) []int64 {
	ids := make([]int64, len(legs))
	for i, leg := range legs {
		ids[i] = leg.ID
	}
	return ids
}

func gameIDs(games []db.Game) []string {
	ids := make([]string, len(games))
	for i, game := range games {
		ids[i] = game.ID
	}
	return ids
}

func TestLoadViewTable(t *testing.T) {
	t.Parallel()

	ada := db.SlipMember{User: db.User{ID: 1, Name: "Ada"}}
	ben := db.SlipMember{User: db.User{ID: 2, Name: "Ben"}}
	members := []db.SlipMember{ada, ben}
	bothLegs := []db.Leg{
		viewLeg(101, 42, ada.User.ID, "g1"),
		viewLeg(102, 42, ben.User.ID, "g1"),
	}
	adaOnlyLegs := bothLegs[:1]

	base := db.Slip{
		ID:            42,
		GroupID:       7,
		WeekID:        10,
		SlateScope:    db.SlateScopeSundayMain,
		LegsPerMember: 1,
		Status:        db.SlipOpen,
		Result:        parlay.Pending,
	}
	coOpOpen := base
	coOpOpen.Mode = db.SlipModeCoOp
	coOpLocked := coOpOpen
	coOpLocked.Status = db.SlipLocked
	coOpGraded := coOpOpen
	coOpGraded.Status = db.SlipGraded
	coOpGraded.Result = parlay.Won
	versusOpen := base
	versusOpen.Mode = db.SlipModeVersus
	versusLocked := versusOpen
	versusLocked.Status = db.SlipLocked
	versusGraded := versusOpen
	versusGraded.Status = db.SlipGraded
	versusGraded.Result = parlay.Lost

	type testCase struct {
		name            string
		slip            db.Slip
		members         []db.SlipMember
		legs            []db.Leg
		viewerID        int64
		now             time.Time
		wantRevealed    bool
		wantVisible     []int64
		wantMine        []int64
		wantStep        slips.Step
		wantNeed        int
		wantWaitingOn   []string
		wantMemberLegs  []int
		wantMemberValid []bool
	}

	cases := []testCase{
		{
			name:            "coop open owner",
			slip:            coOpOpen,
			members:         members,
			legs:            bothLegs,
			viewerID:        ada.User.ID,
			now:             viewBeforeReveal,
			wantRevealed:    true,
			wantVisible:     []int64{101, 102},
			wantMine:        []int64{101},
			wantStep:        slips.StepFinalize,
			wantMemberLegs:  []int{1, 1},
			wantMemberValid: []bool{true, true},
		},
		{
			name:            "coop open opponent",
			slip:            coOpOpen,
			members:         members,
			legs:            bothLegs,
			viewerID:        ben.User.ID,
			now:             viewBeforeReveal,
			wantRevealed:    true,
			wantVisible:     []int64{101, 102},
			wantMine:        []int64{102},
			wantStep:        slips.StepFinalize,
			wantMemberLegs:  []int{1, 1},
			wantMemberValid: []bool{true, true},
		},
		{
			name:            "coop open non-member",
			slip:            coOpOpen,
			members:         members,
			legs:            bothLegs,
			viewerID:        3,
			now:             viewBeforeReveal,
			wantRevealed:    true,
			wantVisible:     []int64{101, 102},
			wantMine:        []int64{},
			wantStep:        slips.StepJoin,
			wantMemberLegs:  []int{1, 1},
			wantMemberValid: []bool{true, true},
		},
		{
			name:            "coop open signed out",
			slip:            coOpOpen,
			members:         members,
			legs:            bothLegs,
			viewerID:        0,
			now:             viewBeforeReveal,
			wantRevealed:    true,
			wantVisible:     []int64{101, 102},
			wantMine:        []int64{},
			wantStep:        slips.StepJoin,
			wantMemberLegs:  []int{1, 1},
			wantMemberValid: []bool{true, true},
		},
		{
			name:            "coop open waiting on ben from ada",
			slip:            coOpOpen,
			members:         members,
			legs:            adaOnlyLegs,
			viewerID:        ada.User.ID,
			now:             viewBeforeReveal,
			wantRevealed:    true,
			wantVisible:     []int64{101},
			wantMine:        []int64{101},
			wantStep:        slips.StepWaiting,
			wantWaitingOn:   []string{"Ben"},
			wantMemberLegs:  []int{1, 0},
			wantMemberValid: []bool{true, false},
		},
		{
			name:            "coop open waiting viewed by ben",
			slip:            coOpOpen,
			members:         members,
			legs:            adaOnlyLegs,
			viewerID:        ben.User.ID,
			now:             viewBeforeReveal,
			wantRevealed:    true,
			wantVisible:     []int64{101},
			wantMine:        []int64{},
			wantStep:        slips.StepPick,
			wantNeed:        1,
			wantMemberLegs:  []int{1, 0},
			wantMemberValid: []bool{true, false},
		},
		{
			name:            "coop locked owner",
			slip:            coOpLocked,
			members:         members,
			legs:            bothLegs,
			viewerID:        ada.User.ID,
			now:             viewBeforeReveal,
			wantRevealed:    true,
			wantVisible:     []int64{101, 102},
			wantMine:        []int64{101},
			wantStep:        slips.StepExport,
			wantMemberLegs:  []int{1, 1},
			wantMemberValid: []bool{true, true},
		},
		{
			name:            "coop graded owner",
			slip:            coOpGraded,
			members:         members,
			legs:            bothLegs,
			viewerID:        ada.User.ID,
			now:             viewLateKickoff,
			wantRevealed:    true,
			wantVisible:     []int64{101, 102},
			wantMine:        []int64{101},
			wantStep:        slips.StepDone,
			wantMemberLegs:  []int{1, 1},
			wantMemberValid: []bool{true, true},
		},
		{
			name:            "versus open before reveal owner",
			slip:            versusOpen,
			members:         members,
			legs:            bothLegs,
			viewerID:        ada.User.ID,
			now:             viewBeforeReveal,
			wantRevealed:    false,
			wantVisible:     []int64{101},
			wantMine:        []int64{101},
			wantStep:        slips.StepReady,
			wantMemberLegs:  []int{1, 1},
			wantMemberValid: []bool{true, true},
		},
		{
			name:            "versus open before reveal opponent",
			slip:            versusOpen,
			members:         members,
			legs:            bothLegs,
			viewerID:        ben.User.ID,
			now:             viewBeforeReveal,
			wantRevealed:    false,
			wantVisible:     []int64{102},
			wantMine:        []int64{102},
			wantStep:        slips.StepReady,
			wantMemberLegs:  []int{1, 1},
			wantMemberValid: []bool{true, true},
		},
		{
			name:            "versus open before reveal non-member",
			slip:            versusOpen,
			members:         members,
			legs:            bothLegs,
			viewerID:        3,
			now:             viewBeforeReveal,
			wantRevealed:    false,
			wantVisible:     []int64{},
			wantMine:        []int64{},
			wantStep:        slips.StepJoin,
			wantMemberLegs:  []int{1, 1},
			wantMemberValid: []bool{true, true},
		},
		{
			name:            "versus open before reveal signed out",
			slip:            versusOpen,
			members:         members,
			legs:            bothLegs,
			viewerID:        0,
			now:             viewBeforeReveal,
			wantRevealed:    false,
			wantVisible:     []int64{},
			wantMine:        []int64{},
			wantStep:        slips.StepJoin,
			wantMemberLegs:  []int{1, 1},
			wantMemberValid: []bool{true, true},
		},
		{
			name:            "versus open before reveal incomplete owner",
			slip:            versusOpen,
			members:         members,
			legs:            adaOnlyLegs,
			viewerID:        ada.User.ID,
			now:             viewBeforeReveal,
			wantRevealed:    false,
			wantVisible:     []int64{101},
			wantMine:        []int64{101},
			wantStep:        slips.StepReady,
			wantMemberLegs:  []int{1, 0},
			wantMemberValid: []bool{true, false},
		},
		{
			name:            "versus open before reveal incomplete opponent",
			slip:            versusOpen,
			members:         members,
			legs:            adaOnlyLegs,
			viewerID:        ben.User.ID,
			now:             viewBeforeReveal,
			wantRevealed:    false,
			wantVisible:     []int64{},
			wantMine:        []int64{},
			wantStep:        slips.StepPick,
			wantNeed:        1,
			wantMemberLegs:  []int{1, 0},
			wantMemberValid: []bool{true, false},
		},
		{
			name:            "versus open after reveal owner",
			slip:            versusOpen,
			members:         members,
			legs:            bothLegs,
			viewerID:        ada.User.ID,
			now:             viewFirstKickoff,
			wantRevealed:    true,
			wantVisible:     []int64{101, 102},
			wantMine:        []int64{101},
			wantStep:        slips.StepLive,
			wantMemberLegs:  []int{1, 1},
			wantMemberValid: []bool{true, true},
		},
		{
			name:            "versus open after reveal opponent",
			slip:            versusOpen,
			members:         members,
			legs:            bothLegs,
			viewerID:        ben.User.ID,
			now:             viewFirstKickoff,
			wantRevealed:    true,
			wantVisible:     []int64{101, 102},
			wantMine:        []int64{102},
			wantStep:        slips.StepLive,
			wantMemberLegs:  []int{1, 1},
			wantMemberValid: []bool{true, true},
		},
		{
			name:            "versus open after reveal non-member",
			slip:            versusOpen,
			members:         members,
			legs:            bothLegs,
			viewerID:        3,
			now:             viewFirstKickoff,
			wantRevealed:    true,
			wantVisible:     []int64{101, 102},
			wantMine:        []int64{},
			wantStep:        slips.StepJoin,
			wantMemberLegs:  []int{1, 1},
			wantMemberValid: []bool{true, true},
		},
		{
			name:            "versus open after reveal signed out",
			slip:            versusOpen,
			members:         members,
			legs:            bothLegs,
			viewerID:        0,
			now:             viewFirstKickoff,
			wantRevealed:    true,
			wantVisible:     []int64{101, 102},
			wantMine:        []int64{},
			wantStep:        slips.StepJoin,
			wantMemberLegs:  []int{1, 1},
			wantMemberValid: []bool{true, true},
		},
		{
			name:            "versus locked owner",
			slip:            versusLocked,
			members:         members,
			legs:            bothLegs,
			viewerID:        ada.User.ID,
			now:             viewBeforeReveal,
			wantRevealed:    true,
			wantVisible:     []int64{101, 102},
			wantMine:        []int64{101},
			wantStep:        slips.StepLive,
			wantMemberLegs:  []int{1, 1},
			wantMemberValid: []bool{true, true},
		},
		{
			name:            "versus graded owner",
			slip:            versusGraded,
			members:         members,
			legs:            bothLegs,
			viewerID:        ada.User.ID,
			now:             viewLateKickoff,
			wantRevealed:    true,
			wantVisible:     []int64{101, 102},
			wantMine:        []int64{101},
			wantStep:        slips.StepDone,
			wantMemberLegs:  []int{1, 1},
			wantMemberValid: []bool{true, true},
		},
	}

	games := viewGames()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			store := &countingViewStore{
				legsBySlip:    map[int64][]db.Leg{tc.slip.ID: tc.legs},
				membersBySlip: map[int64][]db.SlipMember{tc.slip.ID: tc.members},
				gamesByWeek:   map[int64][]db.Game{tc.slip.WeekID: games},
			}
			view, err := slips.LoadView(t.Context(), store, tc.slip, tc.viewerID, tc.now)
			require.NoError(t, err)

			assert.Equal(t, tc.wantRevealed, view.Revealed)
			assert.Equal(t, tc.wantVisible, legIDs(view.Visible))
			assert.Equal(t, tc.wantMine, legIDs(view.Mine))
			assert.Equal(t, len(tc.legs), view.LegCount)
			assert.Equal(t, tc.wantStep, view.Next.Step)
			assert.Equal(t, tc.wantNeed, view.Next.Need)
			assert.Equal(t, tc.wantWaitingOn, view.Next.WaitingOn)
			assert.Equal(t, []string{"g1", "g2"}, gameIDs(view.Games))
			assert.Equal(t, []string{"g1", "g2", "g-other"}, gameIDs(view.WeekGames))

			require.Len(t, view.Members, len(tc.members))
			for i, member := range view.Members {
				assert.Equal(t, tc.members[i].User.ID, member.User.ID)
				assert.Equal(t, tc.wantMemberLegs[i], member.LegCount)
				assert.Equal(t, tc.wantMemberValid[i], member.EntryValid)
			}
		})
	}
}

func TestLoadPicksAppliesSlipScopeAndGameLoad(t *testing.T) {
	t.Parallel()

	games := viewGames()
	legs := []db.Leg{
		viewLeg(101, 42, 1, "g1"),
		viewLeg(102, 42, 2, "g1"),
	}
	custom := db.Slip{
		ID:            42,
		WeekID:        10,
		SlateScope:    db.SlateScopeCustom,
		GameIDs:       []string{"g2"},
		LegsPerMember: 1,
		Mode:          db.SlipModeVersus,
		Status:        db.SlipOpen,
	}
	store := &countingViewStore{
		legsBySlip:  map[int64][]db.Leg{42: legs},
		gamesByWeek: map[int64][]db.Game{10: games},
	}

	picks, err := slips.LoadPicks(t.Context(), store, custom, 2, viewFirstKickoff, slips.GamesAlways)
	require.NoError(t, err)
	assert.Equal(t, []string{"g1", "g2", "g-other"}, gameIDs(picks.WeekGames))
	assert.Equal(t, []string{"g2"}, gameIDs(picks.Games))
	assert.False(t, picks.Revealed, "the custom slip reveals at its own first kickoff, not g1's")
	assert.Equal(t, []int64{102}, legIDs(picks.Visible))
	assert.Equal(t, []int64{102}, legIDs(picks.Mine))
	assert.Equal(t, 2, picks.LegCount)

	picks, err = slips.LoadPicks(t.Context(), store, custom, 2, viewLateKickoff, slips.GamesNever)
	require.NoError(t, err)
	assert.Nil(t, picks.WeekGames)
	assert.Nil(t, picks.Games)
	assert.False(t, picks.Revealed, "GamesNever leaves an open Versus slip hidden")
	assert.Equal(t, []int64{102}, legIDs(picks.Visible))
}

func TestViewLoadsPinQueries(t *testing.T) {
	t.Parallel()

	games := viewGames()
	members := []db.SlipMember{
		{User: db.User{ID: 1, Name: "Ada"}},
		{User: db.User{ID: 2, Name: "Ben"}},
	}
	legs := []db.Leg{
		viewLeg(101, 42, 1, "g1"),
		viewLeg(102, 42, 2, "g1"),
	}
	base := db.Slip{
		ID:            42,
		WeekID:        10,
		SlateScope:    db.SlateScopeSundayMain,
		LegsPerMember: 1,
		Status:        db.SlipOpen,
	}
	coOpOpen := base
	coOpOpen.Mode = db.SlipModeCoOp
	coOpLocked := coOpOpen
	coOpLocked.Status = db.SlipLocked
	versusOpen := base
	versusOpen.Mode = db.SlipModeVersus
	versusLocked := versusOpen
	versusLocked.Status = db.SlipLocked
	versusGraded := versusOpen
	versusGraded.Status = db.SlipGraded

	newStore := func() *countingViewStore {
		return &countingViewStore{
			legsBySlip:    map[int64][]db.Leg{42: legs},
			membersBySlip: map[int64][]db.SlipMember{42: members},
			gamesByWeek:   map[int64][]db.Game{10: games},
		}
	}

	t.Run("LoadView", func(t *testing.T) {
		t.Parallel()

		store := newStore()
		_, err := slips.LoadView(t.Context(), store, versusOpen, 2, viewBeforeReveal)
		require.NoError(t, err)
		assert.Equal(t, 1, store.legsForSlipCalls)
		assert.Equal(t, 1, store.gamesForWeekCalls)
		assert.Equal(t, []int64{10}, store.gotSingleWeeks)
		assert.Equal(t, 1, store.slipMembersCalls)
		assert.Equal(t, []int64{42}, store.gotMemberSlipIDs)
		assert.Zero(t, store.legsForSlipsCalls)
		assert.Zero(t, store.gamesForWeeksCalls)
	})

	gameCases := []struct {
		name       string
		slip       db.Slip
		legs       []db.Leg
		load       slips.GameLoad
		wantGames  int
		wantLoaded bool
	}{
		{"always", versusOpen, legs, slips.GamesAlways, 1, true},
		{"never", versusOpen, legs, slips.GamesNever, 0, false},
		{"reveal open versus", versusOpen, legs, slips.GamesForReveal, 1, true},
		{"reveal open coop", coOpOpen, legs, slips.GamesForReveal, 0, false},
		{"reveal locked versus", versusLocked, legs, slips.GamesForReveal, 0, false},
		{"reveal graded versus", versusGraded, legs, slips.GamesForReveal, 0, false},
		{"legs open coop without legs", coOpOpen, nil, slips.GamesWithLegs, 0, false},
		{"legs open coop with legs", coOpOpen, legs, slips.GamesWithLegs, 1, true},
		{"legs locked coop with legs", coOpLocked, legs, slips.GamesWithLegs, 0, false},
		{"legs open versus without legs", versusOpen, nil, slips.GamesWithLegs, 1, true},
		{"legs locked versus without legs", versusLocked, nil, slips.GamesWithLegs, 1, true},
	}
	for _, tc := range gameCases {
		t.Run("LoadPicks "+tc.name, func(t *testing.T) {
			t.Parallel()

			store := newStore()
			store.legsBySlip[42] = tc.legs
			picks, err := slips.LoadPicks(t.Context(), store, tc.slip, 2, viewBeforeReveal, tc.load)
			require.NoError(t, err)
			assert.Equal(t, 1, store.legsForSlipCalls)
			assert.Equal(t, tc.wantGames, store.gamesForWeekCalls)
			assert.Zero(t, store.slipMembersCalls)
			if tc.wantLoaded {
				require.NotNil(t, picks.WeekGames)
				require.NotNil(t, picks.Games)
			} else {
				assert.Nil(t, picks.WeekGames)
				assert.Nil(t, picks.Games)
			}
		})
	}

	t.Run("LoadViews loads shared pieces once", func(t *testing.T) {
		t.Parallel()

		secondMembers := []db.SlipMember{{User: db.User{ID: 1, Name: "Ada"}}}
		secondLegs := []db.Leg{viewLeg(201, 43, 1, "g2")}
		secondGames := []db.Game{{ID: "g2", WeekID: 11, Kickoff: viewLateKickoff, Status: db.GameScheduled}}
		second := coOpOpen
		second.ID = 43
		second.WeekID = 11
		store := newStore()
		store.membersBySlip[43] = secondMembers
		store.legsBySlip[43] = secondLegs
		store.gamesByWeek[11] = secondGames

		views, err := slips.LoadViews(
			t.Context(), store, []db.Slip{versusOpen, second}, 2, viewBeforeReveal, nil,
		)
		require.NoError(t, err)
		require.Len(t, views, 2)
		assert.Equal(t, 1, store.legsForSlipsCalls)
		assert.Equal(t, []int64{42, 43}, store.gotLegSlipIDs)
		assert.Equal(t, 1, store.gamesForWeeksCalls)
		assert.Equal(t, []int64{10, 11}, store.gotBatchedWeeks)
		assert.Equal(t, 2, store.slipMembersCalls)
		assert.Equal(t, []int64{42, 43}, store.gotMemberSlipIDs)
		assert.Zero(t, store.legsForSlipCalls)
		assert.Zero(t, store.gamesForWeekCalls)
		assert.Equal(t, []int64{102}, legIDs(views[0].Visible))
		assert.False(t, views[0].Revealed)
		assert.Equal(t, []int64{201}, legIDs(views[1].Visible))
		assert.True(t, views[1].Revealed)
	})

	t.Run("LoadViews uses passed week games", func(t *testing.T) {
		t.Parallel()

		store := newStore()
		passed := map[int64][]db.Game{10: games}
		views, err := slips.LoadViews(
			t.Context(), store, []db.Slip{versusOpen}, 2, viewFirstKickoff, passed,
		)
		require.NoError(t, err)
		require.Len(t, views, 1)
		assert.Equal(t, 1, store.legsForSlipsCalls)
		assert.Equal(t, 1, store.slipMembersCalls)
		assert.Zero(t, store.gamesForWeeksCalls)
		assert.Zero(t, store.gamesForWeekCalls)
		assert.True(t, views[0].Revealed)
		assert.Equal(t, []int64{101, 102}, legIDs(views[0].Visible))
	})

	t.Run("LegVisible queries games only for a hidden open Versus leg", func(t *testing.T) {
		t.Parallel()

		store := newStore()
		leg := legs[0]
		hidden := versusOpen
		visible, err := slips.LegVisible(t.Context(), store, hidden, leg, 2, viewBeforeReveal)
		require.NoError(t, err)
		assert.False(t, visible)
		assert.Equal(t, 1, store.gamesForWeekCalls)

		visible, err = slips.LegVisible(t.Context(), store, hidden, leg, 1, viewBeforeReveal)
		require.NoError(t, err)
		assert.True(t, visible, "the owner sees their own leg without loading games")
		assert.Equal(t, 1, store.gamesForWeekCalls)

		visible, err = slips.LegVisible(t.Context(), store, coOpOpen, leg, 2, viewBeforeReveal)
		require.NoError(t, err)
		assert.True(t, visible)
		assert.Equal(t, 1, store.gamesForWeekCalls)

		otherSlipLeg := viewLeg(103, 43, 1, "g1")
		otherStore := newStore()
		visible, err = slips.LegVisible(t.Context(), otherStore, hidden, otherSlipLeg, 1, viewBeforeReveal)
		require.NoError(t, err)
		assert.False(t, visible, "a leg from another slip is never visible, even to its owner")
		assert.Zero(t, otherStore.gamesForWeekCalls)

		noGamesStore := newStore()
		delete(noGamesStore.gamesByWeek, 10)
		visible, err = slips.LegVisible(t.Context(), noGamesStore, hidden, leg, 2, viewBeforeReveal)
		require.NoError(t, err)
		assert.False(t, visible, "an open Versus slip with no week games stays hidden")
		assert.Equal(t, 1, noGamesStore.gamesForWeekCalls)
	})
}

func TestLiveModeActiveGamesAndSignedOutFallback(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 19, 0, 0, 0, time.UTC)
	games := []db.Game{
		{ID: "g-final", Status: db.GameFinal, Kickoff: now.Add(-4 * time.Hour)},
		{ID: "g-live", Status: db.GameLive, Kickoff: now.Add(-1 * time.Hour)},
		{ID: "g-sched-future", Status: db.GameScheduled, Kickoff: now.Add(2 * time.Hour)},
		{ID: "g-sched-past", Status: db.GameScheduled, Kickoff: now.Add(-5 * time.Minute)},
	}
	graded := db.Slip{Status: db.SlipGraded}
	doneNext := slips.Next{Step: slips.StepDone}

	cases := []struct {
		name string
		legs []db.Leg
		want bool
	}{
		{"no legs", nil, false},
		{"unlinked leg", []db.Leg{{ID: 1, GameID: nil}}, false},
		{"final leg alone", []db.Leg{{ID: 1, GameID: new("g-final")}}, false},
		{"future scheduled leg alone", []db.Leg{{ID: 1, GameID: new("g-sched-future")}}, false},
		{"live leg", []db.Leg{{ID: 1, GameID: new("g-live")}}, true},
		{"final and future legs", []db.Leg{
			{ID: 1, GameID: new("g-final")},
			{ID: 2, GameID: new("g-sched-future")},
		}, true},
		{"past scheduled and future legs", []db.Leg{
			{ID: 1, GameID: new("g-sched-past")},
			{ID: 2, GameID: new("g-sched-future")},
		}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := slips.LiveMode(graded, nil, tc.legs, games, games, doneNext, true, now)
			assert.Equal(t, tc.want, got)
		})
	}

	t.Run("next live step wins immediately", func(t *testing.T) {
		t.Parallel()

		open := db.Slip{Status: db.SlipOpen}
		assert.True(t, slips.LiveMode(
			open, nil, nil, games, games, slips.Next{Step: slips.StepLive}, true, now,
		))
	})

	t.Run("signed-out locked slip reads the first member's step", func(t *testing.T) {
		t.Parallel()

		slip := db.Slip{Status: db.SlipLocked, LegsPerMember: 1}
		members := []db.SlipMember{{User: db.User{ID: 1, Name: "Ada"}}}
		lockedLeg := db.Leg{ID: 1, SlipID: 42, UserID: 1, GameID: new("g-sched-past")}
		joinedNext := slips.Next{Step: slips.StepJoin}

		assert.True(t, slips.LiveMode(
			slip, members, []db.Leg{lockedLeg}, games, games, joinedNext, false, now,
		))
		assert.False(t, slips.LiveMode(
			slip, members, []db.Leg{lockedLeg}, games, games, joinedNext, true, now,
		))
	})
}
