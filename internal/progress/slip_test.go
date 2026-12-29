package progress_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
)

func TestWeekEvaluate(t *testing.T) {
	t.Parallel()

	t.Run("empty legs", func(t *testing.T) {
		t.Parallel()
		got := progress.NewWeek(nil, nil).Evaluate(nil)
		assert.Empty(t, got.Legs)
		assert.Equal(t, progress.StateScheduled, got.Slip.State)
		assert.False(t, got.Slip.Show)
		assert.True(t, got.EarliestLiveKickoff.IsZero())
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

		week := progress.NewWeek(games, nil)
		got := week.Evaluate(legs)
		require.Len(t, got.Legs, 2)

		g, box := week.Game("g-live")
		require.NotNil(t, g)
		require.NotNil(t, box)
		assert.Equal(t, "g-live", g.ID)
		assert.True(t, box.HasStats)
		missingG, missingBox := week.Game("missing")
		assert.Nil(t, missingG)
		assert.Nil(t, missingBox)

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

		got := progress.NewWeek(games, nil).Evaluate(legs)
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

		got := progress.NewWeek(nil, nil).Evaluate(legs)
		require.Len(t, got.Legs, 2)
		assert.Equal(t, progress.StateScheduled, got.Legs[1].State)
		assert.Equal(t, progress.StateScheduled, got.Legs[2].State)
		assert.False(t, got.Slip.Show)
		assert.Equal(t, 2, got.Slip.ScheduledCount)
	})

	t.Run("fair prob from week odds, earliest live kickoff, and pushed legs", func(t *testing.T) {
		t.Parallel()
		earlyKickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)
		lateKickoff := earlyKickoff.Add(3 * time.Hour)
		games := []db.Game{
			{
				ID:        "g-late",
				HomeTeam:  "DAL",
				AwayTeam:  "PHI",
				Kickoff:   lateKickoff,
				Status:    db.GameLive,
				HomeScore: new(0),
				AwayScore: new(0),
				Period:    new(1),
				Clock:     new("15:00"),
			},
			{
				ID:        "g-1",
				HomeTeam:  "BUF",
				AwayTeam:  "KC",
				Kickoff:   earlyKickoff,
				Status:    db.GameLive,
				HomeScore: new(0),
				AwayScore: new(0),
				Period:    new(1),
				Clock:     new("15:00"),
			},
		}
		odds := []db.Odds{
			{
				GameID: "g-1", Book: "pinnacle", MarketType: "SPREAD",
				Team: "BUF", Side: "TEAM", Line: new(-3.5), Price: -110, FetchedAt: earlyKickoff,
			},
			{
				GameID: "g-1", Book: "pinnacle", MarketType: "SPREAD",
				Team: "KC", Side: "TEAM", Line: new(3.5), Price: -110, FetchedAt: earlyKickoff,
			},
		}
		legs := []db.Leg{
			{
				ID:         1,
				GameID:     new("g-1"),
				MarketType: "SPREAD",
				Team:       new("BUF"),
				Line:       new(-3.5),
				Odds:       -150,
				Result:     parlay.Pending,
			},
			{
				ID:         2,
				GameID:     new("g-late"),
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

		got := progress.NewWeek(games, odds).Evaluate(legs)
		require.Len(t, got.Legs, 3)
		assert.InDelta(t, 0.50, got.Legs[1].PreGameProb, 1e-9)
		assert.False(t, got.Legs[2].Counts)
		assert.False(t, got.Legs[3].Counts)
		assert.Equal(t, 1, got.Slip.TotalCount)
		assert.InDelta(t, 0.50, got.Slip.PreGameProb, 1e-9)
		assert.True(t, got.Slip.Show)
		assert.Equal(t, earlyKickoff, got.EarliestLiveKickoff)

		// Nil odds fall back to the leg's own implied probability (-150 -> 60%).
		noOdds := progress.NewWeek(games, nil).Evaluate(legs)
		assert.InDelta(t, 0.60, noOdds.Legs[1].PreGameProb, 1e-9)
	})
}

func BenchmarkWeekEvaluateSlipPage(b *testing.B) {
	const (
		numGames   = 16
		rowsPerGm  = 656 // ~10,496 odds rows across a full NFL week
		numBooks   = 8
		numPlayers = 20
	)
	now := time.Date(2026, 11, 8, 17, 0, 0, 0, time.UTC)
	games := make([]db.Game, numGames)
	odds := make([]db.Odds, 0, numGames*rowsPerGm)
	books := [numBooks]string{
		"pinnacle", "lowvig", "fanduel", "draftkings", "betmgm", "caesars", "espnbet", "betrivers",
	}

	for g := range numGames {
		gid := fmt.Sprintf("2026-w10-g%02d", g)
		games[g] = db.Game{
			ID:        gid,
			HomeTeam:  "BUF",
			AwayTeam:  "KC",
			Kickoff:   now.Add(time.Duration(g) * time.Minute),
			Status:    db.GameLive,
			HomeScore: new(7),
			AwayScore: new(3),
			Period:    new(1),
			Clock:     new("10:00"),
		}
		added := 0
		for p := 0; p < numPlayers && added < rowsPerGm; p++ {
			player := fmt.Sprintf("Player %d", p)
			line := 200.5 + float64(p)
			for _, book := range books {
				if added+2 > rowsPerGm {
					break
				}
				odds = append(odds,
					db.Odds{
						GameID: gid, Book: book, MarketType: "PASS_YDS", Team: "BUF",
						PlayerName: player, Side: "OVER", Line: new(line), Price: -115, FetchedAt: now,
					},
					db.Odds{
						GameID: gid, Book: book, MarketType: "PASS_YDS", Team: "BUF",
						PlayerName: player, Side: "UNDER", Line: new(line), Price: -105, FetchedAt: now,
					},
				)
				added += 2
			}
		}
		for b, book := range books {
			if added+2 > rowsPerGm {
				break
			}
			line := -3.5 + float64(b%2)*0.5
			odds = append(odds,
				db.Odds{
					GameID: gid, Book: book, MarketType: "SPREAD", Team: "BUF",
					Side: "TEAM", Line: new(line), Price: -110, FetchedAt: now,
				},
				db.Odds{
					GameID: gid, Book: book, MarketType: "SPREAD", Team: "KC",
					Side: "TEAM", Line: new(-line), Price: -110, FetchedAt: now,
				},
			)
			added += 2
		}
	}

	legs := []db.Leg{
		{ID: 1, GameID: new(games[0].ID), MarketType: "SPREAD", Team: new("BUF"), Line: new(-3.5), Odds: -115},
		{
			ID:         2,
			GameID:     new(games[0].ID),
			MarketType: "PASS_YDS",
			Team:       new("BUF"),
			PlayerName: new("Player 1"),
			Side:       new("OVER"),
			Line:       new(201.5),
			Odds:       -110,
		},
		{ID: 3, GameID: new(games[1].ID), MarketType: "SPREAD", Team: new("KC"), Line: new(3.5), Odds: -105},
		{
			ID:         4,
			GameID:     new(games[2].ID),
			MarketType: "PASS_YDS",
			Team:       new("BUF"),
			PlayerName: new("Player 2"),
			Side:       new("UNDER"),
			Line:       new(202.5),
			Odds:       -110,
		},
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		eval := progress.NewWeek(games, odds).Evaluate(legs)
		if eval.Slip.TotalCount != len(legs) {
			b.Fatalf("expected %d legs, got %d", len(legs), eval.Slip.TotalCount)
		}
	}
}
