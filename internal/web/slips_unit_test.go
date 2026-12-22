package web

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/export"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
	"github.com/kalverra/parlay-club/internal/replay"
	"github.com/kalverra/parlay-club/internal/slips"
	assets "github.com/kalverra/parlay-club/web"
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
		PlayerStatLine:  "18/26, 210 pass yds · 3 rush, 24 rush yds",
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
	assert.Equal(t, "18/26, 210 pass yds · 3 rush, 24 rush yds", lvLive.PlayerStatLine)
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
			AwayScore: new(14), HomeScore: new(24), Situation: new("stale"),
		},
		{
			ID: "g-sched-late", AwayTeam: "SF", HomeTeam: "SEA",
			Kickoff: base.Add(3 * time.Hour), Status: db.GameScheduled,
		},
		{
			ID: "g-live-late", AwayTeam: "KC", HomeTeam: "BUF",
			Kickoff: base.Add(-30 * time.Minute), Status: db.GameLive,
			AwayScore: new(17), HomeScore: new(21), Period: new(3), Clock: new("8:42"),
			Situation: new("KC · 2nd & 7 at BUF 34"),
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

	legProgs := map[int64]progress.LegProgress{
		1: {State: progress.StateCashed},
		2: {State: progress.StateScheduled},
		3: {State: progress.StateBusted},
		4: {State: progress.StateLive},
		5: {State: progress.StateLive},
		6: {State: progress.StateScheduled},
		7: {State: progress.StateScheduled},
	}

	media := legMediaIndex{
		teamLogos: map[string]string{
			"KC":  "/logo/kc.png",
			"BUF": "/logo/buf.png",
		},
	}

	groups := buildLiveGames(legs, games, media, legViewByID, legProgs)
	require.Len(t, groups, 6)

	assert.Equal(t, "g-live-early", groups[0].GameID)
	assert.Equal(t, "LIVE", groups[0].Status)
	assert.Equal(t, "28 - 24", groups[0].ScoreLabel)

	assert.Equal(t, "g-live-late", groups[1].GameID)
	assert.Equal(t, "/logo/kc.png", groups[1].AwayLogo)
	assert.Equal(t, "/logo/buf.png", groups[1].HomeLogo)
	assert.Equal(t, "Q3 8:42", groups[1].ClockLabel)
	assert.Equal(t, "KC · 2nd & 7 at BUF 34", groups[1].Situation)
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
	assert.Empty(t, groups[4].Situation)

	assert.Empty(t, groups[5].GameID)
	assert.Equal(t, "UNLINKED", groups[5].Status)
	assert.Equal(t, "Other legs", groups[5].Matchup)
}

func TestSlipPageDataLiveModeAndUpdatedStamp(t *testing.T) {
	t.Parallel()

	store, _ := dbtest.OpenStore(t)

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

	legProgs := map[int64]progress.LegProgress{
		1: {State: progress.StateLive},
		2: {State: progress.StateLive},
		3: {State: progress.StateCashed},
	}

	groups := buildLiveGames(legs, games, legMediaIndex{}, legViewByID, legProgs)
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
	assert.Equal(t, "helps", groups[1].NotablePlays[0].Sentiment)
	assert.Equal(t, "Helps parlay", groups[1].NotablePlays[0].SentimentLabel)
	assert.Equal(t, "bg-positive", groups[1].NotablePlays[0].DotClass)
	assert.Equal(t, "font-medium text-positive-ink", groups[1].NotablePlays[0].TextClass)
	require.Len(t, groups[1].NotablePlays[0].Impacts, 1)
	assert.Equal(t, "helps", groups[1].NotablePlays[0].Impacts[0].Sentiment)
	assert.Equal(t, "p1", groups[1].NotablePlays[1].ID)

	assert.Equal(t, "g-ot-final", groups[2].GameID)
	assert.Equal(t, base.Add(-4*time.Hour).UTC().Format(time.RFC3339), groups[2].KickoffISO)
	require.Len(t, groups[2].Quarters, 5)
	assert.Equal(t, GameQuarterView{Label: "OT", FillPct: 100}, groups[2].Quarters[4])
}

