package record_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/record"
	"github.com/kalverra/parlay-club/internal/slips"
)

func TestBuildVersusStandingsAndIsolation(t *testing.T) {
	t.Parallel()

	ada := db.User{ID: 1, Name: "Ada", AvatarColor: "amber"}
	sam := db.User{ID: 2, Name: "Sam", AvatarColor: "blue"}
	kai := db.User{ID: 3, Name: "Kai", AvatarColor: "emerald"}
	dnsUser := db.User{ID: 4, Name: "DNS", AvatarColor: "rose"}

	w1 := db.Week{ID: 1, Season: 2025, SeasonType: 2, WeekNum: 1}
	w2 := db.Week{ID: 2, Season: 2025, SeasonType: 2, WeekNum: 2}

	// Match 1 (Week 1): Ada and Sam both cash; Ada has longer odds (Rank 1, Crown).
	// The House ranks 3rd; Kai busts (Rank 4). dnsUser has only 1 leg (DNS, ignored).
	m1 := db.GradedSlip{
		Slip: db.Slip{
			ID:            10,
			Name:          "Week 1 Duel",
			LegsPerMember: 2,
			Mode:          db.SlipModeVersus,
			Rules:         db.VersusRules{ChanceRule: db.ChanceRulePerLeg, MinPct: new(30), MaxPct: new(65)},
			Status:        db.SlipGraded,
			Result:        parlay.Won,
			CreatedAt:     time.Date(2025, 9, 7, 12, 0, 0, 0, time.UTC),
		},
		Week: w1,
	}

	// Match 2 (Week 2): Nobody cashes -> The House wins (Rank 1).
	// Sam hits 1/2 (Rank 2), Ada hits 0/2 (Rank 3).
	m2 := db.GradedSlip{
		Slip: db.Slip{
			ID:            20,
			Name:          "Week 2 Chalk Trap",
			LegsPerMember: 2,
			Mode:          db.SlipModeVersus,
			Rules:         db.VersusRules{ChanceRule: db.ChanceRuleNone},
			Status:        db.SlipGraded,
			Result:        parlay.Lost,
			CreatedAt:     time.Date(2025, 9, 14, 12, 0, 0, 0, time.UTC),
		},
		Week: w2,
	}

	// Co-Op slip slipped into input must be ignored by BuildVersus.
	coopIgnored := db.GradedSlip{
		Slip: db.Slip{
			ID:            99,
			Name:          "Co-Op Should Ignore",
			LegsPerMember: 1,
			Mode:          db.SlipModeCoOp,
			Status:        db.SlipGraded,
			Result:        parlay.Won,
		},
		Week: w2,
	}

	legs := []db.Leg{
		// Match 1: Ada (+150 * +120 = 2.5 * 2.2 = 5.50x) WON
		{ID: 1, SlipID: 10, UserID: ada.ID, Selection: "A1", Odds: 150, Result: parlay.Won},
		{ID: 2, SlipID: 10, UserID: ada.ID, Selection: "A2", Odds: 120, Result: parlay.Won},
		// Match 1: Sam (+100 * +100 = 4.00x) WON
		{ID: 3, SlipID: 10, UserID: sam.ID, Selection: "S1", Odds: 100, Result: parlay.Won},
		{ID: 4, SlipID: 10, UserID: sam.ID, Selection: "S2", Odds: 100, Result: parlay.Won},
		// Match 1: Kai (1/2) LOST
		{ID: 5, SlipID: 10, UserID: kai.ID, Selection: "K1", Odds: -110, Result: parlay.Won},
		{ID: 6, SlipID: 10, UserID: kai.ID, Selection: "K2", Odds: -110, Result: parlay.Lost},
		// Match 1: DNS user (1 of 2 legs)
		{ID: 7, SlipID: 10, UserID: dnsUser.ID, Selection: "D1", Odds: 200, Result: parlay.Won},

		// Match 2: Sam (1/2) LOST
		{ID: 11, SlipID: 20, UserID: sam.ID, Selection: "S3", Odds: 110, Result: parlay.Won},
		{ID: 12, SlipID: 20, UserID: sam.ID, Selection: "S4", Odds: 110, Result: parlay.Lost},
		// Match 2: Ada (0/2) LOST
		{ID: 13, SlipID: 20, UserID: ada.ID, Selection: "A3", Odds: 100, Result: parlay.Lost},
		{ID: 14, SlipID: 20, UserID: ada.ID, Selection: "A4", Odds: 100, Result: parlay.Lost},
	}

	wagers := []db.Wager{
		// Match 1: Ada wins $10 at +450 (+$45), Kai loses $10 (-$10).
		{SlipID: 10, UserID: ada.ID, Stake: 10, Odds: 450},
		{SlipID: 10, UserID: kai.ID, Stake: 10, Odds: 260},
		// Match 1: DNS user's wager is ignored because they did not enter a valid ticket.
		{SlipID: 10, UserID: dnsUser.ID, Stake: 50, Odds: 200},
		// Match 2: Ada loses $20 (-$20).
		{SlipID: 20, UserID: ada.ID, Stake: 20, Odds: 300},
	}

	book, matches := record.BuildVersus(
		2025,
		[]db.GradedSlip{m1, m2, coopIgnored},
		legs,
		[]db.User{ada, sam, kai, dnsUser},
		wagers,
	)

	assert.Equal(t, 2, book.TotalMatches)
	assert.Equal(t, 1, book.GroupBeatsHouse)
	assert.Equal(t, 1, book.HouseWins)
	assert.Equal(t, 2, book.TotalCashers)

	// Newest-first slip order.
	require.Len(t, book.Slips, 2)
	assert.Equal(t, m2.Slip.ID, book.Slips[0].Slip.ID)
	assert.True(t, book.Slips[0].WinnerIsHouse)
	assert.Equal(t, "The House", book.Slips[0].WinnerName)
	assert.Equal(t, "Open", book.Slips[0].RulesSummary)

	assert.Equal(t, m1.Slip.ID, book.Slips[1].Slip.ID)
	assert.False(t, book.Slips[1].WinnerIsHouse)
	assert.Equal(t, "Ada", book.Slips[1].WinnerName)
	assert.Equal(t, "30–65% per leg", book.Slips[1].RulesSummary)
	require.Len(t, book.Slips[1].Podium, 3)
	assert.Equal(t, "Ada", book.Slips[1].Podium[0].Name)
	assert.Equal(t, "Sam", book.Slips[1].Podium[1].Name)
	assert.True(t, book.Slips[1].Podium[2].IsHouse)

	// Leaderboard order: Ada (1 crown, 1 cash), Sam (0 crowns, 1 cash), Kai (0 crowns, 0 cashes).
	require.Len(t, book.Leaderboard, 3)
	assert.Equal(t, "Ada", book.Leaderboard[0].Name)
	assert.Equal(t, 1, book.Leaderboard[0].Crowns)
	assert.Equal(t, 1, book.Leaderboard[0].Cashes)
	assert.Equal(t, 2, book.Leaderboard[0].Podiums) // Rank 1 + Rank 3
	assert.Equal(t, 2, book.Leaderboard[0].MatchesEntered)
	assert.Equal(t, 2, book.Leaderboard[0].LegsHit)
	assert.Equal(t, 4, book.Leaderboard[0].LegsTotal)
	assert.InDelta(t, 3.5, book.Leaderboard[0].UnitsPL, 1e-6) // (+4.5) + (-1.0)
	require.NotNil(t, book.Leaderboard[0].DollarPL)
	assert.InDelta(t, 25.0, *book.Leaderboard[0].DollarPL, 1e-6) // +$45 - $20

	assert.Equal(t, "Sam", book.Leaderboard[1].Name)
	assert.Equal(t, 0, book.Leaderboard[1].Crowns)
	assert.Equal(t, 1, book.Leaderboard[1].Cashes)
	assert.InDelta(t, 2.0, book.Leaderboard[1].UnitsPL, 1e-6) // (+3.0) + (-1.0)
	assert.Nil(t, book.Leaderboard[1].DollarPL)

	assert.Equal(t, "Kai", book.Leaderboard[2].Name)
	assert.Equal(t, 0, book.Leaderboard[2].Cashes)
	assert.InDelta(t, -1.0, book.Leaderboard[2].UnitsPL, 1e-6)
	require.NotNil(t, book.Leaderboard[2].DollarPL)
	assert.InDelta(t, -10.0, *book.Leaderboard[2].DollarPL, 1e-6)

	// DNS user is excluded from leaderboard and match history.
	assert.Empty(t, matches[dnsUser.ID])

	// Member history is newest-first with individual legs and BeatHouse status.
	require.Len(t, matches[ada.ID], 2)
	assert.Equal(t, m2.Slip.ID, matches[ada.ID][0].Slip.ID)
	assert.Equal(t, 3, matches[ada.ID][0].Rank)
	assert.False(t, matches[ada.ID][0].BeatHouse)
	assert.Equal(t, slips.VersusStatusLost, matches[ada.ID][0].Status)
	assert.Len(t, matches[ada.ID][0].Legs, 2)

	assert.Equal(t, m1.Slip.ID, matches[ada.ID][1].Slip.ID)
	assert.Equal(t, 1, matches[ada.ID][1].Rank)
	assert.True(t, matches[ada.ID][1].BeatHouse)
	assert.Equal(t, slips.VersusStatusWon, matches[ada.ID][1].Status)
}

