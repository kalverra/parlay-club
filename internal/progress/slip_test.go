package progress_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
)

func TestEvaluateSlipFromGames(t *testing.T) {
	t.Parallel()

	t.Run("empty legs", func(t *testing.T) {
		t.Parallel()
		got := progress.EvaluateSlipFromGames(nil, nil, nil)
		assert.Empty(t, got.Legs)
		assert.Equal(t, progress.StateScheduled, got.Slip.State)
		assert.False(t, got.Slip.Show)
	})

	t.Run("live and final box scores decoded for prop legs", func(t *testing.T) {
		t.Parallel()
		liveBox, err := json.Marshal(espn.BoxScore{
			HasStats: true,
			Players: []espn.PlayerBoxStats{
				{
					PlayerID:    "p-allen",
					DisplayName: "Josh Allen",
					TeamAbbrev:  "BUF",
					Passing:     espn.PassingStats{PassingYards: 240},
				},
			},
		})
		require.NoError(t, err)
		finalBox, err := json.Marshal(espn.BoxScore{
			HasStats: true,
			Players: []espn.PlayerBoxStats{
				{
					PlayerID:    "p-kelce",
					DisplayName: "Travis Kelce",
					TeamAbbrev:  "KC",
					Receiving:   espn.ReceivingStats{ReceivingYards: 85},
				},
			},
		})
		require.NoError(t, err)

		games := []db.Game{
			{
				ID:           "g-live",
				HomeTeam:     "BUF",
				AwayTeam:     "MIA",
				Status:       db.GameLive,
				HomeScore:    new(14),
				AwayScore:    new(10),
				Period:       new(3),
				Clock:        new("07:30"),
				BoxScoreJSON: new(string(liveBox)),
			},
			{
				ID:           "g-final",
				HomeTeam:     "KC",
				AwayTeam:     "DEN",
				Status:       db.GameFinal,
				HomeScore:    new(24),
				AwayScore:    new(17),
				BoxScoreJSON: new(string(finalBox)),
			},
		}
		legs := []db.Leg{
			{
				ID:         1,
				GameID:     new("g-live"),
				MarketType: "PASS_YDS",
				PlayerID:   new("p-allen"),
				PlayerName: new("Josh Allen"),
				Side:       new("OVER"),
				Line:       new(275.5),
				Odds:       -110,
				Result:     parlay.Pending,
			},
			{
				ID:         2,
				GameID:     new("g-final"),
				MarketType: "REC_YDS",
				PlayerID:   new("p-kelce"),
				PlayerName: new("Travis Kelce"),
				Side:       new("OVER"),
				Line:       new(65.5),
				Odds:       -110,
				Result:     parlay.Won,
			},
		}

		got := progress.EvaluateSlipFromGames(legs, games, nil)
		require.Len(t, got.Legs, 2)

		assert.Equal(t, progress.StateLive, got.Legs[1].State)
		assert.Contains(t, got.Legs[1].StatLabel, "240")
		assert.True(t, got.Legs[1].HasLive)

		assert.Equal(t, progress.StateCashed, got.Legs[2].State)
		assert.Contains(t, got.Legs[2].PlayerStatLine, "85")

		assert.True(t, got.Slip.Show)
		assert.Equal(t, progress.StateLive, got.Slip.State)
		assert.Equal(t, 2, got.Slip.TotalCount)
		assert.Equal(t, 1, got.Slip.HitCount)
		assert.Equal(t, 1, got.Slip.LiveCount)
	})

	t.Run("malformed box score JSON fails soft", func(t *testing.T) {
		t.Parallel()
		games := []db.Game{
			{
				ID:           "g-bad",
				HomeTeam:     "BUF",
				AwayTeam:     "KC",
				Status:       db.GameLive,
				HomeScore:    new(14),
				AwayScore:    new(7),
				Period:       new(2),
				Clock:        new("05:00"),
				BoxScoreJSON: new("{not-json"),
			},
		}
		legs := []db.Leg{
			{
				ID:         1,
				GameID:     new("g-bad"),
				MarketType: "SPREAD",
				Team:       new("BUF"),
				Line:       new(-3.5),
				Odds:       -110,
				Result:     parlay.Pending,
			},
			{
				ID:         2,
				GameID:     new("g-bad"),
				MarketType: "PASS_YDS",
				PlayerName: new("Josh Allen"),
				Side:       new("OVER"),
				Line:       new(250.5),
				Odds:       -110,
				Result:     parlay.Pending,
			},
		}

		got := progress.EvaluateSlipFromGames(legs, games, nil)
		require.Len(t, got.Legs, 2)
		assert.Equal(t, progress.StateLive, got.Legs[1].State)
		assert.Contains(t, got.Legs[1].StatLabel, "BUF 14-7")
		assert.Equal(t, progress.StateLive, got.Legs[2].State)
		assert.Empty(t, got.Legs[2].PlayerStatLine)
	})

	t.Run("unlinked and unknown game legs", func(t *testing.T) {
		t.Parallel()
		legs := []db.Leg{
			{
				ID:         1,
				GameID:     nil,
				MarketType: "ML",
				Team:       new("BUF"),
				Odds:       -120,
				Result:     parlay.Pending,
			},
			{
				ID:         2,
				GameID:     new("missing-game"),
				MarketType: "SPREAD",
				Team:       new("KC"),
				Line:       new(-3.5),
				Odds:       -110,
				Result:     parlay.Pending,
			},
		}

		got := progress.EvaluateSlipFromGames(legs, nil, nil)
		require.Len(t, got.Legs, 2)
		assert.Equal(t, progress.StateScheduled, got.Legs[1].State)
		assert.Equal(t, progress.StateScheduled, got.Legs[2].State)
		assert.False(t, got.Slip.Show)
		assert.Equal(t, 2, got.Slip.ScheduledCount)
	})

	t.Run("fair prob overrides and pushed legs", func(t *testing.T) {
		t.Parallel()
		games := []db.Game{
			{
				ID:        "g-1",
				HomeTeam:  "BUF",
				AwayTeam:  "KC",
				Status:    db.GameLive,
				HomeScore: new(0),
				AwayScore: new(0),
				Period:    new(1),
				Clock:     new("15:00"),
			},
		}
		legs := []db.Leg{
			{
				ID:         1,
				GameID:     new("g-1"),
				MarketType: "SPREAD",
				Team:       new("BUF"),
				Line:       new(-3.5),
				Odds:       -110,
				Result:     parlay.Pending,
			},
			{
				ID:         2,
				GameID:     new("g-1"),
				MarketType: "TOTAL",
				Side:       new("OVER"),
				Line:       new(45.0),
				Odds:       -110,
				Result:     parlay.Push,
			},
			{
				ID:         3,
				GameID:     new("g-1"),
				MarketType: "ML",
				Team:       new("KC"),
				Odds:       100,
				Result:     parlay.Void,
			},
		}
		fairProbs := map[int64]float64{1: 0.62}

		got := progress.EvaluateSlipFromGames(legs, games, fairProbs)
		require.Len(t, got.Legs, 3)
		assert.InDelta(t, 0.62, got.Legs[1].PreGameProb, 1e-9)
		assert.False(t, got.Legs[2].Counts)
		assert.False(t, got.Legs[3].Counts)
		assert.Equal(t, 1, got.Slip.TotalCount)
		assert.InDelta(t, 0.62, got.Slip.PreGameProb, 1e-9)
		assert.True(t, got.Slip.Show)
	})
}
