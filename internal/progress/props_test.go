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

func TestEvaluatePlayerPropsKickoffAnchoring(t *testing.T) {
	t.Parallel()

	kickoffGame := &db.Game{
		HomeTeam:  "BUF",
		AwayTeam:  "KC",
		Status:    db.GameLive,
		HomeScore: new(0),
		AwayScore: new(0),
		Period:    new(1),
		Clock:     new("15:00"),
	}
	emptyStatsBox := &espn.BoxScore{
		HasStats: true,
		Players: []espn.PlayerBoxStats{
			{PlayerID: "1", DisplayName: "Josh Allen", TeamAbbrev: "BUF"},
		},
	}

	tests := []struct {
		name string
		leg  db.Leg
	}{
		{
			name: "PASS_YDS OVER",
			leg: db.Leg{
				MarketType: "PASS_YDS",
				PlayerID:   new("1"),
				Side:       new("OVER"),
				Line:       new(255.5),
				Odds:       -110,
				Result:     parlay.Pending,
			},
		},
		{
			name: "PASS_YDS UNDER",
			leg: db.Leg{
				MarketType: "PASS_YDS",
				PlayerID:   new("1"),
				Side:       new("UNDER"),
				Line:       new(255.5),
				Odds:       -115,
				Result:     parlay.Pending,
			},
		},
		{
			name: "RUSH_YDS OVER",
			leg: db.Leg{
				MarketType: "RUSH_YDS",
				PlayerID:   new("1"),
				Side:       new("OVER"),
				Line:       new(42.5),
				Odds:       -110,
				Result:     parlay.Pending,
			},
		},
		{
			name: "REC_YDS OVER",
			leg: db.Leg{
				MarketType: "REC_YDS",
				PlayerID:   new("1"),
				Side:       new("OVER"),
				Line:       new(68.5),
				Odds:       105,
				Result:     parlay.Pending,
			},
		},
		{
			name: "RUSH_ATT OVER",
			leg: db.Leg{
				MarketType: "RUSH_ATT",
				PlayerID:   new("1"),
				Side:       new("OVER"),
				Line:       new(8.5),
				Odds:       -120,
				Result:     parlay.Pending,
			},
		},
		{
			name: "RECEPTIONS OVER",
			leg: db.Leg{
				MarketType: "RECEPTIONS",
				PlayerID:   new("1"),
				Side:       new("OVER"),
				Line:       new(5.5),
				Odds:       -130,
				Result:     parlay.Pending,
			},
		},
		{
			name: "KICKER_PTS OVER",
			leg: db.Leg{
				MarketType: "KICKER_PTS",
				PlayerID:   new("1"),
				Side:       new("OVER"),
				Line:       new(7.5),
				Odds:       -110,
				Result:     parlay.Pending,
			},
		},
		{
			name: "PASS_TDS OVER",
			leg: db.Leg{
				MarketType: "PASS_TDS",
				PlayerID:   new("1"),
				Side:       new("OVER"),
				Line:       new(1.5),
				Odds:       -140,
				Result:     parlay.Pending,
			},
		},
		{
			name: "PASS_TDS UNDER",
			leg: db.Leg{
				MarketType: "PASS_TDS",
				PlayerID:   new("1"),
				Side:       new("UNDER"),
				Line:       new(1.5),
				Odds:       115,
				Result:     parlay.Pending,
			},
		},
		{
			name: "ANYTIME_TD YES",
			leg: db.Leg{
				MarketType: "ANYTIME_TD",
				PlayerID:   new("1"),
				Side:       new("YES"),
				Odds:       135,
				Result:     parlay.Pending,
			},
		},
		{
			name: "ANYTIME_TD NO",
			leg: db.Leg{
				MarketType: "ANYTIME_TD",
				PlayerID:   new("1"),
				Side:       new("NO"),
				Odds:       -165,
				Result:     parlay.Pending,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := progress.EvaluateLeg(tt.leg, kickoffGame, emptyStatsBox)
			assert.Equal(t, progress.StateLive, got.State)
			assert.True(t, got.HasLive)
			assert.True(t, got.Counts)
			assert.InDelta(t, got.PreGameProb, got.LiveProb, 1e-4)
		})
	}
}

func TestEvaluatePlayerPropsYardageNonMonotonicity(t *testing.T) {
	t.Parallel()

	liveGame := &db.Game{
		HomeTeam: "BUF",
		AwayTeam: "KC",
		Status:   db.GameLive,
		Period:   new(3),
		Clock:    new("6:00"),
	}
	box := &espn.BoxScore{
		HasStats: true,
		Players: []espn.PlayerBoxStats{
			{
				PlayerID:    "17",
				DisplayName: "Josh Allen",
				TeamAbbrev:  "BUF",
				Passing:     espn.PassingStats{PassingYards: 280},
				Rushing:     espn.RushingStats{RushingYards: 62},
				Receiving:   espn.ReceivingStats{ReceivingYards: 95},
			},
		},
	}

	tests := []struct {
		name      string
		market    string
		side      string
		line      float64
		wantPct   float64
		wantLabel string
	}{
		{
			name:      "PASS_YDS OVER stays live at 100%",
			market:    "PASS_YDS",
			side:      "OVER",
			line:      250.5,
			wantPct:   100,
			wantLabel: "280 / 250.5 yds",
		},
		{
			name:      "PASS_YDS UNDER stays live at 0%",
			market:    "PASS_YDS",
			side:      "UNDER",
			line:      250.5,
			wantPct:   0,
			wantLabel: "280 / 250.5 yds",
		},
		{
			name:      "RUSH_YDS OVER stays live at 100%",
			market:    "RUSH_YDS",
			side:      "OVER",
			line:      45.5,
			wantPct:   100,
			wantLabel: "62 / 45.5 yds",
		},
		{
			name:      "REC_YDS UNDER stays live at 0%",
			market:    "REC_YDS",
			side:      "UNDER",
			line:      80.5,
			wantPct:   0,
			wantLabel: "95 / 80.5 yds",
		},
		{
			name:      "RUSH_REC_YDS OVER stays live at 100%",
			market:    "RUSH_REC_YDS",
			side:      "OVER",
			line:      150.5,
			wantPct:   100,
			wantLabel: "157 / 150.5 yds",
		},
		{
			name:      "RUSH_REC_YDS UNDER stays live at 0%",
			market:    "RUSH_REC_YDS",
			side:      "UNDER",
			line:      150.5,
			wantPct:   0,
			wantLabel: "157 / 150.5 yds",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			leg := db.Leg{
				MarketType: tt.market,
				PlayerID:   new("17"),
				Side:       new(tt.side),
				Line:       new(tt.line),
				Odds:       -110,
				Result:     parlay.Pending,
			}
			got := progress.EvaluateLeg(leg, liveGame, box)
			assert.Equal(t, progress.StateLive, got.State)
			assert.InDelta(t, tt.wantPct, got.ProgressPct, 1e-6)
			assert.Equal(t, tt.wantLabel, got.StatLabel)
			assert.LessOrEqual(t, got.LiveProb, 0.99)
			assert.GreaterOrEqual(t, got.LiveProb, 0.01)
		})
	}

	t.Run("REC_YDS well over line in Q1 reaches 99% cap on OVER and 1% floor on UNDER", func(t *testing.T) {
		t.Parallel()
		q1Game := &db.Game{
			ID:     "g-q1",
			Status: db.GameLive,
			Period: new(1),
			Clock:  new("0:06"),
		}
		over := progress.EvaluateLeg(db.Leg{
			MarketType: "REC_YDS",
			PlayerID:   new("17"),
			Side:       new("OVER"),
			Line:       new(82.5),
			Odds:       -113,
			Result:     parlay.Pending,
		}, q1Game, box)
		assert.Equal(t, progress.StateLive, over.State)
		assert.InDelta(t, 0.99, over.LiveProb, 1e-9)

		under := progress.EvaluateLeg(db.Leg{
			MarketType: "REC_YDS",
			PlayerID:   new("17"),
			Side:       new("UNDER"),
			Line:       new(82.5),
			Odds:       -113,
			Result:     parlay.Pending,
		}, q1Game, box)
		assert.Equal(t, progress.StateLive, under.State)
		assert.InDelta(t, 0.01, under.LiveProb, 1e-9)
	})
}