func TestSlipPageDataEarlyBustLiveMode(t *testing.T) {
	t.Parallel()

	store, _ := dbtest.OpenStore(t)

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

func TestGameNotablePlaysSentimentAndImpacts(t *testing.T) {
	t.Parallel()

	box := espn.BoxScore{
		Plays: []espn.Play{
			{
				ID:          "p-mixed",
				Period:      1,
				Clock:       "10:00",
				Text:        "J.Allen 15 yd pass TD",
				TeamAbbrev:  "BUF",
				Yards:       15,
				ScoringPlay: true,
			},
			{
				ID:          "p-hurts",
				Period:      2,
				Clock:       "08:00",
				Text:        "T.Tagovailoa 12 yd pass TD",
				TeamAbbrev:  "MIA",
				Yards:       12,
				ScoringPlay: true,
			},
			{
				ID:         "p-helps",
				Period:     3,
				Clock:      "05:00",
				Text:       "T.Tagovailoa pass intercepted by M.Milano",
				TeamAbbrev: "MIA",
				Turnover:   true,
			},
			{
				ID:         "p-neutral",
				Period:     4,
				Clock:      "02:00",
				Text:       "BUF timeout / spike for 0 yds",
				TeamAbbrev: "",
				Yards:      0,
			},
		},
	}
	boxJSON, err := json.Marshal(box)
	require.NoError(t, err)

	g := db.Game{
		ID:           "g1",
		AwayTeam:     "MIA",
		HomeTeam:     "BUF",
		Status:       db.GameLive,
		BoxScoreJSON: new(string(boxJSON)),
	}
	legs := []db.Leg{
		{ID: 1, GameID: new("g1"), MarketType: "SPREAD", Team: new("BUF"), Selection: "BUF -3.5"},
		{ID: 2, GameID: new("g1"), MarketType: "TOTAL", Side: new("UNDER"), Selection: "Under 48.5"},
	}

	got := notablePlayViews(progress.NotablePlaysForGame(g, legs))
	require.Len(t, got, 3)

	// Most recent first: p-helps (Q3), p-hurts (Q2), p-mixed (Q1).
	// Wait: p-helps is MIA turnover: helps BUF -3.5 AND helps Under 48.5 -> helps.
	assert.Equal(t, "p-helps", got[0].ID)
	assert.Equal(t, "helps", got[0].Sentiment)
	assert.Equal(t, "Helps parlay", got[0].SentimentLabel)
	assert.Equal(t, "bg-positive", got[0].DotClass)
	assert.Equal(t, "font-medium text-positive-ink", got[0].TextClass)
	assert.Equal(t, "bg-positive-soft text-positive-ink", got[0].SentimentBadgeClass)
	require.Len(t, got[0].Impacts, 2)

	// p-hurts is MIA TD: hurts BUF -3.5 AND hurts Under 48.5 -> hurts.
	assert.Equal(t, "p-hurts", got[1].ID)
	assert.Equal(t, "hurts", got[1].Sentiment)
	assert.Equal(t, "Hurts parlay", got[1].SentimentLabel)
	assert.Equal(t, "bg-danger", got[1].DotClass)
	assert.Equal(t, "font-medium text-danger-ink", got[1].TextClass)
	assert.Equal(t, "bg-danger-soft text-danger-ink", got[1].SentimentBadgeClass)

	// p-mixed is BUF TD: helps BUF -3.5, hurts Under 48.5 -> mixed.
	assert.Equal(t, "p-mixed", got[2].ID)
	assert.Equal(t, "mixed", got[2].Sentiment)
	assert.Equal(t, "Mixed impact", got[2].SentimentLabel)
	assert.Equal(t, "bg-warning", got[2].DotClass)
	assert.Equal(t, "font-medium text-warning-ink", got[2].TextClass)
	assert.Equal(t, "bg-warning-soft text-warning-ink", got[2].SentimentBadgeClass)
	require.Len(t, got[2].Impacts, 2)
	assert.Equal(t, "helps", got[2].Impacts[0].Sentiment)
	assert.Equal(t, "bg-positive", got[2].Impacts[0].DotClass)
	assert.Equal(t, "bg-positive-soft text-positive-ink", got[2].Impacts[0].BadgeClass)
	assert.Equal(t, "hurts", got[2].Impacts[1].Sentiment)
	assert.Equal(t, "bg-danger", got[2].Impacts[1].DotClass)
	assert.Equal(t, "bg-danger-soft text-danger-ink", got[2].Impacts[1].BadgeClass)

	// Neutral sentiment style check (e.g., team-dependent play with empty TeamAbbrev).
	neutralBox := espn.BoxScore{
		Plays: []espn.Play{
			{ID: "p-ambig", Period: 1, Clock: "12:00", Text: "Scoring play", ScoringPlay: true, TeamAbbrev: ""},
		},
	}
	neutralJSON, err := json.Marshal(neutralBox)
	require.NoError(t, err)
	g.BoxScoreJSON = new(string(neutralJSON))
	neutralGot := notablePlayViews(progress.NotablePlaysForGame(
		g,
		[]db.Leg{{ID: 1, GameID: new("g1"), MarketType: "ML", Team: new("BUF"), Selection: "BUF ML"}},
	))
	require.Len(t, neutralGot, 1)
	assert.Equal(t, "neutral", neutralGot[0].Sentiment)
	assert.Equal(t, "Notable play", neutralGot[0].SentimentLabel)
	assert.Equal(t, "bg-ink-muted", neutralGot[0].DotClass)
	assert.Equal(t, "text-ink-muted", neutralGot[0].TextClass)
	assert.Equal(t, "bg-surface-2 text-ink-muted", neutralGot[0].SentimentBadgeClass)
}

var unitTestRenderer = sync.OnceValues(func() (*Renderer, error) {
	return NewRenderer(assets.Templates, false)
})

func newPartialEquivalenceHandler(
	t *testing.T,
	now time.Time,
) (*slipHandlers, http.Handler, *db.Store, *sql.DB, db.User, db.Group, db.Week, db.Slip) {
	t.Helper()

	store, rawDB := dbtest.OpenStore(t)
	ctx := t.Context()
	user, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, user.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(ctx, 2026, 2, 6)
	require.NoError(t, err)
	slip, err := store.CreateSlip(
		ctx,
		group.ID,
		week.ID,
		nil,
		"Main",
		db.SlateScopeFullWeek,
		2,
		[]int64{user.ID},
	)
	require.NoError(t, err)

	renderer, err := unitTestRenderer()
	require.NoError(t, err)

	nowFn := func() time.Time { return now }
	h := &slipHandlers{deps: Dependencies{
		Logger:      zerolog.Nop(),
		Renderer:    renderer,
		Store:       store,
		Board:       board.NewLoader(store),
		Slips:       slips.New(store, &live.Hub{}, nowFn),
		ReplayCache: replay.NewCache(),
		UserFrom: func(context.Context) (db.User, bool) {
			return user, true
		},
		GroupFrom: func(context.Context) (db.Group, bool) {
			return group, true
		},
		GroupsFrom: func(context.Context) []GroupOption {
			return []GroupOption{{ID: group.ID, Name: group.Name, Current: true}}
		},
		Now: nowFn,
	}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /slips/{id}/activity", h.activity)
	mux.HandleFunc("GET /slips/{id}/share-card", h.shareCard)

	return h, mux, store, rawDB, user, group, week, slip
}

func TestActivityPartialEquivalenceAndNoOddsQuery(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 18, 15, 0, 0, 0, time.UTC)
	h, mux, store, rawDB, user, _, week, slip := newPartialEquivalenceHandler(t, now)
	ctx := t.Context()

	game := db.Game{
		ID:       "2026-w6-buf-mia-activity",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	}
	_, err := store.UpsertGame(ctx, game)
	require.NoError(t, err)
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{GameID: game.ID, Book: "fanduel", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -150, FetchedAt: now},
		{GameID: game.ID, Book: "fanduel", MarketType: "ML", Team: "MIA", Side: "TEAM", Price: 130, FetchedAt: now},
	})
	require.NoError(t, err)
	_, err = store.AddActivity(ctx, slip.ID, &user.ID, "Ada joined the slip")
	require.NoError(t, err)
	_, err = store.AddActivity(ctx, slip.ID, &user.ID, "Ada picked BUF ML")
	require.NoError(t, err)

	fullPage, err := h.slipPageData(ctx, slip)
	require.NoError(t, err)
	expectedRec := httptest.NewRecorder()
	h.renderPartial(expectedRec, "slip-activity", fullPage)
	require.Equal(t, http.StatusOK, expectedRec.Code)

	actualRec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d/activity", slip.ID), nil)
	mux.ServeHTTP(actualRec, req)
	require.Equal(t, http.StatusOK, actualRec.Code)
	assert.Equal(t, expectedRec.Body.String(), actualRec.Body.String())
	assert.Contains(t, actualRec.Body.String(), "Ada picked BUF ML")

	// Drop the odds table to prove activity never calls OddsForWeek or touches odds.
	_, err = rawDB.ExecContext(ctx, "DROP TABLE odds")
	require.NoError(t, err)

	noOddsRec := httptest.NewRecorder()
	noOddsReq := httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d/activity", slip.ID), nil)
	mux.ServeHTTP(noOddsRec, noOddsReq)
	require.Equal(t, http.StatusOK, noOddsRec.Code)
	assert.Equal(t, expectedRec.Body.String(), noOddsRec.Body.String())
}

