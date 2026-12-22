package record_test

import (
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/record"
	"github.com/kalverra/parlay-club/internal/replay"
)

func seedGameWithOdds(t *testing.T, store *db.Store, weekID int64, gameID string, kickoff time.Time) {
	t.Helper()
	ctx := t.Context()
	_, err := store.UpsertGame(ctx, db.Game{
		ID:       gameID,
		WeekID:   weekID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		HomeName: "Bills",
		AwayName: "Dolphins",
		Kickoff:  kickoff,
		Status:   db.GameFinal,
	})
	require.NoError(t, err)
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     gameID,
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "BUF",
			Side:       "TEAM",
			Price:      -110,
			FetchedAt:  kickoff.Add(-time.Hour),
		},
		{
			GameID:     gameID,
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "MIA",
			Side:       "TEAM",
			Price:      -110,
			FetchedAt:  kickoff.Add(-time.Hour),
		},
	})
	require.NoError(t, err)
}

func seedGradedSlip(
	t *testing.T,
	store *db.Store,
	groupID, weekID int64,
	name string,
	result parlay.Result,
	legs []db.Leg,
) db.Slip {
	t.Helper()
	ctx := t.Context()

	seen := make(map[int64]struct{}, len(legs))
	var memberIDs []int64
	for _, l := range legs {
		if _, ok := seen[l.UserID]; !ok {
			seen[l.UserID] = struct{}{}
			memberIDs = append(memberIDs, l.UserID)
		}
	}

	slip, err := store.CreateSlip(ctx, groupID, weekID, nil, name, db.SlateScopeFullWeek, 1, memberIDs)
	require.NoError(t, err)

	for _, l := range legs {
		l.SlipID = slip.ID
		leg, err := store.CreateLeg(ctx, l)
		require.NoError(t, err)
		require.NoError(t, store.SetLegResult(ctx, leg.ID, l.Result, "Grader"))
	}
	require.NoError(t, store.SetSlipGrade(ctx, slip.ID, result, db.SlipGraded))
	slip.Result = result
	slip.Status = db.SlipGraded
	return slip
}