func TestEvaluatePlayerPropsRushRecYdsZeroAndNegative(t *testing.T) {
	t.Parallel()

	liveGame := &db.Game{
		HomeTeam: "BUF",
		AwayTeam: "KC",
		Status:   db.GameLive,
		Period:   new(2),
		Clock:    new("9:45"),
	}
	box := &espn.BoxScore{
		HasStats: true,
		Players: []espn.PlayerBoxStats{
			{
				PlayerID:    "3001",
				DisplayName: "No Touches",
				TeamAbbrev:  "BUF",
			},
			{
				PlayerID:    "3002",
				DisplayName: "Negative Scrimmage",
				TeamAbbrev:  "BUF",
				Rushing:     espn.RushingStats{RushingYards: -9},
				Receiving:   espn.ReceivingStats{ReceivingYards: 4},
			},
		},
	}

	tests := []struct {
		name      string
		playerID  string
		side      string
		line      float64
		wantPct   float64
		wantLabel string
	}{
		{
			name:      "zero combined yards over stays live",
			playerID:  "3001",
			side:      "OVER",
			line:      0.5,
			wantPct:   0,
			wantLabel: "0 / 0.5 yds",
		},
		{
			name:      "negative combined yards over clamps to 0%",
			playerID:  "3002",
			side:      "OVER",
			line:      10.5,
			wantPct:   0,
			wantLabel: "-5 / 10.5 yds",
		},
		{
			name:      "negative combined yards under clamps to 100%",
			playerID:  "3002",
			side:      "UNDER",
			line:      10.5,
			wantPct:   100,
			wantLabel: "-5 / 10.5 yds",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			leg := db.Leg{
				MarketType: "RUSH_REC_YDS",
				PlayerID:   new(tt.playerID),
				Side:       new(tt.side),
				Line:       new(tt.line),
				Odds:       -110,
				Result:     parlay.Pending,
			}
			got := progress.EvaluateLeg(leg, liveGame, box)
			assert.Equal(t, progress.StateLive, got.State)
			assert.InDelta(t, tt.wantPct, got.ProgressPct, 1e-6)
			assert.Equal(t, tt.wantLabel, got.StatLabel)
			assert.True(t, got.Counts)
			assert.True(t, got.HasLive)
		})
	}
}

func TestEvaluatePlayerPropsMonotonicEarlySettlement(t *testing.T) {
	t.Parallel()

	liveGame := &db.Game{
		HomeTeam: "BUF",
		AwayTeam: "KC",
		Status:   db.GameLive,
		Period:   new(3),
		Clock:    new("4:00"),
	}
	box := &espn.BoxScore{
		HasStats: true,
		Players: []espn.PlayerBoxStats{
			{
				PlayerID:    "17",
				DisplayName: "Josh Allen",
				TeamAbbrev:  "BUF",
				Passing:     espn.PassingStats{PassingTDs: 3},
				Rushing:     espn.RushingStats{RushingAttempts: 12, RushingTDs: 1},
				Receiving:   espn.ReceivingStats{Receptions: 7},
				Kicking:     espn.KickingStats{FieldGoalsMade: 2, ExtraPointsMade: 3},
			},
		},
	}

	tests := []struct {
		name      string
		market    string
		side      string
		line      *float64
		wantState progress.State
		wantProb  float64
		wantPct   float64
		wantLabel string
	}{
		{
			name:      "RUSH_ATT OVER cashes",
			market:    "RUSH_ATT",
			side:      "OVER",
			line:      new(10.5),
			wantState: progress.StateCashed,
			wantProb:  1.0,
			wantPct:   100,
			wantLabel: "12 / 10.5 att",
		},
		{
			name:      "RECEPTIONS UNDER busts",
			market:    "RECEPTIONS",
			side:      "UNDER",
			line:      new(5.5),
			wantState: progress.StateBusted,
			wantProb:  0.0,
			wantPct:   0,
			wantLabel: "7 / 5.5 rec",
		},
		{
			name:      "KICKER_PTS OVER cashes via FG+XP fallback",
			market:    "KICKER_PTS",
			side:      "OVER",
			line:      new(8.5),
			wantState: progress.StateCashed,
			wantProb:  1.0,
			wantPct:   100,
			wantLabel: "9 / 8.5 pts",
		},
		{
			name:      "PASS_TDS OVER cashes",
			market:    "PASS_TDS",
			side:      "OVER",
			line:      new(2.5),
			wantState: progress.StateCashed,
			wantProb:  1.0,
			wantPct:   100,
			wantLabel: "3 / 2.5 TD",
		},
		{
			name:      "ANYTIME_TD YES cashes",
			market:    "ANYTIME_TD",
			side:      "YES",
			wantState: progress.StateCashed,
			wantProb:  1.0,
			wantPct:   100,
			wantLabel: "1 TD",
		},
		{
			name:      "ANYTIME_TD NO busts",
			market:    "ANYTIME_TD",
			side:      "NO",
			wantState: progress.StateBusted,
			wantProb:  0.0,
			wantPct:   0,
			wantLabel: "1 TD",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			leg := db.Leg{
				MarketType: tt.market,
				PlayerID:   new("17"),
				Side:       new(tt.side),
				Line:       tt.line,
				Odds:       -110,
				Result:     parlay.Pending,
			}
			got := progress.EvaluateLeg(leg, liveGame, box)
			assert.Equal(t, tt.wantState, got.State)
			assert.InDelta(t, tt.wantProb, got.LiveProb, 1e-9)
			assert.InDelta(t, tt.wantPct, got.ProgressPct, 1e-9)
			assert.Equal(t, tt.wantLabel, got.StatLabel)
			assert.True(t, got.Counts)
			assert.True(t, got.HasLive)
		})
	}
}