func TestShareCardPartialEquivalence(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 18, 15, 0, 0, 0, time.UTC)
	h, mux, store, _, user, group, week, slip := newPartialEquivalenceHandler(t, now)
	ctx := t.Context()

	game := db.Game{
		ID:       "2026-w6-buf-mia-share",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	}
	_, err := store.UpsertGame(ctx, game)
	require.NoError(t, err)
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{GameID: game.ID, Book: "fanduel", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -150, FetchedAt: now},
		{GameID: game.ID, Book: "fanduel", MarketType: "ML", Team: "MIA", Side: "TEAM", Price: 130, FetchedAt: now},
		{GameID: game.ID, Book: "pinnacle", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -140, FetchedAt: now},
		{GameID: game.ID, Book: "pinnacle", MarketType: "ML", Team: "MIA", Side: "TEAM", Price: 125, FetchedAt: now},
	})
	require.NoError(t, err)

	leg, err := store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -150,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegVote(ctx, leg.ID, user.ID, 1, now))
	_, err = store.AddActivity(ctx, slip.ID, &user.ID, "Ada picked BUF ML")
	require.NoError(t, err)
	_, err = store.CreateSlip(ctx, group.ID, week.ID, nil, "Side Slip", db.SlateScopeFullWeek, 1, []int64{user.ID})
	require.NoError(t, err)

	assertMatchesFullPage := func(label string, currentSlip db.Slip) {
		t.Helper()
		fullPage, fullErr := h.slipPageData(ctx, currentSlip)
		require.NoError(t, fullErr, label)

		expectedRec := httptest.NewRecorder()
		h.renderPartial(expectedRec, "slip-share-card", fullPage)
		require.Equal(t, http.StatusOK, expectedRec.Code, label)

		actualRec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(
			ctx,
			http.MethodGet,
			fmt.Sprintf("/slips/%d/share-card", currentSlip.ID),
			nil,
		)
		mux.ServeHTTP(actualRec, req)
		require.Equal(t, http.StatusOK, actualRec.Code, label)
		assert.Equal(t, expectedRec.Body.String(), actualRec.Body.String(), label)
	}

	assertMatchesFullPage("open slip", slip)

	require.NoError(t, store.SetSlipStatus(ctx, slip.ID, db.SlipLocked))
	slip.Status = db.SlipLocked
	assertMatchesFullPage("locked slip", slip)

	require.NoError(t, store.SetSlipGrade(ctx, slip.ID, parlay.Won, db.SlipGraded))
	slip.Status = db.SlipGraded
	slip.Result = parlay.Won
	assertMatchesFullPage("graded slip", slip)
}