func TestServiceIsolatesCoOpAndVersusRecordBooks(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)
	ada, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "sub-ada", "")
	require.NoError(t, err)
	sam, err := store.CreateUserWithIdentity(ctx, "Sam", "sam@example.com", "sub-sam", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, ada.ID, "Sunday Squad")
	require.NoError(t, err)
	_, err = store.JoinByToken(ctx, sam.ID, group.InviteToken)
	require.NoError(t, err)

	wk, err := store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)

	// One graded Co-Op WIN.
	coopSlip, err := store.CreateSlipWithOptions(
		ctx, group.ID, wk.ID, nil, "Co-Op Winner", db.SlateScopeSundayMain, 1,
		[]int64{ada.ID, sam.ID},
		db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	coopLeg, err := store.CreateLeg(ctx, db.Leg{
		SlipID: coopSlip.ID, UserID: ada.ID, MarketType: "ML", Selection: "Chiefs ML", Odds: -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, coopLeg.ID, parlay.Won, "test"))
	require.NoError(t, store.SetSlipGrade(ctx, coopSlip.ID, parlay.Won, db.SlipGraded))

	// Three graded Versus LOSSes (must NOT pollute Co-Op W-L or trigger SlumpNudge!).
	for i := range 3 {
		vSlip, err := store.CreateSlipWithOptions(
			ctx, group.ID, wk.ID, nil, fmt.Sprintf("Versus Loss %d", i+1), db.SlateScopeSundayMain, 1,
			[]int64{ada.ID, sam.ID},
			db.SlipCreateOptions{Mode: db.SlipModeVersus},
		)
		require.NoError(t, err)
		adaLeg, err := store.CreateLeg(ctx, db.Leg{
			SlipID: vSlip.ID, UserID: ada.ID, MarketType: "ML", Selection: "Lost Leg", Odds: 100 + i,
		})
		require.NoError(t, err)
		require.NoError(t, store.SetLegResult(ctx, adaLeg.ID, parlay.Lost, "test"))
		samLeg, err := store.CreateLeg(ctx, db.Leg{
			SlipID: vSlip.ID, UserID: sam.ID, MarketType: "ML", Selection: "Lost Leg S", Odds: 110 + i,
		})
		require.NoError(t, err)
		require.NoError(t, store.SetLegResult(ctx, samLeg.ID, parlay.Lost, "test"))
		require.NoError(t, store.SetSlipGrade(ctx, vSlip.ID, parlay.Lost, db.SlipGraded))
	}

	svc := record.New(store, nil, zerolog.Nop(), func() time.Time {
		return time.Date(2025, 9, 8, 12, 0, 0, 0, time.UTC)
	})

	coopReport, err := svc.LoadSeason(ctx, group.ID, 2025)
	require.NoError(t, err)
	assert.Equal(t, 1, coopReport.Book.TotalSlips)
	assert.Equal(t, 1, coopReport.Book.Wins)
	assert.Equal(t, 0, coopReport.Book.Losses)

	nudge, err := svc.SlumpNudge(ctx, group.ID, wk.ID, 1)
	require.NoError(t, err)
	assert.Nil(t, nudge)

	versusReport, err := svc.LoadVersusSeason(ctx, group.ID, 2025)
	require.NoError(t, err)
	assert.Equal(t, 2025, versusReport.Season)
	assert.Equal(t, 3, versusReport.Book.TotalMatches)
	assert.Equal(t, 0, versusReport.Book.GroupBeatsHouse)
	assert.Equal(t, 3, versusReport.Book.HouseWins)
	require.Len(t, versusReport.Book.Leaderboard, 2)
	assert.Len(t, versusReport.MemberMatches(ada.ID), 3)
}
