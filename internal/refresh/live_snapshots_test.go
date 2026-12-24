package refresh

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/oddsync"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
	"github.com/kalverra/parlay-club/internal/slips"
)

func TestSyncLiveRecordsDeduplicatedSnapshotsAndZeroPaidAPICalls(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := openTestStore(t)
	ada, week, liveSlip := seedGradeFixture(t, store)

	// Second slip in the same week with only a scheduled game should not record snapshots.
	schedSlip, err := store.CreateSlip(
		ctx,
		liveSlip.GroupID,
		week.ID,
		nil,
		"Scheduled Only",
		db.SlateScopeFullWeek,
		2,
		[]int64{ada.ID},
	)
	require.NoError(t, err)

	now := time.Date(2026, 11, 8, 18, 30, 0, 0, time.UTC)
	kickoff1 := now.Add(-45 * time.Minute)
	kickoff2 := now.Add(2 * time.Hour)

	g1 := liveTestGame(week.ID, "G1", kickoff1, db.GameLive)
	g1.HomeTeam = "BUF"
	g1.AwayTeam = "KC"
	g1.HomeScore = new(14)
	g1.AwayScore = new(7)
	g1.Period = new(2)
	g1.Clock = new("10:00")
	_, err = store.UpsertGame(ctx, g1)
	require.NoError(t, err)

	g2 := liveTestGame(week.ID, "G2", kickoff2, db.GameScheduled)
	g2.HomeTeam = "MIA"
	g2.AwayTeam = "NYJ"
	_, err = store.UpsertGame(ctx, g2)
	require.NoError(t, err)

	leg1, err := store.CreateLeg(ctx, db.Leg{
		SlipID: liveSlip.ID, UserID: ada.ID, GameID: &g1.ID,
		MarketType: "SPREAD", Selection: "BUF -3.5", Team: new("BUF"), Line: new(-3.5), Odds: -110,
	})
	require.NoError(t, err)
	leg2, err := store.CreateLeg(ctx, db.Leg{
		SlipID: liveSlip.ID, UserID: ada.ID, GameID: &g2.ID,
		MarketType: "ML", Selection: "MIA ML", Team: new("MIA"), Odds: -140,
	})
	require.NoError(t, err)
	_, err = store.CreateLeg(ctx, db.Leg{
		SlipID: schedSlip.ID, UserID: ada.ID, GameID: &g2.ID,
		MarketType: "ML", Selection: "MIA ML", Team: new("MIA"), Odds: -140,
	})
	require.NoError(t, err)

	g1Live := espnLiveGame("G1", "BUF", "KC", kickoff1, espn.Live, 14, 7)
	g1Live.Period = new(2)
	g1Live.Clock = new("10:00")
	g2Sched := espnLiveGame("G2", "MIA", "NYJ", kickoff2, espn.Scheduled, 0, 0)

	sb := &liveTestScoreboard{
		board: liveScoreboard(now, g1Live, g2Sched),
	}
	espnClient := &liveTestSummaryClient{
		summaries: map[string]espn.GameSummary{
			"G1": {InjuriesJSON: `{"live":1}`},
		},
	}
	provider := &oddsync.MemoryProvider{}
	pub := &syncPublisher{}

	curNow := now
	svc := New(Deps{
		Store:        store,
		Scoreboard:   sb,
		ESPN:         espnClient,
		PrimaryOdds:  provider,
		FallbackOdds: provider,
		Slips:        slips.New(store, pub, func() time.Time { return curNow }),
		Now:          func() time.Time { return curNow },
		Logger:       zerolog.Nop(),
	})

	// Tick 1: seeds SCHEDULED anchor + first LIVE snapshot for slip and leg1;
	// unstarted leg2 (SCHEDULED) is omitted until it goes live or settles.
	require.NoError(t, svc.SyncLive(ctx, liveSlip.ID, week.ID))

	snaps, err := store.LiveProbSnapshotsForSlip(ctx, liveSlip.ID)
	require.NoError(t, err)
	// 2 active series (slip, leg1): each gets anchor + LIVE -> 4 rows total.
	require.Len(t, snaps, 4)
	assert.Nil(t, snaps[0].LegID)
	assert.Equal(t, "SCHEDULED", snaps[0].State)
	assert.Equal(t, kickoff1.UTC(), snaps[0].RecordedAt)
	for _, sn := range snaps {
		if sn.LegID != nil {
			assert.NotEqual(t, leg2.ID, *sn.LegID, "unstarted leg must not be anchored early")
		}
	}

	schedSnaps, err := store.LiveProbSnapshotsForSlip(ctx, schedSlip.ID)
	require.NoError(t, err)
	assert.Empty(t, schedSnaps, "scheduled-only slip must not record snapshots")

	// Tick 2 (25s later, same score, tiny clock tick -> < 1% prob change): deduplicated.
	curNow = curNow.Add(25 * time.Second)
	g1Tiny := espnLiveGame("G1", "BUF", "KC", kickoff1, espn.Live, 14, 7)
	g1Tiny.Period = new(2)
	g1Tiny.Clock = new("9:55")
	sb.setBoard(liveScoreboard(curNow, g1Tiny, g2Sched))
	require.NoError(t, svc.SyncLive(ctx, liveSlip.ID, week.ID))

	snapsAfterTinyTick, err := store.LiveProbSnapshotsForSlip(ctx, liveSlip.ID)
	require.NoError(t, err)
	assert.Len(t, snapsAfterTinyTick, 4, "sub-1% move in same state must be deduplicated")

	// Tick 3 (2m later, BUF scores twice -> >= 1% prob change): writes new LIVE point.
	curNow = curNow.Add(2 * time.Minute)
	g1Swing := espnLiveGame("G1", "BUF", "KC", kickoff1, espn.Live, 28, 7)
	g1Swing.Period = new(3)
	g1Swing.Clock = new("8:00")
	sb.setBoard(liveScoreboard(curNow, g1Swing, g2Sched))
	require.NoError(t, svc.SyncLive(ctx, liveSlip.ID, week.ID))

	snapsAfterSwing, err := store.LiveProbSnapshotsForSlip(ctx, liveSlip.ID)
	require.NoError(t, err)
	assert.Greater(t, len(snapsAfterSwing), 4, "meaningful probability swing must write new snapshot")

	// Tick 4 (3h later, both games FINAL): SyncLive runs syncGrade, seeds leg2's
	// SCHEDULED anchor at kickoff2, and records CASHED snapshots.
	curNow = curNow.Add(3 * time.Hour)
	g1Final := espnLiveGame("G1", "BUF", "KC", kickoff1, espn.Final, 31, 17)
	g2Final := espnLiveGame("G2", "MIA", "NYJ", kickoff2, espn.Final, 24, 10)
	sb.setBoard(liveScoreboard(curNow, g1Final, g2Final))
	require.NoError(t, svc.SyncLive(ctx, liveSlip.ID, week.ID))

	snapsFinal, err := store.LiveProbSnapshotsForSlip(ctx, liveSlip.ID)
	require.NoError(t, err)

	lastBySeries := make(map[int64]db.LiveProbSnapshot)
	var leg2Snaps []db.LiveProbSnapshot
	for _, sn := range snapsFinal {
		var key int64
		if sn.LegID != nil {
			key = *sn.LegID
			if *sn.LegID == leg2.ID {
				leg2Snaps = append(leg2Snaps, sn)
			}
		}
		lastBySeries[key] = sn
	}
	require.Len(t, leg2Snaps, 2)
	assert.Equal(t, "SCHEDULED", leg2Snaps[0].State)
	assert.Equal(t, kickoff2.UTC(), leg2Snaps[0].RecordedAt)
	assert.Equal(t, "CASHED", leg2Snaps[1].State)
	assert.Equal(t, "CASHED", lastBySeries[0].State)
	assert.Equal(t, 10000, lastBySeries[0].ProbBps)
	assert.Equal(t, "CASHED", lastBySeries[leg1.ID].State)
	assert.Equal(t, "CASHED", lastBySeries[leg2.ID].State)

	// Tick 5: another SyncLive must not duplicate terminal CASHED rows.
	curNow = curNow.Add(time.Minute)
	require.NoError(t, svc.SyncLive(ctx, liveSlip.ID, week.ID))
	snapsAfterFinal, err := store.LiveProbSnapshotsForSlip(ctx, liveSlip.ID)
	require.NoError(t, err)
	assert.Len(t, snapsAfterFinal, len(snapsFinal), "terminal states must not be duplicated")

	// Zero paid API calls across the entire live + grading lifecycle.
	assert.Empty(t, provider.Calls)
}