func TestPickBoardCacheReuseInvalidationAndMineOverlay(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 18, 15, 0, 0, 0, time.UTC)
	store, _ := dbtest.OpenStore(t)
	ctx := t.Context()

	dk := "draftkings"
	userA, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "google-ada", "")
	require.NoError(t, err)
	userA, err = store.SetUserHomeBook(ctx, userA.ID, &dk)
	require.NoError(t, err)

	userB, err := store.CreateUserWithIdentity(ctx, "Bob", "bob@example.com", "google-bob", "")
	require.NoError(t, err)
	userB, err = store.SetUserHomeBook(ctx, userB.ID, &dk)
	require.NoError(t, err)

	group, err := store.Create(ctx, userA.ID, "Sunday Parlay Club")
	require.NoError(t, err)
	_, err = store.JoinByToken(ctx, userB.ID, group.InviteToken)
	require.NoError(t, err)

	week, err := store.UpsertWeek(ctx, 2026, 2, 6)
	require.NoError(t, err)
	slip, err := store.CreateSlip(
		ctx,
		group.ID,
		week.ID,
		nil,
		"Main",
		db.SlateScopeFullWeek,
		2,
		[]int64{userA.ID, userB.ID},
	)
	require.NoError(t, err)

	game := db.Game{
		ID:       "2026-w6-buf-mia-cache",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	}
	_, err = store.UpsertGame(ctx, game)
	require.NoError(t, err)
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{GameID: game.ID, Book: "draftkings", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -150, FetchedAt: now},
		{GameID: game.ID, Book: "fanduel", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -145, FetchedAt: now},
		{GameID: game.ID, Book: "draftkings", MarketType: "ML", Team: "MIA", Side: "TEAM", Price: 130, FetchedAt: now},
		{GameID: game.ID, Book: "fanduel", MarketType: "ML", Team: "MIA", Side: "TEAM", Price: 125, FetchedAt: now},
	})
	require.NoError(t, err)

	renderer, err := unitTestRenderer()
	require.NoError(t, err)

	var currentUser atomic.Value
	currentUser.Store(userA)
	nowFn := func() time.Time { return now }
	h := &slipHandlers{deps: Dependencies{
		Logger:      zerolog.Nop(),
		Renderer:    renderer,
		Store:       store,
		Board:       board.NewLoader(store),
		Slips:       slips.New(store, &live.Hub{}, nowFn),
		ReplayCache: replay.NewCache(),
		UserFrom: func(context.Context) (db.User, bool) {
			return currentUser.Load().(db.User), true
		},
		GroupFrom: func(context.Context) (db.Group, bool) {
			return group, true
		},
		GroupsFrom: func(context.Context) []GroupOption {
			return []GroupOption{{ID: group.ID, Name: group.Name, Current: true}}
		},
		Now: nowFn,
	}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /slips/{id}/pick/results", h.pickResults)

	q := board.Query{GameID: game.ID, Now: now}

	// 1. Initial pickPageData misses cache and builds base board.
	page1, err := h.pickPageData(ctx, slip, q, false)
	require.NoError(t, err)
	hits, misses := h.deps.Board.CacheStats()
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, uint64(0), hits)
	assert.Equal(t, 0, page1.Dock.Picked)

	// 2. pickSlateData reuses cached base board.
	_, err = h.pickSlateData(ctx, slip, q)
	require.NoError(t, err)
	hits, misses = h.deps.Board.CacheStats()
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, uint64(1), hits)

	// 3. pickResults reuses cached base board.
	resRec := httptest.NewRecorder()
	resReq := httptest.NewRequestWithContext(
		ctx,
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/results?game=%s", slip.ID, game.ID),
		nil,
	)
	mux.ServeHTTP(resRec, resReq)
	require.Equal(t, http.StatusOK, resRec.Code, resRec.Body.String())
	hits, misses = h.deps.Board.CacheStats()
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, uint64(2), hits)
	assert.NotContains(t, resRec.Body.String(), "Picked")

	// 4. Adding a leg for User A reflects immediately in pickPageData and pickResults without a cache miss.
	leg, err := store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     userA.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Selection:  "BUF ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -150,
	})
	require.NoError(t, err)

	pageWithLeg, err := h.pickPageData(ctx, slip, q, false)
	require.NoError(t, err)
	hits, misses = h.deps.Board.CacheStats()
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, uint64(3), hits)
	assert.Equal(t, 1, pageWithLeg.Dock.Picked)
	require.NotNil(t, pageWithLeg.Body.Detail)
	var foundPicked bool
	for _, sec := range pageWithLeg.Body.Detail.Sections {
		for _, opt := range sec.Options {
			if opt.Team == "BUF" && opt.PickID == leg.ID {
				foundPicked = true
			}
		}
		for _, lg := range sec.Lines {
			for _, opt := range lg.Options {
				if opt.Team == "BUF" && opt.PickID == leg.ID {
					foundPicked = true
				}
			}
		}
	}
	assert.True(t, foundPicked, "added leg must be overlaid as picked on cached board rows")

	// 4b. pickDockData reuses the cached base board when the viewer has legs.
	dockWithLeg, err := h.pickDockData(ctx, slip)
	require.NoError(t, err)
	hits, misses = h.deps.Board.CacheStats()
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, uint64(4), hits)
	assert.Equal(t, 1, dockWithLeg.Picked)

	// 5. User B shares the same (weekID, homeBook, oddsVersion) base board without seeing User A's pick.
	currentUser.Store(userB)
	pageUserB, err := h.pickPageData(ctx, slip, q, false)
	require.NoError(t, err)
	hits, misses = h.deps.Board.CacheStats()
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, uint64(5), hits)
	assert.Equal(t, 0, pageUserB.Dock.Picked)

	// 6. Deleting User A's leg reflects immediately without a cache miss.
	currentUser.Store(userA)
	require.NoError(t, store.DeleteLeg(ctx, leg.ID))
	pageAfterDelete, err := h.pickPageData(ctx, slip, q, false)
	require.NoError(t, err)
	hits, misses = h.deps.Board.CacheStats()
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, uint64(6), hits)
	assert.Equal(t, 0, pageAfterDelete.Dock.Picked)

	// 7. UpsertOdds bumps OddsVersion and invalidates the cached base board.
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{GameID: game.ID, Book: "draftkings", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -160, FetchedAt: now},
	})
	require.NoError(t, err)
	pageAfterOdds, err := h.pickPageData(ctx, slip, q, false)
	require.NoError(t, err)
	hits, misses = h.deps.Board.CacheStats()
	assert.Equal(t, uint64(2), misses)
	assert.Equal(t, uint64(6), hits)
	require.NotNil(t, pageAfterOdds.Body.Detail)
	var updatedOdds int
	for _, sec := range pageAfterOdds.Body.Detail.Sections {
		for _, opt := range sec.Options {
			if opt.Team == "BUF" {
				updatedOdds = opt.Odds
			}
		}
		for _, lg := range sec.Lines {
			for _, opt := range lg.Options {
				if opt.Team == "BUF" {
					updatedOdds = opt.Odds
				}
			}
		}
	}
	assert.Equal(t, -160, updatedOdds)
}

func TestBuildLockedGamesSortingAndOtherLegs(t *testing.T) {
	t.Parallel()

	t1 := time.Date(2026, 9, 13, 17, 0, 0, 0, time.UTC)  // 1:00 PM ET
	t2 := time.Date(2026, 9, 13, 20, 25, 0, 0, time.UTC) // 4:25 PM ET
	t3 := time.Date(2026, 9, 14, 0, 20, 0, 0, time.UTC)  // SNF

	games := []db.Game{
		{ID: "g-snf", AwayTeam: "KC", HomeTeam: "BAL", Kickoff: t3, Status: db.GameScheduled},
		{ID: "g-early", AwayTeam: "IND", HomeTeam: "PHI", Kickoff: t1, Status: db.GameScheduled},
		{ID: "g-late", AwayTeam: "BUF", HomeTeam: "MIA", Kickoff: t2, Status: db.GameScheduled},
	}
	media := legMediaIndex{
		teamLogos: map[string]string{
			"IND": "/logos/ind.png",
			"PHI": "/logos/phi.png",
		},
	}

	legs := []db.Leg{
		{ID: 1, GameID: nil, MarketType: "OTHER", Selection: "Custom prop"},
		{ID: 2, GameID: new("g-snf"), MarketType: "SPREAD", Selection: "KC -2.5"},
		{ID: 3, GameID: new("g-early"), MarketType: "PASS_YDS", Selection: "Jalen Hurts Over 245.5"},
		{ID: 4, GameID: new("g-early"), MarketType: "TOTAL", Selection: "Over 47.5"},
		{ID: 5, GameID: new("g-late"), MarketType: "ML", Selection: "BUF ML"},
	}
	legViewsByID := map[int64]LegView{
		1: {ID: 1, Selection: "Custom prop", OwnerFirstName: firstName("Adam Hamrick")},
		2: {ID: 2, Selection: "KC -2.5", OwnerFirstName: firstName("Sam")},
		3: {ID: 3, Selection: "Jalen Hurts Over 245.5", OwnerFirstName: firstName("Kai Lee")},
		4: {ID: 4, Selection: "Over 47.5", OwnerFirstName: firstName("Ada")},
		5: {ID: 5, Selection: "BUF ML", OwnerFirstName: firstName("Noa")},
	}

	groups := buildLockedGames(legs, games, media, legViewsByID)
	require.Len(t, groups, 4)

	assert.Equal(t, "g-early", groups[0].GameID)
	assert.Equal(t, "IND @ PHI", groups[0].Matchup)
	assert.Equal(t, "/logos/ind.png", groups[0].AwayLogo)
	assert.Equal(t, "/logos/phi.png", groups[0].HomeLogo)
	assert.Equal(t, t1.UTC().Format(time.RFC3339), groups[0].KickoffISO)
	// TOTAL (ID 4) sorts ahead of PASS_YDS (ID 3) within the same game.
	require.Len(t, groups[0].Legs, 2)
	assert.Equal(t, int64(4), groups[0].Legs[0].ID)
	assert.Equal(t, int64(3), groups[0].Legs[1].ID)

	assert.Equal(t, "g-late", groups[1].GameID)
	assert.Equal(t, "BUF @ MIA", groups[1].Matchup)

	assert.Equal(t, "g-snf", groups[2].GameID)
	assert.Equal(t, "KC @ BAL", groups[2].Matchup)

	assert.Empty(t, groups[3].GameID)
	assert.Equal(t, "Other legs", groups[3].Matchup)
	require.Len(t, groups[3].Legs, 1)
	assert.Equal(t, "Adam", groups[3].Legs[0].OwnerFirstName)
}

