package web

import (
	"context"
	"encoding/json"
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
)

func TestSiblingSummaryTargetsEveryMemberQuota(t *testing.T) {
	t.Parallel()

	slip := db.Slip{ID: 1, LegsPerMember: 2, Status: db.SlipOpen, Result: parlay.Pending}
	members := []db.SlipMember{
		{User: db.User{ID: 1, Name: "Ada"}},
		{User: db.User{ID: 2, Name: "Sam"}},
		{User: db.User{ID: 3, Name: "Kai"}},
		{User: db.User{ID: 4, Name: "Noa"}},
	}
	legs := []db.Leg{{ID: 1}, {ID: 2}, {ID: 3}}

	// A viewer outside the members sees the whole-ticket count: four members
	// with two legs each leave eight slots for three picks.
	assert.Equal(t, "3/8 Picks", siblingSummary(slip, members, legs, 99))

	// A member sees their own quota.
	assert.Equal(t, "0/2 Picks", siblingSummary(slip, members, legs, 1))
}

func TestFormatProbDelta(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "+14%", formatProbDelta(0.142, "up"))
	assert.Equal(t, "-8%", formatProbDelta(-0.084, "down"))
	assert.Empty(t, formatProbDelta(0.002, "flat"))
	assert.Empty(t, formatProbDelta(0, ""))
	assert.Empty(t, formatProbDelta(math.NaN(), "up"))
	assert.Empty(t, formatProbDelta(math.Inf(1), "up"))
}

func TestLegLiveViewModes(t *testing.T) {
	t.Parallel()

	sched := progress.LegProgress{
		State:           progress.StateScheduled,
		GameProgressPct: 0,
		Tone:            "neutral",
		PreGameProb:     0.52,
		LiveProb:        0.52,
		ProbDelta:       0,
		ProbTrend:       "flat",
		Counts:          true,
		HasLive:         false,
	}
	assert.Nil(t, legLiveView(sched, false))

	lv := legLiveView(sched, true)
	require.NotNil(t, lv)
	assert.Equal(t, "SCHEDULED", lv.State)
	assert.Equal(t, "Upcoming", lv.StatLabel)
	assert.Equal(t, "52%", lv.PreGameChance)
	assert.Equal(t, "52%", lv.LiveChance)
	assert.Empty(t, lv.ProbDelta)
	assert.Equal(t, "flat", lv.ProbTrend)
	assert.Equal(t, 0, lv.GameProgressPct)

	live := progress.LegProgress{
		State:           progress.StateLive,
		ProgressPct:     78,
		GameProgressPct: 62.5,
		Tone:            "on_track",
		StatLabel:       "210 / 245.5 yds",
		ClockLabel:      "Q3 8:42",
		PreGameProb:     0.52,
		LiveProb:        0.66,
		ProbDelta:       0.14,
		ProbTrend:       "up",
		Counts:          true,
		HasLive:         true,
		Segments: []progress.BarSegment{
			{FillPct: 100, Tone: "on_track"},
			{FillPct: 55.6, Tone: "on_track"},
			{FillPct: 0, Tone: "neutral"},
		},
	}
	lvLive := legLiveView(live, true)
	require.NotNil(t, lvLive)
	assert.Equal(t, "52%", lvLive.PreGameChance)
	assert.Equal(t, "66%", lvLive.LiveChance)
	assert.Equal(t, "+14%", lvLive.ProbDelta)
	assert.Equal(t, "up", lvLive.ProbTrend)
	assert.Equal(t, 63, lvLive.GameProgressPct)
	require.Len(t, lvLive.Segments, 3)
	assert.Equal(t, BarSegmentView{FillPct: 100, BarClass: "bg-positive", Tone: "on_track"}, lvLive.Segments[0])
	assert.Equal(t, BarSegmentView{FillPct: 56, BarClass: "bg-positive", Tone: "on_track"}, lvLive.Segments[1])
	assert.Equal(t, BarSegmentView{FillPct: 0, BarClass: "bg-line-strong", Tone: "neutral"}, lvLive.Segments[2])
}

