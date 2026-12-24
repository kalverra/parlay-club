package record

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func closenessBox(completed, hasStats bool) *espn.BoxScore {
	return &espn.BoxScore{
		Completed: completed,
		HasStats:  hasStats,
		Players: []espn.PlayerBoxStats{
			{
				PlayerID:    "1",
				DisplayName: "Josh Allen",
				TeamAbbrev:  "BUF",
				Passing: espn.PassingStats{
					PassingYards:  253,
					PassingTDs:    2,
					Interceptions: 1,
				},
				Rushing: espn.RushingStats{RushingYards: 12, RushingAttempts: 3},
			},
			{
				PlayerID:    "2",
				DisplayName: "Khalil Shakir",
				TeamAbbrev:  "BUF",
				Receiving:   espn.ReceivingStats{Receptions: 4, ReceivingYards: 45},
			},
			{
				PlayerID:    "3",
				DisplayName: "James Cook",
				TeamAbbrev:  "BUF",
				Rushing:     espn.RushingStats{RushingYards: 67, RushingAttempts: 18, RushingTDs: 1},
			},
		},
	}
}

func closenessGame() *ProfileGame {
	return &ProfileGame{
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		Status:    db.GameFinal,
		HomeScore: new(24),
		AwayScore: new(17),
	}
}

func closenessLeg(marketType, team, playerID, playerName, side string, line *float64, result parlay.Result) ProfileLeg {
	return ProfileLeg{
		LegID:      1,
		UserID:     1,
		SlipID:     1,
		SlipName:   "Slip",
		Week:       db.Week{Season: 2025, SeasonType: 2, WeekNum: 1},
		MarketType: marketType,
		Team:       team,
		PlayerID:   playerID,
		PlayerName: playerName,
		Side:       side,
		Line:       line,
		Result:     result,
		Game:       closenessGame(),
	}
}

func TestLegClosenessMarketKindsAndScores(t *testing.T) {
	t.Parallel()

	box := closenessBox(true, true)
	cases := []struct {
		name string
		leg  ProfileLeg
		want float64
	}{
		{
			name: "spread uses final margin",
			leg:  closenessLeg("SPREAD", "BUF", "", "", "TEAM", new(-3.5), parlay.Won),
			want: 3.5 / 13.5,
		},
		{
			name: "moneyline uses final margin without a line",
			leg:  closenessLeg("ML", "BUF", "", "", "TEAM", nil, parlay.Won),
			want: 7 / 13.5,
		},
		{
			name: "total uses final combined score",
			leg:  closenessLeg("TOTAL", "", "", "", "UNDER", new(45.5), parlay.Won),
			want: 4.5 / 13.5,
		},
		{
			name: "team total uses team score",
			leg:  closenessLeg("TEAM_TOTAL", "BUF", "", "", "OVER", new(20.5), parlay.Won),
			want: 3.5 / 9.5,
		},
		{
			name: "passing yards use box score and relative spread",
			leg:  closenessLeg("PASS_YDS", "BUF", "1", "Josh Allen", "OVER", new(250.5), parlay.Won),
			want: 2.5 / (0.30 * 250.5),
		},
		{
			name: "receptions use box score and relative spread",
			leg:  closenessLeg("RECEPTIONS", "BUF", "2", "Khalil Shakir", "UNDER", new(4.5), parlay.Won),
			want: 0.5 / (0.40 * 4.5),
		},
		{
			name: "count props use poisson spread",
			leg:  closenessLeg("PASS_TDS", "BUF", "1", "Josh Allen", "OVER", new(1.5), parlay.Won),
			want: 0.5 / math.Sqrt(1.5),
		},
		{
			name: "player matched by normalized name without an id",
			leg:  closenessLeg("PASS_YDS", "BUF", "", "Josh Allen (BUF)", "OVER", new(250.5), parlay.Won),
			want: 2.5 / (0.30 * 250.5),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := legCloseness(tc.leg, box)
			require.True(t, ok)
			assert.InDelta(t, tc.want, got, 1e-9)
		})
	}
}

