package web

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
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

func TestApplySlipOverlayFallback(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		slipState    progress.State
		preGameProb  float64
		origLiveProb float64
		legProgs     map[int64]progress.LegProgress
		overlays     []progress.LegOverlay
		wantUpdated  bool
		wantLiveProb float64
		wantChance   string
		wantDelta    string
		wantTrend    string
	}{
		{
			name:         "recomputes product from 4 stats-pending fallback legs",
			slipState:    progress.StateLive,
			preGameProb:  0.015,
			origLiveProb: 0.015,
			legProgs: map[int64]progress.LegProgress{
				1: {
					State:       progress.StateLive,
					StatLabel:   "Live · stats pending",
					PreGameProb: 0.35,
					LiveProb:    0.35,
					Counts:      true,
				},
				2: {
					State:       progress.StateLive,
					StatLabel:   "Live · stats pending",
					PreGameProb: 0.50,
					LiveProb:    0.50,
					Counts:      true,
				},
				3: {
					State:       progress.StateLive,
					StatLabel:   "Live · stats pending",
					PreGameProb: 0.40,
					LiveProb:    0.40,
					Counts:      true,
				},
				4: {
					State:       progress.StateLive,
					StatLabel:   "Live · stats pending",
					PreGameProb: 0.21,
					LiveProb:    0.21,
					Counts:      true,
				},
			},
			overlays: []progress.LegOverlay{
				{LegID: 1, CurrentProb: 0.017},
				{LegID: 2, CurrentProb: 0.99},
				{LegID: 3, CurrentProb: 0.74},
				{LegID: 4, CurrentProb: 0.24},
			},
			wantUpdated:  true,
			wantLiveProb: 0.017 * 0.99 * 0.74 * 0.24,
			wantChance:   "0.3%",
			wantDelta:    "-1%",
			wantTrend:    "down",
		},
		{
			name:         "mixes won, fallback live, box-score live, scheduled, and void legs",
			slipState:    progress.StateLive,
			preGameProb:  0.12,
			origLiveProb: 0.20,
			legProgs: map[int64]progress.LegProgress{
				1: {State: progress.StateCashed, PreGameProb: 0.50, LiveProb: 1.0, Counts: true},
				2: {
					State:       progress.StateLive,
					StatLabel:   "Live · stats pending",
					PreGameProb: 0.50,
					LiveProb:    0.50,
					Counts:      true,
				},
				3: {
					State:       progress.StateLive,
					StatLabel:   "180 / 245.5 yds",
					PreGameProb: 0.50,
					LiveProb:    0.80,
					Counts:      true,
				},
				4: {State: progress.StateScheduled, PreGameProb: 0.50, LiveProb: 0.50, Counts: true},
				5: {State: progress.StateVoid, PreGameProb: 0.50, LiveProb: 0, Counts: false},
			},
			overlays: []progress.LegOverlay{
				{LegID: 2, CurrentProb: 0.75},
				{LegID: 3, CurrentProb: 0.10}, // ignored because leg 3 has box-score stats
			},
			wantUpdated:  true,
			wantLiveProb: 1.0 * 0.75 * 0.80 * 0.50,
			wantChance:   "30%",
			wantDelta:    "+18%",
			wantTrend:    "up",
		},
		{
			name:         "busted counting leg drives product to zero",
			slipState:    progress.StateLive,
			preGameProb:  0.25,
			origLiveProb: 0.25,
			legProgs: map[int64]progress.LegProgress{
				1: {State: progress.StateBusted, PreGameProb: 0.50, LiveProb: 0, Counts: true},
				2: {
					State:       progress.StateLive,
					StatLabel:   "Live · stats pending",
					PreGameProb: 0.50,
					LiveProb:    0.50,
					Counts:      true,
				},
			},
			overlays: []progress.LegOverlay{
				{LegID: 2, CurrentProb: 0.80},
			},
			wantUpdated:  true,
			wantLiveProb: 0,
			wantChance:   "", // EvaluateSlip marks real slips StateBusted; formatLiveChance(StateLive, 0) yields ""
			wantDelta:    "-25%",
			wantTrend:    "down",
		},
		{
			name:         "no stats-pending fallback leaves slip progress unchanged",
			slipState:    progress.StateLive,
			preGameProb:  0.25,
			origLiveProb: 0.32,
			legProgs: map[int64]progress.LegProgress{
				1: {
					State:       progress.StateLive,
					StatLabel:   "180 / 245.5 yds",
					PreGameProb: 0.50,
					LiveProb:    0.64,
					Counts:      true,
				},
				2: {State: progress.StateScheduled, PreGameProb: 0.50, LiveProb: 0.50, Counts: true},
			},
			overlays: []progress.LegOverlay{
				{LegID: 1, CurrentProb: 0.90},
			},
			wantUpdated:  false,
			wantLiveProb: 0.32,
			wantChance:   "32%",
		},
		{
			name:         "settled slip ignores overlay fallback",
			slipState:    progress.StateCashed,
			preGameProb:  0.25,
			origLiveProb: 1.0,
			legProgs: map[int64]progress.LegProgress{
				1: {
					State:       progress.StateLive,
					StatLabel:   "Live · stats pending",
					PreGameProb: 0.50,
					LiveProb:    0.50,
					Counts:      true,
				},
			},
			overlays: []progress.LegOverlay{
				{LegID: 1, CurrentProb: 0.74},
			},
			wantUpdated:  false,
			wantLiveProb: 1.0,
			wantChance:   "100%",
		},
		{
			name:         "busted slip ignores overlay fallback",
			slipState:    progress.StateBusted,
			preGameProb:  0.25,
			origLiveProb: 0.0,
			legProgs: map[int64]progress.LegProgress{
				1: {
					State:       progress.StateLive,
					StatLabel:   "Live · stats pending",
					PreGameProb: 0.50,
					LiveProb:    0.50,
					Counts:      true,
				},
			},
			overlays: []progress.LegOverlay{
				{LegID: 1, CurrentProb: 0.74},
			},
			wantUpdated:  false,
			wantLiveProb: 0.0,
			wantChance:   "0%",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			sp := progress.SlipProgress{
				Show:        true,
				State:       tc.slipState,
				PreGameProb: tc.preGameProb,
				LiveProb:    tc.origLiveProb,
			}
			gotUpdated := applySlipOverlayFallback(&sp, tc.legProgs, tc.overlays)
			assert.Equal(t, tc.wantUpdated, gotUpdated)
			assert.InDelta(t, tc.wantLiveProb, sp.LiveProb, 1e-6)
			if tc.wantUpdated {
				assert.Equal(t, tc.wantTrend, sp.ProbTrend)
				assert.Equal(t, tc.wantDelta, formatProbDelta(sp.ProbDelta, sp.ProbTrend))
			}
			lv := slipLiveView(sp, true)
			assert.Equal(t, tc.wantChance, lv.LiveChance)
		})
	}
}

