package parlay_test

import (
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestAmericanToDecimal(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		american int
		want     float64
	}{
		{name: "minus 110", american: -110, want: 1.9090909090909092},
		{name: "plus 150", american: 150, want: 2.5},
		{name: "minus 200", american: -200, want: 1.5},
		{name: "plus 100", american: 100, want: 2},
		{name: "minus 100", american: -100, want: 2},
		{name: "plus 250", american: 250, want: 3.5},
		{name: "minus 400", american: -400, want: 1.25},
		{name: "zero is not a price", american: 0, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.InDelta(t, tt.want, parlay.AmericanToDecimal(tt.american), 1e-12)
		})
	}
}

func TestDecimalToAmerican(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		decimal float64
		want    int
	}{
		{name: "minus 110", decimal: 1.9090909090909092, want: -110},
		{name: "plus 150", decimal: 2.5, want: 150},
		{name: "minus 200", decimal: 1.5, want: -200},
		{name: "even money", decimal: 2, want: 100},
		{name: "plus 250", decimal: 3.5, want: 250},
		{name: "minus 400", decimal: 1.25, want: -400},
		{name: "one is not a price", decimal: 1, want: 0},
		{name: "below one is not a price", decimal: 0.5, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, parlay.DecimalToAmerican(tt.decimal))
		})
	}
}

func TestConversionsRoundTrip(t *testing.T) {
	t.Parallel()

	for _, american := range []int{-110, -200, -400, 100, 150, 250} {
		t.Run(strconv.Itoa(american), func(t *testing.T) {
			t.Parallel()

			roundTripped := parlay.DecimalToAmerican(parlay.AmericanToDecimal(american))
			assert.Equal(t, american, roundTripped)
		})
	}
}

func TestCombinedOdds(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		legs []parlay.Leg
		want float64
	}{
		{
			name: "one leg",
			legs: []parlay.Leg{{Decimal: parlay.AmericanToDecimal(-110), Result: parlay.Pending}},
			want: 1.9090909090909092,
		},
		{
			name: "three leg combo",
			legs: []parlay.Leg{
				{Decimal: parlay.AmericanToDecimal(-110), Result: parlay.Pending},
				{Decimal: parlay.AmericanToDecimal(150), Result: parlay.Pending},
				{Decimal: parlay.AmericanToDecimal(-200), Result: parlay.Pending},
			},
			want: 7.159090909090909,
		},
		{
			name: "push and void legs drop out",
			legs: []parlay.Leg{
				{Decimal: parlay.AmericanToDecimal(-110), Result: parlay.Pending},
				{Decimal: parlay.AmericanToDecimal(150), Result: parlay.Push},
				{Decimal: parlay.AmericanToDecimal(-200), Result: parlay.Pending},
				{Decimal: parlay.AmericanToDecimal(250), Result: parlay.Void},
			},
			want: 2.8636363636363638,
		},
		{
			name: "every leg dropped is even money",
			legs: []parlay.Leg{
				{Decimal: parlay.AmericanToDecimal(150), Result: parlay.Push},
				{Decimal: parlay.AmericanToDecimal(-200), Result: parlay.Void},
			},
			want: 1,
		},
		{
			name: "no legs is even money",
			legs: nil,
			want: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.InDelta(t, tt.want, parlay.CombinedOdds(tt.legs), 1e-12)
		})
	}
}

func TestPayoutWithBoost(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		stake    float64
		decimal  float64
		boostPct float64
		want     float64
	}{
		{name: "no boost", stake: 10, decimal: 3, boostPct: 0, want: 30},
		{name: "profit boost", stake: 10, decimal: 3, boostPct: 25, want: 35},
		{name: "half boost", stake: 50, decimal: 1.9, boostPct: 50, want: 117.5},
		{name: "full boost", stake: 100, decimal: 2, boostPct: 100, want: 300},
		{name: "winning stake only", stake: 10, decimal: 1, boostPct: 50, want: 10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.InDelta(t, tt.want, parlay.Payout(tt.stake, tt.decimal, tt.boostPct), 1e-12)
		})
	}
}