func TestMergeExportDriftsAndAttach(t *testing.T) {
	t.Parallel()

	plans := []export.BookPlan{
		{
			Book: export.DraftKings,
			Linked: []export.LegLink{
				{
					Leg:       export.Leg{Leg: db.Leg{ID: 1, MarketType: "PASS_YDS", Line: new(70.5)}},
					Line:      new(73.5),
					LineMoved: true,
				},
				{
					Leg:       export.Leg{Leg: db.Leg{ID: 2, MarketType: "TOTAL", Line: new(42.5)}},
					Line:      new(41.5),
					LineMoved: true,
				},
				{
					Leg:       export.Leg{Leg: db.Leg{ID: 3, MarketType: "TOTAL", Line: new(44.5)}},
					Line:      new(43.5),
					LineMoved: true,
				},
			},
			Manual: []export.ManualLeg{
				{
					Leg:    export.Leg{Leg: db.Leg{ID: 4, MarketType: "SPREAD", Line: new(-3.5)}},
					Reason: export.ReasonLineMoved,
					Line:   new(-3.0),
				},
			},
		},
		{
			Book: export.FanDuel,
			Linked: []export.LegLink{
				{
					Leg:       export.Leg{Leg: db.Leg{ID: 2, MarketType: "TOTAL", Line: new(42.5)}},
					Line:      new(41.5),
					LineMoved: true,
				},
				{
					Leg:       export.Leg{Leg: db.Leg{ID: 3, MarketType: "TOTAL", Line: new(44.5)}},
					Line:      new(42.5),
					LineMoved: true,
				},
			},
		},
	}

	drifts := mergeExportDrifts(plans)
	require.Len(t, drifts, 4)

	assert.Equal(t, LegDriftView{
		Direction: "up",
		Arrow:     "↑",
		Label:     "DK ↑ 73.5",
		Title:     "DraftKings moved up to 73.5",
	}, drifts[1])

	assert.Equal(t, LegDriftView{
		Direction: "down",
		Arrow:     "↓",
		Label:     "FD & DK ↓ 41.5",
		Title:     "FanDuel & DraftKings moved down to 41.5",
	}, drifts[2])

	assert.Equal(t, LegDriftView{
		Direction: "down",
		Arrow:     "↓",
		Label:     "FD ↓ 42.5 · DK ↓ 43.5",
		Title:     "FanDuel moved down to 42.5; DraftKings moved down to 43.5",
	}, drifts[3])

	assert.Equal(t, LegDriftView{
		Direction: "up",
		Arrow:     "↑",
		Label:     "DK ↑ -3",
		Title:     "DraftKings moved up to -3",
	}, drifts[4])

	persisted := buildLegDrift(db.Leg{
		ID:           10,
		MarketType:   "TOTAL",
		Line:         new(41.5),
		OriginalLine: new(42.5),
	})
	require.NotNil(t, persisted)
	assert.Equal(t, "down", persisted.Direction)
	assert.Equal(t, "↓ 42.5", persisted.Label)

	slip := &SlipView{
		LockedGames: []LockedGameGroup{
			{
				GameID: "g1",
				Legs: []LegView{
					{ID: 1},
					{ID: 10, Drift: persisted},
				},
			},
		},
	}
	attachExportDrifts(slip, drifts)
	require.NotNil(t, slip.LockedGames[0].Legs[0].Drift)
	assert.Equal(t, "DK ↑ 73.5", slip.LockedGames[0].Legs[0].Drift.Label)
	require.NotNil(t, slip.LockedGames[0].Legs[1].Drift)
	assert.Equal(t, "↓ 42.5", slip.LockedGames[0].Legs[1].Drift.Label)
}