func TestSyncLiveWeekScopeRecordsAllLiveSlips(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := openTestStore(t)
	ada, week, slip1 := seedGradeFixture(t, store)

	slip2, err := store.CreateSlip(
		ctx,
		slip1.GroupID,
		week.ID,
		nil,
		"Scheduled Slip",
		db.SlateScopeFullWeek,
		2,
		[]int64{ada.ID},
	)
	require.NoError(t, err)

	now := time.Date(2026, 11, 8, 18, 30, 0, 0, time.UTC)
	gLive := liveTestGame(week.ID, "G_LIVE", now.Add(-30*time.Minute), db.GameLive)
	gLive.HomeTeam = "BUF"
	gLive.AwayTeam = "KC"
	gLive.HomeScore = new(10)
	gLive.AwayScore = new(7)
	gLive.Period = new(2)
	gLive.Clock = new("4:00")
	_, err = store.UpsertGame(ctx, gLive)
	require.NoError(t, err)

	gSched := liveTestGame(week.ID, "G_SCHED", now.Add(2*time.Hour), db.GameScheduled)
	gSched.HomeTeam = "MIA"
	gSched.AwayTeam = "NYJ"
	_, err = store.UpsertGame(ctx, gSched)
	require.NoError(t, err)

	_, err = store.CreateLeg(ctx, db.Leg{
		SlipID: slip1.ID, UserID: ada.ID, GameID: &gLive.ID,
		MarketType: "ML", Selection: "BUF ML", Team: new("BUF"), Odds: -150,
	})
	require.NoError(t, err)
	_, err = store.CreateLeg(ctx, db.Leg{
		SlipID: slip2.ID, UserID: ada.ID, GameID: &gSched.ID,
		MarketType: "ML", Selection: "MIA ML", Team: new("MIA"), Odds: -120,
	})
	require.NoError(t, err)

	svc := New(Deps{
		Store:  store,
		Now:    func() time.Time { return now },
		Logger: zerolog.Nop(),
	})

	require.NoError(t, svc.SyncLive(ctx, 0, week.ID))

	slip1Snaps, err := store.LiveProbSnapshotsForSlip(ctx, slip1.ID)
	require.NoError(t, err)
	assert.NotEmpty(t, slip1Snaps)

	slip2Snaps, err := store.LiveProbSnapshotsForSlip(ctx, slip2.ID)
	require.NoError(t, err)
	assert.Empty(t, slip2Snaps)
}