func TestReferencePrice(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		candidates []float64
		own        float64
		want       float64
	}{
		{name: "no candidates falls back to own price", candidates: nil, own: 1.91, want: 1.91},
		{name: "odd count", candidates: []float64{2, 1.5, 3}, own: 1.91, want: 2},
		{name: "even count means the middle two", candidates: []float64{1.5, 2, 2.5, 3}, own: 1.91, want: 2.25},
		{name: "even count of two", candidates: []float64{1.9, 2.1}, own: 1.91, want: 2},
		{name: "unsorted input", candidates: []float64{3, 1.5, 2.5, 2}, own: 1.91, want: 2.25},
		{name: "one candidate wins over own", candidates: []float64{2.4}, own: 1.91, want: 2.4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			candidates := slices.Clone(tt.candidates)
			assert.InDelta(t, tt.want, parlay.ReferencePrice(tt.candidates, tt.own), 1e-12)
			assert.Equal(t, candidates, tt.candidates, "reference price must not reorder its input")
		})
	}
}

func TestUnits(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		result  parlay.Result
		decimal float64
		want    float64
	}{
		{name: "won pays decimal minus one", result: parlay.Won, decimal: 3, want: 2},
		{name: "lost costs one unit", result: parlay.Lost, decimal: 3, want: -1},
		{name: "push breaks even", result: parlay.Push, decimal: 3, want: 0},
		{name: "void breaks even", result: parlay.Void, decimal: 3, want: 0},
		{name: "pending has no units", result: parlay.Pending, decimal: 3, want: 0},
		{name: "needs grading has no units", result: parlay.NeedsGrading, decimal: 3, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.InDelta(t, tt.want, parlay.Units(tt.result, tt.decimal), 1e-12)
		})
	}
}

func TestResultCounts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		result parlay.Result
		want   bool
	}{
		{result: parlay.Pending, want: true},
		{result: parlay.NeedsGrading, want: true},
		{result: parlay.Won, want: true},
		{result: parlay.Lost, want: true},
		{result: parlay.Push, want: false},
		{result: parlay.Void, want: false},
	}

	for _, tt := range tests {
		t.Run(string(tt.result), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.result.Counts())
		})
	}
}

func TestResultValidity(t *testing.T) {
	t.Parallel()

	tests := []struct {
		result parlay.Result
		leg    bool
		slip   bool
	}{
		{result: parlay.Pending, leg: true, slip: true},
		{result: parlay.NeedsGrading, leg: true, slip: false},
		{result: parlay.Won, leg: true, slip: true},
		{result: parlay.Lost, leg: true, slip: true},
		{result: parlay.Push, leg: true, slip: true},
		{result: parlay.Void, leg: true, slip: false},
		{result: parlay.Result("MAYBE"), leg: false, slip: false},
		{result: parlay.Result(""), leg: false, slip: false},
	}

	for _, tt := range tests {
		t.Run(string(tt.result), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.leg, tt.result.IsLegResult())
			assert.Equal(t, tt.slip, tt.result.IsSlipResult())
		})
	}
}

func TestImpliedProb(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		american int
		want     float64
	}{
		{name: "minus 110", american: -110, want: 110.0 / 210.0},
		{name: "plus 100", american: 100, want: 0.5},
		{name: "minus 100", american: -100, want: 0.5},
		{name: "plus 150", american: 150, want: 100.0 / 250.0},
		{name: "minus 200", american: -200, want: 200.0 / 300.0},
		{name: "zero is invalid", american: 0, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.InDelta(t, tt.want, parlay.ImpliedProb(tt.american), 1e-12)
		})
	}
}

func TestDecimalImpliedProb(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		decimal float64
		want    float64
	}{
		{name: "minus 110 decimal", decimal: parlay.AmericanToDecimal(-110), want: 110.0 / 210.0},
		{name: "even money", decimal: 2.0, want: 0.5},
		{name: "plus 150 decimal", decimal: 2.5, want: 0.4},
		{name: "long shot", decimal: 13.0, want: 1.0 / 13.0},
		{name: "one is non-betting", decimal: 1.0, want: 0},
		{name: "zero is invalid", decimal: 0, want: 0},
		{name: "negative is invalid", decimal: -2.5, want: 0},
		{name: "NaN is invalid", decimal: math.NaN(), want: 0},
		{name: "positive Inf is invalid", decimal: math.Inf(1), want: 0},
		{name: "negative Inf is invalid", decimal: math.Inf(-1), want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.InDelta(t, tt.want, parlay.DecimalImpliedProb(tt.decimal), 1e-12)
		})
	}

	t.Run("combined odds with pushed and voided legs", func(t *testing.T) {
		t.Parallel()

		counting := parlay.CombinedOdds([]parlay.Leg{
			{Decimal: parlay.AmericanToDecimal(-110), Result: parlay.Pending},
			{Decimal: parlay.AmericanToDecimal(150), Result: parlay.Push},
			{Decimal: parlay.AmericanToDecimal(-200), Result: parlay.Won},
			{Decimal: parlay.AmericanToDecimal(250), Result: parlay.Void},
		})
		want := (110.0 / 210.0) * (200.0 / 300.0)
		assert.InDelta(t, want, parlay.DecimalImpliedProb(counting), 1e-12)

		allDropped := parlay.CombinedOdds([]parlay.Leg{
			{Decimal: parlay.AmericanToDecimal(150), Result: parlay.Push},
			{Decimal: parlay.AmericanToDecimal(-200), Result: parlay.Void},
		})
		assert.Zero(t, parlay.DecimalImpliedProb(allDropped))

		empty := parlay.CombinedOdds(nil)
		assert.Zero(t, parlay.DecimalImpliedProb(empty))
	})
}