func TestEvaluatePlayerPropsAbsentAndPendingBoxScore(t *testing.T) {
	t.Parallel()

	liveGame := &db.Game{
		HomeTeam: "BUF",
		AwayTeam: "KC",
		Status:   db.GameLive,
		Period:   new(2),
		Clock:    new("8:10"),
	}

	t.Run("absent player in populated live box score evaluates as 0, never VOID", func(t *testing.T) {
		t.Parallel()
		box := &espn.BoxScore{
			HasStats: true,
			Players: []espn.PlayerBoxStats{
				{PlayerID: "99", DisplayName: "Other Player", TeamAbbrev: "BUF"},
			},
		}
		leg := db.Leg{
			MarketType: "REC_YDS",
			PlayerName: new("Dalton Kincaid (BUF)"),
			Side:       new("OVER"),
			Line:       new(45.5),
			Odds:       -110,
			Result:     parlay.Pending,
		}
		got := progress.EvaluateLeg(leg, liveGame, box)
		require.Equal(t, progress.StateLive, got.State)
		assert.Equal(t, "0 / 45.5 yds", got.StatLabel)
		assert.True(t, got.Counts)
		assert.True(t, got.HasLive)
		assert.Less(t, got.LiveProb, got.PreGameProb)
	})

	t.Run("missing or unpopulated box score shows stats pending at pre-game prob", func(t *testing.T) {
		t.Parallel()
		leg := db.Leg{
			MarketType: "PASS_YDS",
			PlayerID:   new("17"),
			Side:       new("OVER"),
			Line:       new(250.5),
			Odds:       -110,
			Result:     parlay.Pending,
		}
		for _, box := range []*espn.BoxScore{nil, {HasStats: false}} {
			got := progress.EvaluateLeg(leg, liveGame, box)
			assert.Equal(t, progress.StateLive, got.State)
			assert.Equal(t, "Live · stats pending", got.StatLabel)
			assert.Equal(t, "Q2 8:10", got.ClockLabel)
			assert.InDelta(t, got.PreGameProb, got.LiveProb, 1e-9)
			assert.True(t, got.HasLive)
		}
	})

	t.Run("unlinked leg with nil game stays scheduled", func(t *testing.T) {
		t.Parallel()
		leg := db.Leg{
			MarketType: "PASS_YDS",
			PlayerID:   new("17"),
			Side:       new("OVER"),
			Line:       new(250.5),
			Odds:       120,
			Result:     parlay.Pending,
		}
		got := progress.EvaluateLeg(leg, nil, nil)
		assert.Equal(t, progress.StateScheduled, got.State)
		assert.False(t, got.HasLive)
		assert.InDelta(t, parlay.ImpliedProb(120), got.LiveProb, 1e-9)
	})
}

func TestEvaluateSlip(t *testing.T) {
	t.Parallel()

	t.Run("empty slip", func(t *testing.T) {
		t.Parallel()
		got := progress.EvaluateSlip(nil)
		assert.False(t, got.Show)
		assert.Equal(t, progress.StateScheduled, got.State)
	})

	t.Run("all scheduled legs hide live card", func(t *testing.T) {
		t.Parallel()
		got := progress.EvaluateSlip([]progress.LegProgress{
			{State: progress.StateScheduled, PreGameProb: 0.5, LiveProb: 0.5, Counts: true},
			{State: progress.StateScheduled, PreGameProb: 0.5, LiveProb: 0.5, Counts: true},
		})
		assert.False(t, got.Show)
		assert.Equal(t, progress.StateScheduled, got.State)
		assert.InDelta(t, 0.25, got.PreGameProb, 1e-9)
		assert.InDelta(t, 0.25, got.LiveProb, 1e-9)
	})

	t.Run("mixed live cashed scheduled with push and void excluded", func(t *testing.T) {
		t.Parallel()
		got := progress.EvaluateSlip([]progress.LegProgress{
			{
				State:       progress.StateCashed,
				ProgressPct: 100,
				PreGameProb: 0.5,
				LiveProb:    1.0,
				Counts:      true,
				HasLive:     true,
			},
			{State: progress.StateLive, ProgressPct: 60, PreGameProb: 0.5, LiveProb: 0.8, Counts: true, HasLive: true},
			{
				State:       progress.StateScheduled,
				ProgressPct: 0,
				PreGameProb: 0.5,
				LiveProb:    0.5,
				Counts:      true,
				HasLive:     false,
			},
			{State: progress.StatePush, Counts: false, HasLive: true},
			{State: progress.StateVoid, Counts: false, HasLive: true},
		})
		assert.True(t, got.Show)
		assert.Equal(t, progress.StateLive, got.State)
		assert.Equal(t, "on_track", got.Tone)
		assert.Equal(t, "1/3 hit · 1 live · 1 upcoming", got.Summary)
		assert.Equal(t, 1, got.HitCount)
		assert.Equal(t, 1, got.LiveCount)
		assert.Equal(t, 1, got.ScheduledCount)
		assert.Equal(t, 0, got.LostCount)
		assert.Equal(t, 3, got.TotalCount)
		assert.InDelta(t, 0.125, got.PreGameProb, 1e-9)
		assert.InDelta(t, 0.4, got.LiveProb, 1e-9)
		assert.InDelta(t, (100.0+60.0+0.0)/3.0, got.ProgressPct, 1e-9)
	})

	t.Run("busted parlay collapses live prob to 0", func(t *testing.T) {
		t.Parallel()
		got := progress.EvaluateSlip([]progress.LegProgress{
			{
				State:       progress.StateCashed,
				ProgressPct: 100,
				PreGameProb: 0.5,
				LiveProb:    1.0,
				Counts:      true,
				HasLive:     true,
			},
			{State: progress.StateBusted, ProgressPct: 0, PreGameProb: 0.5, LiveProb: 0.0, Counts: true, HasLive: true},
			{State: progress.StateLive, ProgressPct: 80, PreGameProb: 0.5, LiveProb: 0.9, Counts: true, HasLive: true},
		})
		assert.True(t, got.Show)
		assert.Equal(t, progress.StateBusted, got.State)
		assert.Equal(t, "lost", got.Tone)
		assert.Zero(t, got.LiveProb)
		assert.Equal(t, 1, got.LostCount)
		assert.Equal(t, "1/3 hit · 1 lost", got.Summary)
	})

	t.Run("all cashed parlay reaches 100%", func(t *testing.T) {
		t.Parallel()
		got := progress.EvaluateSlip([]progress.LegProgress{
			{
				State:       progress.StateCashed,
				ProgressPct: 100,
				PreGameProb: 0.5,
				LiveProb:    1.0,
				Counts:      true,
				HasLive:     true,
			},
			{
				State:       progress.StateCashed,
				ProgressPct: 100,
				PreGameProb: 0.4,
				LiveProb:    1.0,
				Counts:      true,
				HasLive:     true,
			},
			{State: progress.StateVoid, Counts: false, HasLive: true},
		})
		assert.True(t, got.Show)
		assert.Equal(t, progress.StateCashed, got.State)
		assert.Equal(t, "won", got.Tone)
		assert.InDelta(t, 1.0, got.LiveProb, 1e-9)
		assert.InDelta(t, 100.0, got.ProgressPct, 1e-9)
		assert.Equal(t, "2/2 hit", got.Summary)
	})

	t.Run("all pushed or voided legs", func(t *testing.T) {
		t.Parallel()
		got := progress.EvaluateSlip([]progress.LegProgress{
			{State: progress.StatePush, Counts: false, HasLive: true},
			{State: progress.StateVoid, Counts: false, HasLive: true},
		})
		assert.True(t, got.Show)
		assert.Equal(t, progress.StatePush, got.State)
		assert.Equal(t, "neutral", got.Tone)
		assert.Equal(t, "Push", got.Summary)
	})
}