func TestSyncGradeRecordsSettlementSnapshots(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := openTestStore(t)
	ada, week, slip := seedGradeFixture(t, store)

	now := time.Date(2026, 11, 8, 21, 0, 0, 0, time.UTC)
	game := storedGame(week.ID, now.Add(-4*time.Hour))
	game.Status = db.GameFinal
	game.HomeTeam = "BUF"
	game.AwayTeam = "KC"
	game.HomeScore = new(20)
	game.AwayScore = new(27)
	game, err := store.UpsertGame(ctx, game)
	require.NoError(t, err)

	leg, err := store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: ada.ID, GameID: &game.ID,
		MarketType: "ML", Selection: "BUF ML", Team: new("BUF"), Odds: -120,
	})
	require.NoError(t, err)

	provider := &oddsync.MemoryProvider{}
	pub := &syncPublisher{}
	svc := New(Deps{
		Store:       store,
		PrimaryOdds: provider,
		Slips:       slips.New(store, pub, func() time.Time { return now }),
		Now:         func() time.Time { return now },
		Logger:      zerolog.Nop(),
	})

	changed, err := svc.syncGrade(ctx, now, nil)
	require.NoError(t, err)
	assert.True(t, changed)

	gotLeg, err := store.LegByID(ctx, leg.ID)
	require.NoError(t, err)
	assert.Equal(t, parlay.Lost, gotLeg.Result)

	snaps, err := store.LiveProbSnapshotsForSlip(ctx, slip.ID)
	require.NoError(t, err)
	// Anchor + BUSTED for both slip and leg -> 4 rows.
	require.Len(t, snaps, 4)

	var slipBusted, legBusted bool
	for _, sn := range snaps {
		if sn.LegID == nil && sn.State == "BUSTED" && sn.ProbBps == 0 {
			slipBusted = true
		}
		if sn.LegID != nil && *sn.LegID == leg.ID && sn.State == "BUSTED" && sn.ProbBps == 0 {
			legBusted = true
		}
	}
	assert.True(t, slipBusted, "expected combined slip BUSTED snapshot")
	assert.True(t, legBusted, "expected leg BUSTED snapshot")
	assert.Empty(t, provider.Calls)
}

