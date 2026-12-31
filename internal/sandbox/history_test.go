package sandbox_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/record"
	"github.com/kalverra/parlay-club/internal/replay"
	"github.com/kalverra/parlay-club/internal/sandbox"
	"github.com/kalverra/parlay-club/internal/slips"
)

func TestSeedHistoryBuildsReplayableRecordBook(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping full history seed and replay test in -short mode")
	}
	t.Parallel()

	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)
	week9, err := store.UpsertWeek(ctx, 2026, 2, 9)
	require.NoError(t, err)

	// Upsert the active week's games that SeedScenario's legs reference.
	for _, g := range []db.Game{
		{
			ID:         sandbox.FeaturedGameID,
			WeekID:     week9.ID,
			AwayTeam:   "CIN",
			HomeTeam:   "ATL",
			AwayName:   "Cincinnati Bengals",
			HomeName:   "Atlanta Falcons",
			AwayESPNID: sandbox.FeaturedAwayESPNID,
			HomeESPNID: sandbox.FeaturedHomeESPNID,
			Kickoff:    time.Date(2026, time.November, 8, 18, 0, 0, 0, time.UTC),
			Status:     db.GameScheduled,
		},
		{
			ID:         "401873045",
			WeekID:     week9.ID,
			AwayTeam:   "NYJ",
			HomeTeam:   "KC",
			AwayName:   "New York Jets",
			HomeName:   "Kansas City Chiefs",
			AwayESPNID: "20",
			HomeESPNID: "12",
			Kickoff:    time.Date(2026, time.November, 8, 21, 5, 0, 0, time.UTC),
			Status:     db.GameScheduled,
		},
		{
			ID:         "401873049",
			WeekID:     week9.ID,
			AwayTeam:   "GB",
			HomeTeam:   "NE",
			AwayName:   "Green Bay Packers",
			HomeName:   "New England Patriots",
			AwayESPNID: "9",
			HomeESPNID: "17",
			Kickoff:    time.Date(2026, time.November, 8, 18, 0, 0, 0, time.UTC),
			Status:     db.GameScheduled,
		},
		{
			ID:         "401873043",
			WeekID:     week9.ID,
			AwayTeam:   "LAR",
			HomeTeam:   "WSH",
			AwayName:   "Los Angeles Rams",
			HomeName:   "Washington Commanders",
			AwayESPNID: "14",
			HomeESPNID: "28",
			Kickoff:    time.Date(2026, time.November, 8, 18, 0, 0, 0, time.UTC),
			Status:     db.GameScheduled,
		},
	} {
		_, upsertErr := store.UpsertGame(ctx, g)
		require.NoError(t, upsertErr)
	}

	registry := week9Registry(t)

	hub := &live.Hub{}
	slipSvc := slips.New(store, hub, sandbox.MorningTime)
	seed, err := sandbox.SeedScenario(ctx, store, slipSvc, week9)
	require.NoError(t, err)

	require.NoError(t, sandbox.SeedHistory(ctx, store, seed, registry))

	// Verify 4 prior completed weeks (5-8) + active week 9.
	weeks, err := store.Weeks(ctx)
	require.NoError(t, err)
	require.Len(t, weeks, 5)

	// Verify active week's pre-kickoff odds and roster archives exist at MorningTime().
	activeLines, ok, err := store.LatestAPIResponseBefore(
		ctx,
		db.ArchiveOddsLinesKey,
		sandbox.MorningTime().Add(time.Minute),
	)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, sandbox.MorningTime().UTC(), activeLines.FetchedAt.UTC())

	activeRoster, ok, err := store.LatestAPIResponseBefore(
		ctx,
		db.ArchiveRosterKey(sandbox.FeaturedHomeESPNID),
		sandbox.MorningTime().Add(time.Minute),
	)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, sandbox.MorningTime().UTC(), activeRoster.FetchedAt.UTC())

	// Replay the Record Book dataset through the production pipeline.
	dataset, err := replay.LoadDataset(ctx, store, replay.ReplayFilter{
		Season:  2026,
		GroupID: seed.SharedGroup.ID,
	})
	require.NoError(t, err)
	require.Len(t, dataset.Weeks, 4)

	grades := replay.BuildRecordGrades(dataset)
	require.Len(t, grades.SlipSummaries, 4)

	gradedSlips, err := store.GradedSlipsForGroupSeason(ctx, seed.SharedGroup.ID, 2026)
	require.NoError(t, err)
	require.Len(t, gradedSlips, 4)

	quadrants := make(map[string]bool, 4)
	slipIDs := make([]int64, 0, len(gradedSlips))
	for _, gs := range gradedSlips {
		slipIDs = append(slipIDs, gs.Slip.ID)
		summary, ok := grades.SlipSummaries[gs.Slip.ID]
		require.True(t, ok && summary.Checked, "slip %s missing replay check", gs.Slip.Name)
		po := analyzer.ClassifyProcessResult(summary.Checked, summary.CalloutCode != "", gs.Slip.Result)
		require.NotEmpty(
			t,
			po.Label,
			"slip %s (%s, %s) missing Process vs. Outcome",
			gs.Slip.Name,
			summary.CalloutCode,
			gs.Slip.Result,
		)
		quadrants[po.Label] = true
	}
	assert.True(t, quadrants["Clean Hit"], "expected Clean Hit quadrant")
	assert.True(t, quadrants["Total Bailout"], "expected Total Bailout quadrant")
	assert.True(t, quadrants["Tough Beat"], "expected Tough Beat quadrant")
	assert.True(t, quadrants["Book Donation"], "expected Book Donation quadrant")

	// Build the Record Book and verify qualification, streaks, tags, and wagers.
	legsBySlip, err := store.LegsForSlips(ctx, slipIDs)
	require.NoError(t, err)
	var allLegs []db.Leg
	votes := make(map[int64]int)
	for _, id := range slipIDs {
		slipVotes, voteErr := store.VotesForSlip(ctx, id)
		require.NoError(t, voteErr)
		for _, v := range slipVotes {
			votes[v.LegID] += v.Value
		}
		allLegs = append(allLegs, legsBySlip[id]...)
	}
	wagers, err := store.WagersForGroupPeriod(ctx, seed.SharedGroup.ID, db.Period{Season: 2026})
	require.NoError(t, err)
	members, err := store.Members(ctx, seed.SharedGroup.ID)
	require.NoError(t, err)

	recSlips := make([]record.Slip, 0, len(gradedSlips))
	for _, gs := range gradedSlips {
		recSlips = append(recSlips, record.Slip{
			ID:         gs.Slip.ID,
			Season:     gs.Week.Season,
			SeasonType: gs.Week.SeasonType,
			WeekNum:    gs.Week.WeekNum,
			CreatedAt:  gs.Slip.CreatedAt,
			Status:     string(gs.Slip.Status),
			Result:     gs.Slip.Result,
		})
	}
	recLegs := make([]record.Leg, 0, len(allLegs))
	for _, leg := range allLegs {
		recLegs = append(recLegs, record.Leg{
			ID:       leg.ID,
			SlipID:   leg.SlipID,
			UserID:   leg.UserID,
			Odds:     leg.Odds,
			Result:   leg.Result,
			Grade:    grades.Legs[leg.ID],
			NetVotes: votes[leg.ID],
		})
	}
	recMembers := make([]record.Member, 0, len(members))
	for _, m := range members {
		recMembers = append(recMembers, record.Member{
			ID:   m.ID,
			Name: m.Name,
		})
	}
	recWagers := make([]record.Wager, 0, len(wagers))
	for _, w := range wagers {
		recWagers = append(recWagers, record.Wager{
			SlipID:           w.SlipID,
			UserID:           w.UserID,
			Stake:            w.Stake,
			Odds:             w.Odds,
			BoostPct:         w.BoostPct,
			ProtectionFeePct: w.ProtectionFeePct,
		})
	}

	book := record.Build(2026, recSlips, recLegs, recMembers, recWagers)
	assert.Equal(t, 4, book.TotalSlips)
	assert.Equal(t, 2, book.Wins)
	assert.Equal(t, 2, book.Losses)
	assert.Equal(t, 2, book.LongestWin)
	assert.Equal(t, 2, book.LongestLoss)
	require.Len(t, book.Leaderboard, 3)

	rowsByName := make(map[string]record.MemberRow, 3)
	for _, row := range book.Leaderboard {
		rowsByName[row.Name] = row
		assert.GreaterOrEqual(t, row.DecidedLegs, record.MinDecidedLegs, "member %s below MinDecidedLegs", row.Name)
		assert.NotNil(t, row.HitPct, "member %s missing HitPct", row.Name)
		assert.NotNil(t, row.ImpliedLift, "member %s missing ImpliedLift", row.Name)
		assert.NotNil(t, row.DollarPL, "member %s missing DollarPL", row.Name)
		assert.GreaterOrEqual(t, row.WagerCount, 4, "member %s missing wagers", row.Name)
	}

	assert.True(t, hasTag(rowsByName["Ada"], "told_you_so"), "Ada should earn Told You So")
	assert.True(t, hasTag(rowsByName["Ada"], "ball_knower"), "Ada should earn Ball Knower")
	assert.True(t, hasTag(rowsByName["Ada"], "sniper"), "Ada should earn Sniper")
	assert.True(t, hasTag(rowsByName["Ben"], "natural"), "Ben should earn Natural")
	assert.True(t, rowsByName["Cleo"].ParlayTerrorist, "Cleo should be Parlay Terrorist")
	assert.True(t, hasTag(rowsByName["Cleo"], "parlay_terrorist"), "Cleo should earn Parlay Terrorist tag")
	assert.True(t, hasTag(rowsByName["Cleo"], "fraud"), "Cleo should earn Fraud tag")

	// Grading the active week's slip should replay against the MorningTime() archive.
	ada, ok := seed.Person(sandbox.PersonaAda)
	require.True(t, ok)
	require.NoError(t, slipSvc.Finalize(ctx, ada.User.ID, seed.Slip.ID))
	for _, legID := range seed.Legs {
		_, err = slipSvc.SetLegResult(ctx, ada.User.ID, legID, parlay.Won)
		require.NoError(t, err)
	}
	datasetWithWeek9, err := replay.LoadDataset(ctx, store, replay.ReplayFilter{
		Season:  2026,
		GroupID: seed.SharedGroup.ID,
	})
	require.NoError(t, err)
	require.Len(t, datasetWithWeek9.Weeks, 5)
	gradesWithWeek9 := replay.BuildRecordGrades(datasetWithWeek9)
	week9Summary, ok := gradesWithWeek9.SlipSummaries[seed.Slip.ID]
	require.True(t, ok && week9Summary.Checked, "active week slip should receive a replayed review check")
	week9PO := analyzer.ClassifyProcessResult(week9Summary.Checked, week9Summary.CalloutCode != "", parlay.Won)
	require.NotEmpty(t, week9PO.Label, "active week slip should receive a Process vs. Outcome label")
}

func hasTag(row record.MemberRow, key string) bool {
	for _, tag := range row.Tags {
		if tag.Key == key {
			return true
		}
	}
	return false
}