func TestServiceLoadSeasonFallbackPrecedence(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	fixedNow := time.Date(2028, 10, 1, 12, 0, 0, 0, time.UTC)

	t.Run("no weeks falls back to now year", func(t *testing.T) {
		t.Parallel()
		store, _ := dbtest.OpenStore(t)
		u, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "sub-ada", "")
		require.NoError(t, err)
		g, err := store.Create(ctx, u.ID, "Club")
		require.NoError(t, err)

		svc := record.New(store, nil, zerolog.Nop(), func() time.Time { return fixedNow })
		report, err := svc.LoadSeason(ctx, g.ID, 0)
		require.NoError(t, err)
		assert.Equal(t, 2028, report.Season)
		assert.Empty(t, report.Slips)
	})

	t.Run("no slips falls back to latest week", func(t *testing.T) {
		t.Parallel()
		store, _ := dbtest.OpenStore(t)
		u, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "sub-ada", "")
		require.NoError(t, err)
		g, err := store.Create(ctx, u.ID, "Club")
		require.NoError(t, err)
		_, err = store.UpsertWeek(ctx, 2024, nflverse.SeasonTypeRegular, 1)
		require.NoError(t, err)
		_, err = store.UpsertWeek(ctx, 2026, nflverse.SeasonTypeRegular, 3)
		require.NoError(t, err)

		svc := record.New(store, nil, zerolog.Nop(), func() time.Time { return fixedNow })
		report, err := svc.LoadSeason(ctx, g.ID, 0)
		require.NoError(t, err)
		assert.Equal(t, 2026, report.Season)
	})

	t.Run("ungraded season beats latest week and graded season beats ungraded", func(t *testing.T) {
		t.Parallel()
		store, _ := dbtest.OpenStore(t)
		u, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "sub-ada", "")
		require.NoError(t, err)
		g, err := store.Create(ctx, u.ID, "Club")
		require.NoError(t, err)

		wk2024, err := store.UpsertWeek(ctx, 2024, nflverse.SeasonTypeRegular, 1)
		require.NoError(t, err)
		wk2025, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
		require.NoError(t, err)
		_, err = store.UpsertWeek(ctx, 2026, nflverse.SeasonTypeRegular, 1)
		require.NoError(t, err)

		// Open slip in 2025 (ungraded season beats latest week 2026).
		_, err = store.CreateSlip(ctx, g.ID, wk2025.ID, nil, "Open 2025", db.SlateScopeFullWeek, 1, []int64{u.ID})
		require.NoError(t, err)

		svc := record.New(store, nil, zerolog.Nop(), func() time.Time { return fixedNow })
		report, err := svc.LoadSeason(ctx, g.ID, 0)
		require.NoError(t, err)
		assert.Equal(t, 2025, report.Season)

		// Add graded slip in 2024 -> graded season 2024 beats ungraded 2025.
		gameID := "g-2024-1"
		seedGameWithOdds(t, store, wk2024.ID, gameID, time.Date(2024, 9, 8, 17, 0, 0, 0, time.UTC))
		seedGradedSlip(t, store, g.ID, wk2024.ID, "Graded 2024", parlay.Won, []db.Leg{
			{
				UserID: u.ID, GameID: &gameID, MarketType: "ML", Team: new("BUF"),
				Odds: -110, Selection: "BUF ML", Result: parlay.Won,
			},
		})

		report, err = svc.LoadSeason(ctx, g.ID, 0)
		require.NoError(t, err)
		assert.Equal(t, 2024, report.Season)
		assert.Equal(t, []int{2025, 2024}, report.AllSeasons)

		// Explicit requestedSeason overrides default.
		explicit, err := svc.LoadSeason(ctx, g.ID, 2025)
		require.NoError(t, err)
		assert.Equal(t, 2025, explicit.Season)
		assert.Empty(t, explicit.Slips)
	})
}