func TestEvaluatePlayerPropsSituational(t *testing.T) {
	t.Parallel()

	box := &espn.BoxScore{
		HasStats: true,
		Players: []espn.PlayerBoxStats{
			{
				PlayerID:    "qb1",
				DisplayName: "Josh Allen",
				TeamAbbrev:  "BUF",
				Passing:     espn.PassingStats{PassingYards: 180, PassingTDs: 1},
			},
			{
				PlayerID:    "rb1",
				DisplayName: "James Cook",
				TeamAbbrev:  "BUF",
				Rushing:     espn.RushingStats{RushingAttempts: 12, RushingYards: 55},
			},
			{
				PlayerID:    "k1",
				DisplayName: "Tyler Bass",
				TeamAbbrev:  "BUF",
				Kicking:     espn.KickingStats{FieldGoalsMade: 1, ExtraPointsMade: 2},
			},
		},
	}

	t.Run("kickoff anchoring ignores opening drive situation", func(t *testing.T) {
		t.Parallel()
		kickoff := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(0), AwayScore: new(0), Period: new(1), Clock: new("15:00"),
			Situation: new("BUF · 1st & 10 at BUF 25"),
		}
		emptyBox := &espn.BoxScore{
			HasStats: true,
			Players: []espn.PlayerBoxStats{
				{PlayerID: "qb1", DisplayName: "Josh Allen", TeamAbbrev: "BUF"},
				{PlayerID: "rb1", DisplayName: "James Cook", TeamAbbrev: "BUF"},
				{PlayerID: "k1", DisplayName: "Tyler Bass", TeamAbbrev: "BUF"},
			},
		}
		legs := []db.Leg{
			{
				MarketType: "PASS_YDS", PlayerID: new("qb1"), Team: new("BUF"),
				Side: new("OVER"), Line: new(255.5), Odds: -110, Result: parlay.Pending,
			},
			{
				MarketType: "RUSH_YDS", PlayerID: new("rb1"), Team: new("BUF"),
				Side: new("OVER"), Line: new(64.5), Odds: -110, Result: parlay.Pending,
			},
			{
				MarketType: "PASS_TDS", PlayerID: new("qb1"), Team: new("BUF"),
				Side: new("OVER"), Line: new(1.5), Odds: -110, Result: parlay.Pending,
			},
			{
				MarketType: "ANYTIME_TD", PlayerID: new("rb1"), Team: new("BUF"),
				Side: new("YES"), Odds: 120, Result: parlay.Pending,
			},
			{
				MarketType: "KICKER_PTS", PlayerID: new("k1"), Team: new("BUF"),
				Side: new("OVER"), Line: new(7.5), Odds: -110, Result: parlay.Pending,
			},
		}
		for _, leg := range legs {
			got := progress.EvaluateLeg(leg, kickoff, emptyBox)
			assert.InDelta(t, got.PreGameProb, got.LiveProb, 1e-4, "market %s", leg.MarketType)
		}
	})

	t.Run("trailing vs leading game scripts in Q4", func(t *testing.T) {
		t.Parallel()
		trailing := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(14), AwayScore: new(28), Period: new(4), Clock: new("10:00"),
		}
		tied := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(21), AwayScore: new(21), Period: new(4), Clock: new("10:00"),
		}
		leading := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(28), AwayScore: new(14), Period: new(4), Clock: new("10:00"),
		}

		passYds := db.Leg{
			MarketType: "PASS_YDS", PlayerID: new("qb1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(255.5), Odds: -110, Result: parlay.Pending,
		}
		passTDs := db.Leg{
			MarketType: "PASS_TDS", PlayerID: new("qb1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(1.5), Odds: -110, Result: parlay.Pending,
		}
		rushAtt := db.Leg{
			MarketType: "RUSH_ATT", PlayerID: new("rb1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(16.5), Odds: -110, Result: parlay.Pending,
		}
		rushYds := db.Leg{
			MarketType: "RUSH_YDS", PlayerID: new("rb1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(72.5), Odds: -110, Result: parlay.Pending,
		}

		assert.Greater(
			t,
			progress.EvaluateLeg(passYds, trailing, box).LiveProb,
			progress.EvaluateLeg(passYds, tied, box).LiveProb,
		)
		assert.Greater(
			t,
			progress.EvaluateLeg(passTDs, trailing, box).LiveProb,
			progress.EvaluateLeg(passTDs, tied, box).LiveProb,
		)
		assert.Greater(
			t,
			progress.EvaluateLeg(rushAtt, leading, box).LiveProb,
			progress.EvaluateLeg(rushAtt, trailing, box).LiveProb,
		)
		assert.Greater(
			t,
			progress.EvaluateLeg(rushYds, leading, box).LiveProb,
			progress.EvaluateLeg(rushYds, trailing, box).LiveProb,
		)
	})

	t.Run("OT neutrality", func(t *testing.T) {
		t.Parallel()
		otTied := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(24), AwayScore: new(24), Period: new(5), Clock: new("8:00"),
		}
		otMargin := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(24), AwayScore: new(30), Period: new(5), Clock: new("8:00"),
		}
		passYds := db.Leg{
			MarketType: "PASS_YDS", PlayerID: new("qb1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(255.5), Odds: -110, Result: parlay.Pending,
		}
		assert.InDelta(
			t,
			progress.EvaluateLeg(passYds, otTied, box).LiveProb,
			progress.EvaluateLeg(passYds, otMargin, box).LiveProb,
			1e-9,
		)
	})

	t.Run("red zone vs 4th down FG range boosts", func(t *testing.T) {
		t.Parallel()
		neutralDrive := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(17), AwayScore: new(17), Period: new(3), Clock: new("6:00"),
			Situation: new("BUF · 1st & 10 at BUF 25"),
		}
		redZone := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(17), AwayScore: new(17), Period: new(3), Clock: new("6:00"),
			Situation: new("BUF · 1st & Goal at KC 5"),
		}
		fgRange4th := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(17), AwayScore: new(17), Period: new(3), Clock: new("6:00"),
			Situation: new("BUF · 4th & 8 at KC 22"),
		}

		rbTD := db.Leg{
			MarketType: "ANYTIME_TD", PlayerID: new("rb1"), Team: new("BUF"),
			Side: new("YES"), Odds: 120, Result: parlay.Pending,
		}
		passTDs := db.Leg{
			MarketType: "PASS_TDS", PlayerID: new("qb1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(1.5), Odds: -110, Result: parlay.Pending,
		}
		kickerPts := db.Leg{
			MarketType: "KICKER_PTS", PlayerID: new("k1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(7.5), Odds: -110, Result: parlay.Pending,
		}

		assert.Greater(
			t,
			progress.EvaluateLeg(rbTD, redZone, box).LiveProb,
			progress.EvaluateLeg(rbTD, neutralDrive, box).LiveProb,
		)
		assert.Greater(
			t,
			progress.EvaluateLeg(passTDs, redZone, box).LiveProb,
			progress.EvaluateLeg(passTDs, neutralDrive, box).LiveProb,
		)
		assert.Greater(
			t,
			progress.EvaluateLeg(kickerPts, fgRange4th, box).LiveProb,
			progress.EvaluateLeg(kickerPts, neutralDrive, box).LiveProb,
		)
		assert.InDelta(
			t,
			progress.EvaluateLeg(rbTD, fgRange4th, box).LiveProb,
			progress.EvaluateLeg(rbTD, neutralDrive, box).LiveProb,
			1e-9,
		)
	})

	t.Run("leg.Team nil resolution and unknown-team fallback", func(t *testing.T) {
		t.Parallel()
		trailing := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(14), AwayScore: new(28), Period: new(4), Clock: new("10:00"),
		}
		tied := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(21), AwayScore: new(21), Period: new(4), Clock: new("10:00"),
		}

		withTeam := db.Leg{
			MarketType: "PASS_YDS", PlayerID: new("qb1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(255.5), Odds: -110, Result: parlay.Pending,
		}
		nilTeamViaBox := db.Leg{
			MarketType: "PASS_YDS", PlayerID: new("qb1"),
			Side: new("OVER"), Line: new(255.5), Odds: -110, Result: parlay.Pending,
		}
		nilTeamViaTag := db.Leg{
			MarketType: "PASS_TDS", PlayerName: new("Absent QB (BUF)"),
			Side: new("OVER"), Line: new(0.5), Odds: -150, Result: parlay.Pending,
		}
		unknownTeam := db.Leg{
			MarketType: "PASS_TDS", PlayerName: new("Absent QB (NYJ)"),
			Side: new("OVER"), Line: new(0.5), Odds: -150, Result: parlay.Pending,
		}

		// nil leg.Team resolves via box.Players[i].TeamAbbrev.
		assert.InDelta(
			t,
			progress.EvaluateLeg(withTeam, trailing, box).LiveProb,
			progress.EvaluateLeg(nilTeamViaBox, trailing, box).LiveProb,
			1e-9,
		)
		// Absent player with (BUF) tag resolves via StripPlayerTag and gets trailing boost vs tied.
		assert.Greater(
			t,
			progress.EvaluateLeg(nilTeamViaTag, trailing, box).LiveProb,
			progress.EvaluateLeg(nilTeamViaTag, tied, box).LiveProb,
		)
		// Unknown team falls back neutrally: trailing matches tied.
		assert.InDelta(
			t,
			progress.EvaluateLeg(unknownTeam, trailing, box).LiveProb,
			progress.EvaluateLeg(unknownTeam, tied, box).LiveProb,
			1e-9,
		)
	})

	t.Run("Over/Under symmetry at p0=0.50 under trailing script", func(t *testing.T) {
		t.Parallel()
		trailing := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(14), AwayScore: new(28), Period: new(4), Clock: new("10:00"),
		}
		over := progress.EvaluateLeg(db.Leg{
			MarketType: "PASS_YDS", PlayerID: new("qb1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(255.5), Odds: 100, Result: parlay.Pending,
		}, trailing, box)
		under := progress.EvaluateLeg(db.Leg{
			MarketType: "PASS_YDS", PlayerID: new("qb1"), Team: new("BUF"),
			Side: new("UNDER"), Line: new(255.5), Odds: 100, Result: parlay.Pending,
		}, trailing, box)
		assert.InDelta(t, 1.0, over.LiveProb+under.LiveProb, 1e-6)
	})
}

