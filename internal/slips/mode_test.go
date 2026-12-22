package slips_test

import (
	"testing"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

func TestEffectiveDisplayMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name             string
		mode             db.SlipMode
		groupMemberCount int
		slipMemberCount  int
		want             slips.DisplayMode
		wantLabel        string
	}{
		{
			name:             "solo group coop is single-player",
			mode:             db.SlipModeCoOp,
			groupMemberCount: 1,
			slipMemberCount:  1,
			want:             slips.DisplayModeSinglePlayer,
			wantLabel:        "Single-Player",
		},
		{
			name:             "multi-person group with 1-member coop slip is single-player",
			mode:             db.SlipModeCoOp,
			groupMemberCount: 4,
			slipMemberCount:  1,
			want:             slips.DisplayModeSinglePlayer,
			wantLabel:        "Single-Player",
		},
		{
			name:             "empty mode defaults to coop when multiple members",
			mode:             "",
			groupMemberCount: 3,
			slipMemberCount:  2,
			want:             slips.DisplayModeCoOp,
			wantLabel:        "Co-Op",
		},
		{
			name:             "multi-member coop slip is coop",
			mode:             db.SlipModeCoOp,
			groupMemberCount: 3,
			slipMemberCount:  3,
			want:             slips.DisplayModeCoOp,
			wantLabel:        "Co-Op",
		},
		{
			name:             "versus stays versus even with one slip member",
			mode:             db.SlipModeVersus,
			groupMemberCount: 3,
			slipMemberCount:  1,
			want:             slips.DisplayModeVersus,
			wantLabel:        "Versus",
		},
		{
			name:             "versus stays versus with multiple members",
			mode:             db.SlipModeVersus,
			groupMemberCount: 4,
			slipMemberCount:  4,
			want:             slips.DisplayModeVersus,
			wantLabel:        "Versus",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			slip := db.Slip{Mode: tc.mode}
			got := slips.EffectiveDisplayMode(slip, tc.groupMemberCount, tc.slipMemberCount)
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			if got.Label() != tc.wantLabel {
				t.Fatalf("Label() = %q, want %q", got.Label(), tc.wantLabel)
			}
		})
	}
}