func TestSlipAndExportWarmOddsCache(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 18, 15, 0, 0, 0, time.UTC)
	h, _, store, rawDB, user, _, week, slip := newPartialEquivalenceHandler(t, now)
	ctx := t.Context()

	game1 := db.Game{
		ID:       "2026-w6-buf-mia-cache",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	}
	game2 := db.Game{
		ID:       "2026-w6-kc-lac-cache",
		WeekID:   week.ID,
		HomeTeam: "KC",
		AwayTeam: "LAC",
		Kickoff:  now.Add(3 * time.Hour),
		Status:   db.GameScheduled,
	}
	_, err := store.UpsertGame(ctx, game1)
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, game2)
	require.NoError(t, err)

	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     game1.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -110,
			Link:       new("https://sportsbook.fanduel.com/addToBetslip?marketId=1&selectionId=fd-buf"),
			Sid:        new("fd-buf"),
			FetchedAt:  now,
		},
		{
			GameID:     game1.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-2.5),
			Price:      -115,
			Link:       new("https://sportsbook.draftkings.com/?outcomes=dk-buf"),
			Sid:        new("dk-buf"),
			FetchedAt:  now,
		},
		{
			GameID:     game2.ID,
			Book:       "fanduel",
			MarketType: "ML",
			Team:       "KC",
			Side:       "TEAM",
			Price:      -150,
			Link:       new("https://sportsbook.fanduel.com/addToBetslip?marketId=2&selectionId=fd-kc"),
			Sid:        new("fd-kc"),
			FetchedAt:  now,
		},
		{
			GameID:     game2.ID,
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "KC",
			Side:       "TEAM",
			Price:      -140,
			Link:       new("https://sportsbook.draftkings.com/?outcomes=dk-kc"),
			Sid:        new("dk-kc"),
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	_, err = store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     user.ID,
		GameID:     &game1.ID,
		MarketType: "SPREAD",
		Team:       new("BUF"),
		Selection:  "BUF -3.5",
		Side:       new("TEAM"),
		Line:       new(-3.5),
		Odds:       -110,
	})
	require.NoError(t, err)
	_, err = store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     user.ID,
		GameID:     &game2.ID,
		MarketType: "ML",
		Team:       new("KC"),
		Selection:  "KC ML",
		Side:       new("TEAM"),
		Odds:       -150,
	})
	require.NoError(t, err)

	games, err := store.GamesForWeek(ctx, week.ID)
	require.NoError(t, err)
	legs, err := store.LegsForSlip(ctx, slip.ID)
	require.NoError(t, err)

	// Warm the board cache (slipSplitLinesForLegs) and per-week odds cache
	// (prefillWagerOdds, exportView) and capture baseline results before dropping odds.
	wantSplit, err := h.slipSplitLinesForLegs(ctx, slip.WeekID, games, games, legs, user.ID, "fanduel", now)
	require.NoError(t, err)
	require.NotEmpty(t, wantSplit)

	wantOdds, err := h.prefillWagerOdds(ctx, slip.WeekID, legs, "DraftKings")
	require.NoError(t, err)
	require.NotEmpty(t, wantOdds)

	require.NoError(t, store.SetSlipStatus(ctx, slip.ID, db.SlipLocked))
	lockedSlip, err := store.SlipByID(ctx, slip.ID)
	require.NoError(t, err)
	wantExport, err := h.exportView(ctx, lockedSlip)
	require.NoError(t, err)
	require.NotEmpty(t, wantExport.Books)

	// Drop the odds table to prove all three paths read from their warm caches.
	_, err = rawDB.ExecContext(ctx, "DROP TABLE odds")
	require.NoError(t, err)

	gotSplit, err := h.slipSplitLinesForLegs(ctx, slip.WeekID, games, games, legs, user.ID, "fanduel", now)
	require.NoError(t, err)
	assert.Equal(t, wantSplit, gotSplit)

	gotOdds, err := h.prefillWagerOdds(ctx, slip.WeekID, legs, "DraftKings")
	require.NoError(t, err)
	assert.Equal(t, wantOdds, gotOdds)

	gotExport, err := h.exportView(ctx, lockedSlip)
	require.NoError(t, err)
	assert.Equal(t, wantExport, gotExport)
}

func TestSlipViewsReusePickBoardCacheWithoutExtraOddsReads(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 18, 15, 0, 0, 0, time.UTC)
	h, _, store, rawDB, user, _, week, slip := newPartialEquivalenceHandler(t, now)
	ctx := t.Context()

	dk := "draftkings"
	user, err := store.SetUserHomeBook(ctx, user.ID, &dk)
	require.NoError(t, err)
	h.deps.UserFrom = func(context.Context) (db.User, bool) {
		return user, true
	}

	game1 := db.Game{
		ID:       "2026-w6-buf-mia-shared",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	}
	game2 := db.Game{
		ID:       "2026-w6-kc-lac-shared",
		WeekID:   week.ID,
		HomeTeam: "KC",
		AwayTeam: "LAC",
		Kickoff:  now.Add(3 * time.Hour),
		Status:   db.GameScheduled,
	}
	_, err = store.UpsertGame(ctx, game1)
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, game2)
	require.NoError(t, err)
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     game1.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-2.5),
			Price:      -115,
			FetchedAt:  now,
		},
		{
			GameID:     game1.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{GameID: game2.ID, Book: "draftkings", MarketType: "ML", Team: "KC", Side: "TEAM", Price: -140, FetchedAt: now},
		{GameID: game2.ID, Book: "fanduel", MarketType: "ML", Team: "KC", Side: "TEAM", Price: -150, FetchedAt: now},
	})
	require.NoError(t, err)

	_, err = store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     user.ID,
		GameID:     &game1.ID,
		MarketType: "SPREAD",
		Team:       new("BUF"),
		Selection:  "BUF -2.5",
		Side:       new("TEAM"),
		Line:       new(-2.5),
		Odds:       -115,
	})
	require.NoError(t, err)

	allGames, err := store.GamesForWeek(ctx, week.ID)
	require.NoError(t, err)
	legs, err := store.LegsForSlip(ctx, slip.ID)
	require.NoError(t, err)

	// 1. Pick Board warms the shared week board cache once.
	_, err = h.pickPageData(ctx, slip, board.Query{Now: now}, false)
	require.NoError(t, err)
	hits, misses := h.deps.Board.CacheStats()
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, uint64(0), hits)

	// 2. Drop odds to prove subsequent Slip board loads do not execute OddsForWeek.
	_, err = rawDB.ExecContext(ctx, "DROP TABLE odds")
	require.NoError(t, err)

	rows, err := h.slipBoardRows(ctx, slip, allGames, allGames, legs, true, user.ID, dk, now)
	require.NoError(t, err)
	require.NotEmpty(t, rows)
	hits, misses = h.deps.Board.CacheStats()
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, uint64(1), hits)

	splitLines, err := h.slipSplitLinesForLegs(ctx, slip.WeekID, allGames, allGames, legs, user.ID, dk, now)
	require.NoError(t, err)
	require.NotEmpty(t, splitLines)
	hits, misses = h.deps.Board.CacheStats()
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, uint64(2), hits)
}

