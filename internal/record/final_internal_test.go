package record

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestLegFinalNamesTheNumberAndTheGap(t *testing.T) {
	t.Parallel()

	box := closenessBox(true, true)
	cases := []struct {
		name     string
		leg      ProfileLeg
		wantStat string
		wantGap  string
	}{
		{
			name:     "moneyline names the score and the margin",
			leg:      closenessLeg("ML", "BUF", "", "", "TEAM", nil, parlay.Won),
			wantStat: "BUF 24, MIA 17",
			wantGap:  "Won by 7",
		},
		{
			name:     "lost moneyline reads as a loss",
			leg:      closenessLeg("ML", "MIA", "", "", "TEAM", nil, parlay.Lost),
			wantStat: "MIA 17, BUF 24",
			wantGap:  "Lost by 7",
		},
		{
			name:     "spread covering reads as covered",
			leg:      closenessLeg("SPREAD", "BUF", "", "", "TEAM", new(-3.5), parlay.Won),
			wantStat: "BUF 24, MIA 17",
			wantGap:  "Covered by 3.5",
		},
		{
			name:     "spread missing reads as missed",
			leg:      closenessLeg("SPREAD", "MIA", "", "", "TEAM", new(3.5), parlay.Lost),
			wantStat: "MIA 17, BUF 24",
			wantGap:  "Missed by 3.5",
		},
		{
			name:     "total names the points and the gap",
			leg:      closenessLeg("TOTAL", "", "", "", "UNDER", new(45.5), parlay.Won),
			wantStat: "41 pts",
			wantGap:  "Cleared by 4.5",
		},
		{
			name:     "team total names the team score",
			leg:      closenessLeg("TEAM_TOTAL", "BUF", "", "", "OVER", new(20.5), parlay.Won),
			wantStat: "BUF 24 pts",
			wantGap:  "Cleared by 3.5",
		},
		{
			name:     "prop names the final stat and the gap",
			leg:      closenessLeg("PASS_YDS", "BUF", "1", "Josh Allen", "OVER", new(250.5), parlay.Won),
			wantStat: "253 Pass Yds",
			wantGap:  "Cleared by 2.5",
		},
		{
			name:     "missed prop reads as missed",
			leg:      closenessLeg("RECEPTIONS", "BUF", "2", "Khalil Shakir", "OVER", new(5.5), parlay.Lost),
			wantStat: "4 Receptions",
			wantGap:  "Missed by 1.5",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := LegFinalFor(tc.leg, box)
			require.True(t, ok)
			assert.Equal(t, tc.wantStat, got.Stat)
			assert.Equal(t, tc.wantGap, got.Gap)
		})
	}
}

func TestLegFinalCarriesThePlayerStatLine(t *testing.T) {
	t.Parallel()

	leg := closenessLeg("PASS_YDS", "BUF", "1", "Josh Allen", "OVER", new(250.5), parlay.Won)
	got, ok := LegFinalFor(leg, closenessBox(true, true))
	require.True(t, ok)
	assert.Equal(t, "253 Pass Yds", got.Stat)
	assert.Contains(t, got.Detail, "253 pass yds")
}

func TestLegFinalSkipsLegsWithoutAFinalNumber(t *testing.T) {
	t.Parallel()

	box := closenessBox(true, true)
	noStats := closenessBox(true, false)
	incomplete := closenessBox(false, true)

	cases := []struct {
		name string
		leg  ProfileLeg
		box  *espn.BoxScore
	}{
		{
			name: "hand grade disagrees with the score",
			leg:  closenessLeg("ML", "BUF", "", "", "TEAM", nil, parlay.Lost),
			box:  box,
		},
		{
			name: "push is skipped",
			leg:  closenessLeg("TOTAL", "", "", "", "OVER", new(float64(41)), parlay.Push),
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
			name: "game that is not final is skipped",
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
			name: "prop without a line is skipped",
			leg:  closenessLeg("PASS_YDS", "BUF", "1", "Josh Allen", "OVER", nil, parlay.Won),
			box:  box,
		},
		{
			name: "prop without a box score is skipped",
			leg:  closenessLeg("PASS_YDS", "BUF", "1", "Josh Allen", "OVER", new(250.5), parlay.Won),
			box:  nil,
		},
		{
			name: "prop with an incomplete box score is skipped",
			leg:  closenessLeg("PASS_YDS", "BUF", "1", "Josh Allen", "OVER", new(250.5), parlay.Won),
			box:  incomplete,
		},
		{
			name: "prop with an empty box score is skipped",
			leg:  closenessLeg("PASS_YDS", "BUF", "1", "Josh Allen", "OVER", new(250.5), parlay.Won),
			box:  noStats,
		},
		{
			name: "prop for a missing player is skipped",
			leg:  closenessLeg("PASS_YDS", "BUF", "99", "Ghost Player", "OVER", new(250.5), parlay.Won),
			box:  box,
		},
		{
			name: "team total for a missing team is skipped",
			leg:  closenessLeg("TEAM_TOTAL", "KC", "", "", "OVER", new(20.5), parlay.Won),
			box:  box,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, ok := LegFinalFor(tc.leg, tc.box)
			assert.False(t, ok)
		})
	}
}

func TestLegFinalCountsTouchdownScorers(t *testing.T) {
	t.Parallel()

	scored := closenessLeg("ANYTIME_TD", "BUF", "3", "James Cook", "YES", nil, parlay.Won)
	got, ok := LegFinalFor(scored, closenessBox(true, true))
	require.True(t, ok)
	assert.Equal(t, "1 TD", got.Stat)
	assert.Equal(t, "Scored", got.Gap)

	didNotScore := closenessLeg("ANYTIME_TD", "BUF", "2", "Khalil Shakir", "YES", nil, parlay.Lost)
	got, ok = LegFinalFor(didNotScore, closenessBox(true, true))
	require.True(t, ok)
	assert.Equal(t, "0 TDs", got.Stat)
	assert.Equal(t, "No TD", got.Gap)
}
