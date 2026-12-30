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