func TestDevigTwoWay(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		priceA    int
		priceB    int
		wantProbA float64
		wantProbB float64
		wantOK    bool
	}{
		{
			name:      "standard minus 110 both sides",
			priceA:    -110,
			priceB:    -110,
			wantProbA: 0.5,
			wantProbB: 0.5,
			wantOK:    true,
		},
		{
			name:      "asymmetric minus 150 and plus 130",
			priceA:    -150,
			priceB:    130,
			wantProbA: 0.6 / (0.6 + 100.0/230.0),
			wantProbB: (100.0 / 230.0) / (0.6 + 100.0/230.0),
			wantOK:    true,
		},
		{
			name:      "even money no vig",
			priceA:    100,
			priceB:    100,
			wantProbA: 0.5,
			wantProbB: 0.5,
			wantOK:    true,
		},
		{
			name:   "invalid zero side A",
			priceA: 0,
			priceB: -110,
			wantOK: false,
		},
		{
			name:   "invalid zero side B",
			priceA: -110,
			priceB: 0,
			wantOK: false,
		},
		{
			name:   "corrupt under-round below 0.95",
			priceA: 200,
			priceB: 200,
			wantOK: false,
		},
		{
			name:   "corrupt over-round above 1.25",
			priceA: -300,
			priceB: -300,
			wantOK: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			probA, probB, ok := parlay.DevigTwoWay(tt.priceA, tt.priceB)
			assert.Equal(t, tt.wantOK, ok)
			if !tt.wantOK {
				assert.Zero(t, probA)
				assert.Zero(t, probB)
				return
			}
			assert.InDelta(t, tt.wantProbA, probA, 1e-12)
			assert.InDelta(t, tt.wantProbB, probB, 1e-12)
			assert.InDelta(t, 1.0, probA+probB, 1e-12)
		})
	}
}

func TestFormatChance(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		prob float64
		want string
	}{
		{name: "zero is empty", prob: 0, want: ""},
		{name: "negative is empty", prob: -0.25, want: ""},
		{name: "one is empty", prob: 1, want: ""},
		{name: "above one is empty", prob: 1.2, want: ""},
		{name: "NaN is empty", prob: math.NaN(), want: ""},
		{name: "positive Inf is empty", prob: math.Inf(1), want: ""},
		{name: "negative Inf is empty", prob: math.Inf(-1), want: ""},
		{name: "below 0.1 percent", prob: parlay.ImpliedProb(200000), want: "<0.1%"},
		{name: "just below 0.1 percent", prob: 0.00099, want: "<0.1%"},
		{name: "at 0.1 percent", prob: 0.001, want: "0.1%"},
		{name: "plus 5000", prob: parlay.ImpliedProb(5000), want: "2.0%"},
		{name: "plus 1200", prob: parlay.ImpliedProb(1200), want: "7.7%"},
		{name: "9.94 percent stays one decimal", prob: 0.0994, want: "9.9%"},
		{name: "9.96 percent rounds to whole 10", prob: 0.0996, want: "10%"},
		{name: "10 percent", prob: 0.10, want: "10%"},
		{name: "plus 150", prob: parlay.ImpliedProb(150), want: "40%"},
		{name: "minus 110", prob: parlay.ImpliedProb(-110), want: "52%"},
		{name: "99.4 percent stays 99", prob: 0.994, want: "99%"},
		{name: "99.5 percent caps at >99%", prob: 0.995, want: ">99%"},
		{name: "minus 50000", prob: parlay.ImpliedProb(-50000), want: ">99%"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, parlay.FormatChance(tt.prob))
		})
	}
}

