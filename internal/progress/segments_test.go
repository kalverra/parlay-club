package progress_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
)

func TestSlipProgressSegments(t *testing.T) {
	t.Parallel()

	t.Run("empty legs produce no segments", func(t *testing.T) {
		t.Parallel()
		got := progress.EvaluateSlip(nil)
		assert.Empty(t, got.Segments)
	})

	t.Run("all push or void legs produce no segments", func(t *testing.T) {
		t.Parallel()
		got := progress.EvaluateSlip([]progress.LegProgress{
			{State: progress.StatePush, Counts: false, HasLive: true},
			{State: progress.StateVoid, Counts: false, HasLive: true},
		})
		assert.Empty(t, got.Segments)
	})

	t.Run("one segment per counting leg with state fills and tones", func(t *testing.T) {
		t.Parallel()
		got := progress.EvaluateSlip([]progress.LegProgress{
			{
				State:       progress.StateCashed,
				ProgressPct: 100,
				Tone:        "won",
				PreGameProb: 0.5,
				LiveProb:    1.0,
				Counts:      true,
				HasLive:     true,
			},
			{State: progress.StatePush, Counts: false, HasLive: true},
			{
				State:       progress.StateBusted,
				ProgressPct: 0,
				Tone:        "lost",
				PreGameProb: 0.5,
				LiveProb:    0.0,
				Counts:      true,
				HasLive:     true,
			},
			{
				State:       progress.StateLive,
				ProgressPct: 68.5,
				Tone:        "on_track",
				PreGameProb: 0.5,
				LiveProb:    0.7,
				Counts:      true,
				HasLive:     true,
			},
			{
				State:       progress.StateLive,
				ProgressPct: 120,
				Tone:        "trailing",
				PreGameProb: 0.5,
				LiveProb:    0.3,
				Counts:      true,
				HasLive:     true,
			},
			{State: progress.StateVoid, Counts: false, HasLive: true},
			{
				State:       progress.StateScheduled,
				ProgressPct: 0,
				Tone:        "neutral",
				PreGameProb: 0.5,
				LiveProb:    0.5,
				Counts:      true,
			},
			{
				State:       progress.StateUnavailable,
				ProgressPct: 0,
				Tone:        "neutral",
				PreGameProb: 0.5,
				LiveProb:    0.5,
				Counts:      true,
			},
		})

		require.Len(t, got.Segments, 6)
		assert.Equal(t, progress.BarSegment{FillPct: 100, Tone: "won"}, got.Segments[0])
		assert.Equal(t, progress.BarSegment{FillPct: 100, Tone: "lost"}, got.Segments[1])
		assert.Equal(t, progress.BarSegment{FillPct: 68.5, Tone: "on_track"}, got.Segments[2])
		assert.Equal(t, progress.BarSegment{FillPct: 100, Tone: "trailing"}, got.Segments[3])
		assert.Equal(t, progress.BarSegment{FillPct: 0, Tone: "neutral"}, got.Segments[4])
		assert.Equal(t, progress.BarSegment{FillPct: 0, Tone: "neutral"}, got.Segments[5])
	})
}