func TestSyncLiveSkipsSettledSlipWithoutSnapshots(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := openTestStore(t)
	ada, week, settledSlip := seedGradeFixture(t, store)

	now := time.Date(2026, 11, 10, 18, 0, 0, 0, time.UTC)
	game := liveTestGame(week.ID, "G_FINAL", now.Add(-48*time.Hour), db.GameFinal)
	game.HomeTeam = "BUF"
	game.AwayTeam = "KC"
	game.HomeScore = new(27)
	game.AwayScore = new(20)
	_, err := store.UpsertGame(ctx, game)
	require.NoError(t, err)

	leg, err := store.CreateLeg(ctx, db.Leg{
		SlipID: settledSlip.ID, UserID: ada.ID, GameID: &game.ID,
		MarketType: "ML", Selection: "BUF ML", Team: new("BUF"), Odds: -120,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, leg.ID, parlay.Won, "auto"))
	require.NoError(t, store.SetSlipGrade(ctx, settledSlip.ID, parlay.Won, db.SlipGraded))

	svc := New(Deps{
		Store:  store,
		Now:    func() time.Time { return now },
		Logger: zerolog.Nop(),
	})

	// Both slip-scoped and week-scoped SyncLive must leave legacy settled slips untouched.
	require.NoError(t, svc.SyncLive(ctx, settledSlip.ID, week.ID))
	snaps, err := store.LiveProbSnapshotsForSlip(ctx, settledSlip.ID)
	require.NoError(t, err)
	assert.Empty(t, snaps, "slip-scoped SyncLive must not fabricate snapshots for settled slips")

	require.NoError(t, svc.SyncLive(ctx, 0, week.ID))
	snaps, err = store.LiveProbSnapshotsForSlip(ctx, settledSlip.ID)
	require.NoError(t, err)
	assert.Empty(t, snaps, "week-scoped SyncLive must not fabricate snapshots for settled slips")
}

