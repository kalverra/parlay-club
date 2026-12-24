package record_test

import (
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/pickem"
	"github.com/kalverra/parlay-club/internal/record"
	"github.com/kalverra/parlay-club/internal/replay"
)

func TestServicePeriodsAcrossTwoSeasonsAllModes(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)

	ada, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "sub-ada", "")
	require.NoError(t, err)
	ben, err := store.CreateUserWithIdentity(ctx, "Ben", "ben@example.com", "sub-ben", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, ada.ID, "Sunday Club")
	require.NoError(t, err)
	_, err = store.JoinByToken(ctx, ben.ID, group.InviteToken)
	require.NoError(t, err)

	wk25a, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)
	wk25b, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 2)
	require.NoError(t, err)
	wk26a, err := store.UpsertWeek(ctx, 2026, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)
	wk26b, err := store.UpsertWeek(ctx, 2026, nflverse.SeasonTypeRegular, 2)
	require.NoError(t, err)

	// Co-Op: two seasons, with a two-slip win streak running across the new year.
	g25, g26 := "g-period-25", "g-period-26"
	seedGameWithOdds(t, store, wk25a.ID, g25, time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC))
	seedGameWithOdds(t, store, wk26a.ID, g26, time.Date(2026, 9, 13, 17, 0, 0, 0, time.UTC))

	seedGradedSlip(t, store, group.ID, wk25a.ID, "2025 Loss", parlay.Lost, []db.Leg{
		{
			UserID: ada.ID, GameID: &g25, MarketType: "ML", Team: new("BUF"),
			Odds: -110, Selection: "BUF ML", Result: parlay.Lost,
		},
	})
	s25Win := seedGradedSlip(t, store, group.ID, wk25b.ID, "2025 Win", parlay.Won, []db.Leg{
		{
			UserID: ada.ID, GameID: &g25, MarketType: "ML", Team: new("BUF"),
			Odds: 150, Selection: "BUF ML", Result: parlay.Won,
		},
	})
	s26Win := seedGradedSlip(t, store, group.ID, wk26a.ID, "2026 Win", parlay.Won, []db.Leg{
		{
			UserID: ada.ID, GameID: &g26, MarketType: "ML", Team: new("BUF"),
			Odds: 100, Selection: "BUF ML", Result: parlay.Won,
		},
	})
	seedGradedSlip(t, store, group.ID, wk26b.ID, "2026 Loss", parlay.Lost, []db.Leg{
		{
			UserID: ada.ID, GameID: &g26, MarketType: "ML", Team: new("BUF"),
			Odds: -150, Selection: "BUF ML", Result: parlay.Lost,
		},
	})

	_, err = store.UpsertWager(ctx, db.Wager{SlipID: s25Win.ID, UserID: ada.ID, Stake: 10, Odds: 200})
	require.NoError(t, err)
	_, err = store.UpsertWager(ctx, db.Wager{SlipID: s26Win.ID, UserID: ada.ID, Stake: 20, Odds: 150})
	require.NoError(t, err)

	// Versus: one graded round per season, Ada cashes 2025 and Ben cashes 2026.
	v25, err := store.CreateSlipWithOptions(
		ctx, group.ID, wk25a.ID, nil, "Versus 2025", db.SlateScopeSundayMain, 1,
		[]int64{ada.ID, ben.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus, Rules: db.VersusRules{ChanceRule: db.ChanceRuleNone}},
	)
	require.NoError(t, err)
	for _, spec := range []struct {
		userID int64
		sel    string
		odds   int
		res    parlay.Result
	}{
		{ada.ID, "BUF ML 2025", 100, parlay.Won},
		{ben.ID, "KC ML 2025", -110, parlay.Lost},
	} {
		leg, legErr := store.CreateLeg(ctx, db.Leg{
			SlipID: v25.ID, UserID: spec.userID, MarketType: "ML", Selection: spec.sel, Odds: spec.odds,
		})
		require.NoError(t, legErr)
		require.NoError(t, store.SetLegResult(ctx, leg.ID, spec.res, "Grader"))
	}
	require.NoError(t, store.SetSlipGrade(ctx, v25.ID, parlay.Won, db.SlipGraded))

	v26, err := store.CreateSlipWithOptions(
		ctx, group.ID, wk26a.ID, nil, "Versus 2026", db.SlateScopeSundayMain, 1,
		[]int64{ada.ID, ben.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus, Rules: db.VersusRules{ChanceRule: db.ChanceRuleNone}},
	)
	require.NoError(t, err)
	for _, spec := range []struct {
		userID int64
		sel    string
		odds   int
		res    parlay.Result
	}{
		{ada.ID, "SF ML 2026", -110, parlay.Lost},
		{ben.ID, "DAL ML 2026", 200, parlay.Won},
	} {
		leg, legErr := store.CreateLeg(ctx, db.Leg{
			SlipID: v26.ID, UserID: spec.userID, MarketType: "ML", Selection: spec.sel, Odds: spec.odds,
		})
		require.NoError(t, legErr)
		require.NoError(t, store.SetLegResult(ctx, leg.ID, spec.res, "Grader"))
	}
	require.NoError(t, store.SetSlipGrade(ctx, v26.ID, parlay.Lost, db.SlipGraded))
	_, err = store.UpsertWager(ctx, db.Wager{SlipID: v25.ID, UserID: ada.ID, Stake: 10, Odds: 100})
	require.NoError(t, err)
	_, err = store.UpsertWager(ctx, db.Wager{SlipID: v26.ID, UserID: ada.ID, Stake: 10, Odds: 100})
	require.NoError(t, err)
	_, err = store.UpsertWager(ctx, db.Wager{SlipID: v26.ID, UserID: ben.ID, Stake: 10, Odds: 200})
	require.NoError(t, err)

	// Pick-Em: one graded week per season for both members.
	seedPickEmWeek := func(week db.Week, gameID string, homeScore, awayScore int, adaTeam string) {
		_, gameErr := store.UpsertGame(ctx, db.Game{
			ID:        gameID,
			WeekID:    week.ID,
			HomeTeam:  "BUF",
			AwayTeam:  "KC",
			Kickoff:   time.Date(week.Season, 9, 7, 17, 0, 0, 0, time.UTC),
			Status:    db.GameFinal,
			HomeScore: new(homeScore),
			AwayScore: new(awayScore),
		})
		require.NoError(t, gameErr)
		adaPick, pickErr := store.UpsertPickEmPick(ctx, group.ID, week.ID, gameID, ada.ID, adaTeam, time.Now())
		require.NoError(t, pickErr)
		benTeam := "KC"
		if adaTeam == "KC" {
			benTeam = "BUF"
		}
		benPick, pickErr := store.UpsertPickEmPick(ctx, group.ID, week.ID, gameID, ben.ID, benTeam, time.Now())
		require.NoError(t, pickErr)
		adaRes, benRes := parlay.Lost, parlay.Won
		if adaTeam == "BUF" {
			adaRes, benRes = parlay.Won, parlay.Lost
		}
		_, gradeErr := store.GradePickEmPicks(ctx, []db.PickEmGradeUpdate{
			{ID: adaPick.ID, Result: adaRes},
			{ID: benPick.ID, Result: benRes},
		})
		require.NoError(t, gradeErr)
	}
	seedPickEmWeek(wk25a, "pk-period-25", 24, 17, "BUF")
	seedPickEmWeek(wk26a, "pk-period-26", 24, 17, "KC")

	svc := record.New(store, replay.NewCache(), zerolog.Nop())

	allTime := record.Period{}
	season2025 := record.Period{Season: 2025}
	season2026 := record.Period{Season: 2026}

	// Co-Op: cached all-time pages need every season cached, then replay merges
	// grades for both seasons.
	coldAll, err := svc.LoadSeason(ctx, group.ID, allTime)
	require.NoError(t, err)
	assert.True(t, coldAll.GradesCold)
	assert.Zero(t, coldAll.Transparency.GradedSlips)
	coop25, err := svc.LoadSeasonReplay(ctx, group.ID, season2025)
	require.NoError(t, err)
	partialAll, err := svc.LoadSeason(ctx, group.ID, allTime)
	require.NoError(t, err)
	assert.True(t, partialAll.GradesCold, "one cold season keeps all-time grades out of the main page")
	assert.Zero(t, partialAll.Transparency.GradedSlips)
	coop26, err := svc.LoadSeasonReplay(ctx, group.ID, season2026)
	require.NoError(t, err)
	coopAll, err := svc.LoadSeasonReplay(ctx, group.ID, allTime)
	require.NoError(t, err)
	warmAll, err := svc.LoadSeason(ctx, group.ID, allTime)
	require.NoError(t, err)
	assert.False(t, warmAll.GradesCold)
	assert.Equal(t, coopAll.Transparency.GradedSlips, warmAll.Transparency.GradedSlips)
	assert.True(t, coopAll.Period.IsAllTime())
	assert.Equal(t, 2025, coop25.Period.Season)
	assert.Equal(t, 2026, coop26.Period.Season)
	assert.Equal(t, coop25.Book.TotalSlips+coop26.Book.TotalSlips, coopAll.Book.TotalSlips)
	assert.Equal(t, coop25.Book.Wins+coop26.Book.Wins, coopAll.Book.Wins)
	assert.Equal(t, coop25.Book.Losses+coop26.Book.Losses, coopAll.Book.Losses)
	assert.InDelta(t, coop25.Book.UnitsPL+coop26.Book.UnitsPL, coopAll.Book.UnitsPL, 1e-9)
	assert.Equal(t, 2, coopAll.Book.LongestWin, "win streak runs across the new year")
	assert.Equal(t, 1, coop25.Book.LongestWin)
	assert.Equal(t, 1, coop26.Book.LongestWin)
	require.Len(t, coopAll.Book.Leaderboard, 1)
	adaAll := coopAll.Book.Leaderboard[0]
	ada25 := coop25.Book.Leaderboard[0]
	ada26 := coop26.Book.Leaderboard[0]
	require.NotNil(t, adaAll.DollarPL)
	require.NotNil(t, ada25.DollarPL)
	require.NotNil(t, ada26.DollarPL)
	assert.InDelta(t, *ada25.DollarPL+*ada26.DollarPL, *adaAll.DollarPL, 1e-9)
	assert.Equal(t, ada25.TotalLegs+ada26.TotalLegs, adaAll.TotalLegs)
	assert.Equal(t, ada25.WonLegs+ada26.WonLegs, adaAll.WonLegs)
	assert.Equal(t, ada25.LostLegs+ada26.LostLegs, adaAll.LostLegs)
	assert.Len(t, coopAll.Slips, 4)
	// Replay grades from both seasons merge for all time.
	assert.Positive(t, coopAll.Transparency.GradedSlips)
	assert.Equal(
		t,
		coop25.Transparency.GradedSlips+coop26.Transparency.GradedSlips,
		coopAll.Transparency.GradedSlips,
	)

	// Versus.
	vAll, err := svc.LoadVersusSeason(ctx, group.ID, allTime)
	require.NoError(t, err)
	v25Report, err := svc.LoadVersusSeason(ctx, group.ID, season2025)
	require.NoError(t, err)
	v26Report, err := svc.LoadVersusSeason(ctx, group.ID, season2026)
	require.NoError(t, err)
	assert.Equal(t, v25Report.Book.TotalMatches+v26Report.Book.TotalMatches, vAll.Book.TotalMatches)
	assert.Equal(t, v25Report.Book.GroupBeatsHouse+v26Report.Book.GroupBeatsHouse, vAll.Book.GroupBeatsHouse)
	assert.Len(t, vAll.Book.Slips, 2)
	assert.Len(t, vAll.MemberMatches(ada.ID), 2)
	assert.Len(t, v25Report.MemberMatches(ada.ID), 1)
	vAllAda := versusRow(vAll.Book, ada.ID)
	v25Ada := versusRow(v25Report.Book, ada.ID)
	v26Ada := versusRow(v26Report.Book, ada.ID)
	assert.Equal(t, v25Ada.MatchesEntered+v26Ada.MatchesEntered, vAllAda.MatchesEntered)
	assert.Equal(t, v25Ada.Crowns+v26Ada.Crowns, vAllAda.Crowns)
	assert.Equal(t, v25Ada.Cashes+v26Ada.Cashes, vAllAda.Cashes)
	assert.InDelta(t, v25Ada.UnitsPL+v26Ada.UnitsPL, vAllAda.UnitsPL, 1e-9)
	require.NotNil(t, vAllAda.DollarPL)
	require.NotNil(t, v25Ada.DollarPL)
	require.NotNil(t, v26Ada.DollarPL)
	assert.InDelta(t, *v25Ada.DollarPL+*v26Ada.DollarPL, *vAllAda.DollarPL, 1e-9)

	// Pick-Em.
	peAll, err := svc.LoadPickEmSeason(ctx, group.ID, allTime)
	require.NoError(t, err)
	pe25, err := svc.LoadPickEmSeason(ctx, group.ID, season2025)
	require.NoError(t, err)
	pe26, err := svc.LoadPickEmSeason(ctx, group.ID, season2026)
	require.NoError(t, err)
	assert.Equal(
		t,
		pe25.Record.GroupTotals.TotalPicks+pe26.Record.GroupTotals.TotalPicks,
		peAll.Record.GroupTotals.TotalPicks,
	)
	assert.Equal(t, pe25.Record.GroupTotals.Wins+pe26.Record.GroupTotals.Wins, peAll.Record.GroupTotals.Wins)
	assert.Equal(t, pe25.Record.GroupTotals.Losses+pe26.Record.GroupTotals.Losses, peAll.Record.GroupTotals.Losses)
	assert.Len(t, peAll.Record.WeeklyRows, 2)
	assert.Len(t, pe25.Record.WeeklyRows, 1)
	assert.Len(t, pe26.Record.WeeklyRows, 1)
	assert.Len(t, peAll.Record.MemberHistory[ada.ID], 2)
	assert.Equal(t, 2, pickEmMember(peAll.Record, ada.ID).WeeksPlayed)
	assert.Equal(
		t,
		pickEmMember(pe25.Record, ada.ID).TotalPicks+pickEmMember(pe26.Record, ada.ID).TotalPicks,
		pickEmMember(peAll.Record, ada.ID).TotalPicks,
	)
}

func versusRow(book record.VersusBook, userID int64) record.VersusMemberRow {
	for _, row := range book.Leaderboard {
		if row.UserID == userID {
			return row
		}
	}
	return record.VersusMemberRow{}
}

func pickEmMember(rec pickem.Record, userID int64) pickem.MemberRow {
	for _, row := range rec.Leaderboard {
		if row.UserID == userID {
			return row
		}
	}
	return pickem.MemberRow{}
}
