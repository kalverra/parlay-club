package parlay_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestProtectionFeeAndOutlay(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		stake      float64
		feePct     float64
		wantFee    float64
		wantOutlay float64
	}{
		{name: "zero fee", stake: 10, feePct: 0, wantFee: 0, wantOutlay: 10},
		{name: "three percent on ten", stake: 10, feePct: 3, wantFee: 0.30, wantOutlay: 10.30},
		{
			name:       "three percent on twenty five",
			stake:      25,
			feePct:     parlay.DefaultProtectionFeePct,
			wantFee:    0.75,
			wantOutlay: 25.75,
		},
		{name: "zero stake", stake: 0, feePct: 3, wantFee: 0, wantOutlay: 0},
		{name: "negative stake clamps fee", stake: -10, feePct: 3, wantFee: 0, wantOutlay: -10},
		{name: "negative fee clamps", stake: 10, feePct: -3, wantFee: 0, wantOutlay: 10},
		{name: "nan fee clamps", stake: 10, feePct: math.NaN(), wantFee: 0, wantOutlay: 10},
		{name: "inf stake clamps", stake: math.Inf(1), feePct: 3, wantFee: 0, wantOutlay: math.Inf(1)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.InDelta(t, tt.wantFee, parlay.ProtectionFee(tt.stake, tt.feePct), 1e-12)
			if !math.IsInf(tt.wantOutlay, 0) {
				assert.InDelta(t, tt.wantOutlay, parlay.TotalOutlay(tt.stake, tt.feePct), 1e-12)
			} else {
				assert.True(t, math.IsInf(parlay.TotalOutlay(tt.stake, tt.feePct), 1))
			}
		})
	}
}

func TestNetProfitAndEffectiveOdds(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name              string
		stake             float64
		decimal           float64
		boostPct          float64
		feePct            float64
		wantNetProfit     float64
		wantEffectiveOdds float64
		wantEffectiveAm   int
	}{
		{
			name:              "0 percent fee matches unboosted profit",
			stake:             10,
			decimal:           5.0,
			boostPct:          0,
			feePct:            0,
			wantNetProfit:     40.0,
			wantEffectiveOdds: 5.0,
			wantEffectiveAm:   400,
		},
		{
			name:              "3 percent fee at plus 400",
			stake:             10,
			decimal:           5.0,
			boostPct:          0,
			feePct:            3,
			wantNetProfit:     39.70,
			wantEffectiveOdds: 5.0 / 1.03,
			wantEffectiveAm:   385,
		},
		{
			name:              "profit boost with 0 percent fee",
			stake:             10,
			decimal:           3.0,
			boostPct:          25,
			feePct:            0,
			wantNetProfit:     25.0,
			wantEffectiveOdds: 3.5,
			wantEffectiveAm:   250,
		},
		{
			name:              "profit boost with 3 percent fee",
			stake:             10,
			decimal:           3.0,
			boostPct:          25,
			feePct:            3,
			wantNetProfit:     24.70,
			wantEffectiveOdds: 3.5 / 1.03,
			wantEffectiveAm:   240,
		},
		{
			name:              "decimal one returns zero effective odds",
			stake:             10,
			decimal:           1.0,
			boostPct:          0,
			feePct:            3,
			wantNetProfit:     -0.30,
			wantEffectiveOdds: 0,
			wantEffectiveAm:   0,
		},
		{
			name:              "nan decimal returns zero effective odds",
			stake:             10,
			decimal:           math.NaN(),
			boostPct:          0,
			feePct:            3,
			wantNetProfit:     math.NaN(),
			wantEffectiveOdds: 0,
			wantEffectiveAm:   0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			net := parlay.NetProfit(tt.stake, tt.decimal, tt.boostPct, tt.feePct)
			if math.IsNaN(tt.wantNetProfit) {
				assert.True(t, math.IsNaN(net))
			} else {
				assert.InDelta(t, tt.wantNetProfit, net, 1e-12)
			}

			eff := parlay.EffectiveOdds(tt.decimal, tt.boostPct, tt.feePct)
			assert.InDelta(t, tt.wantEffectiveOdds, eff, 1e-12)
			assert.Equal(t, tt.wantEffectiveAm, parlay.DecimalToAmerican(eff))
		})
	}
}

