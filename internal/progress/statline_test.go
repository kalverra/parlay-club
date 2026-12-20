package progress_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
)

func TestFormatPlayerStatLine(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		player espn.PlayerBoxStats
		want   string
	}{
		{
			name:   "empty player",
			player: espn.PlayerBoxStats{PlayerID: "1", DisplayName: "Nobody"},
			want:   "",
		},
		{
			name: "passing only",
			player: espn.PlayerBoxStats{
				Passing: espn.PassingStats{
					Completions:     18,
					PassingAttempts: 26,
					PassingYards:    214,
					PassingTDs:      2,
					Interceptions:   1,
				},
			},
			want: "18/26, 214 yds, 2 TD, 1 INT",
		},
		{
			name: "dual threat qb",
			player: espn.PlayerBoxStats{
				Passing: espn.PassingStats{
					Completions:     16,
					PassingAttempts: 24,
					PassingYards:    195,
					PassingTDs:      1,
				},
				Rushing: espn.RushingStats{
					RushingAttempts: 5,
					RushingYards:    32,
					RushingTDs:      1,
				},
			},
			want: "16/24, 195 pass yds, 1 TD · 5 rush, 32 rush yds, 1 TD",
		},
		{
			name: "rushing only",
			player: espn.PlayerBoxStats{
				Rushing: espn.RushingStats{
					RushingAttempts: 12,
					RushingYards:    64,
				},
			},
			want: "12 rush, 64 yds",
		},
		{
			name: "receiving only with targets",
			player: espn.PlayerBoxStats{
				Receiving: espn.ReceivingStats{
					Receptions:     5,
					Targets:        7,
					ReceivingYards: 68,
					ReceivingTDs:   1,
				},
			},
			want: "5 rec, 7 tgt, 68 yds, 1 TD",
		},
		{
			name: "targets with zero receptions",
			player: espn.PlayerBoxStats{
				Receiving: espn.ReceivingStats{
					Receptions: 0,
					Targets:    3,
				},
			},
			want: "0 rec, 3 tgt",
		},
		{
			name: "rb rushing and receiving",
			player: espn.PlayerBoxStats{
				Rushing: espn.RushingStats{
					RushingAttempts: 14,
					RushingYards:    71,
					RushingTDs:      1,
				},
				Receiving: espn.ReceivingStats{
					Receptions:     3,
					Targets:        4,
					ReceivingYards: 22,
				},
			},
			want: "14 rush, 71 rush yds, 1 TD · 3 rec, 4 tgt, 22 rec yds",
		},
		{
			name: "kicking",
			player: espn.PlayerBoxStats{
				Kicking: espn.KickingStats{
					FieldGoalsMade:     2,
					ExtraPointsMade:    3,
					TotalKickingPoints: 9,
				},
			},
			want: "2 FG, 3 XP, 9 pts",
		},
		{
			name: "defense singular sack",
			player: espn.PlayerBoxStats{
				Defense: espn.DefensiveStats{
					TotalTackles: 6,
					SoloTackles:  4,
					Sacks:        1,
				},
			},
			want: "6 tkl (4 solo), 1 sack",
		},
		{
			name: "defense fractional sacks",
			player: espn.PlayerBoxStats{
				Defense: espn.DefensiveStats{
					TotalTackles: 3,
					SoloTackles:  3,
					Sacks:        1.5,
				},
			},
			want: "3 tkl, 1.5 sacks",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, progress.FormatPlayerStatLine(tc.player))
		})
	}
}

func TestEvaluateLegPlayerStatLine(t *testing.T) {
	t.Parallel()
	period := 2
	clock := "6:12"
	homeScore := 14
	awayScore := 10
	game := &db.Game{
		ID:        "g1",
		Status:    db.GameLive,
		HomeTeam:  "BUF",
		AwayTeam:  "KC",
		Period:    &period,
		Clock:     &clock,
		HomeScore: &homeScore,
		AwayScore: &awayScore,
	}
	playerID := "p1"
	playerName := "Khalil Shakir"
	team := "BUF"
	side := "OVER"
	line := 4.5
	box := &espn.BoxScore{
		HasStats: true,
		Players: []espn.PlayerBoxStats{
			{
				PlayerID:    playerID,
				DisplayName: playerName,
				TeamAbbrev:  team,
				Receiving: espn.ReceivingStats{
					Receptions:     3,
					Targets:        5,
					ReceivingYards: 41,
				},
			},
		},
	}

	t.Run("live player prop", func(t *testing.T) {
		t.Parallel()
		leg := db.Leg{
			MarketType: "RECEPTIONS",
			PlayerID:   &playerID,
			PlayerName: &playerName,
			Team:       &team,
			Side:       &side,
			Line:       &line,
			Odds:       -110,
		}
		lp := progress.EvaluateLeg(leg, game, box)
		assert.Equal(t, "3 rec, 5 tgt, 41 yds", lp.PlayerStatLine)
	})

	t.Run("settled player prop keeps stat line", func(t *testing.T) {
		t.Parallel()
		leg := db.Leg{
			MarketType: "RECEPTIONS",
			PlayerID:   &playerID,
			PlayerName: &playerName,
			Team:       &team,
			Side:       &side,
			Line:       &line,
			Odds:       -110,
			Result:     parlay.Won,
		}
		lp := progress.EvaluateLeg(leg, game, box)
		assert.Equal(t, "3 rec, 5 tgt, 41 yds", lp.PlayerStatLine)
	})

	t.Run("non-player leg stays empty", func(t *testing.T) {
		t.Parallel()
		spreadLine := -3.5
		leg := db.Leg{
			MarketType: "SPREAD",
			Team:       &team,
			Line:       &spreadLine,
			Odds:       -110,
		}
		lp := progress.EvaluateLeg(leg, game, box)
		assert.Empty(t, lp.PlayerStatLine)
	})

	t.Run("missing box score stays empty", func(t *testing.T) {
		t.Parallel()
		leg := db.Leg{
			MarketType: "RECEPTIONS",
			PlayerID:   &playerID,
			PlayerName: &playerName,
			Team:       &team,
			Side:       &side,
			Line:       &line,
			Odds:       -110,
		}
		lp := progress.EvaluateLeg(leg, game, nil)
		assert.Empty(t, lp.PlayerStatLine)
	})
}
