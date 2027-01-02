package web

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/progress"
)

func TestApplyLegOverlayFallback(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		statLabel      string
		state          progress.State
		preGameProb    float64
		liveProb       float64
		overlayProb    float64
		hasOverlay     bool
		wantLiveChance string
		wantDelta      string
		wantTrend      string
	}{
		{
			name:           "stats pending with newer overlay probability updates Now and delta",
			statLabel:      "Live · stats pending",
			state:          progress.StateLive,
			preGameProb:    0.51,
			liveProb:       0.51,
			overlayProb:    0.74,
			hasOverlay:     true,
			wantLiveChance: "74%",
			wantDelta:      "+23%",
			wantTrend:      "up",
		},
		{
			name:           "stats pending with lower overlay probability shows negative delta",
			statLabel:      "Live · stats pending",
			state:          progress.StateLive,
			preGameProb:    0.51,
			liveProb:       0.51,
			overlayProb:    0.017,
			hasOverlay:     true,
			wantLiveChance: "1.7%",
			wantDelta:      "-49%",
			wantTrend:      "down",
		},
		{
			name:           "stats pending without overlay leaves live chance untouched",
			statLabel:      "Live · stats pending",
			state:          progress.StateLive,
			preGameProb:    0.51,
			liveProb:       0.51,
			hasOverlay:     false,
			wantLiveChance: "51%",
			wantDelta:      "",
			wantTrend:      "flat",
		},
		{
			name:           "live leg with box score stats keeps evaluated chance over overlay",
			statLabel:      "182 / 245.5 yds",
			state:          progress.StateLive,
			preGameProb:    0.51,
			liveProb:       0.68,
			overlayProb:    0.42,
			hasOverlay:     true,
			wantLiveChance: "68%",
			wantDelta:      "+17%",
			wantTrend:      "up",
		},
		{
			name:           "settled leg ignores overlay",
			statLabel:      "Cashed",
			state:          progress.StateCashed,
			preGameProb:    0.51,
			liveProb:       1.0,
			overlayProb:    0.74,
			hasOverlay:     true,
			wantLiveChance: "100%",
			wantDelta:      "+49%",
			wantTrend:      "up",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			delta := tc.liveProb - tc.preGameProb
			trend := "flat"
			if delta >= 0.005 {
				trend = "up"
			} else if delta <= -0.005 {
				trend = "down"
			}
			lv := &LegLiveView{
				State:         string(tc.state),
				StatLabel:     tc.statLabel,
				LiveChance:    formatLiveChance(tc.state, tc.liveProb),
				PreGameChance: formatLiveChance(progress.StateLive, tc.preGameProb),
				ProbDelta:     formatProbDelta(delta, trend),
				ProbTrend:     trend,
			}
			legsByUser := map[int64][]LegView{
				1: {{ID: 10, Live: lv}},
			}
			legProgs := map[int64]progress.LegProgress{
				10: {
					State:       tc.state,
					StatLabel:   tc.statLabel,
					PreGameProb: tc.preGameProb,
					LiveProb:    tc.liveProb,
				},
			}
			var overlays []progress.LegOverlay
			if tc.hasOverlay {
				overlays = []progress.LegOverlay{
					{LegID: 10, CurrentProb: tc.overlayProb},
				}
			}

			applyLegOverlayFallback(legsByUser, legProgs, overlays)

			got := legsByUser[1][0].Live
			require.NotNil(t, got)
			assert.Equal(t, tc.wantLiveChance, got.LiveChance)
			assert.Equal(t, tc.wantDelta, got.ProbDelta)
			assert.Equal(t, tc.wantTrend, got.ProbTrend)
		})
	}
}
