package web

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/analyzer"
)

func TestNewPriceChanceView(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		odds        int
		hit         analyzer.HitChance
		wantPrice   string
		wantChance  string
		wantImplied bool
		wantAria    string
	}{
		{
			name:       "fair chance",
			odds:       145,
			hit:        analyzer.HitChance{Percent: "39%", NoVig: true},
			wantPrice:  "+145",
			wantChance: "39%",
			wantAria:   "39% chance at +145",
		},
		{
			name:        "implied chance",
			odds:        145,
			hit:         analyzer.HitChance{Percent: "41%", NoVig: false},
			wantPrice:   "+145",
			wantChance:  "41%",
			wantImplied: true,
			wantAria:    "41% implied at +145",
		},
		{
			name:      "unpriced leg shows dash alone",
			odds:      0,
			hit:       analyzer.HitChance{Percent: "50%", NoVig: true},
			wantPrice: "—",
			wantAria:  "—",
		},
		{
			name:      "OTHER or chance-less leg shows price alone",
			odds:      -110,
			hit:       analyzer.HitChance{},
			wantPrice: "-110",
			wantAria:  "-110",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := newPriceChanceView(tc.odds, tc.hit)
			assert.Equal(t, tc.wantPrice, got.Price)
			assert.Equal(t, tc.wantChance, got.Chance)
			assert.Equal(t, tc.wantImplied, got.Implied)
			assert.Equal(t, tc.wantAria, got.AriaLabel)
		})
	}
}

func TestPriceChanceViewWithHitChance(t *testing.T) {
	t.Parallel()

	view := newPriceChanceView(-110, analyzer.HitChance{})
	assert.Equal(t, "-110", view.Price)
	assert.Empty(t, view.Chance)

	view = view.withHitChance(analyzer.HitChance{Percent: "52%", NoVig: false})
	assert.Equal(t, "-110", view.Price)
	assert.Equal(t, "52%", view.Chance)
	assert.True(t, view.Implied)
	assert.Equal(t, "52% implied at -110", view.AriaLabel)
}