func TestServiceLoadSeasonSlipsMemberBetsAndSoleKiller(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)

	u1, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "sub-ada", "")
	require.NoError(t, err)
	u2, err := store.CreateUserWithIdentity(ctx, "Ben", "ben@example.com", "sub-ben", "")
	require.NoError(t, err)
	outsider, err := store.CreateUserWithIdentity(ctx, "Cam", "cam@example.com", "sub-cam", "")
	require.NoError(t, err)

	g, err := store.Create(ctx, u1.ID, "Sunday Club")
	require.NoError(t, err)
	_, err = store.JoinByToken(ctx, u2.ID, g.InviteToken)
	require.NoError(t, err)

	wk1, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)
	wk2, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 2)
	require.NoError(t, err)
	wk3, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 3)
	require.NoError(t, err)

	g1 := "g-2025-1"
	g2 := "g-2025-2"
	g3 := "g-2025-3"
	seedGameWithOdds(t, store, wk1.ID, g1, time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC))
	seedGameWithOdds(t, store, wk2.ID, g2, time.Date(2025, 9, 14, 17, 0, 0, 0, time.UTC))
	seedGameWithOdds(t, store, wk3.ID, g3, time.Date(2025, 9, 21, 17, 0, 0, 0, time.UTC))

	// Slip 1 (Week 1, LOST): Ada sole killer.
	slip1 := seedGradedSlip(t, store, g.ID, wk1.ID, "Week 1", parlay.Lost, []db.Leg{
		{
			UserID:     u1.ID,
			GameID:     &g1,
			MarketType: "ML",
			Team:       new("BUF"),
			Odds:       -110,
			Selection:  "BUF ML",
			Result:     parlay.Lost,
		},
		{
			UserID:     u2.ID,
			GameID:     &g1,
			MarketType: "ML",
			Team:       new("MIA"),
			Odds:       -110,
			Selection:  "MIA ML",
			Result:     parlay.Won,
		},
	})
	// Slip 2 (Week 2, LOST): both lose -> no sole killer.
	slip2 := seedGradedSlip(t, store, g.ID, wk2.ID, "Week 2", parlay.Lost, []db.Leg{
		{
			UserID:     u1.ID,
			GameID:     &g2,
			MarketType: "ML",
			Team:       new("BUF"),
			Odds:       -110,
			Selection:  "BUF ML",
			Result:     parlay.Lost,
		},
		{
			UserID:     u2.ID,
			GameID:     &g2,
			MarketType: "ML",
			Team:       new("MIA"),
			Odds:       -110,
			Selection:  "MIA ML",
			Result:     parlay.Lost,
		},
	})
	// Slip 3 (Week 3, WON): clean win.
	slip3 := seedGradedSlip(t, store, g.ID, wk3.ID, "Week 3", parlay.Won, []db.Leg{
		{
			UserID:     u1.ID,
			GameID:     &g3,
			MarketType: "ML",
			Team:       new("BUF"),
			Odds:       -110,
			Selection:  "BUF ML",
			Result:     parlay.Won,
		},
		{
			UserID:     u2.ID,
			GameID:     &g3,
			MarketType: "ML",
			Team:       new("MIA"),
			Odds:       -110,
			Selection:  "MIA ML",
			Result:     parlay.Won,
		},
	})

	// With nil cache, service degrades gracefully with empty grades.
	nilCacheSvc := record.New(store, nil, zerolog.Nop(), nil)
	noCacheReport, err := nilCacheSvc.LoadSeason(ctx, g.ID, 2025)
	require.NoError(t, err)
	require.Len(t, noCacheReport.Slips, 3)
	assert.Empty(t, noCacheReport.Slips[0].ParlayGrade)
	assert.Zero(t, noCacheReport.Slips[0].ProcessOutcome)

	// With replay cache, slips are newest-first with grades and Process vs. Outcome.
	cache := replay.NewCache()
	svc := record.New(store, cache, zerolog.Nop(), nil)
	report, err := svc.LoadSeason(ctx, g.ID, 2025)
	require.NoError(t, err)
	assert.Equal(t, 2025, report.Season)
	assert.Equal(t, 3, report.Book.TotalSlips)
	assert.Equal(t, 1, report.Book.Wins)
	assert.Equal(t, 2, report.Book.Losses)

	require.Len(t, report.Slips, 3)
	assert.Equal(t, slip3.ID, report.Slips[0].Slip.ID)
	assert.Equal(t, slip2.ID, report.Slips[1].Slip.ID)
	assert.Equal(t, slip1.ID, report.Slips[2].Slip.ID)
	assert.NotEmpty(t, report.Slips[0].ParlayGrade)
	assert.NotEmpty(t, report.Slips[0].ProcessOutcome.Key)

	// Member bets for Ada are newest-first; only Week 1 is a sole killer.
	adaBets := report.MemberBets(u1.ID)
	require.Len(t, adaBets, 3)
	assert.Equal(t, slip3.ID, adaBets[0].Slip.ID)
	assert.False(t, adaBets[0].SoleKiller)
	assert.Equal(t, slip2.ID, adaBets[1].Slip.ID)
	assert.False(t, adaBets[1].SoleKiller)
	assert.Equal(t, slip1.ID, adaBets[2].Slip.ID)
	assert.True(t, adaBets[2].SoleKiller)

	// Ben was never a sole killer.
	benBets := report.MemberBets(u2.ID)
	require.Len(t, benBets, 3)
	for _, b := range benBets {
		assert.False(t, b.SoleKiller)
	}

	foundUser, ok := report.UserByID(u1.ID)
	assert.True(t, ok)
	assert.Equal(t, "Ada", foundUser.Name)
	_, ok = report.UserByID(outsider.ID)
	assert.False(t, ok)
}