func TestLegClosenessSkipsUnscorableLegs(t *testing.T) {
	t.Parallel()

	box := closenessBox(true, true)
	incomplete := closenessBox(false, true)
	noStats := closenessBox(true, false)

	cases := []struct {
		name string
		leg  ProfileLeg
		box  *espn.BoxScore
	}{
		{
			name: "hand grade disagrees with stat",
			leg:  closenessLeg("PASS_YDS", "BUF", "1", "Josh Allen", "OVER", new(250.5), parlay.Lost),
			box:  box,
		},
		{
			name: "push is skipped",
			leg:  closenessLeg("PASS_TDS", "BUF", "1", "Josh Allen", "OVER", new(float64(2)), parlay.Push),
			box:  box,
		},
		{
			name: "void is skipped",
			leg:  closenessLeg("PASS_YDS", "BUF", "1", "Josh Allen", "OVER", new(250.5), parlay.Void),
			box:  box,
		},
		{
			name: "touchdown scorer bets are skipped",
			leg:  closenessLeg("ANYTIME_TD", "BUF", "1", "Josh Allen", "YES", nil, parlay.Won),
			box:  box,
		},
		{
			name: "free text bets are skipped",
			leg:  closenessLeg("OTHER", "BUF", "", "", "OVER", new(float64(1)), parlay.Won),
			box:  box,
		},
		{
			name: "missing game is skipped",
			leg: func() ProfileLeg {
				leg := closenessLeg("ML", "BUF", "", "", "TEAM", nil, parlay.Won)
				leg.Game = nil
				return leg
			}(),
			box: box,
		},
		{
			name: "non-final game is skipped",
			leg: func() ProfileLeg {
				leg := closenessLeg("ML", "BUF", "", "", "TEAM", nil, parlay.Won)
				leg.Game = &ProfileGame{
					HomeTeam: "BUF", AwayTeam: "MIA", Status: db.GameLive,
					HomeScore: new(24), AwayScore: new(17),
				}
				return leg
			}(),
			box: box,
		},
		{
			name: "missing line is skipped for spreads",
			leg:  closenessLeg("SPREAD", "BUF", "", "", "TEAM", nil, parlay.Won),
			box:  box,
		},
		{
			name: "missing line is skipped for props",
			leg:  closenessLeg("PASS_YDS", "BUF", "1", "Josh Allen", "OVER", nil, parlay.Won),
			box:  box,
		},
		{
			name: "missing box score skips props",
			leg:  closenessLeg("PASS_YDS", "BUF", "1", "Josh Allen", "OVER", new(250.5), parlay.Won),
			box:  nil,
		},
		{
			name: "incomplete box score skips props",
			leg:  closenessLeg("PASS_YDS", "BUF", "1", "Josh Allen", "OVER", new(250.5), parlay.Won),
			box:  incomplete,
		},
		{
			name: "box score without stats skips props",
			leg:  closenessLeg("PASS_YDS", "BUF", "1", "Josh Allen", "OVER", new(250.5), parlay.Won),
			box:  noStats,
		},
		{
			name: "missing player skips prop",
			leg:  closenessLeg("PASS_YDS", "BUF", "99", "Ghost Player", "OVER", new(250.5), parlay.Won),
			box:  box,
		},
		{
			name: "missing team is skipped for team total",
			leg:  closenessLeg("TEAM_TOTAL", "KC", "", "", "OVER", new(20.5), parlay.Won),
			box:  box,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, ok := legCloseness(tc.leg, tc.box)
			assert.False(t, ok)
		})
	}
}

func TestBuildProfileClosestCallsOrderAndLimit(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2025, 9, 7, 12, 0, 0, 0, time.UTC)
	leg := func(id, slip, week int64, score float64) ProfileLeg {
		value := score
		return ProfileLeg{
			LegID:         id,
			UserID:        1,
			SlipID:        slip,
			SlipName:      "Slip",
			SlipCreatedAt: t0,
			Week:          db.Week{Season: 2025, SeasonType: 2, WeekNum: int(week)},
			Odds:          -110,
			Result:        parlay.Won,
			Closeness:     &value,
		}
	}

	profile := BuildProfile(ProfileInput{Legs: []ProfileLeg{
		leg(10, 10, 1, 0.5),
		leg(11, 11, 2, 0.2), // newest tie among 0.2
		leg(12, 12, 2, 0.2), // same week/slip older created, lower leg ID
		leg(13, 13, 3, 0.1),
		leg(14, 14, 3, 0.4),
		// Undecided and unscored legs stay out.
		func() ProfileLeg {
			l := leg(15, 15, 4, 0.01)
			l.Result = parlay.Push
			return l
		}(),
		func() ProfileLeg {
			l := leg(16, 16, 4, 0.01)
			l.Closeness = nil
			return l
		}(),
	}})

	require.Len(t, profile.ClosestCalls, 3)
	assert.Equal(t, []int64{13, 12, 11}, []int64{
		profile.ClosestCalls[0].LegID,
		profile.ClosestCalls[1].LegID,
		profile.ClosestCalls[2].LegID,
	})
}