func TestBuildLiveProbSamplesEventNotesFromPlaysAndSettlements(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 19, 15, 0, 0, time.UTC)
	kickoff := now.Add(-60 * time.Minute)
	gameID := "G_PLAYS"

	box := espn.BoxScore{
		Plays: []espn.Play{
			{
				ID:          "p1",
				Period:      2,
				Clock:       "8:12",
				Text:        "Josh Allen pass complete to Stefon Diggs for 18 yds for a TOUCHDOWN",
				Type:        "Passing Touchdown",
				TeamAbbrev:  "BUF",
				Yards:       18,
				ScoringPlay: true,
			},
		},
	}
	boxJSON, err := json.Marshal(box)
	require.NoError(t, err)
	boxStr := string(boxJSON)

	game := &db.Game{
		ID:           gameID,
		AwayTeam:     "KC",
		HomeTeam:     "BUF",
		Kickoff:      kickoff,
		Status:       db.GameLive,
		AwayScore:    new(7),
		HomeScore:    new(14),
		Period:       new(2),
		Clock:        new("8:12"),
		BoxScoreJSON: &boxStr,
	}

	spreadLeg := db.Leg{
		ID:         101,
		GameID:     &gameID,
		MarketType: "SPREAD",
		Selection:  "BUF -3.5",
		Team:       new("BUF"),
		Line:       new(-3.5),
		Odds:       -110,
	}
	propLeg := db.Leg{
		ID:         102,
		GameID:     &gameID,
		MarketType: "REC_YDS",
		Selection:  "Travis Kelce Over 64.5 Rec Yds",
		PlayerName: new("Travis Kelce"),
		Team:       new("KC"),
		Side:       new("OVER"),
		Line:       new(64.5),
		Odds:       -115,
	}

	gameByID := map[string]*db.Game{gameID: game}
	boxByGame := map[string]*espn.BoxScore{gameID: &box}

	// 1. TD play produces concise BUF TD notes on both leg and slip.
	samples := buildLiveProbSamples([]db.Leg{spreadLeg}, gameByID, boxByGame, nil)
	require.Len(t, samples, 2)
	assert.Equal(t, "BUF TD · BUF -3.5", samples[0].EventNote)
	assert.Equal(t, "BUF TD", samples[1].EventNote)

	// 2. Stale repeat on next tick with same play clock is suppressed, and stays suppressed
	// across a subsequent tick after an empty clock-decay snapshot.
	prevSnaps := []db.LiveProbSnapshot{
		{
			LegID:      &spreadLeg.ID,
			ProbBps:    int(samples[1].Prob * 10000),
			State:      "LIVE",
			ClockLabel: "Q2 8:12",
			EventNote:  "BUF TD",
		},
	}
	prev := latestSnapshotBySeries(prevSnaps)
	repeatSamples := buildLiveProbSamples([]db.Leg{spreadLeg}, gameByID, boxByGame, prev)
	require.Len(t, repeatSamples, 2)
	assert.Empty(t, repeatSamples[1].EventNote)
	assert.Empty(t, repeatSamples[0].EventNote)

	// Tick 3: clock moved to Q2 7:30 with empty EventNote; same p1 play at Q2 8:12 must still be suppressed.
	threeTickPrev := latestSnapshotBySeries(append(prevSnaps, db.LiveProbSnapshot{
		LegID:      &spreadLeg.ID,
		ProbBps:    int(samples[1].Prob * 10000),
		State:      "LIVE",
		ClockLabel: "Q2 7:30",
		EventNote:  "",
	}))
	clockDecayGame := *game
	clockDecayGame.Clock = new("6:50")
	thirdTickSamples := buildLiveProbSamples(
		[]db.Leg{spreadLeg},
		map[string]*db.Game{gameID: &clockDecayGame},
		boxByGame,
		threeTickPrev,
	)
	require.Len(t, thirdTickSamples, 2)
	assert.Empty(t, thirdTickSamples[1].EventNote)
	assert.Empty(t, thirdTickSamples[0].EventNote)

	// New play at a later clock (Q2 5:10) records the new note.
	newTDGame := *game
	newTDGame.Clock = new("5:10")
	newTDBox := espn.BoxScore{
		Plays: []espn.Play{
			box.Plays[0],
			{
				ID:          "p1b",
				Period:      2,
				Clock:       "5:10",
				Text:        "James Cook 12 yd run for a TOUCHDOWN",
				Type:        "Rushing Touchdown",
				TeamAbbrev:  "BUF",
				Yards:       12,
				ScoringPlay: true,
			},
		},
	}
	newTDSamples := buildLiveProbSamples(
		[]db.Leg{spreadLeg},
		map[string]*db.Game{gameID: &newTDGame},
		map[string]*espn.BoxScore{gameID: &newTDBox},
		threeTickPrev,
	)
	require.Len(t, newTDSamples, 2)
	assert.Equal(t, "BUF TD", newTDSamples[1].EventNote)
	assert.Equal(t, "BUF TD · BUF -3.5", newTDSamples[0].EventNote)

	// 3. Interception hurting KC -3.5 formats "INT · hurts KC -3.5".
	kcLeg := db.Leg{
		ID:         103,
		GameID:     &gameID,
		MarketType: "SPREAD",
		Selection:  "KC -3.5",
		Team:       new("KC"),
		Line:       new(-3.5),
		Odds:       -110,
	}
	intBox := espn.BoxScore{
		Plays: []espn.Play{
			{
				ID:         "p2",
				Period:     3,
				Clock:      "6:40",
				Text:       "Patrick Mahomes pass intercepted by Matt Milano",
				Type:       "Interception",
				TeamAbbrev: "KC",
				Turnover:   true,
			},
		},
	}
	intSamples := buildLiveProbSamples([]db.Leg{kcLeg}, gameByID, map[string]*espn.BoxScore{gameID: &intBox}, nil)
	require.Len(t, intSamples, 2)
	assert.Equal(t, "INT · hurts KC -3.5", intSamples[1].EventNote)
	assert.Equal(t, "INT · hurts KC -3.5", intSamples[0].EventNote)

	// 4. Player prop yardage gain formats "+24 yds" on leg and "Kelce +24 yds" on slip.
	propBox := espn.BoxScore{
		Plays: []espn.Play{
			{
				ID:         "p3",
				Period:     3,
				Clock:      "4:10",
				Text:       "Patrick Mahomes pass short middle to Travis Kelce for 24 yds",
				Type:       "Pass Reception",
				TeamAbbrev: "KC",
				Yards:      24,
			},
		},
	}
	propSamples := buildLiveProbSamples(
		[]db.Leg{propLeg},
		gameByID,
		map[string]*espn.BoxScore{gameID: &propBox},
		nil,
	)
	require.Len(t, propSamples, 2)
	assert.Equal(t, "+24 yds", propSamples[1].EventNote)
	assert.Equal(t, "Kelce +24 yds", propSamples[0].EventNote)

	// 5. Settlement transitions take priority over play notes.
	finalGame := &db.Game{
		ID:        gameID,
		AwayTeam:  "KC",
		HomeTeam:  "BUF",
		Kickoff:   kickoff,
		Status:    db.GameFinal,
		AwayScore: new(17),
		HomeScore: new(28),
	}
	finalLeg := spreadLeg
	finalLeg.Result = parlay.Won
	settledSamples := buildLiveProbSamples(
		[]db.Leg{finalLeg},
		map[string]*db.Game{gameID: finalGame},
		map[string]*espn.BoxScore{gameID: &box},
		prev,
	)
	require.Len(t, settledSamples, 2)
	assert.Equal(t, "Cashed", settledSamples[1].EventNote)
	assert.Equal(t, "BUF -3.5 cashed", settledSamples[0].EventNote)

	// 6. Absent box-score plays stay graceful (no panic, stat fallback only on >=3% move).
	noBoxSamples := buildLiveProbSamples([]db.Leg{spreadLeg}, gameByID, nil, nil)
	require.Len(t, noBoxSamples, 2)
	assert.Equal(t, "BUF 14-7 (-3.5)", noBoxSamples[1].EventNote)
}

