package web

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/research"
)

func TestMapTeamBetContextViewMapsMatchupsAndFormChart(t *testing.T) {
	t.Parallel()

	line := -3.5
	closingSpread := -4.5
	closingTotal := 44.5
	view := mapTeamBetContextView(&research.TeamBetContext{
		GameID: "game-1",
		Teams: []research.TeamEPAContext{
			{
				Team:        "BAL",
				HasEPA:      true,
				OffPassRank: 2,
				OffRushRank: 2,
				DefPassRank: 1,
				DefRushRank: 1,
			},
			{
				Team:        "CIN",
				HasEPA:      true,
				OffPassRank: 1,
				OffRushRank: 1,
				DefPassRank: 2,
				DefRushRank: 2,
			},
		},
		EPAMatchups: []research.EPAMatchupRow{
			{
				Key:   "away_off_pass_vs_home_def_pass",
				Label: "Away Off Pass vs Home Def Pass",
				Phase: "pass",
				Offense: research.EPAMatchupSide{
					Team: "BAL", Rank: 2, RankLabel: "#2", BarPct: 97, Tier: research.RankTierTough, HasEPA: true,
				},
				Defense: research.EPAMatchupSide{
					Team: "CIN", Rank: 2, RankLabel: "#2", BarPct: 97, Tier: research.RankTierTough, HasEPA: true,
				},
			},
		},
		StyleMatchup: &research.TeamStyleMatchup{
			PaceRows: []research.TeamStyleRow{
				{
					Key:      "pace_plays",
					Label:    "Plays/gm",
					TermSlug: "pace",
					Left: research.TeamStyleSide{
						Team: "BAL", Label: "Plays/gm", ValueLabel: "70.0",
						Rank: 1, RankLabel: "#1", BarPct: 100, Tier: research.RankTierTough, HasValue: true,
					},
					Right: research.TeamStyleSide{
						Team: "CIN", Label: "Plays/gm", ValueLabel: "60.0",
						Rank: 2, RankLabel: "#2", BarPct: 97, Tier: research.RankTierTough, HasValue: true,
					},
				},
			},
			PassRushRows: []research.TeamStyleRow{
				{
					Key:      "away_ol_vs_home_pass_rush",
					Label:    "Away O-Line vs Home Pass Rush",
					TermSlug: "pass-rush",
					Left: research.TeamStyleSide{
						Team: "BAL", Label: "Sacks allowed/gm", ValueLabel: "3.0",
						Rank: 32, RankLabel: "#32", BarPct: 0, Tier: research.RankTierSoft, HasValue: true,
					},
					Right: research.TeamStyleSide{
						Team: "CIN", Label: "Sacks + QB hits/gm", ValueLabel: "2.0",
						Rank: 32, RankLabel: "#32", BarPct: 0, Tier: research.RankTierSoft, HasValue: true,
					},
				},
			},
		},
		FormChart: &research.TeamFormChart{
			DefaultMode:     research.TeamFormModeMargin,
			Team:            "CIN",
			Opponent:        "BAL",
			TargetLine:      "-3.5",
			HasTargetLine:   true,
			TargetLineValue: &line,
			MarginBars: []research.TeamFormBar{
				{
					Index:         1,
					GameID:        "settled-1",
					Team:          "CIN",
					Opponent:      "CLE",
					Label:         "vs CLE",
					TeamScore:     24,
					OppScore:      17,
					Margin:        7,
					Total:         41,
					MarginPct:     100,
					TotalPct:      69,
					MarginOutcome: research.BarOutcomeOver,
					TotalOutcome:  research.BarOutcomeNeutral,
					ClosingSpread: &closingSpread,
					ATSOutcome:    research.BarOutcomeOver,
					ATSLabel:      "Cover",
					ClosingTotal:  &closingTotal,
					OUOutcome:     research.BarOutcomeUnder,
					OULabel:       "Under",
				},
			},
			MarginSummary:      "1-0 vs -3.5 · avg +7.0",
			TotalSummary:       "L5 avg 41.0",
			OpponentATSSummary: "BAL 2-2-1 ATS L5",
		},
	})
	require.NotNil(t, view)
	require.Len(t, view.EPAMatchups, 1)
	assert.Equal(t, "away_off_pass_vs_home_def_pass", view.EPAMatchups[0].Key)
	assert.Equal(t, "#2", view.EPAMatchups[0].Offense.RankText)
	assert.Equal(t, 97, view.EPAMatchups[0].Offense.BarPct)
	assert.Equal(t, "tough", view.EPAMatchups[0].Offense.Tier)
	assert.Equal(t, "badge-lost", view.EPAMatchups[0].Offense.BadgeClass)

	style := view.StyleMatchup
	require.NotNil(t, style)
	require.Len(t, style.PaceRows, 1)
	pace := style.PaceRows[0]
	assert.Equal(t, "pace_plays", pace.Key)
	assert.Equal(t, "pace", pace.TermSlug)
	assert.Equal(t, "70.0", pace.Left.Value)
	assert.Equal(t, "#1", pace.Left.RankText)
	assert.Equal(t, 100, pace.Left.BarPct)
	assert.Equal(t, "tough", pace.Left.Tier)
	assert.Equal(t, "badge-lost", pace.Left.BadgeClass)
	assert.True(t, pace.Left.HasValue)
	require.Len(t, style.PassRushRows, 1)
	passRush := style.PassRushRows[0]
	assert.Equal(t, "pass-rush", passRush.TermSlug)
	assert.Equal(t, "3.0", passRush.Left.Value)
	assert.Equal(t, "#32", passRush.Left.RankText)
	assert.Equal(t, "soft", passRush.Left.Tier)
	assert.Equal(t, "badge-won", passRush.Left.BadgeClass)
	assert.Equal(t, "badge-won", passRush.Right.BadgeClass)

	chart := view.FormChart
	require.NotNil(t, chart)
	assert.Equal(t, "margin", chart.DefaultMode)
	assert.Equal(t, "-3.5", chart.TargetLine)
	assert.Equal(t, "-3.5", chart.TargetLineValue)
	assert.Equal(t, "1-0 vs -3.5 · avg +7.0", chart.MarginSummary)
	assert.Equal(t, "BAL 2-2-1 ATS L5", chart.OpponentATSSummary)
	require.Len(t, chart.MarginBars, 1)
	bar := chart.MarginBars[0]
	assert.Equal(t, "+7", bar.MarginStr)
	assert.Equal(t, "41", bar.TotalStr)
	assert.Equal(t, "over", bar.MarginOutcome)
	assert.Equal(t, "bar-hit", bar.MarginClass)
	assert.Equal(t, "bar-neutral", bar.TotalClass)
	assert.True(t, bar.HasATS)
	assert.Equal(t, "-4.5", bar.ClosingSpread)
	assert.Equal(t, "Cover", bar.ATSLabel)
	assert.Equal(t, "bar-hit", bar.ATSClass)
	assert.True(t, bar.HasOU)
	assert.Equal(t, "44.5", bar.ClosingTotal)
	assert.Equal(t, "Under", bar.OULabel)
	assert.Equal(t, "bar-miss", bar.OUClass)
}