func TestSlipRoutesRecordDBTiming(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 18, 15, 0, 0, 0, time.UTC)
	h, _, store, _, user, _, week, slip := newPartialEquivalenceHandler(t, now)
	ctx := t.Context()

	game := db.Game{
		ID:       "2026-w6-buf-mia-timing",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	}
	_, err := store.UpsertGame(ctx, game)
	require.NoError(t, err)
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "ML",
			Team:       "BUF",
			Side:       "TEAM",
			Price:      -150,
			Link:       new("https://sportsbook.fanduel.com/addToBetslip?marketId=1&selectionId=fd-buf"),
			Sid:        new("fd-buf"),
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "ML",
			Team:       "BUF",
			Side:       "TEAM",
			Price:      -145,
			Link:       new("https://sportsbook.draftkings.com/?outcomes=dk-buf"),
			Sid:        new("dk-buf"),
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)
	_, err = store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     user.ID,
		GameID:     &game.ID,
		MarketType: "ML",
		Team:       new("BUF"),
		Selection:  "BUF ML",
		Side:       new("TEAM"),
		Odds:       -150,
	})
	require.NoError(t, err)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /slips/{id}", h.slipPage)
	mux.HandleFunc("GET /slips/{id}/panel", h.panel)
	mux.HandleFunc("GET /slips/{id}/highlights", h.highlights)
	mux.HandleFunc("GET /slips/{id}/pick/dock", h.pickDock)
	mux.HandleFunc("GET /slips/{id}/share-card", h.shareCard)
	mux.HandleFunc("GET /slips/{id}/export", h.export)

	assertRouteTiming := func(label, target string) {
		t.Helper()
		reqCtx, timings := WithPhaseTimings(ctx)
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
		start := time.Now()
		mux.ServeHTTP(rec, req)
		elapsed := time.Since(start)
		require.Equal(t, http.StatusOK, rec.Code, "%s: %s", label, rec.Body.String())
		assert.Greater(t, timings.DB(), time.Duration(0), "%s should record db_ms > 0", label)
		assert.Greater(t, timings.Render(), time.Duration(0), "%s should record render_ms > 0", label)
		assert.LessOrEqual(t, timings.DB(), elapsed, "%s db_ms should not exceed total request time", label)
	}

	assertRouteTiming("open slip page", fmt.Sprintf("/slips/%d", slip.ID))
	assertRouteTiming("open slip panel", fmt.Sprintf("/slips/%d/panel", slip.ID))
	assertRouteTiming("open slip highlights", fmt.Sprintf("/slips/%d/highlights", slip.ID))
	assertRouteTiming("open slip pick dock", fmt.Sprintf("/slips/%d/pick/dock", slip.ID))
	assertRouteTiming("open slip share-card", fmt.Sprintf("/slips/%d/share-card", slip.ID))

	require.NoError(t, store.SetSlipStatus(ctx, slip.ID, db.SlipLocked))
	assertRouteTiming("locked slip export", fmt.Sprintf("/slips/%d/export", slip.ID))
	assertRouteTiming("locked slip page", fmt.Sprintf("/slips/%d", slip.ID))
	assertRouteTiming("locked slip panel", fmt.Sprintf("/slips/%d/panel", slip.ID))
}

func TestSlipPageDataUsesDeViggedFairProbForLiveCards(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)
	now := time.Date(2026, 11, 8, 18, 25, 0, 0, time.UTC)

	ada, err := store.CreateUserWithIdentity(ctx, "Ada Lovelace", "ada@example.com", "ada-sub", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, ada.ID, "Sunday Crew")
	require.NoError(t, err)
	week, err := store.UpsertWeek(ctx, 2026, 2, 10)
	require.NoError(t, err)

	game := db.Game{
		ID:        "2026-w10-buf-kc-fair",
		WeekID:    week.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "KC",
		Kickoff:   now.Add(-25 * time.Minute),
		Status:    db.GameLive,
		HomeScore: new(14),
		AwayScore: new(7),
		Period:    new(2),
		Clock:     new("8:00"),
	}
	_, err = store.UpsertGame(ctx, game)
	require.NoError(t, err)

	// Pinnacle spread de-vigs to ~57% vs leg's -110 implied 52.4%.
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     game.ID,
			Book:       "pinnacle",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -145,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "pinnacle",
			MarketType: "SPREAD",
			Team:       "KC",
			Side:       "TEAM",
			Line:       new(3.5),
			Price:      125,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	slip, err := store.CreateSlip(
		ctx,
		group.ID,
		week.ID,
		nil,
		"Fair Ref Slip",
		db.SlateScopeSundayMain,
		1,
		[]int64{ada.ID},
	)
	require.NoError(t, err)
	require.NoError(t, store.SetSlipStatus(ctx, slip.ID, db.SlipLocked))
	loaded, err := store.SlipByID(ctx, slip.ID)
	require.NoError(t, err)
	leg, err := store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     ada.ID,
		GameID:     &game.ID,
		MarketType: "SPREAD",
		Team:       new("BUF"),
		Selection:  "BUF -3.5",
		Side:       new("TEAM"),
		Line:       new(-3.5),
		Odds:       -110,
		Result:     parlay.Pending,
	})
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
	page, err := handlers.slipPageData(ctx, loaded)
	require.NoError(t, err)

	require.NotNil(t, page.Slip)
	require.Len(t, page.Slip.LiveGames, 1)
	require.Len(t, page.Slip.LiveGames[0].Legs, 1)
	legLive := page.Slip.LiveGames[0].Legs[0].Live
	require.NotNil(t, legLive)

	// Both leg card and slip hero PreGameChance match the pre-game Fair reference (58%),
	// not the -110 implied probability (52%).
	assert.Equal(t, page.Slip.Review.Legs[leg.ID].Hit.Percent, legLive.PreGameChance)
	assert.Equal(t, legLive.PreGameChance, page.Slip.Live.PreGameChance)
	assert.NotEqual(t, "52%", legLive.PreGameChance)
}

func TestResearchExploreReusesSharedBoardCache(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 18, 15, 0, 0, 0, time.UTC)
	h, _, store, rawDB, user, _, week, slip := newPartialEquivalenceHandler(t, now)
	ctx := t.Context()

	dk := "draftkings"
	_, err := store.SetUserHomeBook(ctx, user.ID, &dk)
	require.NoError(t, err)
	user.HomeBook = &dk

	game, err := store.UpsertGame(ctx, db.Game{
		ID:       "2026-w6-buf-mia-explore",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -115,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	// 1. Pick Board warms the shared week board cache once.
	_, err = h.pickPageData(ctx, slip, board.Query{Now: now}, false)
	require.NoError(t, err)
	hits, misses := h.deps.Board.CacheStats()
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, uint64(0), hits)

	// 2. Drop odds to prove buildExplore hits the shared cache without querying OddsForWeek.
	_, err = rawDB.ExecContext(ctx, "DROP TABLE odds")
	require.NoError(t, err)

	rh := &researchHandlers{deps: h.deps}
	explore := rh.buildExplore(ctx, researchQuery{}, "")
	assert.NotEmpty(t, explore.Cards)
	assert.False(t, explore.NoLines)

	hits, misses = h.deps.Board.CacheStats()
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, uint64(1), hits)
}

