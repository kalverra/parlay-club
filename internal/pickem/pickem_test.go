package pickem_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/pickem"
)

func TestCanEdit(t *testing.T) {
	t.Parallel()

	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)

	tests := []struct {
		name   string
		status db.GameStatus
		now    time.Time
		want   bool
	}{
		{
			name:   "scheduled before kickoff",
			status: db.GameScheduled,
			now:    kickoff.Add(-time.Second),
			want:   true,
		},
		{
			name:   "scheduled at exact kickoff",
			status: db.GameScheduled,
			now:    kickoff,
			want:   false,
		},
		{
			name:   "scheduled after kickoff",
			status: db.GameScheduled,
			now:    kickoff.Add(time.Minute),
			want:   false,
		},
		{
			name:   "live before kickoff timestamp",
			status: db.GameLive,
			now:    kickoff.Add(-time.Minute),
			want:   false,
		},
		{
			name:   "final after kickoff",
			status: db.GameFinal,
			now:    kickoff.Add(3 * time.Hour),
			want:   false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			game := db.Game{Status: tc.status, Kickoff: kickoff}
			assert.Equal(t, tc.want, pickem.CanEdit(game, tc.now))
		})
	}
}

func TestGradePick(t *testing.T) {
	t.Parallel()

	intPtr := func(v int) *int { return &v }

	tests := []struct {
		name   string
		picked string
		game   db.Game
		want   parlay.Result
	}{
		{
			name:   "home win picked home",
			picked: "BUF",
			game: db.Game{
				HomeTeam:  "BUF",
				AwayTeam:  "MIA",
				HomeScore: intPtr(27),
				AwayScore: intPtr(20),
				Status:    db.GameFinal,
			},
			want: parlay.Won,
		},
		{
			name:   "home win picked away",
			picked: "MIA",
			game: db.Game{
				HomeTeam:  "BUF",
				AwayTeam:  "MIA",
				HomeScore: intPtr(27),
				AwayScore: intPtr(20),
				Status:    db.GameFinal,
			},
			want: parlay.Lost,
		},
		{
			name:   "away win picked away",
			picked: "MIA",
			game: db.Game{
				HomeTeam:  "BUF",
				AwayTeam:  "MIA",
				HomeScore: intPtr(17),
				AwayScore: intPtr(24),
				Status:    db.GameFinal,
			},
			want: parlay.Won,
		},
		{
			name:   "away win picked home",
			picked: "BUF",
			game: db.Game{
				HomeTeam:  "BUF",
				AwayTeam:  "MIA",
				HomeScore: intPtr(17),
				AwayScore: intPtr(24),
				Status:    db.GameFinal,
			},
			want: parlay.Lost,
		},
		{
			name:   "tie grades push",
			picked: "BUF",
			game: db.Game{
				HomeTeam:  "BUF",
				AwayTeam:  "MIA",
				HomeScore: intPtr(20),
				AwayScore: intPtr(20),
				Status:    db.GameFinal,
			},
			want: parlay.Push,
		},
		{
			name:   "lowercase and whitespace normalized",
			picked: " mia ",
			game: db.Game{
				HomeTeam:  "BUF",
				AwayTeam:  "MIA",
				HomeScore: intPtr(10),
				AwayScore: intPtr(13),
				Status:    db.GameFinal,
			},
			want: parlay.Won,
		},
		{
			name:   "scheduled game stays pending",
			picked: "BUF",
			game: db.Game{
				HomeTeam:  "BUF",
				AwayTeam:  "MIA",
				HomeScore: intPtr(27),
				AwayScore: intPtr(20),
				Status:    db.GameScheduled,
			},
			want: parlay.Pending,
		},
		{
			name:   "live game stays pending",
			picked: "BUF",
			game: db.Game{
				HomeTeam:  "BUF",
				AwayTeam:  "MIA",
				HomeScore: intPtr(27),
				AwayScore: intPtr(20),
				Status:    db.GameLive,
			},
			want: parlay.Pending,
		},
		{
			name:   "missing home score stays pending",
			picked: "BUF",
			game:   db.Game{HomeTeam: "BUF", AwayTeam: "MIA", AwayScore: intPtr(20), Status: db.GameFinal},
			want:   parlay.Pending,
		},
		{
			name:   "missing away score stays pending",
			picked: "BUF",
			game:   db.Game{HomeTeam: "BUF", AwayTeam: "MIA", HomeScore: intPtr(27), Status: db.GameFinal},
			want:   parlay.Pending,
		},
		{
			name:   "unknown team stays pending",
			picked: "KC",
			game: db.Game{
				HomeTeam:  "BUF",
				AwayTeam:  "MIA",
				HomeScore: intPtr(27),
				AwayScore: intPtr(20),
				Status:    db.GameFinal,
			},
			want: parlay.Pending,
		},
		{
			name:   "empty picked team stays pending",
			picked: "   ",
			game: db.Game{
				HomeTeam:  "BUF",
				AwayTeam:  "MIA",
				HomeScore: intPtr(27),
				AwayScore: intPtr(20),
				Status:    db.GameFinal,
			},
			want: parlay.Pending,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, pickem.GradePick(tc.picked, tc.game))
		})
	}
}
