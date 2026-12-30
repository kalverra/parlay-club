package web

import (
	"testing"

	"github.com/stretchr/testify/assert"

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