func TestWagerPL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		result   parlay.Result
		stake    float64
		decimal  float64
		boostPct float64
		feePct   float64
		want     float64
	}{
		{name: "won 0 percent fee", result: parlay.Won, stake: 10, decimal: 5, boostPct: 0, feePct: 0, want: 40},
		{name: "won 3 percent fee", result: parlay.Won, stake: 10, decimal: 5, boostPct: 0, feePct: 3, want: 39.70},
		{
			name:     "won boosted 3 percent fee",
			result:   parlay.Won,
			stake:    10,
			decimal:  3,
			boostPct: 25,
			feePct:   3,
			want:     24.70,
		},
		{name: "lost 0 percent fee", result: parlay.Lost, stake: 10, decimal: 5, boostPct: 0, feePct: 0, want: -10},
		{name: "lost 3 percent fee", result: parlay.Lost, stake: 10, decimal: 5, boostPct: 0, feePct: 3, want: -10.30},
		{name: "push 0 percent fee", result: parlay.Push, stake: 10, decimal: 5, boostPct: 0, feePct: 0, want: 0},
		{name: "push 3 percent fee", result: parlay.Push, stake: 10, decimal: 5, boostPct: 0, feePct: 3, want: -0.30},
		{name: "void 0 percent fee", result: parlay.Void, stake: 10, decimal: 5, boostPct: 0, feePct: 0, want: 0},
		{name: "void 3 percent fee", result: parlay.Void, stake: 10, decimal: 5, boostPct: 0, feePct: 3, want: -0.30},
		{name: "pending 3 percent fee", result: parlay.Pending, stake: 10, decimal: 5, boostPct: 0, feePct: 3, want: 0},
		{
			name:     "needs grading 3 percent fee",
			result:   parlay.NeedsGrading,
			stake:    10,
			decimal:  5,
			boostPct: 0,
			feePct:   3,
			want:     0,
		},
		{
			name:     "unknown price win returns zero",
			result:   parlay.Won,
			stake:    10,
			decimal:  0,
			boostPct: 25,
			feePct:   3,
			want:     0,
		},
		{
			name:     "decimal one win returns zero",
			result:   parlay.Won,
			stake:    10,
			decimal:  1,
			boostPct: 0,
			feePct:   3,
			want:     0,
		},
		{
			name:     "nan decimal win returns zero",
			result:   parlay.Won,
			stake:    10,
			decimal:  math.NaN(),
			boostPct: 0,
			feePct:   3,
			want:     0,
		},
		{
			name:     "unknown price loss still subtracts full outlay",
			result:   parlay.Lost,
			stake:    10,
			decimal:  0,
			boostPct: 0,
			feePct:   3,
			want:     -10.30,
		},
		{
			name:     "unknown price push still subtracts fee",
			result:   parlay.Push,
			stake:    10,
			decimal:  0,
			boostPct: 0,
			feePct:   3,
			want:     -0.30,
		},
		{
			name:     "unknown price void still subtracts fee",
			result:   parlay.Void,
			stake:    10,
			decimal:  0,
			boostPct: 0,
			feePct:   3,
			want:     -0.30,
		},
		{
			name:     "unknown result",
			result:   parlay.Result("UNKNOWN"),
			stake:    10,
			decimal:  5,
			boostPct: 0,
			feePct:   3,
			want:     0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := parlay.WagerPL(tt.result, tt.stake, tt.decimal, tt.boostPct, tt.feePct)
			assert.InDelta(t, tt.want, got, 1e-12)
			if tt.want == 0 {
				assert.False(t, math.Signbit(got), "zero P/L must not be -0.0")
			}
		})
	}
}

