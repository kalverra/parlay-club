package signals_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/market"
	"github.com/kalverra/parlay-club/internal/signals"
)

func TestOpportunityMinRelGap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		side     string
		actual   float64
		expected float64
		wantFav  bool
	}{
		{name: "over 9.9% gap not favorable", side: "OVER", actual: 90.1, expected: 100.0, wantFav: false},
		{name: "over 10.0% gap favorable", side: "OVER", actual: 90.0, expected: 100.0, wantFav: true},
		{name: "over 15% gap favorable", side: "OVER", actual: 85.0, expected: 100.0, wantFav: true},
		{name: "over negative gap not favorable", side: "OVER", actual: 110.0, expected: 100.0, wantFav: false},
		{name: "under 9.9% gap not favorable", side: "UNDER", actual: 109.9, expected: 100.0, wantFav: false},
		{name: "under 10.0% gap favorable", side: "UNDER", actual: 110.0, expected: 100.0, wantFav: true},
		{name: "under 15% gap favorable", side: "UNDER", actual: 115.0, expected: 100.0, wantFav: true},
		{name: "under negative gap not favorable", side: "UNDER", actual: 85.0, expected: 100.0, wantFav: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			stats := analyzer.PlayerStats{
				EWMA: &analyzer.PlayerEWMAUsage{
					GamesPlayed: 3,
					RecYds:      tc.actual,
					ExpRecYds:   tc.expected,
				},
			}
			got, ok := signals.Opportunity(market.RecYds, tc.side, stats)
			require.True(t, ok)
			assert.Equal(t, tc.wantFav, got.Favorable)
		})
	}
}

func TestIsHotL5(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		l5   signals.L5Signal
		want bool
	}{
		{name: "3 of 5 not hot", l5: signals.L5Signal{Total: 5, Hits: 3}, want: false},
		{name: "4 of 5 is hot", l5: signals.L5Signal{Total: 5, Hits: 4}, want: true},
		{name: "5 of 5 is hot", l5: signals.L5Signal{Total: 5, Hits: 5}, want: true},
		{name: "4 of 4 not hot", l5: signals.L5Signal{Total: 4, Hits: 4}, want: false},
		{name: "3 of 3 not hot", l5: signals.L5Signal{Total: 3, Hits: 3}, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, signals.IsHotL5(tc.l5))
		})
	}
}

func TestIsPromisingGate(t *testing.T) {
	t.Parallel()

	hotL5 := signals.L5Signal{Total: 5, Hits: 4}
	coolL5 := signals.L5Signal{Total: 5, Hits: 3}

	tests := []struct {
		name     string
		cueCount int
		ripOff   bool
		l5       signals.L5Signal
		l5OK     bool
		want     bool
	}{
		{name: "0 cues rejected", cueCount: 0, want: false},
		{name: "1 cue rejected", cueCount: 1, want: false},
		{name: "2 cues accepted without l5", cueCount: 2, want: true},
		{name: "3 cues accepted with cool l5", cueCount: 3, l5: coolL5, l5OK: true, want: true},
		{name: "2 cues rejected when rip off", cueCount: 2, ripOff: true, want: false},
		{name: "2 cues rejected on hot l5", cueCount: 2, l5: hotL5, l5OK: true, want: false},
		{name: "3 cues rejected on hot l5", cueCount: 3, l5: hotL5, l5OK: true, want: false},
		{name: "hot l5 ignored when l5OK false", cueCount: 2, l5: hotL5, l5OK: false, want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, signals.IsPromisingGate(tc.cueCount, tc.ripOff, tc.l5, tc.l5OK))
		})
	}
}