func TestTrimSidePrefix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		side string
		sel  string
		want string
	}{
		{side: "OVER", sel: "Over 47.5", want: "47.5"},
		{side: "OVER", sel: "OVER 47.5", want: "47.5"},
		{side: "OVER", sel: "Josh Allen Over 245.5 Pass Yds", want: "Josh Allen 245.5 Pass Yds"},
		{side: "OVER", sel: "MIA@BUF Over 47.5", want: "MIA@BUF 47.5"},
		{side: "OVER", sel: "BUF Over-time", want: "BUF Over-time"},
		{side: "UNDER", sel: "Under 47.5", want: "47.5"},
		{side: "UNDER", sel: "UNDER 42.5", want: "42.5"},
		{side: "UNDER", sel: "BUF@MIA Under 42.5", want: "BUF@MIA 42.5"},
		{side: "UNDER", sel: "Over 47.5", want: "Over 47.5"},
		{side: "", sel: "BUF -3.5", want: "BUF -3.5"},
		{side: "", sel: "KC ML", want: "KC ML"},
		{side: "", sel: "James Cook Anytime TD", want: "James Cook Anytime TD"},
		{side: "OVER", sel: "Over", want: "Over"},
	}

	for _, tc := range tests {
		t.Run(tc.side+"_"+tc.sel, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, trimSidePrefix(tc.side, tc.sel))
		})
	}
}

func TestShortChartLegLabel(t *testing.T) {
	t.Parallel()

	player := func(s string) *string { return &s }
	tests := []struct {
		name  string
		label string
		leg   db.Leg
		want  string
	}{
		{
			name:  "player prop uses last name",
			label: "Baker Mayfield Over 245.5 Pass Yds",
			leg:   db.Leg{MarketType: "PASS_YDS", PlayerName: player("Baker Mayfield")},
			want:  "Mayfield",
		},
		{
			name:  "player suffix stripped",
			label: "Travis Etienne Jr. Over 65.5 Rush Yds",
			leg:   db.Leg{MarketType: "RUSH_YDS", PlayerName: player("Travis Etienne Jr.")},
			want:  "Etienne",
		},
		{
			name:  "player brook prop",
			label: "Jonathon Brooks Over 16.5 Rush Yds",
			leg:   db.Leg{MarketType: "RUSH_YDS", PlayerName: player("Jonathon Brooks")},
			want:  "Brooks",
		},
		{
			name:  "player herbert prop",
			label: "Justin Herbert Over 1.5 Pass TDs",
			leg:   db.Leg{MarketType: "PASS_TDS", PlayerName: player("Justin Herbert")},
			want:  "Herbert",
		},
		{
			name:  "player St. Brown keeps St.",
			label: "Amon-Ra St. Brown Over 72.5 Rec Yds",
			leg:   db.Leg{MarketType: "REC_YDS", PlayerName: player("Amon-Ra St. Brown")},
			want:  "St. Brown",
		},
		{
			name:  "team moneyline preserved",
			label: "SF ML",
			leg:   db.Leg{MarketType: "ML"},
			want:  "SF ML",
		},
		{
			name:  "spread preserved",
			label: "BUF -3.5",
			leg:   db.Leg{MarketType: "SPREAD"},
			want:  "BUF -3.5",
		},
		{
			name:  "total over compacted",
			label: "BUF@MIA Over 47.5",
			leg:   db.Leg{MarketType: "TOTAL"},
			want:  "BUF@MIA O47.5",
		},
		{
			name:  "total with spaced @ under compacted",
			label: "MIA @ BUF Under 42.5",
			leg:   db.Leg{MarketType: "TOTAL"},
			want:  "MIA@BUF U42.5",
		},
		{
			name:  "total bare over compacted",
			label: "Over 47.5",
			leg:   db.Leg{MarketType: "TOTAL"},
			want:  "O47.5",
		},
		{
			name:  "fallback infers player from label when metadata absent",
			label: "Baker Mayfield Over 245.5 Pass Yds",
			leg:   db.Leg{},
			want:  "Mayfield",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, shortChartLegLabel(tc.label, tc.leg))
		})
	}
}