func TestSlipLiveViewSegments(t *testing.T) {
	t.Parallel()

	sp := progress.SlipProgress{
		Show:        true,
		State:       progress.StateLive,
		ProgressPct: 50,
		Tone:        "on_track",
		Segments: []progress.BarSegment{
			{FillPct: 100, Tone: "won"},
			{FillPct: 49.6, Tone: "trailing"},
			{FillPct: 0, Tone: "neutral"},
		},
	}
	sv := slipLiveView(sp, true)
	require.Len(t, sv.Segments, 3)
	assert.Equal(t, BarSegmentView{FillPct: 100, BarClass: "bg-positive", Tone: "won"}, sv.Segments[0])
	assert.Equal(t, BarSegmentView{FillPct: 50, BarClass: "bg-warning", Tone: "trailing"}, sv.Segments[1])
	assert.Equal(t, BarSegmentView{FillPct: 0, BarClass: "bg-line-strong", Tone: "neutral"}, sv.Segments[2])
}

func TestHasActiveGames(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 19, 0, 0, 0, time.UTC)
	games := []db.Game{
		{ID: "g-final", Status: db.GameFinal, Kickoff: now.Add(-4 * time.Hour)},
		{ID: "g-live", Status: db.GameLive, Kickoff: now.Add(-1 * time.Hour)},
		{ID: "g-sched-future", Status: db.GameScheduled, Kickoff: now.Add(2 * time.Hour)},
		{ID: "g-sched-past", Status: db.GameScheduled, Kickoff: now.Add(-5 * time.Minute)},
	}

	assert.False(t, hasActiveGames(nil, games, now))
	assert.False(t, hasActiveGames([]db.Leg{{ID: 1, GameID: nil}}, games, now))
	assert.False(t, hasActiveGames([]db.Leg{{ID: 1, GameID: new("g-final")}}, games, now))
	assert.False(t, hasActiveGames([]db.Leg{{ID: 1, GameID: new("g-sched-future")}}, games, now))

	assert.True(t, hasActiveGames([]db.Leg{{ID: 1, GameID: new("g-live")}}, games, now))
	assert.True(t, hasActiveGames([]db.Leg{
		{ID: 1, GameID: new("g-final")},
		{ID: 2, GameID: new("g-sched-future")},
	}, games, now))
	assert.True(t, hasActiveGames([]db.Leg{
		{ID: 1, GameID: new("g-sched-past")},
		{ID: 2, GameID: new("g-sched-future")},
	}, games, now))
}

