package web

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

func TestTicketLegsScope(t *testing.T) {
	t.Parallel()

	own := []db.Leg{
		{ID: 1, UserID: 7},
		{ID: 2, UserID: 7},
	}
	teammate := []db.Leg{{ID: 3, UserID: 8}}
	all := append(append([]db.Leg{}, own...), teammate...)

	legIDs := func(legs []db.Leg) []int64 {
		ids := make([]int64, 0, len(legs))
		for _, leg := range legs {
			ids = append(ids, leg.ID)
		}
		return ids
	}

	tests := []struct {
		name string
		slip db.Slip
		view slips.View
		want []db.Leg
	}{
		{
			name: "draft",
			slip: db.Slip{Mode: db.SlipModeCoOp, Status: db.SlipDraft},
			view: slips.View{Picks: slips.Picks{Visible: own, Mine: own}},
			want: own,
		},
		{
			name: "solo slip",
			slip: db.Slip{Mode: db.SlipModeCoOp, Status: db.SlipOpen},
			view: slips.View{Picks: slips.Picks{Visible: own, Mine: own}},
			want: own,
		},
		{
			name: "co-op slip",
			slip: db.Slip{Mode: db.SlipModeCoOp, Status: db.SlipOpen},
			view: slips.View{Picks: slips.Picks{Visible: all, Mine: own}},
			want: all,
		},
		{
			name: "versus before reveal",
			slip: db.Slip{Mode: db.SlipModeVersus, Status: db.SlipOpen},
			view: slips.View{Picks: slips.Picks{Visible: own, Mine: own}},
			want: own,
		},
		{
			name: "versus after reveal",
			slip: db.Slip{Mode: db.SlipModeVersus, Status: db.SlipOpen},
			view: slips.View{Picks: slips.Picks{Visible: all, Mine: own, Revealed: true}},
			want: own,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := ticketLegs(tc.slip, tc.view)
			assert.Equal(t, legIDs(tc.want), legIDs(got))
		})
	}
}

func TestBuildTicketViewWithoutYoursFigures(t *testing.T) {
	t.Parallel()

	const (
		viewerID  int64 = 7
		partnerID int64 = 8
	)
	names := map[int64]string{viewerID: "Ada", partnerID: "Grace"}
	leg := func(id, userID int64, gameID, team string) db.Leg {
		return db.Leg{
			ID:         id,
			UserID:     userID,
			GameID:     new(gameID),
			MarketType: "ML",
			Selection:  team + " ML",
			Team:       new(team),
			Side:       new("TEAM"),
			Odds:       -110,
		}
	}
	own := leg(1, viewerID, "g1", "BUF")
	theirs := leg(2, partnerID, "g2", "MIA")

	tests := []struct {
		name             string
		visible          []db.Leg
		mine             []db.Leg
		wantShared       bool
		wantEffect       bool
		wantTheirsChance string
		wantTheirsPrice  string
	}{
		{
			name:             "no viewer legs",
			visible:          []db.Leg{theirs},
			mine:             nil,
			wantShared:       true,
			wantEffect:       false,
			wantTheirsChance: "",
			wantTheirsPrice:  "",
		},
		{
			name:             "one viewer leg beside a teammate's",
			visible:          []db.Leg{own, theirs},
			mine:             []db.Leg{own},
			wantShared:       true,
			wantEffect:       true,
			wantTheirsChance: "52%",
			wantTheirsPrice:  "-110",
		},
		{
			name:             "all viewer legs",
			visible:          []db.Leg{own},
			mine:             []db.Leg{own},
			wantShared:       false,
			wantEffect:       false,
			wantTheirsChance: "",
			wantTheirsPrice:  "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			analyzerLegs := make([]analyzer.Leg, 0, len(tc.visible))
			for _, l := range tc.visible {
				analyzerLegs = append(analyzerLegs, analyzer.Leg{
					ID:     l.ID,
					Owner:  names[l.UserID],
					GameID: db.StringValue(l.GameID),
					Market: "ML",
					Team:   db.StringValue(l.Team),
					Side:   db.StringValue(l.Side),
					Odds:   l.Odds,
				})
			}
			review := analyzer.ReviewSlip(analyzerLegs, nil)
			reviewed := analyzer.ReviewedSlip{Legs: analyzerLegs, Review: review}
			slip := db.Slip{Mode: db.SlipModeCoOp, Status: db.SlipOpen}
			view := slips.View{Visible: tc.visible, Mine: tc.mine}

			ticket := buildTicketView(
				slip, view, reviewed, names, reviewLegHits(review.Legs), 10, viewerID,
			)

			assert.Equal(t, tc.wantShared, ticket.Shared)
			assert.Equal(t, tc.wantEffect, ticket.ShowEffect)
			assert.Equal(t, tc.wantTheirsChance, ticket.TheirsChance)
			assert.Equal(t, tc.wantTheirsPrice, ticket.TheirsPrice)
			assert.Equal(t, "$10", ticket.StakeLabel)
			assert.NotEmpty(t, ticket.Chance, "the whole-ticket chance still renders")
			if !tc.wantEffect {
				assert.Empty(t, ticket.EffectLine())
				return
			}
			assert.True(t, strings.HasPrefix(ticket.EffectLine(), "Theirs 52% · -110 → with yours "))
		})
	}
}

