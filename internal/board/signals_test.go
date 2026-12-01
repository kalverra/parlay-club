package board_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
)

func TestDetailSortMatchup(t *testing.T) {
	t.Parallel()

	assert.Contains(t, board.DetailSorts, board.SortMatchup)
	assert.Equal(t, "Matchup", board.SortMatchup.Label())

	kickoff := at(t, 8, 13, 0)
	g := game("g1", kickoff)
	roster := []db.RosterPlayer{
		{AthleteID: "wr_mia", FullName: "Tyreek Hill", Team: "MIA", Position: "WR"},
		{AthleteID: "wr_buf_b", FullName: "Keon Coleman", Team: "BUF", Position: "WR"},
		{AthleteID: "wr_buf_a", FullName: "Aaron Alpha", Team: "BUF", Position: "WR"},
	}
	built := board.Build(
		[]db.Game{g},
		[]db.Odds{
			odds("g1", "dk", "REC_YDS", "MIA", "Tyreek Hill", "OVER", new(75.5), -110),
			odds("g1", "dk", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(45.5), -110),
			odds("g1", "dk", "REC_YDS", "BUF", "Aaron Alpha", "OVER", new(30.5), -110),
		},
		roster,
		"",
		nil,
		kickoff.Add(-time.Hour),
	)

	// BUF WRs face MIA (#28 pass defense) while MIA WRs face BUF (#6 pass defense).
	// Both BUF WRs tie at rank 28 and fall back to Value score / alphabetical order.
	signals := board.BoardSignals{
		TeamEPA: map[string]*analyzer.TeamDefenseProfile{
			"MIA": {DefPassEPAAllowedRank: 28},
			"BUF": {DefPassEPAAllowedRank: 6},
		},
	}

	detail := board.Detail(g, built, board.Query{
		Category: board.CategoryReceiving,
		Sort:     board.SortMatchup,
		Now:      kickoff.Add(-time.Hour),
		Signals:  signals,
	})
	require.Len(t, detail.Players, 3)
	names := make([]string, len(detail.Players))
	for i, p := range detail.Players {
		names[i] = p.Name
	}
	assert.Equal(t, []string{"Aaron Alpha", "Keon Coleman", "Tyreek Hill"}, names)
}