func TestServiceLoadPickEmSeasonIncludesDepartedPicker(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)

	u1, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "sub-ada", "")
	require.NoError(t, err)
	u2, err := store.CreateUserWithIdentity(ctx, "Ben", "ben@example.com", "sub-ben", "")
	require.NoError(t, err)

	g1, err := store.Create(ctx, u1.ID, "Sunday Club")
	require.NoError(t, err)
	g2, err := store.Create(ctx, u1.ID, "Backup Pool")
	require.NoError(t, err)
	_, err = store.JoinByToken(ctx, u2.ID, g1.InviteToken)
	require.NoError(t, err)
	_, err = store.JoinByToken(ctx, u2.ID, g2.InviteToken)
	require.NoError(t, err)

	wk, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)
	homeScore, awayScore := 24, 17
	_, err = store.UpsertGame(ctx, db.Game{
		ID: "g-pe-1", WeekID: wk.ID, HomeTeam: "KC", AwayTeam: "DEN",
		Kickoff:   time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC),
		Status:    db.GameFinal,
		HomeScore: &homeScore, AwayScore: &awayScore,
	})
	require.NoError(t, err)

	now := time.Date(2025, 9, 7, 12, 0, 0, 0, time.UTC)
	p1, err := store.UpsertPickEmPick(ctx, g1.ID, wk.ID, "g-pe-1", u1.ID, "KC", now)
	require.NoError(t, err)
	p2, err := store.UpsertPickEmPick(ctx, g1.ID, wk.ID, "g-pe-1", u2.ID, "DEN", now)
	require.NoError(t, err)
	_, err = store.GradePickEmPicks(ctx, []db.PickEmGradeUpdate{
		{ID: p1.ID, Result: parlay.Won},
		{ID: p2.ID, Result: parlay.Lost},
	})
	require.NoError(t, err)

	// Ben leaves g1 after picking.
	require.NoError(t, store.Leave(ctx, g1.ID, u2.ID))

	svc := record.New(store, nil, zerolog.Nop(), nil)
	report, err := svc.LoadPickEmSeason(ctx, g1.ID, 0)
	require.NoError(t, err)
	assert.Equal(t, 2025, report.Season)
	assert.Equal(t, []int{2025}, report.AllSeasons)
	assert.Equal(t, 2, report.Record.GroupTotals.TotalPicks)
	assert.Equal(t, 1, report.Record.GroupTotals.Wins)
	assert.Equal(t, 1, report.Record.GroupTotals.Losses)
	assert.Len(t, report.Users, 2)

	ben, ok := report.UserByID(u2.ID)
	assert.True(t, ok)
	assert.Equal(t, "Ben", ben.Name)
}

func TestServiceSlumpNudge(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)

	u, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "sub-ada", "")
	require.NoError(t, err)
	g, err := store.Create(ctx, u.ID, "Sunday Club")
	require.NoError(t, err)

	wk1, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)
	wk2, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 2)
	require.NoError(t, err)
	wk3, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 3)
	require.NoError(t, err)
	wk4, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 4)
	require.NoError(t, err)

	gameID := "g-slump-1"
	seedGameWithOdds(t, store, wk1.ID, gameID, time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC))

	leg := db.Leg{
		UserID: u.ID, GameID: &gameID, MarketType: "ML", Team: new("BUF"),
		Odds: -110, Selection: "BUF ML", Result: parlay.Lost,
	}
	svc := record.New(store, replay.NewCache(), zerolog.Nop(), nil)

	// 2 losses -> below MinSlumpStreak (3).
	seedGradedSlip(t, store, g.ID, wk1.ID, "S1", parlay.Lost, []db.Leg{leg})
	seedGradedSlip(t, store, g.ID, wk2.ID, "S2", parlay.Lost, []db.Leg{leg})
	nudge, err := svc.SlumpNudge(ctx, g.ID, wk4.ID, 3)
	require.NoError(t, err)
	assert.Nil(t, nudge)

	// 3rd consecutive loss -> returns slump nudge.
	seedGradedSlip(t, store, g.ID, wk3.ID, "S3", parlay.Lost, []db.Leg{leg})
	nudge, err = svc.SlumpNudge(ctx, g.ID, wk4.ID, 3)
	require.NoError(t, err)
	require.NotNil(t, nudge)
	assert.Equal(t, analyzer.MinSlumpStreak, nudge.Streak)
	assert.NotEmpty(t, nudge.Headline)

	// A win resets the trailing streak.
	winLeg := leg
	winLeg.Result = parlay.Won
	seedGradedSlip(t, store, g.ID, wk4.ID, "S4", parlay.Won, []db.Leg{winLeg})
	nudge, err = svc.SlumpNudge(ctx, g.ID, wk4.ID, 3)
	require.NoError(t, err)
	assert.Nil(t, nudge)
}