func TestLegProgressSegmentsGameAndAnytimeTDMarkets(t *testing.T) {
	t.Parallel()

	liveGame := &db.Game{
		HomeTeam:  "BUF",
		AwayTeam:  "KC",
		Status:    db.GameLive,
		HomeScore: new(21),
		AwayScore: new(17),
		Period:    new(3),
		Clock:     new("7:30"),
	}

	tests := []struct {
		name     string
		leg      db.Leg
		box      *espn.BoxScore
		wantTone string
		wantFill float64 // -1 means check 0..100 without exact value
	}{
		{
			name: "SPREAD emits single continuous segment",
			leg: db.Leg{
				MarketType: "SPREAD",
				Team:       new("BUF"),
				Line:       new(-3.5),
				Odds:       -110,
				Result:     parlay.Pending,
			},
			wantFill: -1,
		},
		{
			name: "ML emits single continuous segment",
			leg: db.Leg{
				MarketType: "ML",
				Team:       new("BUF"),
				Odds:       -150,
				Result:     parlay.Pending,
			},
			wantFill: -1,
		},
		{
			name: "TOTAL OVER emits single continuous segment",
			leg: db.Leg{
				MarketType: "TOTAL",
				Side:       new("OVER"),
				Line:       new(47.5),
				Odds:       -110,
				Result:     parlay.Pending,
			},
			wantFill: -1,
		},
		{
			name: "TEAM_TOTAL UNDER emits single continuous segment",
			leg: db.Leg{
				MarketType: "TEAM_TOTAL",
				Team:       new("KC"),
				Side:       new("UNDER"),
				Line:       new(24.5),
				Odds:       -110,
				Result:     parlay.Pending,
			},
			wantFill: -1,
		},
		{
			name: "ANYTIME_TD YES live with 0 TDs",
			leg: db.Leg{
				MarketType: "ANYTIME_TD",
				PlayerID:   new("1"),
				Side:       new("YES"),
				Odds:       120,
				Result:     parlay.Pending,
			},
			box: &espn.BoxScore{
				HasStats: true,
				Players:  []espn.PlayerBoxStats{{PlayerID: "1", TeamAbbrev: "BUF"}},
			},
			wantFill: 0,
		},
		{
			name: "ANYTIME_TD NO live with 0 TDs",
			leg: db.Leg{
				MarketType: "ANYTIME_TD",
				PlayerID:   new("1"),
				Side:       new("NO"),
				Odds:       -150,
				Result:     parlay.Pending,
			},
			box: &espn.BoxScore{
				HasStats: true,
				Players:  []espn.PlayerBoxStats{{PlayerID: "1", TeamAbbrev: "BUF"}},
			},
			wantFill: 100,
		},
		{
			name: "ANYTIME_TD YES cashes on TD",
			leg: db.Leg{
				MarketType: "ANYTIME_TD",
				PlayerID:   new("1"),
				Side:       new("YES"),
				Odds:       120,
				Result:     parlay.Pending,
			},
			box: &espn.BoxScore{
				HasStats: true,
				Players: []espn.PlayerBoxStats{{
					PlayerID:   "1",
					TeamAbbrev: "BUF",
					Rushing:    espn.RushingStats{RushingTDs: 1},
				}},
			},
			wantTone: "won",
			wantFill: 100,
		},
		{
			name: "ANYTIME_TD NO busts on TD",
			leg: db.Leg{
				MarketType: "ANYTIME_TD",
				PlayerID:   new("1"),
				Side:       new("NO"),
				Odds:       -150,
				Result:     parlay.Pending,
			},
			box: &espn.BoxScore{
				HasStats: true,
				Players: []espn.PlayerBoxStats{{
					PlayerID:   "1",
					TeamAbbrev: "BUF",
					Receiving:  espn.ReceivingStats{ReceivingTDs: 1},
				}},
			},
			wantTone: "lost",
			wantFill: 100,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := progress.EvaluateLeg(tt.leg, liveGame, tt.box)
			require.Len(t, got.Segments, 1)
			if tt.wantTone != "" {
				assert.Equal(t, tt.wantTone, got.Segments[0].Tone)
			} else {
				assert.Equal(t, got.Tone, got.Segments[0].Tone)
			}
			if tt.wantFill >= 0 {
				assert.InDelta(t, tt.wantFill, got.Segments[0].FillPct, 1e-6)
			} else {
				assert.InDelta(t, got.ProgressPct, got.Segments[0].FillPct, 1e-6)
			}
		})
	}
}