func TestBuildLiveGamesOrdering(t *testing.T) {
	t.Parallel()

	base := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	games := []db.Game{
		{
			ID: "g-final", AwayTeam: "NYJ", HomeTeam: "NE",
			Kickoff: base.Add(-4 * time.Hour), Status: db.GameFinal,
			AwayScore: new(14), HomeScore: new(24),
		},
		{
			ID: "g-sched-late", AwayTeam: "SF", HomeTeam: "SEA",
			Kickoff: base.Add(3 * time.Hour), Status: db.GameScheduled,
		},
		{
			ID: "g-live-late", AwayTeam: "KC", HomeTeam: "BUF",
			Kickoff: base.Add(-30 * time.Minute), Status: db.GameLive,
			AwayScore: new(17), HomeScore: new(21), Period: new(3), Clock: new("8:42"),
		},
		{
			ID: "g-live-early", AwayTeam: "BAL", HomeTeam: "CIN",
			Kickoff: base.Add(-90 * time.Minute), Status: db.GameLive,
			AwayScore: new(28), HomeScore: new(24), Period: new(4), Clock: new("2:10"),
		},
		{
			ID: "g-sched-early", AwayTeam: "DAL", HomeTeam: "PHI",
			Kickoff: base.Add(1 * time.Hour), Status: db.GameScheduled,
		},
	}

	legs := []db.Leg{
		{ID: 1, GameID: new("g-final")},
		{ID: 2, GameID: new("g-sched-late")},
		{ID: 3, GameID: new("g-live-late")},
		{ID: 4, GameID: new("g-live-late")},
		{ID: 5, GameID: new("g-live-early")},
		{ID: 6, GameID: new("g-sched-early")},
		{ID: 7, GameID: nil},
	}

	legViewByID := map[int64]LegView{
		1: {ID: 1, Live: &LegLiveView{State: string(progress.StateCashed)}},
		2: {ID: 2, Live: &LegLiveView{State: string(progress.StateScheduled)}},
		3: {ID: 3, Live: &LegLiveView{State: string(progress.StateBusted)}},
		4: {ID: 4, Live: &LegLiveView{State: string(progress.StateLive)}},
		5: {ID: 5, Live: &LegLiveView{State: string(progress.StateLive)}},
		6: {ID: 6, Live: &LegLiveView{State: string(progress.StateScheduled)}},
		7: {ID: 7, Live: &LegLiveView{State: string(progress.StateScheduled)}},
	}

	media := legMediaIndex{
		teamLogos: map[string]string{
			"KC":  "/logo/kc.png",
			"BUF": "/logo/buf.png",
		},
	}

	groups := buildLiveGames(legs, games, media, legViewByID)
	require.Len(t, groups, 6)

	assert.Equal(t, "g-live-early", groups[0].GameID)
	assert.Equal(t, "LIVE", groups[0].Status)
	assert.Equal(t, "28 - 24", groups[0].ScoreLabel)

	assert.Equal(t, "g-live-late", groups[1].GameID)
	assert.Equal(t, "/logo/kc.png", groups[1].AwayLogo)
	assert.Equal(t, "/logo/buf.png", groups[1].HomeLogo)
	assert.Equal(t, "Q3 8:42", groups[1].ClockLabel)
	require.Len(t, groups[1].Legs, 2)
	// LIVE leg sorts before BUSTED leg within the same game.
	assert.Equal(t, int64(4), groups[1].Legs[0].ID)
	assert.Equal(t, int64(3), groups[1].Legs[1].ID)

	assert.Equal(t, "g-sched-early", groups[2].GameID)
	assert.Empty(t, groups[2].ScoreLabel)
	assert.Equal(t, 0, groups[2].GameProgressPct)

	assert.Equal(t, "g-sched-late", groups[3].GameID)

	assert.Equal(t, "g-final", groups[4].GameID)
	assert.Equal(t, 100, groups[4].GameProgressPct)
	assert.Equal(t, "Final", groups[4].ClockLabel)

	assert.Empty(t, groups[5].GameID)
	assert.Equal(t, "UNLINKED", groups[5].Status)
	assert.Equal(t, "Other legs", groups[5].Matchup)
}