func TestRecordLiveSnapshotsUsesDeViggedFairProbBaseline(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := openTestStore(t)
	ada, week, liveSlip := seedGradeFixture(t, store)
	now := time.Date(2026, 11, 8, 18, 25, 0, 0, time.UTC)

	g1 := liveTestGame(week.ID, "G1-FAIR", now.Add(-25*time.Minute), db.GameLive)
	g1.HomeTeam = "BUF"
	g1.AwayTeam = "KC"
	g1.HomeScore = new(14)
	g1.AwayScore = new(7)
	g1.Period = new(2)
	g1.Clock = new("10:00")
	_, err := store.UpsertGame(ctx, g1)
	require.NoError(t, err)

	leg, err := store.CreateLeg(ctx, db.Leg{
		SlipID:     liveSlip.ID,
		UserID:     ada.ID,
		GameID:     &g1.ID,
		MarketType: "SPREAD",
		Selection:  "BUF -3.5",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-3.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	// Cache Pinnacle odds whose de-vigged fair probability differs materially
	// from the leg's own implied probability (-110 -> ~52.4%).
	odds := []db.Odds{
		{
			GameID:     *leg.GameID,
			Book:       "pinnacle",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -145,
			FetchedAt:  now,
		},
		{
			GameID:     *leg.GameID,
			Book:       "pinnacle",
			MarketType: "SPREAD",
			Team:       "KC",
			Side:       "TEAM",
			Line:       new(3.5),
			Price:      125,
			FetchedAt:  now,
		},
	}
	_, err = store.UpsertOdds(ctx, odds)
	require.NoError(t, err)

	games, err := store.GamesForWeek(ctx, week.ID)
	require.NoError(t, err)
	gamesByID, _ := analyzer.LoadSlipSignals(ctx, store, now, week.ID, games, []db.Leg{leg})
	review := analyzer.ReviewSlip([]analyzer.Leg{analyzer.LegFromDB(leg, "Ada")}, gamesByID)
	require.Len(t, review.Legs, 1)
	wantFair := review.Legs[0].Hit.Prob
	require.Greater(t, wantFair, parlay.ImpliedProb(leg.Odds)+0.03)

	svc := New(Deps{Store: store, Logger: zerolog.Nop(), Now: func() time.Time { return now }})
	svc.recordLiveSnapshots(ctx, 0, week.ID, now)

	snaps, err := store.LiveProbSnapshotsForSlip(ctx, liveSlip.ID)
	require.NoError(t, err)
	// Initial tick seeds SCHEDULED anchor + LIVE point for both slip and leg1.
	require.Len(t, snaps, 4)

	var gamePtr *db.Game
	for i := range games {
		if games[i].ID == *leg.GameID {
			gamePtr = &games[i]
			break
		}
	}
	require.NotNil(t, gamePtr)
	cardLP := progress.EvaluateLegWithOptions(leg, gamePtr, nil, progress.EvalOptions{FairProb: wantFair})

	for _, snap := range snaps {
		if snap.State == "SCHEDULED" {
			assert.InDelta(t, wantFair, snap.Prob(), 5e-4)
			assert.InDelta(t, cardLP.PreGameProb, snap.Prob(), 5e-4)
		} else {
			assert.Equal(t, "LIVE", snap.State)
			assert.InDelta(t, cardLP.LiveProb, snap.Prob(), 5e-4)
		}
	}
}

func TestLiveSnapshotsVersusSkipsPreRevealAndRecordsPerLegPostReveal(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := openTestStore(t)

	ada, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	bob, err := store.CreateUserWithIdentity(ctx, "Bob", "bob@example.com", "google-bob", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, ada.ID, "Versus Club")
	require.NoError(t, err)
	_, err = store.JoinByToken(ctx, bob.ID, group.InviteToken)
	require.NoError(t, err)
	week, err := store.UpsertWeek(ctx, 2026, 2, 13)
	require.NoError(t, err)

	now := time.Date(2026, 11, 8, 18, 30, 0, 0, time.UTC)
	futureKickoff := now.Add(2 * time.Hour)
	gPre := liveTestGame(week.ID, "GPRE", futureKickoff, db.GameScheduled)
	gPre.HomeTeam = "BUF"
	gPre.AwayTeam = "KC"
	_, err = store.UpsertGame(ctx, gPre)
	require.NoError(t, err)

	slip, err := store.CreateSlipWithOptions(
		ctx,
		group.ID,
		week.ID,
		nil,
		"Versus Live",
		db.SlateScopeFullWeek,
		1,
		[]int64{ada.ID, bob.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)

	leg1, err := store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: ada.ID, GameID: &gPre.ID,
		MarketType: "ML", Selection: "BUF ML", Team: new("BUF"), Odds: -120,
	})
	require.NoError(t, err)
	leg2, err := store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: bob.ID, GameID: &gPre.ID,
		MarketType: "ML", Selection: "KC ML", Team: new("KC"), Odds: +105,
	})
	require.NoError(t, err)

	svc := New(Deps{Store: store, Logger: zerolog.Nop(), Now: func() time.Time { return now }})

	// Pre-reveal OPEN Versus slip must produce zero snapshots on both paths.
	svc.recordLiveSnapshots(ctx, 0, week.ID, now)
	svc.recordLiveSnapshotsForSlips(ctx, []int64{slip.ID}, now, false)
	snaps, err := store.LiveProbSnapshotsForSlip(ctx, slip.ID)
	require.NoError(t, err)
	assert.Empty(t, snaps)

	// Once revealed (game started / past kickoff), record per-leg snapshots only (no LegID == nil series).
	gPre.Kickoff = now.Add(-30 * time.Minute)
	gPre.Status = db.GameLive
	gPre.HomeScore = new(14)
	gPre.AwayScore = new(7)
	gPre.Period = new(2)
	gPre.Clock = new("10:00")
	_, err = store.UpsertGame(ctx, gPre)
	require.NoError(t, err)

	svc.recordLiveSnapshots(ctx, 0, week.ID, now)
	snaps, err = store.LiveProbSnapshotsForSlip(ctx, slip.ID)
	require.NoError(t, err)
	require.NotEmpty(t, snaps)

	seenLegs := make(map[int64]bool)
	for _, sn := range snaps {
		require.NotNil(t, sn.LegID, "Versus snapshots must not collapse players into a shared slip-level series")
		seenLegs[*sn.LegID] = true
	}
	assert.True(t, seenLegs[leg1.ID])
	assert.True(t, seenLegs[leg2.ID])
}
