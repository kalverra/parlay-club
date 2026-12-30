package web

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestTileLabels(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		leg      db.Leg
		wantTop  string
		wantLine string
	}{
		{
			name: "team leg",
			leg: db.Leg{
				MarketType: "TEAM_TOTAL",
				Team:       new("DET"),
				Side:       new("OVER"),
				Line:       new(51.5),
			},
			wantTop:  "DET",
			wantLine: "O 51.5",
		},
		{
			name: "player prop",
			leg: db.Leg{
				MarketType: "PASS_YDS",
				Team:       new("KC"),
				PlayerName: new("Patrick Mahomes"),
				Side:       new("OVER"),
				Line:       new(262.5),
			},
			wantTop:  "Mahomes",
			wantLine: "O 262.5",
		},
		{
			name: "spread",
			leg: db.Leg{
				MarketType: "SPREAD",
				Team:       new("BUF"),
				Side:       new("TEAM"),
				Line:       new(-2.5),
			},
			wantTop:  "BUF",
			wantLine: "-2.5",
		},
		{
			name: "positive spread",
			leg: db.Leg{
				MarketType: "SPREAD",
				Team:       new("KC"),
				Side:       new("TEAM"),
				Line:       new(2.5),
			},
			wantTop:  "KC",
			wantLine: "+2.5",
		},
		{
			name: "moneyline",
			leg: db.Leg{
				MarketType: "ML",
				Team:       new("KC"),
				Side:       new("TEAM"),
			},
			wantTop:  "KC",
			wantLine: "ML",
		},
		{
			name: "legacy moneyline alias",
			leg: db.Leg{
				MarketType: "MONEYLINE",
				Team:       new("KC"),
				Side:       new("TEAM"),
			},
			wantTop:  "KC",
			wantLine: "ML",
		},
		{
			name: "alt line",
			leg: db.Leg{
				MarketType: "PASS_YDS",
				Team:       new("BUF"),
				PlayerName: new("Josh Allen"),
				Side:       new("OVER"),
				Line:       new(199.5),
				IsAlt:      true,
			},
			wantTop:  "Allen",
			wantLine: "O 199.5",
		},
		{
			name: "multi touchdown alt line",
			leg: db.Leg{
				MarketType: "ANYTIME_TD",
				Team:       new("BUF"),
				PlayerName: new("Josh Allen"),
				Side:       new("YES"),
				Line:       new(1.5),
				IsAlt:      true,
			},
			wantTop:  "Allen",
			wantLine: "2+ TDs",
		},
		{
			name: "no player total",
			leg: db.Leg{
				MarketType: "TOTAL",
				Side:       new("UNDER"),
				Line:       new(45.5),
			},
			wantTop:  "",
			wantLine: "U 45.5",
		},
		{
			name: "no player falls back to team",
			leg: db.Leg{
				MarketType: "PASS_YDS",
				Team:       new("BUF"),
				Side:       new("OVER"),
				Line:       new(245.5),
			},
			wantTop:  "BUF",
			wantLine: "O 245.5",
		},
		{
			name: "no line falls back to market short label",
			leg: db.Leg{
				MarketType: "ANYTIME_TD",
				Team:       new("BUF"),
				PlayerName: new("Josh Allen"),
				Side:       new("YES"),
			},
			wantTop:  "Allen",
			wantLine: "Anytime TD",
		},
		{
			name: "generational suffix dropped from player name",
			leg: db.Leg{
				MarketType: "PASS_YDS",
				Team:       new("KC"),
				PlayerName: new("Patrick Mahomes II"),
				Side:       new("OVER"),
				Line:       new(250.5),
			},
			wantTop:  "Mahomes",
			wantLine: "O 250.5",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			top, line := tileLabels(tc.leg)
			assert.Equal(t, tc.wantTop, top)
			assert.Equal(t, tc.wantLine, line)
		})
	}
}

func TestLegRowLabels(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		leg      db.Leg
		wantName string
		wantLine string
	}{
		{
			name: "player prop",
			leg: db.Leg{
				Selection:  "Josh Allen Over 245.5 Pass Yds",
				Team:       new("BUF"),
				PlayerName: new("Josh Allen"),
			},
			wantName: "Josh Allen",
			wantLine: "Over 245.5 Pass Yds",
		},
		{
			name: "team spread",
			leg: db.Leg{
				Selection: "BUF -3.5",
				Team:      new("BUF"),
			},
			wantName: "BUF",
			wantLine: "-3.5",
		},
		{
			name: "team moneyline",
			leg: db.Leg{
				Selection: "BUF ML",
				Team:      new("BUF"),
			},
			wantName: "BUF",
			wantLine: "ML",
		},
		{
			name: "total without a team",
			leg: db.Leg{
				Selection: "Over 47.5",
			},
			wantName: "Over 47.5",
			wantLine: "",
		},
		{
			name: "other market keeps the whole selection",
			leg: db.Leg{
				Selection: "Bills win both halves",
			},
			wantName: "Bills win both halves",
			wantLine: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			name, line := legRowLabels(tc.leg)
			assert.Equal(t, tc.wantName, name)
			assert.Equal(t, tc.wantLine, line)
		})
	}
}

func TestDockTileCapAndOverflow(t *testing.T) {
	t.Parallel()

	legs := func(n int) []TicketLegView {
		out := make([]TicketLegView, n)
		for i := range out {
			out[i] = TicketLegView{ID: int64(i + 1)}
		}
		return out
	}

	tests := []struct {
		name         string
		legs         int
		wantTiles    int
		wantOverflow int
	}{
		{name: "under the cap", legs: 3, wantTiles: 3, wantOverflow: 0},
		{name: "at the cap", legs: 6, wantTiles: 6, wantOverflow: 0},
		{name: "one past the cap", legs: 7, wantTiles: 5, wantOverflow: 2},
		{name: "long draft", legs: 20, wantTiles: 5, wantOverflow: 15},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ticket := TicketView{Legs: legs(tc.legs)}
			assert.Len(t, ticket.TileLegs(), tc.wantTiles)
			assert.Equal(t, tc.wantOverflow, dockOverflowCount(tc.legs))
			assert.Equal(t, tc.wantOverflow, dockOverflowCount(len(ticket.Legs)))
		})
	}
}
