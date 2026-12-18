package db_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestNormalizeLegAlt(t *testing.T) {
	t.Parallel()

	line := func(v float64) *float64 { return &v }
	tests := []struct {
		name string
		leg  db.Leg
		want bool
	}{
		{"anytime td stays primary", db.Leg{MarketType: "ANYTIME_TD"}, false},
		{"2+ TDs becomes alt", db.Leg{MarketType: "ANYTIME_TD", Line: line(1.5)}, true},
		{"3+ TDs becomes alt", db.Leg{MarketType: "ANYTIME_TD", Line: line(2.5)}, true},
		{"numeric prop line untouched", db.Leg{MarketType: "REC_YDS", Line: line(60.5)}, false},
		{"explicit alt stays alt", db.Leg{MarketType: "REC_YDS", Line: line(60.5), IsAlt: true}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, db.NormalizeLegAlt(tt.leg).IsAlt)
		})
	}
}