func TestServiceSlipProcessOutcome(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)

	u, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "sub-ada", "")
	require.NoError(t, err)
	g, err := store.Create(ctx, u.ID, "Sunday Club")
	require.NoError(t, err)
	wk, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)

	gameID := "g-po-1"
	seedGameWithOdds(t, store, wk.ID, gameID, time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC))

	openSlip, err := store.CreateSlip(ctx, g.ID, wk.ID, nil, "Open", db.SlateScopeFullWeek, 1, []int64{u.ID})
	require.NoError(t, err)
	gradedSlip := seedGradedSlip(t, store, g.ID, wk.ID, "Graded", parlay.Won, []db.Leg{
		{
			UserID:     u.ID,
			GameID:     &gameID,
			MarketType: "ML",
			Team:       new("BUF"),
			Odds:       -110,
			Selection:  "BUF ML",
			Result:     parlay.Won,
		},
	})
	// Graded slip with no game/odds so replay produces no grade.
	ungradedReplaySlip := seedGradedSlip(t, store, g.ID, wk.ID, "NoReplay", parlay.Won, []db.Leg{
		{UserID: u.ID, MarketType: "OTHER", Odds: -110, Selection: "Manual leg", Result: parlay.Won},
	})

	svc := record.New(store, replay.NewCache(), zerolog.Nop(), nil)

	// Open slip -> zero.
	got, err := svc.SlipProcessOutcome(ctx, openSlip)
	require.NoError(t, err)
	assert.Zero(t, got)

	// Nil cache -> zero.
	nilCacheSvc := record.New(store, nil, zerolog.Nop(), nil)
	got, err = nilCacheSvc.SlipProcessOutcome(ctx, gradedSlip)
	require.NoError(t, err)
	assert.Zero(t, got)

	// Missing replay entry -> zero.
	got, err = svc.SlipProcessOutcome(ctx, ungradedReplaySlip)
	require.NoError(t, err)
	assert.Zero(t, got)

	// Graded slip with replay entry -> classified quadrant.
	got, err = svc.SlipProcessOutcome(ctx, gradedSlip)
	require.NoError(t, err)
	assert.NotEmpty(t, got.Key)
	assert.NotEmpty(t, got.Label)
}