func TestPropsUsesScopedLoadGameAndKeepsStartedGames(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 18, 15, 0, 0, 0, time.UTC)
	h, _, store, _, _, _, week, _ := newPartialEquivalenceHandler(t, now)
	ctx := t.Context()

	startedGame, err := store.UpsertGame(ctx, db.Game{
		ID:       "2026-w6-buf-mia-started",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Kickoff:  now.Add(-1 * time.Hour),
		Status:   db.GameLive,
	})
	require.NoError(t, err)

	require.NoError(t, store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{AthleteID: "p-allen", FullName: "Josh Allen", Team: "BUF", Position: "QB"},
	}))
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     startedGame.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(255.5),
			Price:      -110,
			FetchedAt:  now.Add(-2 * time.Hour),
		},
		{
			GameID:     startedGame.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(255.5),
			Price:      -115,
			FetchedAt:  now.Add(-2 * time.Hour),
		},
	})
	require.NoError(t, err)

	handler := NewWithDeps(h.deps)
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/games/"+startedGame.ID+"/props", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Josh Allen")
	assert.Contains(t, rec.Body.String(), "255.5")

	hits, misses := h.deps.Board.CacheStats()
	assert.Equal(t, uint64(0), hits)
	assert.Equal(t, uint64(0), misses)
}

func TestResearchBetUsesScopedLoadGame(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 18, 15, 0, 0, 0, time.UTC)
	h, _, store, _, _, _, week, _ := newPartialEquivalenceHandler(t, now)
	ctx := t.Context()

	game, err := store.UpsertGame(ctx, db.Game{
		ID:       "2026-w6-buf-mia-bet",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "SPREAD",
			Team:       "BUF",
			Side:       "TEAM",
			Line:       new(-3.5),
			Price:      -115,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	handler := NewWithDeps(h.deps)
	req := httptest.NewRequestWithContext(
		ctx,
		http.MethodGet,
		"/research/bet?game_id="+game.ID+"&market=SPREAD&team=BUF&side=TEAM",
		nil,
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "BUF -3.5")

	hits, misses := h.deps.Board.CacheStats()
	assert.Equal(t, uint64(0), hits)
	assert.Equal(t, uint64(0), misses)
}

func TestSuggestReusesSharedBoardCache(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 18, 15, 0, 0, 0, time.UTC)
	h, _, store, rawDB, _, _, week, slip := newPartialEquivalenceHandler(t, now)
	ctx := t.Context()

	game, err := store.UpsertGame(ctx, db.Game{
		ID:       "2026-w6-buf-mia-suggest",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)
	require.NoError(t, store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{AthleteID: "p-allen", FullName: "Josh Allen", Team: "BUF", Position: "QB"},
	}))
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(255.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(255.5),
			Price:      -115,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	// 1. Pick Board warms the shared primary-only week board cache once.
	_, err = h.pickPageData(ctx, slip, board.Query{Now: now}, false)
	require.NoError(t, err)
	hits, misses := h.deps.Board.CacheStats()
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, uint64(0), hits)

	// 2. Drop odds to prove both suggest endpoints hit the shared cache.
	_, err = rawDB.ExecContext(ctx, "DROP TABLE odds")
	require.NoError(t, err)

	handler := NewWithDeps(h.deps)
	pickReq := httptest.NewRequestWithContext(
		ctx,
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/suggest?q=allen", slip.ID),
		nil,
	)
	pickRec := httptest.NewRecorder()
	handler.ServeHTTP(pickRec, pickReq)
	require.Equal(t, http.StatusOK, pickRec.Code)
	assert.Contains(t, pickRec.Body.String(), "Josh Allen")

	researchReq := httptest.NewRequestWithContext(ctx, http.MethodGet, "/research/suggest?q=allen", nil)
	researchRec := httptest.NewRecorder()
	handler.ServeHTTP(researchRec, researchReq)
	require.Equal(t, http.StatusOK, researchRec.Code)
	assert.Contains(t, researchRec.Body.String(), "Josh Allen")

	hits, misses = h.deps.Board.CacheStats()
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, uint64(2), hits)
}

func TestPlayerLinesReusesSharedAltsBoardCache(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 18, 15, 0, 0, 0, time.UTC)
	h, _, store, rawDB, user, _, week, slip := newPartialEquivalenceHandler(t, now)
	ctx := t.Context()

	game, err := store.UpsertGame(ctx, db.Game{
		ID:       "2026-w6-buf-mia-player",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		Kickoff:  now.Add(2 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)
	require.NoError(t, store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{AthleteID: "p-allen", FullName: "Josh Allen", Team: "BUF", Position: "QB"},
	}))
	_, err = store.UpsertOdds(ctx, []db.Odds{
		{
			GameID:     game.ID,
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(255.5),
			Price:      -110,
			FetchedAt:  now,
		},
		{
			GameID:     game.ID,
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "BUF",
			PlayerName: "Josh Allen",
			Side:       "OVER",
			Line:       new(255.5),
			Price:      -115,
			FetchedAt:  now,
		},
	})
	require.NoError(t, err)

	ph := &playerHandlers{deps: h.deps}

	// 1. Standalone player lines warms the includeAlts=true cache entry once.
	body, ok, err := ph.loadStandaloneBody(ctx, week.ID, "p-allen")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "Josh Allen", body.Name)
	hits, misses := h.deps.Board.CacheStats()
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, uint64(0), hits)

	// 2. Drop odds to prove slip player view hits the shared includeAlts=true cache.
	_, err = rawDB.ExecContext(ctx, "DROP TABLE odds")
	require.NoError(t, err)

	slipBody, _, found, err := ph.loadSlipPlayer(ctx, slip, user, "p-allen", false)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "Josh Allen", slipBody.Name)

	hits, misses = h.deps.Board.CacheStats()
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, uint64(1), hits)
}