func TestPickDockSlimLegCountLabel(t *testing.T) {
	t.Parallel()

	makeTicket := func(n int, shared bool) TicketView {
		legs := make([]TicketLegView, n)
		for i := range legs {
			legs[i] = TicketLegView{ID: int64(i + 1)}
		}
		return TicketView{Legs: legs, Shared: shared}
	}

	tests := []struct {
		name string
		dock PickDockView
		want string
	}{
		{
			name: "solo one leg",
			dock: PickDockView{Picked: 1, Ticket: makeTicket(1, false)},
			want: "1 leg",
		},
		{
			name: "solo multiple legs",
			dock: PickDockView{Picked: 3, Ticket: makeTicket(3, false)},
			want: "3 legs",
		},
		{
			name: "coop ticket shows total and yours",
			dock: PickDockView{Picked: 2, Ticket: makeTicket(6, true)},
			want: "6 legs (2 yours)",
		},
		{
			name: "coop with zero of yours",
			dock: PickDockView{Picked: 0, Ticket: makeTicket(2, true)},
			want: "2 legs (0 yours)",
		},
		{
			name: "coop where all legs are yours",
			dock: PickDockView{Picked: 2, Ticket: makeTicket(2, true)},
			want: "2 legs",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, tc.dock.SlimLegCountLabel())
		})
	}
}

func TestBuildCrewTrayLegsRespectsVersusPrivacy(t *testing.T) {
	t.Parallel()

	const (
		viewerID  int64 = 7
		partnerID int64 = 8
	)
	names := map[int64]string{viewerID: "Ada", partnerID: "Grace"}
	own := db.Leg{ID: 1, UserID: viewerID, MarketType: "ML", Selection: "BUF ML", Team: new("BUF"), Odds: -110}
	theirs := db.Leg{
		ID:         2,
		UserID:     partnerID,
		MarketType: "TEAM_TOTAL",
		Selection:  "ARI Team Total Over 17.5",
		Team:       new("ARI"),
		Side:       new("OVER"),
		Odds:       -110,
	}
	view := slips.View{Visible: []db.Leg{own, theirs}, Mine: []db.Leg{own}, Revealed: true}

	coop := db.Slip{Mode: db.SlipModeCoOp, Status: db.SlipOpen}
	crew := buildCrewTrayLegs(coop, view, names, nil, nil, SlipReviewView{}, nil, viewerID)
	assert.Len(t, crew, 1)
	assert.Equal(t, "Grace", crew[0].OwnerName)
	assert.False(t, crew[0].Mine)
	assert.Equal(t, "ARI", crew[0].RowName)
	assert.Equal(t, "Team Total 17.5", crew[0].RowLine)
	assert.Equal(t, "OVER", crew[0].SideBadge)

	versus := db.Slip{Mode: db.SlipModeVersus, Status: db.SlipOpen}
	assert.Nil(t, buildCrewTrayLegs(versus, view, names, nil, nil, SlipReviewView{}, nil, viewerID),
		"versus slips must never populate crew legs even after reveal")
}