func TestServiceLoadWeeklyRecap(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)

	ada, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "sub-ada", "")
	require.NoError(t, err)
	ben, err := store.CreateUserWithIdentity(ctx, "Ben", "ben@example.com", "sub-ben", "")
	require.NoError(t, err)

	g1, err := store.Create(ctx, ada.ID, "Sunday Club")
	require.NoError(t, err)
	_, err = store.JoinByToken(ctx, ben.ID, g1.InviteToken)
	require.NoError(t, err)

	g2, err := store.Create(ctx, ada.ID, "Other Club")
	require.NoError(t, err)

	svc := record.New(store, replay.NewCache(), zerolog.Nop(), nil)

	// No settled weeks yet -> empty recap.
	empty, err := svc.LoadWeeklyRecap(ctx, g1.ID, 0)
	require.NoError(t, err)
	assert.Zero(t, empty.Week.ID)
	assert.Empty(t, empty.SettledWeeks)

	wk1, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)
	wk2, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 2)
	require.NoError(t, err)

	g1Game := "g-recap-1"
	seedGameWithOdds(t, store, wk1.ID, g1Game, time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC))
	g2Game := "g-recap-2"
	seedGameWithOdds(t, store, wk2.ID, g2Game, time.Date(2025, 9, 14, 17, 0, 0, 0, time.UTC))

	// Settled Co-Op slip in g1 wk1 with live snapshots (peaked at 82%, then lost).
	coopSlip := seedGradedSlip(t, store, g1.ID, wk1.ID, "Week 1 Heartbreaker", parlay.Lost, []db.Leg{
		{
			UserID:     ada.ID,
			GameID:     &g1Game,
			MarketType: "ML",
			Team:       new("BUF"),
			Odds:       -110,
			Selection:  "BUF ML",
			Result:     parlay.Won,
		},
		{
			UserID:     ben.ID,
			GameID:     &g1Game,
			MarketType: "ML",
			Team:       new("MIA"),
			Odds:       -110,
			Selection:  "MIA ML",
			Result:     parlay.Lost,
		},
	})
	base := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	require.NoError(t, store.RecordLiveProbSnapshots(ctx, coopSlip.ID, base.Add(time.Hour), []db.LiveProbSeriesSample{
		{PreGameProb: 0.48, AnchorAt: base, Prob: 0.82, State: "LIVE", ClockLabel: "Q4 3:00"},
	}))
	require.NoError(t, store.RecordLiveProbSnapshots(ctx, coopSlip.ID, base.Add(2*time.Hour), []db.LiveProbSeriesSample{
		{Prob: 0.0, State: "BUSTED", ClockLabel: "FINAL", EventNote: "Missed FG"},
	}))

	// Settled Pick-Em pick in g1 wk1.
	pick, err := store.UpsertPickEmPick(ctx, g1.ID, wk1.ID, g1Game, ada.ID, "BUF", base)
	require.NoError(t, err)
	_, err = store.GradePickEmPicks(ctx, []db.PickEmGradeUpdate{{ID: pick.ID, Result: parlay.Won}})
	require.NoError(t, err)

	// Ben joins g2 and leaves g1; his name should still resolve in the recap.
	_, err = store.JoinByToken(ctx, ben.ID, g2.InviteToken)
	require.NoError(t, err)
	require.NoError(t, store.Leave(ctx, g1.ID, ben.ID))

	// g2 has a graded slip in wk2 that must NOT leak into g1.
	seedGradedSlip(t, store, g2.ID, wk2.ID, "Other Group Slip", parlay.Won, []db.Leg{
		{
			UserID:     ada.ID,
			GameID:     &g2Game,
			MarketType: "ML",
			Team:       new("BUF"),
			Odds:       -110,
			Selection:  "BUF ML",
			Result:     parlay.Won,
		},
	})

	// Default resolves newest settled week for g1 (wk1, NOT wk2).
	recap, err := svc.LoadWeeklyRecap(ctx, g1.ID, 0)
	require.NoError(t, err)
	assert.Equal(t, wk1.ID, recap.Week.ID)
	require.Len(t, recap.SettledWeeks, 1)
	assert.Equal(t, 1, recap.CoOp.TotalSlips)
	assert.Equal(t, 1, recap.CoOp.Losses)
	assert.Equal(t, 1, recap.PickEm.TotalPicks)
	assert.Equal(t, 1, recap.PickEm.Wins)
	assert.True(t, recap.CoOp.Slips[0].Autopsy.HasSnapshots)
	assert.Equal(t, 82, recap.CoOp.Slips[0].Autopsy.ExtremePct)
	assert.Equal(t, "Ben", recap.CoOp.Slips[0].Autopsy.DecidingOwner)

	// Requesting another group's settled week returns zero Week.
	foreign, err := svc.LoadWeeklyRecap(ctx, g1.ID, wk2.ID)
	require.NoError(t, err)
	assert.Zero(t, foreign.Week.ID)
	require.Len(t, foreign.SettledWeeks, 1)
}