func TestPayoutPreview(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		stake      float64
		decimal    float64
		wantProfit float64
		wantReturn float64
		wantOK     bool
	}{
		{
			name:       "favorite minus 200",
			stake:      parlay.DefaultPreviewStake,
			decimal:    parlay.AmericanToDecimal(-200),
			wantProfit: 5,
			wantReturn: 15,
			wantOK:     true,
		},
		{
			name:       "standard minus 110",
			stake:      10,
			decimal:    parlay.AmericanToDecimal(-110),
			wantProfit: 100.0 / 11.0,
			wantReturn: 10 + 100.0/11.0,
			wantOK:     true,
		},
		{
			name:       "multi-leg longshot plus 1250",
			stake:      10,
			decimal:    parlay.AmericanToDecimal(1250),
			wantProfit: 125,
			wantReturn: 135,
			wantOK:     true,
		},
		{name: "zero stake", stake: 0, decimal: 2.5, wantOK: false},
		{name: "negative stake", stake: -10, decimal: 2.5, wantOK: false},
		{name: "NaN stake", stake: math.NaN(), decimal: 2.5, wantOK: false},
		{name: "positive Inf stake", stake: math.Inf(1), decimal: 2.5, wantOK: false},
		{name: "negative Inf stake", stake: math.Inf(-1), decimal: 2.5, wantOK: false},
		{name: "decimal equal to one", stake: 10, decimal: 1, wantOK: false},
		{name: "decimal below one", stake: 10, decimal: 0.9, wantOK: false},
		{name: "NaN decimal", stake: 10, decimal: math.NaN(), wantOK: false},
		{name: "positive Inf decimal", stake: 10, decimal: math.Inf(1), wantOK: false},
		{name: "negative Inf decimal", stake: 10, decimal: math.Inf(-1), wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			profit, totalReturn, ok := parlay.PayoutPreview(tt.stake, tt.decimal)
			assert.Equal(t, tt.wantOK, ok)
			if !tt.wantOK {
				assert.Zero(t, profit)
				assert.Zero(t, totalReturn)
				return
			}
			assert.InDelta(t, tt.wantProfit, profit, 1e-12)
			assert.InDelta(t, tt.wantReturn, totalReturn, 1e-12)
		})
	}
}

func TestFormatDollars(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		amount float64
		want   string
	}{
		{name: "zero", amount: 0, want: "$0"},
		{name: "whole dollars", amount: 10, want: "$10"},
		{name: "whole dollars with exact .00", amount: 26.00, want: "$26"},
		{name: "rounds down to whole dollars", amount: 26.004, want: "$26"},
		{name: "rounds up to whole dollars", amount: 25.996, want: "$26"},
		{name: "fractional cents", amount: 26.4, want: "$26.40"},
		{name: "two decimal cents", amount: 9.09, want: "$9.09"},
		{name: "negative amount", amount: -1, want: ""},
		{name: "NaN amount", amount: math.NaN(), want: ""},
		{name: "positive Inf amount", amount: math.Inf(1), want: ""},
		{name: "negative Inf amount", amount: math.Inf(-1), want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, parlay.FormatDollars(tt.amount))
		})
	}
}

func TestFormatProfitPreview(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		stake   float64
		decimal float64
		want    string
	}{
		{
			name:    "favorite minus 200",
			stake:   parlay.DefaultPreviewStake,
			decimal: parlay.AmericanToDecimal(-200),
			want:    "$10 profits $5",
		},
		{name: "standard minus 110", stake: 10, decimal: parlay.AmericanToDecimal(-110), want: "$10 profits $9.09"},
		{name: "plus 264 fractional profit", stake: 10, decimal: 3.64, want: "$10 profits $26.40"},
		{name: "plus 1250 longshot", stake: 10, decimal: parlay.AmericanToDecimal(1250), want: "$10 profits $125"},
		{name: "custom stake", stake: 25, decimal: 3.64, want: "$25 profits $66"},
		{name: "zero stake is empty", stake: 0, decimal: 2.5, want: ""},
		{name: "decimal one is empty", stake: 10, decimal: 1, want: ""},
		{name: "NaN decimal is empty", stake: 10, decimal: math.NaN(), want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, parlay.FormatProfitPreview(tt.stake, tt.decimal))
		})
	}
}