func TestLegProgressSegmentsOverProps(t *testing.T) {
	t.Parallel()

	liveGame := &db.Game{
		HomeTeam:  "BUF",
		AwayTeam:  "KC",
		Status:    db.GameLive,
		HomeScore: new(17),
		AwayScore: new(14),
		Period:    new(3),
		Clock:     new("10:00"),
	}

	tests := []struct {
		name      string
		leg       db.Leg
		player    espn.PlayerBoxStats
		wantFills []float64
		wantTone  string
	}{
		{
			name: "RECEPTIONS 1-rec segments",
			leg: db.Leg{
				MarketType: "RECEPTIONS",
				PlayerID:   new("1"),
				Side:       new("OVER"),
				Line:       new(4.5),
				Odds:       -110,
			},
			player:    espn.PlayerBoxStats{PlayerID: "1", Receiving: espn.ReceivingStats{Receptions: 3}},
			wantFills: []float64{100, 100, 100, 0, 0},
		},
		{
			name: "REC_YDS 10-yd segments",
			leg: db.Leg{
				MarketType: "REC_YDS",
				PlayerID:   new("1"),
				Side:       new("OVER"),
				Line:       new(55.5),
				Odds:       -110,
			},
			player:    espn.PlayerBoxStats{PlayerID: "1", Receiving: espn.ReceivingStats{ReceivingYards: 34}},
			wantFills: []float64{100, 100, 100, 40, 0, 0},
		},
		{
			name: "RUSH_YDS 10-yd segments exceeding line while live fills all to 100",
			leg: db.Leg{
				MarketType: "RUSH_YDS",
				PlayerID:   new("1"),
				Side:       new("OVER"),
				Line:       new(45.5),
				Odds:       -110,
			},
			player:    espn.PlayerBoxStats{PlayerID: "1", Rushing: espn.RushingStats{RushingYards: 52}},
			wantFills: []float64{100, 100, 100, 100, 100},
		},
		{
			name: "RUSH_REC_YDS 10-yd segments with negative yards clamps to 0",
			leg: db.Leg{
				MarketType: "RUSH_REC_YDS",
				PlayerID:   new("1"),
				Side:       new("OVER"),
				Line:       new(35.5),
				Odds:       -110,
			},
			player:    espn.PlayerBoxStats{PlayerID: "1", Rushing: espn.RushingStats{RushingYards: -3}},
			wantFills: []float64{0, 0, 0, 0},
		},
		{
			name: "PASS_YDS under 250 uses 25-yd segments",
			leg: db.Leg{
				MarketType: "PASS_YDS",
				PlayerID:   new("1"),
				Side:       new("OVER"),
				Line:       new(225.5),
				Odds:       -110,
			},
			player:    espn.PlayerBoxStats{PlayerID: "1", Passing: espn.PassingStats{PassingYards: 112}},
			wantFills: []float64{100, 100, 100, 100, 48, 0, 0, 0, 0, 0},
		},
		{
			name: "PASS_YDS at 250 uses 50-yd segments",
			leg: db.Leg{
				MarketType: "PASS_YDS",
				PlayerID:   new("1"),
				Side:       new("OVER"),
				Line:       new(250.0),
				Odds:       -110,
			},
			player:    espn.PlayerBoxStats{PlayerID: "1", Passing: espn.PassingStats{PassingYards: 175}},
			wantFills: []float64{100, 100, 100, 50, 0},
		},
		{
			name: "PASS_YDS over 250 uses 50-yd segments",
			leg: db.Leg{
				MarketType: "PASS_YDS",
				PlayerID:   new("1"),
				Side:       new("OVER"),
				Line:       new(275.5),
				Odds:       -110,
			},
			player:    espn.PlayerBoxStats{PlayerID: "1", Passing: espn.PassingStats{PassingYards: 125}},
			wantFills: []float64{100, 100, 50, 0, 0, 0},
		},
		{
			name: "PASS_TDS 1-TD segments live",
			leg: db.Leg{
				MarketType: "PASS_TDS",
				PlayerID:   new("1"),
				Side:       new("OVER"),
				Line:       new(1.5),
				Odds:       -110,
			},
			player:    espn.PlayerBoxStats{PlayerID: "1", Passing: espn.PassingStats{PassingTDs: 1}},
			wantFills: []float64{100, 0},
		},
		{
			name: "PASS_TDS 1-TD segments cashed",
			leg: db.Leg{
				MarketType: "PASS_TDS",
				PlayerID:   new("1"),
				Side:       new("OVER"),
				Line:       new(1.5),
				Odds:       -110,
			},
			player:    espn.PlayerBoxStats{PlayerID: "1", Passing: espn.PassingStats{PassingTDs: 2}},
			wantFills: []float64{100, 100},
			wantTone:  "won",
		},
		{
			name: "RUSH_ATT 5-att segments",
			leg: db.Leg{
				MarketType: "RUSH_ATT",
				PlayerID:   new("1"),
				Side:       new("OVER"),
				Line:       new(16.5),
				Odds:       -110,
			},
			player:    espn.PlayerBoxStats{PlayerID: "1", Rushing: espn.RushingStats{RushingAttempts: 12}},
			wantFills: []float64{100, 100, 40, 0},
		},
		{
			name: "KICKER_PTS 3-pt segments",
			leg: db.Leg{
				MarketType: "KICKER_PTS",
				PlayerID:   new("1"),
				Side:       new("OVER"),
				Line:       new(7.5),
				Odds:       -110,
			},
			player:    espn.PlayerBoxStats{PlayerID: "1", Kicking: espn.KickingStats{TotalKickingPoints: 4}},
			wantFills: []float64{100, 33.333333, 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			box := &espn.BoxScore{HasStats: true, Players: []espn.PlayerBoxStats{tt.player}}
			got := progress.EvaluateLeg(tt.leg, liveGame, box)
			require.Len(t, got.Segments, len(tt.wantFills))
			wantTone := tt.wantTone
			if wantTone == "" {
				wantTone = got.Tone
			}
			for i, seg := range got.Segments {
				assert.InDelta(t, tt.wantFills[i], seg.FillPct, 1e-4, "segment %d", i)
				assert.Equal(t, wantTone, seg.Tone, "segment %d tone", i)
			}
		})
	}
}