func TestEvaluateProtection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name              string
		legs              []parlay.ProtectionLeg
		feePct            float64
		wantVerdict       parlay.ProtectionVerdict
		wantEligibleCount int
		wantTotalCount    int
		wantHeadline      string
		wantEstGainMin    float64
		wantEstGainMax    float64
	}{
		{
			name:              "empty legs returns none",
			legs:              nil,
			feePct:            parlay.DefaultProtectionFeePct,
			wantVerdict:       parlay.ProtectionNone,
			wantEligibleCount: 0,
			wantTotalCount:    0,
			wantHeadline:      "",
		},
		{
			name: "game lines only returns none",
			legs: []parlay.ProtectionLeg{
				{Eligible: false, Result: parlay.Pending},
				{Eligible: false, Result: parlay.Pending},
			},
			feePct:            parlay.DefaultProtectionFeePct,
			wantVerdict:       parlay.ProtectionNone,
			wantEligibleCount: 0,
			wantTotalCount:    2,
			wantHeadline:      "",
		},
		{
			name: "voided eligible legs drop out to none",
			legs: []parlay.ProtectionLeg{
				{Eligible: true, Position: "RB", Result: parlay.Void},
				{Eligible: true, Position: "WR", Result: parlay.Push},
				{Eligible: false, Result: parlay.Pending},
			},
			feePct:            parlay.DefaultProtectionFeePct,
			wantVerdict:       parlay.ProtectionNone,
			wantEligibleCount: 0,
			wantTotalCount:    1,
			wantHeadline:      "",
		},
		{
			name: "single eligible prop returns skip",
			legs: []parlay.ProtectionLeg{
				{Eligible: true, Position: "WR", Result: parlay.Pending},
			},
			feePct:            parlay.DefaultProtectionFeePct,
			wantVerdict:       parlay.ProtectionSkip,
			wantEligibleCount: 1,
			wantTotalCount:    1,
			wantHeadline:      "Skip 3% protection",
			wantEstGainMin:    1.49,
			wantEstGainMax:    1.51,
		},
		{
			name: "mixed slip with one eligible RB and two game lines returns skip",
			legs: []parlay.ProtectionLeg{
				{Eligible: true, Position: "RB", Result: parlay.Pending},
				{Eligible: false, Result: parlay.Pending},
				{Eligible: false, Result: parlay.Pending},
			},
			feePct:            parlay.DefaultProtectionFeePct,
			wantVerdict:       parlay.ProtectionSkip,
			wantEligibleCount: 1,
			wantTotalCount:    3,
			wantHeadline:      "Skip 3% protection",
			wantEstGainMin:    1.60,
			wantEstGainMax:    1.65,
		},
		{
			name: "two eligible fallback skill props return borderline",
			legs: []parlay.ProtectionLeg{
				{Eligible: true, Result: parlay.Pending},
				{Eligible: true, Result: parlay.Pending},
			},
			feePct:            parlay.DefaultProtectionFeePct,
			wantVerdict:       parlay.ProtectionBorderline,
			wantEligibleCount: 2,
			wantTotalCount:    2,
			wantHeadline:      "Close call on 3% protection",
			wantEstGainMin:    2.65,
			wantEstGainMax:    2.67,
		},
		{
			name: "three eligible props with two game lines return borderline",
			legs: []parlay.ProtectionLeg{
				{Eligible: true, Position: "WR", Result: parlay.Pending},
				{Eligible: true, Position: "TE", Result: parlay.Pending},
				{Eligible: true, Position: "QB", Result: parlay.Pending},
				{Eligible: false, Result: parlay.Pending},
				{Eligible: false, Result: parlay.Pending},
			},
			feePct:            parlay.DefaultProtectionFeePct,
			wantVerdict:       parlay.ProtectionBorderline,
			wantEligibleCount: 3,
			wantTotalCount:    5,
			wantHeadline:      "Close call on 3% protection",
			wantEstGainMin:    3.15,
			wantEstGainMax:    3.20,
		},
		{
			name: "four eligible skill props return take",
			legs: []parlay.ProtectionLeg{
				{Eligible: true, Position: "RB", Result: parlay.Pending},
				{Eligible: true, Position: "TE", Result: parlay.Pending},
				{Eligible: true, Position: "WR", Result: parlay.Pending},
				{Eligible: true, Position: "", Result: parlay.Won},
			},
			feePct:            parlay.DefaultProtectionFeePct,
			wantVerdict:       parlay.ProtectionTake,
			wantEligibleCount: 4,
			wantTotalCount:    4,
			wantHeadline:      "Consider 3% protection",
			wantEstGainMin:    5.40,
			wantEstGainMax:    5.50,
		},
		{
			name: "voided leg in five leg slip drops counts to four",
			legs: []parlay.ProtectionLeg{
				{Eligible: true, Position: "RB", Result: parlay.Pending},
				{Eligible: true, Position: "TE", Result: parlay.Pending},
				{Eligible: true, Position: "WR", Result: parlay.Pending},
				{Eligible: true, Position: "K", Result: parlay.Void},
				{Eligible: true, Position: "QB", Result: parlay.Pending},
			},
			feePct:            parlay.DefaultProtectionFeePct,
			wantVerdict:       parlay.ProtectionTake,
			wantEligibleCount: 4,
			wantTotalCount:    4,
			wantHeadline:      "Consider 3% protection",
			wantEstGainMin:    4.85,
			wantEstGainMax:    4.95,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := parlay.EvaluateProtection(tt.legs, tt.feePct)
			assert.Equal(t, tt.wantVerdict, got.Verdict)
			assert.Equal(t, tt.wantEligibleCount, got.EligibleCount)
			assert.Equal(t, tt.wantTotalCount, got.TotalCount)
			assert.InDelta(t, tt.feePct, got.FeePct, 1e-12)
			assert.Equal(t, tt.wantHeadline, got.Headline)
			if tt.wantVerdict == parlay.ProtectionNone {
				assert.Empty(t, got.Summary)
				assert.Zero(t, got.EstGainPct)
			} else {
				assert.NotEmpty(t, got.Summary)
				assert.GreaterOrEqual(t, got.EstGainPct, tt.wantEstGainMin)
				assert.LessOrEqual(t, got.EstGainPct, tt.wantEstGainMax)
			}
		})
	}
}