func TestBlowoutStarterPullDampening(t *testing.T) {
	t.Parallel()

	box := &espn.BoxScore{
		HasStats: true,
		Players: []espn.PlayerBoxStats{
			{
				PlayerID:    "qb1",
				DisplayName: "Josh Allen",
				TeamAbbrev:  "BUF",
				Passing:     espn.PassingStats{PassingYards: 210, PassingTDs: 1},
			},
			{
				PlayerID:    "wr1",
				DisplayName: "Khalil Shakir",
				TeamAbbrev:  "BUF",
				Receiving:   espn.ReceivingStats{Receptions: 4, ReceivingYards: 55},
			},
			{
				PlayerID:    "rb1",
				DisplayName: "James Cook",
				TeamAbbrev:  "BUF",
				Rushing:     espn.RushingStats{RushingYards: 55},
			},
		},
	}

	makeQ4Game := func(bufScore, kcScore int) *db.Game {
		return &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(bufScore), AwayScore: new(kcScore),
			Period: new(4), Clock: new("10:00"),
		}
	}

	t.Run("Q4 24-point lead dampens passing, receiving, and TD props below 10-point lead", func(t *testing.T) {
		t.Parallel()
		lead10 := makeQ4Game(24, 14)
		lead24 := makeQ4Game(31, 7)

		passYds := db.Leg{
			MarketType: "PASS_YDS", PlayerID: new("qb1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(275.5), Odds: -110, Result: parlay.Pending,
		}
		recYds := db.Leg{
			MarketType: "REC_YDS", PlayerID: new("wr1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(85.5), Odds: -110, Result: parlay.Pending,
		}
		passTDs := db.Leg{
			MarketType: "PASS_TDS", PlayerID: new("qb1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(1.5), Odds: -110, Result: parlay.Pending,
		}
		anytimeTD := db.Leg{
			MarketType: "ANYTIME_TD", PlayerID: new("wr1"), Team: new("BUF"),
			Side: new("YES"), Odds: 150, Result: parlay.Pending,
		}

		for _, leg := range []db.Leg{passYds, recYds, passTDs, anytimeTD} {
			lp10 := progress.EvaluateLeg(leg, lead10, box)
			lp24 := progress.EvaluateLeg(leg, lead24, box)
			assert.Less(t, lp24.LiveProb, lp10.LiveProb, "expected 24-pt lead to dampen %s", leg.MarketType)
		}
	})

	t.Run("Q4 28-point lead dampens more sharply than 21-point lead", func(t *testing.T) {
		t.Parallel()
		lead21 := makeQ4Game(28, 7)
		lead28 := makeQ4Game(35, 7)

		passYds := db.Leg{
			MarketType: "PASS_YDS", PlayerID: new("qb1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(275.5), Odds: -110, Result: parlay.Pending,
		}
		recYds := db.Leg{
			MarketType: "REC_YDS", PlayerID: new("wr1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(85.5), Odds: -110, Result: parlay.Pending,
		}

		assert.Less(
			t,
			progress.EvaluateLeg(passYds, lead28, box).LiveProb,
			progress.EvaluateLeg(passYds, lead21, box).LiveProb,
		)
		assert.Less(
			t,
			progress.EvaluateLeg(recYds, lead28, box).LiveProb,
			progress.EvaluateLeg(recYds, lead21, box).LiveProb,
		)
	})

	t.Run("Q4 24-point lead dampens rushing props below 20-point lead", func(t *testing.T) {
		t.Parallel()
		lead20 := makeQ4Game(27, 7)
		lead24 := makeQ4Game(31, 7)

		rushYds := db.Leg{
			MarketType: "RUSH_YDS", PlayerID: new("rb1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(85.5), Odds: -110, Result: parlay.Pending,
		}

		assert.Less(
			t,
			progress.EvaluateLeg(rushYds, lead24, box).LiveProb,
			progress.EvaluateLeg(rushYds, lead20, box).LiveProb,
		)
	})

	t.Run("Q4 24-point deficit mildly dampens props below 14-point deficit", func(t *testing.T) {
		t.Parallel()
		down14 := makeQ4Game(10, 24)
		down24 := makeQ4Game(10, 34)

		passYds := db.Leg{
			MarketType: "PASS_YDS", PlayerID: new("qb1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(275.5), Odds: -110, Result: parlay.Pending,
		}

		assert.Less(
			t,
			progress.EvaluateLeg(passYds, down24, box).LiveProb,
			progress.EvaluateLeg(passYds, down14, box).LiveProb,
		)
	})

	t.Run("Q3 and OT stay unaffected by blowout dampener", func(t *testing.T) {
		t.Parallel()
		q3Lead21 := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(28), AwayScore: new(7), Period: new(3), Clock: new("5:00"),
		}
		q3Lead28 := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(35), AwayScore: new(7), Period: new(3), Clock: new("5:00"),
		}
		otTie := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(21), AwayScore: new(21), Period: new(5), Clock: new("5:00"),
		}
		otBlowout := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(49), AwayScore: new(21), Period: new(5), Clock: new("5:00"),
		}

		passYds := db.Leg{
			MarketType: "PASS_YDS", PlayerID: new("qb1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(275.5), Odds: -110, Result: parlay.Pending,
		}

		assert.InDelta(
			t,
			progress.EvaluateLeg(passYds, q3Lead21, box).LiveProb,
			progress.EvaluateLeg(passYds, q3Lead28, box).LiveProb,
			1e-9,
		)
		assert.InDelta(
			t,
			progress.EvaluateLeg(passYds, otTie, box).LiveProb,
			progress.EvaluateLeg(passYds, otBlowout, box).LiveProb,
			1e-9,
		)
	})
}

func TestEvaluateMultiTDs(t *testing.T) {
	t.Parallel()

	kickoffGame := &db.Game{
		HomeTeam:  "BUF",
		AwayTeam:  "KC",
		Status:    db.GameLive,
		HomeScore: new(0),
		AwayScore: new(0),
		Period:    new(1),
		Clock:     new("15:00"),
	}
	midGame := &db.Game{
		HomeTeam:  "BUF",
		AwayTeam:  "KC",
		Status:    db.GameLive,
		HomeScore: new(21),
		AwayScore: new(17),
		Period:    new(3),
		Clock:     new("7:30"),
	}

	t.Run("kickoff anchor matches pre-game implied probability", func(t *testing.T) {
		t.Parallel()
		emptyBox := &espn.BoxScore{
			HasStats: true,
			Players:  []espn.PlayerBoxStats{{PlayerID: "rb1", TeamAbbrev: "BUF"}},
		}
		for _, tc := range []struct {
			name string
			line float64
			odds int
		}{
			{name: "2+ TDs", line: 1.5, odds: 450},
			{name: "3+ TDs", line: 2.5, odds: 1800},
		} {
			leg := db.Leg{
				MarketType: "ANYTIME_TD",
				PlayerID:   new("rb1"),
				Team:       new("BUF"),
				Side:       new("YES"),
				Line:       new(tc.line),
				Odds:       tc.odds,
				Result:     parlay.Pending,
			}
			got := progress.EvaluateLeg(leg, kickoffGame, emptyBox)
			assert.Equal(t, progress.StateLive, got.State, tc.name)
			assert.InDelta(t, got.PreGameProb, got.LiveProb, 1e-4, tc.name)
		}
	})

	t.Run("2+ TDs tracks progress, excludes passing TDs, and cashes at 2", func(t *testing.T) {
		t.Parallel()
		leg := db.Leg{
			MarketType: "ANYTIME_TD",
			PlayerID:   new("rb1"),
			Team:       new("BUF"),
			Side:       new("YES"),
			Line:       new(1.5),
			Odds:       450,
			Result:     parlay.Pending,
		}

		zeroBox := &espn.BoxScore{
			HasStats: true,
			Players: []espn.PlayerBoxStats{{
				PlayerID:   "rb1",
				TeamAbbrev: "BUF",
				Passing:    espn.PassingStats{PassingTDs: 3},
			}},
		}
		zero := progress.EvaluateLeg(leg, midGame, zeroBox)
		assert.Equal(t, progress.StateLive, zero.State)
		assert.Equal(t, "0 / 2 TD", zero.StatLabel)
		assert.InDelta(t, 0.0, zero.ProgressPct, 1e-9)

		oneBox := &espn.BoxScore{
			HasStats: true,
			Players: []espn.PlayerBoxStats{{
				PlayerID:   "rb1",
				TeamAbbrev: "BUF",
				Rushing:    espn.RushingStats{RushingTDs: 1},
			}},
		}
		one := progress.EvaluateLeg(leg, midGame, oneBox)
		assert.Equal(t, progress.StateLive, one.State)
		assert.Equal(t, "1 / 2 TD", one.StatLabel)
		assert.InDelta(t, 50.0, one.ProgressPct, 1e-9)
		assert.Greater(t, one.LiveProb, zero.LiveProb)

		twoBox := &espn.BoxScore{
			HasStats: true,
			Players: []espn.PlayerBoxStats{{
				PlayerID:   "rb1",
				TeamAbbrev: "BUF",
				Rushing:    espn.RushingStats{RushingTDs: 1},
				Receiving:  espn.ReceivingStats{ReceivingTDs: 1},
			}},
		}
		two := progress.EvaluateLeg(leg, midGame, twoBox)
		assert.Equal(t, progress.StateCashed, two.State)
		assert.Equal(t, "2 / 2 TD", two.StatLabel)
		assert.InDelta(t, 100.0, two.ProgressPct, 1e-9)
		assert.InDelta(t, 1.0, two.LiveProb, 1e-9)
	})

	t.Run("3+ TDs tracks progress and cashes at 3", func(t *testing.T) {
		t.Parallel()
		leg := db.Leg{
			MarketType: "ANYTIME_TD",
			PlayerID:   new("rb1"),
			Team:       new("BUF"),
			Side:       new("YES"),
			Line:       new(2.5),
			Odds:       1800,
			Result:     parlay.Pending,
		}

		twoBox := &espn.BoxScore{
			HasStats: true,
			Players: []espn.PlayerBoxStats{{
				PlayerID:   "rb1",
				TeamAbbrev: "BUF",
				Rushing:    espn.RushingStats{RushingTDs: 2},
			}},
		}
		two := progress.EvaluateLeg(leg, midGame, twoBox)
		assert.Equal(t, progress.StateLive, two.State)
		assert.Equal(t, "2 / 3 TD", two.StatLabel)
		assert.InDelta(t, 200.0/3.0, two.ProgressPct, 1e-6)

		threeBox := &espn.BoxScore{
			HasStats: true,
			Players: []espn.PlayerBoxStats{{
				PlayerID:   "rb1",
				TeamAbbrev: "BUF",
				Rushing:    espn.RushingStats{RushingTDs: 2},
				OtherTDs:   1,
			}},
		}
		three := progress.EvaluateLeg(leg, midGame, threeBox)
		assert.Equal(t, progress.StateCashed, three.State)
		assert.Equal(t, "3 / 3 TD", three.StatLabel)
		assert.InDelta(t, 100.0, three.ProgressPct, 1e-9)
		assert.InDelta(t, 1.0, three.LiveProb, 1e-9)
	})
}

func TestEvaluateExpandedPlayerProps(t *testing.T) {
	t.Parallel()

	kickoffGame := &db.Game{
		HomeTeam:  "BUF",
		AwayTeam:  "KC",
		Status:    db.GameLive,
		HomeScore: new(0),
		AwayScore: new(0),
		Period:    new(1),
		Clock:     new("15:00"),
	}
	emptyBox := &espn.BoxScore{
		HasStats: true,
		Players:  []espn.PlayerBoxStats{{PlayerID: "p1", DisplayName: "Test Player", TeamAbbrev: "BUF"}},
	}

	t.Run("all 14 new markets anchor at kickoff and return StateLive with segments", func(t *testing.T) {
		t.Parallel()
		markets := []struct {
			market string
			line   float64
		}{
			{"PASS_COMP", 22.5},
			{"PASS_ATT", 33.5},
			{"PASS_INT", 0.5},
			{"PASS_RUSH_YDS", 265.5},
			{"LONGEST_RUSH", 15.5},
			{"RUSH_TDS", 0.5},
			{"TARGETS", 7.5},
			{"LONGEST_REC", 22.5},
			{"REC_TDS", 0.5},
			{"FG_MADE", 1.5},
			{"XP_MADE", 2.5},
			{"SACKS", 0.5},
			{"SOLO_TACKLES", 3.5},
			{"TACKLES_ASSISTS", 6.5},
		}
		for _, tc := range markets {
			leg := db.Leg{
				MarketType: tc.market,
				PlayerID:   new("p1"),
				Team:       new("BUF"),
				Side:       new("OVER"),
				Line:       new(tc.line),
				Odds:       -110,
				Result:     parlay.Pending,
			}
			got := progress.EvaluateLeg(leg, kickoffGame, emptyBox)
			assert.Equal(t, progress.StateLive, got.State, tc.market)
			assert.True(t, got.HasLive, tc.market)
			assert.True(t, got.Counts, tc.market)
			assert.NotEmpty(t, got.Segments, tc.market)
			assert.InDelta(t, got.PreGameProb, got.LiveProb, 1e-4, tc.market)
		}
	})

	midGame := &db.Game{
		HomeTeam:  "BUF",
		AwayTeam:  "KC",
		Status:    db.GameLive,
		HomeScore: new(17),
		AwayScore: new(14),
		Period:    new(3),
		Clock:     new("6:00"),
	}
	activeBox := &espn.BoxScore{
		HasStats: true,
		Players: []espn.PlayerBoxStats{{
			PlayerID:    "p1",
			DisplayName: "Test Player",
			TeamAbbrev:  "BUF",
			Passing: espn.PassingStats{
				Completions:     24,
				PassingAttempts: 36,
				PassingYards:    240,
				Interceptions:   1,
			},
			Rushing: espn.RushingStats{
				RushingYards: 35,
				RushingTDs:   1,
				LongRushing:  22,
			},
			Receiving: espn.ReceivingStats{
				Targets:       9,
				ReceivingTDs:  1,
				LongReception: 31,
			},
			Kicking: espn.KickingStats{
				FieldGoalsMade:  2,
				ExtraPointsMade: 3,
			},
			Defense: espn.DefensiveStats{
				Sacks:        1.5,
				SoloTackles:  5,
				TotalTackles: 8,
			},
		}},
	}

	t.Run("monotonic new markets settle early when crossed live", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			market    string
			side      string
			line      float64
			wantState progress.State
			wantLabel string
		}{
			{"PASS_COMP", "OVER", 22.5, progress.StateCashed, "24 / 22.5 comp"},
			{"PASS_ATT", "UNDER", 33.5, progress.StateBusted, "36 / 33.5 att"},
			{"PASS_INT", "OVER", 0.5, progress.StateCashed, "1 / 0.5 INT"},
			{"LONGEST_RUSH", "OVER", 18.5, progress.StateCashed, "22 / 18.5 yds"},
			{"RUSH_TDS", "UNDER", 0.5, progress.StateBusted, "1 / 0.5 TD"},
			{"TARGETS", "OVER", 8.5, progress.StateCashed, "9 / 8.5 tgts"},
			{"LONGEST_REC", "OVER", 29.5, progress.StateCashed, "31 / 29.5 yds"},
			{"REC_TDS", "OVER", 0.5, progress.StateCashed, "1 / 0.5 TD"},
			{"FG_MADE", "OVER", 1.5, progress.StateCashed, "2 / 1.5 FG"},
			{"XP_MADE", "UNDER", 2.5, progress.StateBusted, "3 / 2.5 XP"},
			{"SACKS", "OVER", 0.5, progress.StateCashed, "1.5 / 0.5 sacks"},
			{"SOLO_TACKLES", "OVER", 4.5, progress.StateCashed, "5 / 4.5 tkl"},
			{"TACKLES_ASSISTS", "UNDER", 7.5, progress.StateBusted, "8 / 7.5 tkl"},
		}
		for _, tc := range tests {
			leg := db.Leg{
				MarketType: tc.market,
				PlayerID:   new("p1"),
				Team:       new("BUF"),
				Side:       new(tc.side),
				Line:       new(tc.line),
				Odds:       -110,
				Result:     parlay.Pending,
			}
			got := progress.EvaluateLeg(leg, midGame, activeBox)
			assert.Equal(t, tc.wantState, got.State, tc.market)
			assert.Equal(t, tc.wantLabel, got.StatLabel, tc.market)
			assert.NotEmpty(t, got.Segments, tc.market)
		}
	})

	t.Run("PASS_RUSH_YDS stays live when above line", func(t *testing.T) {
		t.Parallel()
		leg := db.Leg{
			MarketType: "PASS_RUSH_YDS",
			PlayerID:   new("p1"),
			Team:       new("BUF"),
			Side:       new("OVER"),
			Line:       new(260.5),
			Odds:       -110,
			Result:     parlay.Pending,
		}
		got := progress.EvaluateLeg(leg, midGame, activeBox)
		assert.Equal(t, progress.StateLive, got.State)
		assert.Equal(t, "275 / 260.5 yds", got.StatLabel)
		assert.InDelta(t, 100.0, got.ProgressPct, 1e-6)
		assert.NotEmpty(t, got.Segments)
	})

	t.Run("script multiplier and blowout dampener apply to new markets", func(t *testing.T) {
		t.Parallel()
		trailing := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(14), AwayScore: new(28), Period: new(4), Clock: new("10:00"),
		}
		tied := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(21), AwayScore: new(21), Period: new(4), Clock: new("10:00"),
		}
		leading := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(28), AwayScore: new(14), Period: new(4), Clock: new("10:00"),
		}
		blowoutLead := &db.Game{
			HomeTeam: "BUF", AwayTeam: "KC", Status: db.GameLive,
			HomeScore: new(38), AwayScore: new(7), Period: new(4), Clock: new("10:00"),
		}
		partialBox := &espn.BoxScore{
			HasStats: true,
			Players: []espn.PlayerBoxStats{{
				PlayerID: "p1", TeamAbbrev: "BUF",
				Passing: espn.PassingStats{Completions: 15},
				Rushing: espn.RushingStats{LongRushing: 10},
				Kicking: espn.KickingStats{FieldGoalsMade: 1},
				Defense: espn.DefensiveStats{Sacks: 0},
			}},
		}

		passComp := db.Leg{
			MarketType: "PASS_COMP", PlayerID: new("p1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(22.5), Odds: -110, Result: parlay.Pending,
		}
		assert.Greater(
			t,
			progress.EvaluateLeg(passComp, trailing, partialBox).LiveProb,
			progress.EvaluateLeg(passComp, tied, partialBox).LiveProb,
		)
		assert.Less(
			t,
			progress.EvaluateLeg(passComp, blowoutLead, partialBox).LiveProb,
			progress.EvaluateLeg(passComp, leading, partialBox).LiveProb,
		)

		longRush := db.Leg{
			MarketType: "LONGEST_RUSH", PlayerID: new("p1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(18.5), Odds: -110, Result: parlay.Pending,
		}
		assert.Greater(
			t,
			progress.EvaluateLeg(longRush, leading, partialBox).LiveProb,
			progress.EvaluateLeg(longRush, trailing, partialBox).LiveProb,
		)

		fgMade := db.Leg{
			MarketType: "FG_MADE", PlayerID: new("p1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(1.5), Odds: -110, Result: parlay.Pending,
		}
		assert.Less(
			t,
			progress.EvaluateLeg(fgMade, blowoutLead, partialBox).LiveProb,
			progress.EvaluateLeg(fgMade, leading, partialBox).LiveProb,
		)

		sacks := db.Leg{
			MarketType: "SACKS", PlayerID: new("p1"), Team: new("BUF"),
			Side: new("OVER"), Line: new(0.5), Odds: -110, Result: parlay.Pending,
		}
		assert.InDelta(
			t,
			progress.EvaluateLeg(sacks, leading, partialBox).LiveProb,
			progress.EvaluateLeg(sacks, blowoutLead, partialBox).LiveProb,
			1e-9,
		)
	})
}