func TestLegProgressSegmentsUnderPropsBudgetUsed(t *testing.T) {
	t.Parallel()

	liveGame := &db.Game{
		HomeTeam:  "BUF",
		AwayTeam:  "KC",
		Status:    db.GameLive,
		HomeScore: new(14),
		AwayScore: new(10),
		Period:    new(2),
		Clock:     new("5:00"),
	}

	tests := []struct {
		name      string
		leg       db.Leg
		player    espn.PlayerBoxStats
		wantFills []float64
		wantTone  string
	}{
		{
			name: "0 stats is on_track with 0% budget used",
			leg: db.Leg{
				MarketType: "REC_YDS",
				PlayerID:   new("1"),
				Side:       new("UNDER"),
				Line:       new(55.5),
				Odds:       -110,
			},
			player:    espn.PlayerBoxStats{PlayerID: "1"},
			wantFills: []float64{0, 0, 0, 0, 0, 0},
			wantTone:  "on_track",
		},
		{
			name: "at or below 75% is on_track",
			leg: db.Leg{
				MarketType: "PASS_YDS",
				PlayerID:   new("1"),
				Side:       new("UNDER"),
				Line:       new(200.0),
				Odds:       -110,
			},
			player:    espn.PlayerBoxStats{PlayerID: "1", Passing: espn.PassingStats{PassingYards: 150}},
			wantFills: []float64{100, 100, 100, 100, 100, 100, 0, 0},
			wantTone:  "on_track",
		},
		{
			name: "above 75% and below line is trailing",
			leg: db.Leg{
				MarketType: "RECEPTIONS",
				PlayerID:   new("1"),
				Side:       new("UNDER"),
				Line:       new(4.5),
				Odds:       -110,
			},
			player:    espn.PlayerBoxStats{PlayerID: "1", Receiving: espn.ReceivingStats{Receptions: 4}},
			wantFills: []float64{100, 100, 100, 100, 0},
			wantTone:  "trailing",
		},
		{
			name: "exactly at integer line is lost with 100% budget used",
			leg: db.Leg{
				MarketType: "RECEPTIONS",
				PlayerID:   new("1"),
				Side:       new("UNDER"),
				Line:       new(4.0),
				Odds:       -110,
			},
			player:    espn.PlayerBoxStats{PlayerID: "1", Receiving: espn.ReceivingStats{Receptions: 4}},
			wantFills: []float64{100, 100, 100, 100},
			wantTone:  "lost",
		},
		{
			name: "over line is lost with 100% budget used",
			leg: db.Leg{
				MarketType: "PASS_TDS",
				PlayerID:   new("1"),
				Side:       new("UNDER"),
				Line:       new(1.5),
				Odds:       -110,
			},
			player:    espn.PlayerBoxStats{PlayerID: "1", Passing: espn.PassingStats{PassingTDs: 2}},
			wantFills: []float64{100, 100},
			wantTone:  "lost",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			box := &espn.BoxScore{HasStats: true, Players: []espn.PlayerBoxStats{tt.player}}
			got := progress.EvaluateLeg(tt.leg, liveGame, box)
			require.Len(t, got.Segments, len(tt.wantFills))
			for i, seg := range got.Segments {
				assert.InDelta(t, tt.wantFills[i], seg.FillPct, 1e-4, "segment %d", i)
				assert.Equal(t, tt.wantTone, seg.Tone, "segment %d tone", i)
			}
		})
	}
}