func TestApplySignalsComboWarning(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("g1", kickoff)
	roster := []db.RosterPlayer{
		{AthleteID: "k1", FullName: "Tyler Bass", Team: "BUF", Position: "K"},
		{AthleteID: "wr1", FullName: "Khalil Shakir", Team: "BUF", Position: "WR"},
		{AthleteID: "rb1", FullName: "James Cook", Team: "BUF", Position: "RB"},
	}

	buildRow := func(market, team, player, side string, line *float64) board.Row {
		rows := board.Build(
			[]db.Game{g},
			[]db.Odds{odds("g1", "dk", market, team, player, side, line, -110)},
			roster,
			"",
			nil,
			kickoff.Add(-time.Hour),
		)
		require.Len(t, rows, 1)
		return rows[0]
	}

	tests := []struct {
		name        string
		row         board.Row
		picked      int64
		slipLegs    []analyzer.Leg
		wantSubstr  string
		wantPresent bool
	}{
		{
			name: "ineligible same-team ML and spread surfaces warning",
			row:  buildRow("SPREAD", "BUF", "", "TEAM", new(-3.5)),
			slipLegs: []analyzer.Leg{
				{ID: 1, GameID: "g1", Market: "ML", Team: "BUF", Side: "TEAM", Odds: -165},
			},
			wantPresent: true,
			wantSubstr:  "BUF ML",
		},
		{
			name: "SGP-restricted kicker prop and game total surfaces warning",
			row:  buildRow("KICKER_PTS", "BUF", "Tyler Bass", "OVER", new(7.5)),
			slipLegs: []analyzer.Leg{
				{ID: 2, GameID: "g1", Market: "TOTAL", Side: "OVER", Line: new(47.5), Odds: -110},
			},
			wantPresent: true,
			wantSubstr:  "Kicking Pts",
		},
		{
			name: "valid same-game combo has no warning",
			row:  buildRow("REC_YDS", "BUF", "Khalil Shakir", "OVER", new(55.5)),
			slipLegs: []analyzer.Leg{
				{
					ID:         3,
					GameID:     "g1",
					Market:     "PASS_YDS",
					Team:       "BUF",
					PlayerName: "Josh Allen",
					Side:       "OVER",
					Line:       new(255.5),
				},
			},
			wantPresent: false,
		},
		{
			name: "opposite-side rush and rec yards surfaces inverse prop warning",
			row:  buildRow("RUSH_REC_YDS", "BUF", "James Cook", "OVER", new(84.5)),
			slipLegs: []analyzer.Leg{
				{
					ID:         5,
					GameID:     "g1",
					Market:     "RUSH_YDS",
					Team:       "BUF",
					PlayerID:   "rb1",
					PlayerName: "James Cook",
					Side:       "UNDER",
					Line:       new(60.5),
				},
			},
			wantPresent: true,
			wantSubstr:  "Rush + Rec Yds",
		},
		{
			name: "different game leg has no warning",
			row:  buildRow("SPREAD", "BUF", "", "TEAM", new(-3.5)),
			slipLegs: []analyzer.Leg{
				{ID: 4, GameID: "g2", Market: "ML", Team: "BUF", Side: "TEAM", Odds: -165},
			},
			wantPresent: false,
		},
		{
			name:   "already picked row skips combo warning",
			row:    buildRow("SPREAD", "BUF", "", "TEAM", new(-3.5)),
			picked: 10,
			slipLegs: []analyzer.Leg{
				{ID: 1, GameID: "g1", Market: "ML", Team: "BUF", Side: "TEAM", Odds: -165},
			},
			wantPresent: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			row := tc.row
			row.Picked = tc.picked
			got := board.ApplySignals(g, []board.Row{row}, board.BoardSignals{SlipLegs: tc.slipLegs})
			require.Len(t, got, 1)
			if tc.wantPresent {
				assert.NotEmpty(t, got[0].ComboWarning)
				assert.Contains(t, got[0].ComboWarning, tc.wantSubstr)
			} else {
				assert.Empty(t, got[0].ComboWarning)
			}
		})
	}

	t.Run("tap-to-switch opposite side excludes replaced leg", func(t *testing.T) {
		t.Parallel()

		pickedRow := buildRow("SPREAD", "BUF", "", "TEAM", new(-3.5))
		pickedRow.Picked = 10
		switchRow := buildRow("SPREAD", "MIA", "", "TEAM", new(3.5))

		got := board.ApplySignals(g, []board.Row{pickedRow, switchRow}, board.BoardSignals{
			SlipLegs: []analyzer.Leg{
				{ID: 10, GameID: "g1", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-3.5), Odds: -110},
			},
		})
		require.Len(t, got, 2)
		assert.Empty(t, got[0].ComboWarning)
		assert.Empty(t, got[1].ComboWarning)
	})

	t.Run("tap-to-switch opposite side still warns on conflict with other slip leg", func(t *testing.T) {
		t.Parallel()

		pickedRow := buildRow("SPREAD", "BUF", "", "TEAM", new(-3.5))
		pickedRow.Picked = 10
		switchRow := buildRow("SPREAD", "MIA", "", "TEAM", new(3.5))

		got := board.ApplySignals(g, []board.Row{pickedRow, switchRow}, board.BoardSignals{
			SlipLegs: []analyzer.Leg{
				{ID: 10, GameID: "g1", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-3.5), Odds: -110},
				{ID: 20, GameID: "g1", Market: "ML", Team: "MIA", Side: "TEAM", Odds: 145},
			},
		})
		require.Len(t, got, 2)
		assert.Empty(t, got[0].ComboWarning)
		assert.NotEmpty(t, got[1].ComboWarning)
		assert.Contains(t, got[1].ComboWarning, "MIA ML")
	})
}
