package parlay_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestEvaluateSGPHaircut(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		enteredDec  float64
		straightDec float64
		boostPct    float64
		wantShow    bool
		wantCutPct  float64
		wantCovered bool
		wantBoostAm int
	}{
		{
			name:        "significant cut without boost",
			enteredDec:  4.4,
			straightDec: 5.55,
			wantShow:    true,
			wantCutPct:  (1 - 4.4/5.55) * 100,
		},
		{
			name:        "cut below 2 percent threshold hidden",
			enteredDec:  4.95,
			straightDec: 5.0,
			wantShow:    false,
		},
		{
			name:        "exact 2 percent cut shown",
			enteredDec:  4.9,
			straightDec: 5.0,
			wantShow:    true,
			wantCutPct:  2.0,
		},
		{
			name:        "boost trails straight math",
			enteredDec:  4.0,
			straightDec: 5.5,
			boostPct:    25,
			wantShow:    true,
			wantCutPct:  (1 - 4.0/5.5) * 100,
			wantCovered: false,
			wantBoostAm: 375,
		},
		{
			name:        "boost exactly covers cut",
			enteredDec:  4.0,
			straightDec: 5.5,
			boostPct:    50,
			wantShow:    true,
			wantCutPct:  (1 - 4.0/5.5) * 100,
			wantCovered: true,
			wantBoostAm: 450,
		},
		{
			name:        "boost exceeds straight math",
			enteredDec:  4.4,
			straightDec: 5.55,
			boostPct:    40,
			wantShow:    true,
			wantCutPct:  (1 - 4.4/5.55) * 100,
			wantCovered: true,
			wantBoostAm: 476,
		},
		{
			name:        "entered greater than or equal to straight",
			enteredDec:  5.5,
			straightDec: 5.5,
			wantShow:    false,
		},
		{
			name:        "invalid entered decimal",
			enteredDec:  1.0,
			straightDec: 5.0,
			wantShow:    false,
		},
		{
			name:        "invalid straight decimal",
			enteredDec:  4.0,
			straightDec: 0,
			wantShow:    false,
		},
		{
			name:        "nan input",
			enteredDec:  math.NaN(),
			straightDec: 5.0,
			wantShow:    false,
		},
		{
			name:        "inf input",
			enteredDec:  4.0,
			straightDec: math.Inf(1),
			wantShow:    false,
		},
		{
			name:        "negative boost ignored",
			enteredDec:  4.0,
			straightDec: 5.5,
			boostPct:    -10,
			wantShow:    true,
			wantCutPct:  (1 - 4.0/5.5) * 100,
			wantCovered: false,
			wantBoostAm: 0,
		},
		{
			name:        "inf boost ignored",
			enteredDec:  4.0,
			straightDec: 5.5,
			boostPct:    math.Inf(1),
			wantShow:    true,
			wantCutPct:  (1 - 4.0/5.5) * 100,
			wantCovered: false,
			wantBoostAm: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := parlay.EvaluateSGPHaircut(tt.enteredDec, tt.straightDec, tt.boostPct)
			assert.Equal(t, tt.wantShow, got.Show)
			assert.InDelta(t, tt.wantCutPct, got.CutPct, 1e-9)
			assert.Equal(t, tt.wantCovered, got.BoostCovered)
			assert.Equal(t, tt.wantBoostAm, got.BoostedAmerican)
		})
	}
}