func TestLegProgressSegmentsEdgeCases(t *testing.T) {
	t.Parallel()

	liveGame := &db.Game{Status: db.GameLive, Period: new(1), Clock: new("12:00")}
	schedGame := &db.Game{Status: db.GameScheduled}

	t.Run("settled props preserve unit segment count", func(t *testing.T) {
		t.Parallel()
		won := progress.EvaluateLeg(db.Leg{
			MarketType: "RECEPTIONS",
			Line:       new(3.5),
			Result:     parlay.Won,
		}, nil, nil)
		require.Len(t, won.Segments, 4)
		for _, seg := range won.Segments {
			assert.Equal(t, progress.BarSegment{FillPct: 100, Tone: "won"}, seg)
		}

		lost := progress.EvaluateLeg(db.Leg{
			MarketType: "RUSH_ATT",
			Line:       new(14.5),
			Result:     parlay.Lost,
		}, nil, nil)
		require.Len(t, lost.Segments, 3)
		for _, seg := range lost.Segments {
			assert.Equal(t, progress.BarSegment{FillPct: 100, Tone: "lost"}, seg)
		}

		pushed := progress.EvaluateLeg(db.Leg{
			MarketType: "SPREAD",
			Line:       new(-3.0),
			Result:     parlay.Push,
		}, nil, nil)
		assert.Equal(t, []progress.BarSegment{{FillPct: 0, Tone: "neutral"}}, pushed.Segments)
	})

	t.Run("scheduled and stats-pending props emit zero-filled neutral segments", func(t *testing.T) {
		t.Parallel()
		sched := progress.EvaluateLeg(db.Leg{
			MarketType: "KICKER_PTS",
			Line:       new(7.5),
			Result:     parlay.Pending,
		}, schedGame, nil)
		require.Len(t, sched.Segments, 3)
		for _, seg := range sched.Segments {
			assert.Equal(t, progress.BarSegment{FillPct: 0, Tone: "neutral"}, seg)
		}

		pending := progress.EvaluateLeg(db.Leg{
			MarketType: "KICKER_PTS",
			PlayerID:   new("1"),
			Side:       new("OVER"),
			Line:       new(7.5),
			Result:     parlay.Pending,
		}, liveGame, &espn.BoxScore{HasStats: false})
		require.Len(t, pending.Segments, 3)
		for _, seg := range pending.Segments {
			assert.Equal(t, progress.BarSegment{FillPct: 0, Tone: "neutral"}, seg)
		}
	})

	t.Run("non-positive prop line falls back to single segment", func(t *testing.T) {
		t.Parallel()
		got := progress.EvaluateLeg(db.Leg{
			MarketType: "REC_YDS",
			PlayerID:   new("1"),
			Side:       new("OVER"),
			Line:       new(0.0),
			Result:     parlay.Pending,
		}, liveGame, &espn.BoxScore{HasStats: true})
		require.Len(t, got.Segments, 1)
	})

	t.Run("2+ and 3+ TDs emit multi-segment bars across scheduled, live, and cashed states", func(t *testing.T) {
		t.Parallel()
		twoTDLeg := db.Leg{
			MarketType: "ANYTIME_TD",
			PlayerID:   new("1"),
			Side:       new("YES"),
			Line:       new(1.5),
			Odds:       450,
			Result:     parlay.Pending,
		}
		schedTwo := progress.EvaluateLeg(twoTDLeg, schedGame, nil)
		assert.Equal(t, []progress.BarSegment{
			{FillPct: 0, Tone: "neutral"},
			{FillPct: 0, Tone: "neutral"},
		}, schedTwo.Segments)

		oneOfTwo := progress.EvaluateLeg(twoTDLeg, liveGame, &espn.BoxScore{
			HasStats: true,
			Players: []espn.PlayerBoxStats{
				{PlayerID: "1", TeamAbbrev: "BUF", Rushing: espn.RushingStats{RushingTDs: 1}},
			},
		})
		require.Len(t, oneOfTwo.Segments, 2)
		assert.InDelta(t, 100, oneOfTwo.Segments[0].FillPct, 1e-6)
		assert.InDelta(t, 0, oneOfTwo.Segments[1].FillPct, 1e-6)

		twoOfTwo := progress.EvaluateLeg(twoTDLeg, liveGame, &espn.BoxScore{
			HasStats: true,
			Players: []espn.PlayerBoxStats{
				{PlayerID: "1", TeamAbbrev: "BUF", Rushing: espn.RushingStats{RushingTDs: 2}},
			},
		})
		assert.Equal(t, []progress.BarSegment{
			{FillPct: 100, Tone: "won"},
			{FillPct: 100, Tone: "won"},
		}, twoOfTwo.Segments)

		threeTDLeg := db.Leg{
			MarketType: "ANYTIME_TD",
			PlayerID:   new("1"),
			Side:       new("YES"),
			Line:       new(2.5),
			Odds:       1800,
			Result:     parlay.Pending,
		}
		twoOfThree := progress.EvaluateLeg(threeTDLeg, liveGame, &espn.BoxScore{
			HasStats: true,
			Players: []espn.PlayerBoxStats{
				{PlayerID: "1", TeamAbbrev: "BUF", Receiving: espn.ReceivingStats{ReceivingTDs: 2}},
			},
		})
		require.Len(t, twoOfThree.Segments, 3)
		assert.InDelta(t, 100, twoOfThree.Segments[0].FillPct, 1e-6)
		assert.InDelta(t, 100, twoOfThree.Segments[1].FillPct, 1e-6)
		assert.InDelta(t, 0, twoOfThree.Segments[2].FillPct, 1e-6)

		threeOfThree := progress.EvaluateLeg(threeTDLeg, liveGame, &espn.BoxScore{
			HasStats: true,
			Players: []espn.PlayerBoxStats{
				{PlayerID: "1", TeamAbbrev: "BUF", Receiving: espn.ReceivingStats{ReceivingTDs: 3}},
			},
		})
		assert.Equal(t, []progress.BarSegment{
			{FillPct: 100, Tone: "won"},
			{FillPct: 100, Tone: "won"},
			{FillPct: 100, Tone: "won"},
		}, threeOfThree.Segments)
	})
}