func TestSlipPageDataLiveModeAndUpdatedStamp(t *testing.T) {
	t.Parallel()

	database, err := db.Open(filepath.Join(t.TempDir(), "parlay.db"))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, database.Close()) })
	require.NoError(t, db.Migrate(t.Context(), database))

	store := db.NewStore(database)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	now := kickoff.Add(45 * time.Minute)

	ada, err := store.CreateUserWithIdentity(t.Context(), "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	ben, err := store.CreateUserWithIdentity(t.Context(), "Ben", "ben@example.com", "google-ben", "")
	require.NoError(t, err)
	group, err := store.Create(t.Context(), ada.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)

	liveGame, err := store.UpsertGame(t.Context(), db.Game{
		ID:        "g-live",
		WeekID:    week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "KC",
		Kickoff:   kickoff,
		Status:    db.GameLive,
		HomeScore: new(21),
		AwayScore: new(17),
		Period:    new(3),
		Clock:     new("8:42"),
		UpdatedAt: now,
	})
	require.NoError(t, err)

	schedGame, err := store.UpsertGame(t.Context(), db.Game{
		ID:        "g-sched",
		WeekID:    week.ID,
		HomeTeam:  "DAL",
		AwayTeam:  "PHI",
		Kickoff:   now.Add(2 * time.Hour),
		Status:    db.GameScheduled,
		UpdatedAt: now,
	})
	require.NoError(t, err)

	slip, err := store.CreateSlip(
		t.Context(),
		group.ID,
		week.ID,
		nil,
		"Live Slip",
		db.SlateScopeSundayMain,
		1,
		[]int64{ada.ID, ben.ID},
	)
	require.NoError(t, err)

	_, err = store.CreateLeg(t.Context(), db.Leg{
		SlipID:     slip.ID,
		UserID:     ada.ID,
		GameID:     new(liveGame.ID),
		MarketType: "SPREAD",
		Selection:  "BUF -3.5",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Line:       new(-3.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	_, err = store.CreateLeg(t.Context(), db.Leg{
		SlipID:     slip.ID,
		UserID:     ben.ID,
		GameID:     new(schedGame.ID),
		MarketType: "ML",
		Selection:  "DAL ML",
		Team:       new("DAL"),
		Side:       new("TEAM"),
		Odds:       +120,
	})
	require.NoError(t, err)

	require.NoError(t, store.SetSlipStatus(t.Context(), slip.ID, db.SlipLocked))

	sbTime := now.Add(-2 * time.Minute)
	sumTime := now.Add(-15 * time.Second)
	require.NoError(t, store.RecordSync(t.Context(), espnScoreboardSource, sbTime, nil))
	require.NoError(t, store.RecordSync(t.Context(), db.ArchiveSummaryKey(liveGame.ID), sumTime, nil))

	loaded, err := store.SlipByID(t.Context(), slip.ID)
	require.NoError(t, err)

	handlers := &slipHandlers{
		deps: Dependencies{
			Store: store,
			Now:   func() time.Time { return now },
			UserFrom: func(context.Context) (db.User, bool) {
				return ada, true
			},
		},
	}
	page, err := handlers.slipPageData(t.Context(), loaded)
	require.NoError(t, err)

	assert.True(t, page.LiveMode)
	require.NotNil(t, page.Slip)
	assert.True(t, page.Slip.LiveMode)
	assert.Equal(t, sumTime.UTC().Format(time.RFC3339), page.Slip.LiveUpdatedISO)
	assert.Equal(t, sumTime.UTC().Format("3:04 PM")+" UTC", page.Slip.LiveUpdatedLabel)
	assert.True(t, page.Slip.Live.Show)
	assert.Equal(t, 1, page.Slip.Live.ScheduledCount)
	assert.NotEmpty(t, page.Slip.Live.PreGameChance)
	assert.NotEmpty(t, page.Slip.Live.LiveChance)

	require.Len(t, page.Slip.LiveGames, 2)
	assert.Equal(t, liveGame.ID, page.Slip.LiveGames[0].GameID)
	assert.Equal(t, "KC @ BUF", page.Slip.LiveGames[0].Matchup)
	assert.Equal(t, "17 - 21", page.Slip.LiveGames[0].ScoreLabel)
	require.Len(t, page.Slip.LiveGames[0].Legs, 1)
	assert.Equal(t, ada.Name, page.Slip.LiveGames[0].Legs[0].Owner.Name)
	assert.NotEmpty(t, page.Slip.LiveGames[0].Legs[0].Owner.Initials)
	require.NotNil(t, page.Slip.LiveGames[0].Legs[0].Live)
	assert.NotEmpty(t, page.Slip.LiveGames[0].Legs[0].Live.PreGameChance)
	assert.NotEmpty(t, page.Slip.LiveGames[0].Legs[0].Live.LiveChance)

	assert.Equal(t, schedGame.ID, page.Slip.LiveGames[1].GameID)
	assert.Equal(t, "SCHEDULED", page.Slip.LiveGames[1].Status)
	require.Len(t, page.Slip.LiveGames[1].Legs, 1)
	assert.Equal(t, ben.Name, page.Slip.LiveGames[1].Legs[0].Owner.Name)
	require.NotNil(t, page.Slip.LiveGames[1].Legs[0].Live)
	assert.Equal(t, "SCHEDULED", page.Slip.LiveGames[1].Legs[0].Live.State)
	assert.Equal(t, "45%", page.Slip.LiveGames[1].Legs[0].Live.PreGameChance)
	assert.Equal(t, "45%", page.Slip.LiveGames[1].Legs[0].Live.LiveChance)
}

func TestBuildLiveGamesQuartersNotablePlaysAndKickoff(t *testing.T) {
	t.Parallel()

	base := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
	box := espn.BoxScore{
		Plays: []espn.Play{
			{
				ID:         "p1",
				Period:     1,
				Clock:      "10:00",
				Text:       "(10:00) J.Allen pass short right to K.Coleman to BUF 40 for 14 yards.",
				Type:       "Pass Reception",
				TeamAbbrev: "BUF",
				Yards:      14,
			},
			{
				ID:          "p2",
				Period:      3,
				Clock:       "8:42",
				Text:        "(8:42) K.Coleman 22 yd pass from J.Allen, Touchdown.",
				Type:        "Passing Touchdown",
				TeamAbbrev:  "BUF",
				Yards:       22,
				ScoringPlay: true,
			},
		},
	}
	boxJSON, err := json.Marshal(box)
	require.NoError(t, err)

	games := []db.Game{
		{
			ID: "g-live", AwayTeam: "KC", HomeTeam: "BUF",
			Kickoff: base, Status: db.GameLive,
			AwayScore: new(17), HomeScore: new(21), Period: new(3), Clock: new("8:42"),
			BoxScoreJSON: new(string(boxJSON)),
		},
		{
			ID: "g-ot-live", AwayTeam: "SF", HomeTeam: "SEA",
			Kickoff: base.Add(-2 * time.Hour), Status: db.GameLive,
			AwayScore: new(24), HomeScore: new(24), Period: new(5), Clock: new("5:00"),
		},
		{
			ID: "g-ot-final", AwayTeam: "BAL", HomeTeam: "CIN",
			Kickoff: base.Add(-4 * time.Hour), Status: db.GameFinal,
			AwayScore: new(30), HomeScore: new(27), Period: new(5), Clock: new("0:00"),
		},
	}

	legs := []db.Leg{
		{ID: 1, GameID: new("g-live"), MarketType: "REC_YDS", PlayerName: new("Keon Coleman"), Team: new("BUF")},
		{ID: 2, GameID: new("g-ot-live"), MarketType: "ML", Team: new("SF")},
		{ID: 3, GameID: new("g-ot-final"), MarketType: "ML", Team: new("BAL")},
	}
	legViewByID := map[int64]LegView{
		1: {ID: 1, Live: &LegLiveView{State: string(progress.StateLive)}},
		2: {ID: 2, Live: &LegLiveView{State: string(progress.StateLive)}},
		3: {ID: 3, Live: &LegLiveView{State: string(progress.StateCashed)}},
	}

	groups := buildLiveGames(legs, games, legMediaIndex{}, legViewByID)
	require.Len(t, groups, 3)

	// g-ot-live sorts before g-live (earlier kickoff), g-ot-final is last.
	assert.Equal(t, "g-ot-live", groups[0].GameID)
	require.Len(t, groups[0].Quarters, 5)
	assert.Equal(t, "OT", groups[0].Quarters[4].Label)
	assert.Equal(t, 100, groups[0].Quarters[3].FillPct)
	assert.Equal(t, 50, groups[0].Quarters[4].FillPct)

	assert.Equal(t, "g-live", groups[1].GameID)
	assert.Equal(t, base.UTC().Format(time.RFC3339), groups[1].KickoffISO)
	assert.Equal(t, base.UTC().Format("Mon 3:04 PM")+" UTC", groups[1].KickoffLabel)
	require.Len(t, groups[1].Quarters, 4)
	assert.Equal(t, []GameQuarterView{
		{Label: "Q1", FillPct: 100},
		{Label: "Q2", FillPct: 100},
		{Label: "Q3", FillPct: 42},
		{Label: "Q4", FillPct: 0},
	}, groups[1].Quarters)
	require.Len(t, groups[1].NotablePlays, 2)
	// Most recent play first.
	assert.Equal(t, "p2", groups[1].NotablePlays[0].ID)
	assert.Equal(t, "Q3 8:42", groups[1].NotablePlays[0].ClockLabel)
	assert.Equal(t, 61, groups[1].NotablePlays[0].GamePct)
	assert.True(t, groups[1].NotablePlays[0].ScoringPlay)
	assert.Equal(t, "p1", groups[1].NotablePlays[1].ID)

	assert.Equal(t, "g-ot-final", groups[2].GameID)
	assert.Equal(t, base.Add(-4*time.Hour).UTC().Format(time.RFC3339), groups[2].KickoffISO)
	require.Len(t, groups[2].Quarters, 5)
	assert.Equal(t, GameQuarterView{Label: "OT", FillPct: 100}, groups[2].Quarters[4])
}

func TestSlipPageDataEarlyBustLiveMode(t *testing.T) {
	t.Parallel()

	database, err := db.Open(filepath.Join(t.TempDir(), "parlay.db"))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, database.Close()) })
	require.NoError(t, db.Migrate(t.Context(), database))

	store := db.NewStore(database)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })

	now := time.Date(2026, 11, 8, 21, 30, 0, 0, time.UTC)

	ada, err := store.CreateUserWithIdentity(t.Context(), "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	ben, err := store.CreateUserWithIdentity(t.Context(), "Ben", "ben@example.com", "google-ben", "")
	require.NoError(t, err)
	group, err := store.Create(t.Context(), ada.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(t.Context(), 2026, 2, 9)
	require.NoError(t, err)

	finalGame, err := store.UpsertGame(t.Context(), db.Game{
		ID:        "g-final",
		WeekID:    week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "KC",
		Kickoff:   now.Add(-4 * time.Hour),
		Status:    db.GameFinal,
		HomeScore: new(17),
		AwayScore: new(24),
		UpdatedAt: now,
	})
	require.NoError(t, err)

	liveGame, err := store.UpsertGame(t.Context(), db.Game{
		ID:        "g-live",
		WeekID:    week.ID,
		HomeTeam:  "DAL",
		AwayTeam:  "PHI",
		Kickoff:   now.Add(-1 * time.Hour),
		Status:    db.GameLive,
		HomeScore: new(14),
		AwayScore: new(10),
		Period:    new(2),
		Clock:     new("4:15"),
		UpdatedAt: now,
	})
	require.NoError(t, err)

	slip, err := store.CreateSlip(
		t.Context(),
		group.ID,
		week.ID,
		nil,
		"Early Bust Slip",
		db.SlateScopeSundayMain,
		1,
		[]int64{ada.ID, ben.ID},
	)
	require.NoError(t, err)

	_, err = store.CreateLeg(t.Context(), db.Leg{
		SlipID:     slip.ID,
		UserID:     ada.ID,
		GameID:     new(finalGame.ID),
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -120,
	})
	require.NoError(t, err)

	_, err = store.CreateLeg(t.Context(), db.Leg{
		SlipID:     slip.ID,
		UserID:     ben.ID,
		GameID:     new(liveGame.ID),
		MarketType: "ML",
		Selection:  "DAL ML",
		Team:       new("DAL"),
		Side:       new("TEAM"),
		Odds:       +110,
	})
	require.NoError(t, err)

	require.NoError(t, store.SetSlipStatus(t.Context(), slip.ID, db.SlipLocked))
	require.NoError(t, store.SetSlipGrade(t.Context(), slip.ID, parlay.Lost, db.SlipGraded))

	loaded, err := store.SlipByID(t.Context(), slip.ID)
	require.NoError(t, err)
	require.Equal(t, db.SlipGraded, loaded.Status)

	handlers := &slipHandlers{
		deps: Dependencies{
			Store: store,
			Now:   func() time.Time { return now },
			UserFrom: func(context.Context) (db.User, bool) {
				return ada, true
			},
		},
	}

	// Early-busted slip with a live game stays in liveMode.
	page, err := handlers.slipPageData(t.Context(), loaded)
	require.NoError(t, err)
	assert.True(t, page.LiveMode)
	require.NotNil(t, page.Slip)
	assert.True(t, page.Slip.LiveMode)
	assert.Len(t, page.Slip.LiveGames, 2)

	// Once the remaining game goes FINAL, liveMode turns off.
	liveGame.Status = db.GameFinal
	_, err = store.UpsertGame(t.Context(), liveGame)
	require.NoError(t, err)

	pageAfterFinal, err := handlers.slipPageData(t.Context(), loaded)
	require.NoError(t, err)
	assert.False(t, pageAfterFinal.LiveMode)
	assert.False(t, pageAfterFinal.Slip.LiveMode)
	assert.Empty(t, pageAfterFinal.Slip.LiveGames)
}
