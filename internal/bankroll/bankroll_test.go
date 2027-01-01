package bankroll_test

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/bankroll"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/tz"
)

func etTime(year int, month time.Month, day, hour, minute int) time.Time {
	return time.Date(year, month, day, hour, minute, 0, 0, tz.Eastern)
}

func coopWager(
	slipID int64,
	status db.SlipStatus,
	result parlay.Result,
	stake float64,
	feePct float64,
	createdAt time.Time,
) db.BankrollWager {
	wager := db.Wager{
		SlipID:           slipID,
		UserID:           1,
		Stake:            stake,
		Odds:             200,
		ProtectionFeePct: feePct,
		CreatedAt:        createdAt,
	}
	return db.BankrollWager{
		Wager:  wager,
		Mode:   db.SlipModeCoOp,
		Status: status,
		Result: result,
	}
}

func versusWager(
	legs []parlay.Result,
	stake float64,
	feePct float64,
	createdAt time.Time,
) db.BankrollWager {
	ownLegs := make([]db.Leg, 0, len(legs))
	for i, result := range legs {
		ownLegs = append(ownLegs, db.Leg{
			ID:     int64(i + 1),
			SlipID: 1,
			UserID: 1,
			Result: result,
		})
	}
	wager := db.Wager{
		SlipID:           1,
		UserID:           1,
		Stake:            stake,
		Odds:             200,
		ProtectionFeePct: feePct,
		CreatedAt:        createdAt,
	}
	return db.BankrollWager{
		Wager:   wager,
		Mode:    db.SlipModeVersus,
		Status:  db.SlipGraded,
		Result:  parlay.Won,
		OwnLegs: ownLegs,
	}
}

func TestComputeBalanceReconcilesLedgerAndWagers(t *testing.T) {
	t.Parallel()

	trackedSince := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	tracked := trackedSince.Add(time.Hour)
	beforeTracking := trackedSince.Add(-time.Second)
	entries := []db.BankrollEntry{
		{Kind: db.BankrollEntryDeposit, Amount: 100},
	}

	tests := []struct {
		name     string
		entries  []db.BankrollEntry
		wagers   []db.BankrollWager
		expected bankroll.Balance
	}{
		{
			name:     "empty bankroll",
			expected: bankroll.Balance{},
		},
		{
			name:    "deposit plus open wager holds outlay in play",
			entries: entries,
			wagers: []db.BankrollWager{
				coopWager(1, db.SlipOpen, parlay.Pending, 20, 3, tracked),
			},
			expected: bankroll.Balance{
				ManualTotal:  100,
				InPlay:       20.60,
				TotalBalance: 100,
				Available:    79.40,
			},
		},
		{
			name:    "graded won coop settles net profit",
			entries: entries,
			wagers: []db.BankrollWager{
				coopWager(1, db.SlipGraded, parlay.Won, 10, 3, tracked),
			},
			expected: bankroll.Balance{
				ManualTotal:    100,
				SettledWagerPL: 19.70,
				TotalBalance:   119.70,
				Available:      119.70,
			},
		},
		{
			name:    "graded lost coop settles full outlay",
			entries: entries,
			wagers: []db.BankrollWager{
				coopWager(1, db.SlipGraded, parlay.Lost, 10, 3, tracked),
			},
			expected: bankroll.Balance{
				ManualTotal:    100,
				SettledWagerPL: -10.30,
				TotalBalance:   89.70,
				Available:      89.70,
			},
		},
		{
			name:    "graded push coop loses only protection fee",
			entries: entries,
			wagers: []db.BankrollWager{
				coopWager(1, db.SlipGraded, parlay.Push, 10, 3, tracked),
			},
			expected: bankroll.Balance{
				ManualTotal:    100,
				SettledWagerPL: -0.30,
				TotalBalance:   99.70,
				Available:      99.70,
			},
		},
		{
			name: "deposits withdrawals and adjustments sum into manual total",
			entries: []db.BankrollEntry{
				{Kind: db.BankrollEntryDeposit, Amount: 100},
				{Kind: db.BankrollEntryWithdrawal, Amount: -25},
				{Kind: db.BankrollEntryAdjustment, Amount: 5},
			},
			expected: bankroll.Balance{
				ManualTotal:  80,
				TotalBalance: 80,
				Available:    80,
			},
		},
		{
			name:    "versus wager uses own lost leg even when groupmate cashes",
			entries: entries,
			wagers: []db.BankrollWager{
				versusWager(
					[]parlay.Result{parlay.Won, parlay.Lost},
					20,
					0,
					tracked,
				),
			},
			expected: bankroll.Balance{
				ManualTotal:    100,
				SettledWagerPL: -20,
				TotalBalance:   80,
				Available:      80,
			},
		},
		{
			name:    "versus wager with all pushed legs only loses fee",
			entries: entries,
			wagers: []db.BankrollWager{
				versusWager(
					[]parlay.Result{parlay.Push, parlay.Void},
					10,
					3,
					tracked,
				),
			},
			expected: bankroll.Balance{
				ManualTotal:    100,
				SettledWagerPL: -0.30,
				TotalBalance:   99.70,
				Available:      99.70,
			},
		},
		{
			name:    "versus wager with no own legs is ignored",
			entries: entries,
			wagers: []db.BankrollWager{
				versusWager(nil, 20, 0, tracked),
			},
			expected: bankroll.Balance{
				ManualTotal:  100,
				TotalBalance: 100,
				Available:    100,
			},
		},
		{
			name:    "pre-tracking and zero-timestamp wagers are excluded",
			entries: entries,
			wagers: []db.BankrollWager{
				coopWager(1, db.SlipOpen, parlay.Pending, 50, 0, beforeTracking),
				coopWager(2, db.SlipGraded, parlay.Won, 50, 0, time.Time{}),
			},
			expected: bankroll.Balance{
				ManualTotal:  100,
				TotalBalance: 100,
				Available:    100,
			},
		},
		{
			name:    "wager at exact tracked_since is included",
			entries: entries,
			wagers: []db.BankrollWager{
				coopWager(1, db.SlipOpen, parlay.Pending, 20, 0, trackedSince),
			},
			expected: bankroll.Balance{
				ManualTotal:  100,
				InPlay:       20,
				TotalBalance: 100,
				Available:    80,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := bankroll.ComputeBalance(tt.wagers, tt.entries, trackedSince)
			assert.InDelta(t, tt.expected.ManualTotal, got.ManualTotal, 1e-9)
			assert.InDelta(t, tt.expected.SettledWagerPL, got.SettledWagerPL, 1e-9)
			assert.InDelta(t, tt.expected.InPlay, got.InPlay, 1e-9)
			assert.InDelta(t, tt.expected.TotalBalance, got.TotalBalance, 1e-9)
			assert.InDelta(t, tt.expected.Available, got.Available, 1e-9)
		})
	}
}

func TestPersonalResultVersus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		legs     []parlay.Result
		expected parlay.Result
		ok       bool
	}{
		{name: "zero legs ignored", ok: false},
		{name: "any lost leg loses", legs: []parlay.Result{parlay.Won, parlay.Lost}, expected: parlay.Lost, ok: true},
		{name: "all won legs win", legs: []parlay.Result{parlay.Won, parlay.Won}, expected: parlay.Won, ok: true},
		{name: "won plus push wins", legs: []parlay.Result{parlay.Won, parlay.Push}, expected: parlay.Won, ok: true},
		{
			name:     "all push or void pushes",
			legs:     []parlay.Result{parlay.Push, parlay.Void},
			expected: parlay.Push,
			ok:       true,
		},
		{name: "pending leg ignored", legs: []parlay.Result{parlay.Won, parlay.Pending}, ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := bankroll.PersonalResult(versusWager(tt.legs, 10, 0, time.Now()))
			assert.Equal(t, tt.ok, ok)
			if tt.ok {
				assert.Equal(t, tt.expected, got)
			}
		})
	}
}

func TestRoundFriendly(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		amount    float64
		available float64
		expected  float64
	}{
		{name: "below five rounds to half dollars", amount: 2.887, available: 200, expected: 3},
		{name: "five to fifty rounds to dollars", amount: 6.15, available: 200, expected: 6},
		{name: "above fifty rounds to fives", amount: 52, available: 200, expected: 50},
		{name: "exact half dollar", amount: 1.5, available: 200, expected: 1.5},
		{name: "tiny positive stake floors at one dollar", amount: 0.1, available: 200, expected: 1},
		{name: "floor respects available under one dollar", amount: 0.4, available: 0.4, expected: 0.4},
		{name: "caps raw stake at available before rounding", amount: 6.5, available: 6.25, expected: 6},
		{name: "rounding up never exceeds available", amount: 10, available: 4.75, expected: 4.75},
		{name: "zero available returns zero", amount: 10, available: 0, expected: 0},
		{name: "negative available returns zero", amount: 10, available: -50, expected: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.InDelta(t, tt.expected, bankroll.RoundFriendly(tt.amount, tt.available), 1e-9)
		})
	}
}

func TestSuggestKellyScalesByHitChance(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		available float64
		basePct   float64
		fairProb  float64
		decimal   float64
		boostPct  float64
		amount    float64
		units     float64
		label     string
	}{
		{
			name:      "straight heavy favorite caps at one unit",
			available: 200,
			basePct:   5,
			decimal:   parlay.AmericanToDecimal(-110),
			amount:    10,
			units:     1.0,
			label:     "$10 · 1.0u",
		},
		{
			name:      "two leg parlay scales to six tenths",
			available: 200,
			basePct:   5,
			decimal:   parlay.AmericanToDecimal(264),
			amount:    6,
			units:     0.6,
			label:     "$6 · 0.6u",
		},
		{
			name:      "three leg parlay scales to four tenths",
			available: 200,
			basePct:   5,
			decimal:   parlay.AmericanToDecimal(600),
			amount:    4,
			units:     0.4,
			label:     "$4 · 0.4u",
		},
		{
			name:      "four leg parlay scales to three dollars",
			available: 200,
			basePct:   5,
			decimal:   parlay.AmericanToDecimal(1200),
			amount:    3,
			units:     0.3,
			label:     "$3 · 0.3u",
		},
		{
			name:      "long shot floors at fifteen percent of a unit",
			available: 200,
			basePct:   5,
			decimal:   parlay.AmericanToDecimal(4500),
			amount:    1.5,
			units:     0.15,
			label:     "$1.50 · 0.15u",
		},
		{
			name:      "profit boost nudges stake up",
			available: 200,
			basePct:   5,
			decimal:   parlay.AmericanToDecimal(264),
			boostPct:  50,
			amount:    7,
			units:     0.7,
			label:     "$7 · 0.7u",
		},
		{
			name:      "explicit fair probability wins over implied",
			available: 200,
			basePct:   5,
			fairProb:  0.5,
			decimal:   5,
			amount:    10,
			units:     1.0,
			label:     "$10 · 1.0u",
		},
		{
			name:      "zero bankroll returns zero cleanly",
			available: 0,
			basePct:   5,
			decimal:   3,
			amount:    0,
			units:     0,
			label:     "$0",
		},
		{
			name:      "negative bankroll returns zero cleanly",
			available: -25,
			basePct:   5,
			decimal:   3,
			amount:    0,
			units:     0,
			label:     "$0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := bankroll.SuggestKelly(bankroll.KellyInput{
				Available:   tt.available,
				BaseUnitPct: tt.basePct,
				FairProb:    tt.fairProb,
				DecimalOdds: tt.decimal,
				BoostPct:    tt.boostPct,
			})
			assert.Equal(t, db.SizingModeKelly, got.Mode)
			assert.InDelta(t, tt.amount, got.Amount, 1e-9)
			assert.InDelta(t, tt.units, got.Units, 1e-9)
			assert.Equal(t, tt.label, got.Label)
		})
	}
}

func TestSuggestKellyBoostCapsAtOneAndQuarterUnits(t *testing.T) {
	t.Parallel()

	got := bankroll.SuggestKelly(bankroll.KellyInput{
		Available:   200,
		BaseUnitPct: 5,
		FairProb:    0.9,
		DecimalOdds: 1.11,
		BoostPct:    500,
	})
	assert.InDelta(t, 1.25, got.Scale, 1e-9)
	assert.InDelta(t, 13, got.Amount, 1e-9)
	assert.InDelta(t, 1.3, got.Units, 1e-9)
}

func TestSuggestKellyConvictionBounds(t *testing.T) {
	t.Parallel()

	base := bankroll.KellyInput{
		Available:   200,
		BaseUnitPct: 5,
		FairProb:    1.0 / 6.0,
		DecimalOdds: parlay.AmericanToDecimal(500),
	}
	market := bankroll.SuggestKelly(base)
	assert.InDelta(t, 4.5, market.Amount, 1e-9)
	assert.Equal(t, "$4.50 · 0.45u", market.Label)

	t.Run("extreme high estimate caps at twenty five percent lift", func(t *testing.T) {
		t.Parallel()
		in := base
		in.Conviction = bankroll.ConvictionInput{
			RatedCount:         1,
			TotalCount:         1,
			PlayerCombinedProb: 0.99,
		}
		got := bankroll.SuggestKelly(in)
		assert.InDelta(t, 1.25, got.Scale/market.Scale, 1e-9)
		assert.InDelta(t, 6, got.Amount, 1e-9)
		assert.Equal(t, "$6 · market $4.50, nudged for your read", got.Label)
		assert.Empty(t, got.Note)
	})

	t.Run("lower estimate trims within bounds and explains the nudge", func(t *testing.T) {
		t.Parallel()
		in := bankroll.KellyInput{
			Available:   200,
			BaseUnitPct: 5,
			FairProb:    0.275,
			DecimalOdds: parlay.AmericanToDecimal(264),
			Conviction: bankroll.ConvictionInput{
				RatedCount:         1,
				TotalCount:         1,
				PlayerCombinedProb: 0.01,
			},
		}
		market := bankroll.SuggestKelly(bankroll.KellyInput{
			Available:   200,
			BaseUnitPct: 5,
			FairProb:    0.275,
			DecimalOdds: parlay.AmericanToDecimal(264),
		})
		got := bankroll.SuggestKelly(in)
		ratio := got.Scale / market.Scale
		assert.GreaterOrEqual(t, ratio, 0.75-1e-9)
		assert.LessOrEqual(t, ratio, 1.25+1e-9)
		assert.Less(t, got.Amount, market.Amount)
		assert.Equal(t, "$5 · market $6, nudged for your read", got.Label)
	})

	t.Run("pure vibes trims to seventy five percent and notes both amounts", func(t *testing.T) {
		t.Parallel()
		in := bankroll.KellyInput{
			Available:   200,
			BaseUnitPct: 5,
			FairProb:    0.275,
			DecimalOdds: parlay.AmericanToDecimal(264),
			Conviction: bankroll.ConvictionInput{
				VibesCount: 1,
				TotalCount: 1,
			},
		}
		market := bankroll.SuggestKelly(bankroll.KellyInput{
			Available:   200,
			BaseUnitPct: 5,
			FairProb:    0.275,
			DecimalOdds: parlay.AmericanToDecimal(264),
		})
		got := bankroll.SuggestKelly(in)
		assert.InDelta(t, market.Scale*0.75, got.Scale, 1e-9)
		assert.InDelta(t, 4.5, got.Amount, 1e-9)
		assert.Equal(t, "$4.50 · 0.45u", got.Label)
		assert.Equal(t, "Vibes pick — kept light at $4.50 (market-scaled $6).", got.Note)
	})

	t.Run("pure vibes scale floors at fifteen percent", func(t *testing.T) {
		t.Parallel()
		got := bankroll.SuggestKelly(bankroll.KellyInput{
			Available:   200,
			BaseUnitPct: 5,
			FairProb:    1.0 / 26.0,
			DecimalOdds: 27,
			Conviction: bankroll.ConvictionInput{
				VibesCount: 1,
				TotalCount: 1,
			},
		})
		assert.InDelta(t, 0.15, got.Scale, 1e-9)
		assert.InDelta(t, 1.5, got.Amount, 1e-9)
		assert.Equal(t, "Vibes pick — kept light at $1.50 (market-scaled $2).", got.Note)
	})

	t.Run("rated leg takes precedence over a vibes teammate", func(t *testing.T) {
		t.Parallel()
		got := bankroll.SuggestKelly(bankroll.KellyInput{
			Available:   200,
			BaseUnitPct: 5,
			FairProb:    0.275,
			DecimalOdds: parlay.AmericanToDecimal(264),
			Conviction: bankroll.ConvictionInput{
				RatedCount:         1,
				VibesCount:         1,
				TotalCount:         2,
				PlayerCombinedProb: 0.5,
			},
		})
		assert.Empty(t, got.Note)
		assert.Contains(t, got.Label, "nudged for your read")
		assert.Greater(t, got.Amount, 6.0)
	})

	t.Run("unrated ticket matches market baseline", func(t *testing.T) {
		t.Parallel()
		got := bankroll.SuggestKelly(bankroll.KellyInput{
			Available:   200,
			BaseUnitPct: 5,
			FairProb:    base.FairProb,
			DecimalOdds: base.DecimalOdds,
		})
		assert.Equal(t, market, got)
	})
}

func TestSuggestHorizonConvictionBounds(t *testing.T) {
	t.Parallel()

	base := bankroll.HorizonInput{
		Available:   200,
		Period:      db.HorizonPeriodWeek,
		BetsPerWeek: 2,
		Now:         etTime(2026, time.December, 30, 15, 0),
	}
	market := bankroll.SuggestHorizon(base)
	assert.InDelta(t, 100, market.Amount, 1e-9)

	t.Run("high conviction never raises the horizon budget", func(t *testing.T) {
		t.Parallel()
		in := base
		in.Conviction = bankroll.ConvictionInput{
			RatedCount:         1,
			TotalCount:         1,
			PlayerCombinedProb: 0.99,
		}
		got := bankroll.SuggestHorizon(in)
		assert.Equal(t, market, got)
	})

	t.Run("pure vibes trims the per-bet stake only", func(t *testing.T) {
		t.Parallel()
		in := base
		in.Conviction = bankroll.ConvictionInput{
			VibesCount: 1,
			TotalCount: 1,
		}
		got := bankroll.SuggestHorizon(in)
		assert.InDelta(t, 75, got.Amount, 1e-9)
		assert.InDelta(t, 200, got.WeeklyBudget, 1e-9)
		assert.Equal(t, "$75/bet · $200/wk to last 1 wk", got.Label)
		assert.Equal(t, "Vibes pick — kept light at $75 (market-scaled $100).", got.Note)
	})

	t.Run("rated leg with a vibes teammate stays on market pace", func(t *testing.T) {
		t.Parallel()
		in := base
		in.Conviction = bankroll.ConvictionInput{
			RatedCount:         1,
			VibesCount:         1,
			TotalCount:         2,
			PlayerCombinedProb: 0.5,
		}
		got := bankroll.SuggestHorizon(in)
		assert.Equal(t, market, got)
	})
}

func TestSuggestHorizon(t *testing.T) {
	t.Parallel()

	week9 := []db.Week{{ID: 1, Season: 2026, SeasonType: 2, WeekNum: 9}}
	week18 := []db.Week{{ID: 1, Season: 2026, SeasonType: 2, WeekNum: 18}}
	postseason1 := []db.Week{{ID: 1, Season: 2026, SeasonType: 3, WeekNum: 1}}
	postseason4 := []db.Week{{ID: 1, Season: 2026, SeasonType: 3, WeekNum: 4}}

	tests := []struct {
		name      string
		input     bankroll.HorizonInput
		weeksLeft int
		remaining int
		amount    float64
		weekly    float64
		label     string
	}{
		{
			name: "week spreads across bets remaining this week",
			input: bankroll.HorizonInput{
				Available:   200,
				Period:      db.HorizonPeriodWeek,
				BetsPerWeek: 2,
				Now:         etTime(2026, time.December, 30, 15, 0),
			},
			weeksLeft: 1,
			remaining: 2,
			amount:    100,
			weekly:    200,
			label:     "$100/bet · $200/wk to last 1 wk",
		},
		{
			name: "month uses remaining weeks in ET month",
			input: bankroll.HorizonInput{
				Available:   300,
				Period:      db.HorizonPeriodMonth,
				BetsPerWeek: 2,
				Now:         etTime(2026, time.November, 15, 12, 0),
			},
			weeksLeft: 3,
			remaining: 6,
			amount:    50,
			weekly:    100,
			label:     "$50/bet · $100/wk to last 3 wks",
		},
		{
			name: "month on last day is one week",
			input: bankroll.HorizonInput{
				Available:   100,
				Period:      db.HorizonPeriodMonth,
				BetsPerWeek: 2,
				Now:         etTime(2026, time.November, 30, 8, 0),
			},
			weeksLeft: 1,
			remaining: 2,
			amount:    50,
			weekly:    100,
			label:     "$50/bet · $100/wk to last 1 wk",
		},
		{
			name: "month on first day clamps at five weeks",
			input: bankroll.HorizonInput{
				Available:   500,
				Period:      db.HorizonPeriodMonth,
				BetsPerWeek: 1,
				Now:         etTime(2026, time.November, 1, 8, 0),
			},
			weeksLeft: 5,
			remaining: 5,
			amount:    100,
			weekly:    100,
			label:     "$100/bet · $100/wk to last 5 wks",
		},
		{
			name: "season paces regular season week nine",
			input: bankroll.HorizonInput{
				Available:   200,
				Period:      db.HorizonPeriodSeason,
				BetsPerWeek: 2,
				Now:         etTime(2026, time.November, 4, 12, 0),
				Weeks:       week9,
			},
			weeksLeft: 10,
			remaining: 20,
			amount:    10,
			weekly:    20,
			label:     "$10/bet · $20/wk to last 10 wks",
		},
		{
			name: "season mid-week placed bets trim remaining bets",
			input: bankroll.HorizonInput{
				Available:          190,
				Period:             db.HorizonPeriodSeason,
				BetsPerWeek:        2,
				BetsPlacedThisWeek: 2,
				Now:                etTime(2026, time.November, 4, 12, 0),
				Weeks:              week9,
			},
			weeksLeft: 10,
			remaining: 19,
			amount:    10,
			weekly:    19,
			label:     "$10/bet · $19/wk to last 10 wks",
		},
		{
			name: "season paces week eighteen at one week",
			input: bankroll.HorizonInput{
				Available:   100,
				Period:      db.HorizonPeriodSeason,
				BetsPerWeek: 2,
				Now:         etTime(2027, time.January, 6, 12, 0),
				Weeks:       week18,
			},
			weeksLeft: 1,
			remaining: 2,
			amount:    50,
			weekly:    100,
			label:     "$50/bet · $100/wk to last 1 wk",
		},
		{
			name: "season postseason counts four weeks",
			input: bankroll.HorizonInput{
				Available:   200,
				Period:      db.HorizonPeriodSeason,
				BetsPerWeek: 2,
				Now:         etTime(2027, time.January, 15, 12, 0),
				Weeks:       postseason1,
			},
			weeksLeft: 4,
			remaining: 8,
			amount:    25,
			weekly:    50,
			label:     "$25/bet · $50/wk to last 4 wks",
		},
		{
			name: "season postseason final week clamps at one",
			input: bankroll.HorizonInput{
				Available:   100,
				Period:      db.HorizonPeriodSeason,
				BetsPerWeek: 2,
				Now:         etTime(2027, time.February, 10, 12, 0),
				Weeks:       postseason4,
			},
			weeksLeft: 1,
			remaining: 2,
			amount:    50,
			weekly:    100,
			label:     "$50/bet · $100/wk to last 1 wk",
		},
		{
			name: "season offseason falls back to eighteen weeks",
			input: bankroll.HorizonInput{
				Available:   180,
				Period:      db.HorizonPeriodSeason,
				BetsPerWeek: 1,
				Now:         etTime(2027, time.May, 1, 12, 0),
			},
			weeksLeft: 18,
			remaining: 18,
			amount:    10,
			weekly:    10,
			label:     "$10/bet · $10/wk to last 18 wks",
		},
		{
			name: "season uses latest week across seasons",
			input: bankroll.HorizonInput{
				Available:   200,
				Period:      db.HorizonPeriodSeason,
				BetsPerWeek: 2,
				Now:         etTime(2026, time.November, 4, 12, 0),
				Weeks: []db.Week{
					{ID: 1, Season: 2025, SeasonType: 2, WeekNum: 17},
					{ID: 2, Season: 2026, SeasonType: 2, WeekNum: 9},
				},
			},
			weeksLeft: 10,
			remaining: 20,
			amount:    10,
			weekly:    20,
			label:     "$10/bet · $20/wk to last 10 wks",
		},
		{
			name: "zero bankroll stays at zero",
			input: bankroll.HorizonInput{
				Available:   0,
				Period:      db.HorizonPeriodSeason,
				BetsPerWeek: 2,
				Now:         etTime(2026, time.November, 4, 12, 0),
				Weeks:       week9,
			},
			weeksLeft: 10,
			remaining: 20,
			amount:    0,
			weekly:    0,
			label:     "$0/bet · $0/wk to last 10 wks",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := bankroll.SuggestHorizon(tt.input)
			assert.Equal(t, db.SizingModeHorizon, got.Mode)
			assert.Equal(t, tt.weeksLeft, got.WeeksLeft)
			assert.Equal(t, tt.remaining, got.RemainingBets)
			assert.InDelta(t, tt.amount, got.Amount, 1e-9)
			assert.InDelta(t, tt.weekly, got.WeeklyBudget, 1e-9)
			assert.Equal(t, tt.label, got.Label)
		})
	}
}

func TestLimitWindowsUseEasternTime(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		compute   func() (time.Time, time.Time)
		wantStart time.Time
		wantEnd   time.Time
	}{
		{
			name: "week window from Wednesday starts Tuesday",
			compute: func() (time.Time, time.Time) {
				return bankroll.WeekWindow(etTime(2026, time.December, 30, 15, 0))
			},
			wantStart: etTime(2026, time.December, 29, 0, 0),
			wantEnd:   etTime(2027, time.January, 5, 0, 0),
		},
		{
			name: "week window on Tuesday midnight includes that Tuesday",
			compute: func() (time.Time, time.Time) {
				return bankroll.WeekWindow(etTime(2026, time.December, 29, 0, 0))
			},
			wantStart: etTime(2026, time.December, 29, 0, 0),
			wantEnd:   etTime(2027, time.January, 5, 0, 0),
		},
		{
			name: "week window on Monday night stays in same week",
			compute: func() (time.Time, time.Time) {
				return bankroll.WeekWindow(etTime(2027, time.January, 4, 23, 59))
			},
			wantStart: etTime(2026, time.December, 29, 0, 0),
			wantEnd:   etTime(2027, time.January, 5, 0, 0),
		},
		{
			name: "month window runs ET month",
			compute: func() (time.Time, time.Time) {
				return bankroll.MonthWindow(etTime(2026, time.December, 15, 12, 0))
			},
			wantStart: etTime(2026, time.December, 1, 0, 0),
			wantEnd:   etTime(2027, time.January, 1, 0, 0),
		},
		{
			name: "season window uses NFL league year from weeks",
			compute: func() (time.Time, time.Time) {
				return bankroll.SeasonWindow(
					etTime(2027, time.January, 15, 12, 0),
					[]db.Week{{Season: 2026, SeasonType: 3, WeekNum: 2}},
				)
			},
			wantStart: etTime(2026, time.March, 1, 0, 0),
			wantEnd:   etTime(2027, time.March, 1, 0, 0),
		},
		{
			name: "season window falls back to ET calendar year",
			compute: func() (time.Time, time.Time) {
				return bankroll.SeasonWindow(etTime(2026, time.December, 15, 12, 0), nil)
			},
			wantStart: etTime(2026, time.January, 1, 0, 0),
			wantEnd:   etTime(2027, time.January, 1, 0, 0),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			start, end := tt.compute()
			assert.True(t, start.Equal(tt.wantStart), "start: got %s want %s", start, tt.wantStart)
			assert.True(t, end.Equal(tt.wantEnd), "end: got %s want %s", end, tt.wantEnd)
		})
	}
}

func TestComputeLimitUsage(t *testing.T) {
	t.Parallel()

	now := etTime(2026, time.December, 30, 15, 0)
	trackedSince := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	start, end := bankroll.WeekWindow(now)
	wagers := []db.BankrollWager{
		coopWager(1, db.SlipOpen, parlay.Pending, 20, 3, etTime(2026, time.December, 29, 1, 0)),
		coopWager(2, db.SlipGraded, parlay.Lost, 30, 0, etTime(2027, time.January, 4, 23, 59)),
		coopWager(3, db.SlipGraded, parlay.Won, 10, 0, etTime(2026, time.December, 29, 2, 0)),
		coopWager(4, db.SlipOpen, parlay.Pending, 100, 0, etTime(2026, time.December, 28, 23, 59)),
		coopWager(5, db.SlipOpen, parlay.Pending, 100, 0, etTime(2027, time.January, 5, 0, 0)),
		coopWager(
			6,
			db.SlipOpen,
			parlay.Pending,
			100,
			0,
			trackedSince.Add(-time.Hour),
		),
	}

	tests := []struct {
		name          string
		kind          db.LimitKind
		excludeSlipID int64
		expected      float64
	}{
		{name: "spend sums every tracked outlay in window", kind: db.LimitKindSpend, expected: 60.6},
		{name: "spend excludes edited slip", kind: db.LimitKindSpend, excludeSlipID: 1, expected: 40},
		{name: "spend excludes lost slip", kind: db.LimitKindSpend, excludeSlipID: 2, expected: 30.6},
		{name: "loss counts net settled loss plus in play", kind: db.LimitKindLoss, expected: 30.6},
		{name: "loss excluding open wager drops in play", kind: db.LimitKindLoss, excludeSlipID: 1, expected: 10},
		{
			name:          "loss excluding lost wager keeps net win offset",
			kind:          db.LimitKindLoss,
			excludeSlipID: 2,
			expected:      0.6,
		},
		{name: "loss excluding winning wager grows", kind: db.LimitKindLoss, excludeSlipID: 3, expected: 50.6},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := bankroll.ComputeLimitUsage(
				wagers,
				tt.kind,
				start,
				end,
				trackedSince,
				tt.excludeSlipID,
			)
			assert.InDelta(t, tt.expected, got, 1e-9)
		})
	}

	t.Run("net winning window floors loss usage at zero", func(t *testing.T) {
		t.Parallel()
		got := bankroll.ComputeLimitUsage(
			[]db.BankrollWager{
				coopWager(10, db.SlipGraded, parlay.Won, 10, 0, etTime(2026, time.December, 29, 3, 0)),
				coopWager(11, db.SlipOpen, parlay.Pending, 5, 0, etTime(2026, time.December, 29, 4, 0)),
			},
			db.LimitKindLoss,
			start,
			end,
			trackedSince,
			0,
		)
		assert.Zero(t, got)
	})
}

func TestEvaluateLimit(t *testing.T) {
	t.Parallel()

	baseSettings := db.BankrollSettings{
		LimitPeriod: db.LimitPeriodWeek,
		LimitKind:   db.LimitKindSpend,
		LimitAmount: new(100.0),
	}

	tests := []struct {
		name         string
		settings     db.BankrollSettings
		usage        float64
		candidate    float64
		active       bool
		status       bankroll.LimitStatus
		projected    float64
		remaining    float64
		percent      float64
		headlinePart string
		summaryPart  string
	}{
		{
			name:        "below eighty percent is ok",
			settings:    baseSettings,
			usage:       20,
			candidate:   30,
			active:      true,
			status:      bankroll.LimitStatusOK,
			projected:   50,
			remaining:   50,
			percent:     50,
			summaryPart: "$50 of $100 weekly spend limit",
		},
		{
			name:         "eighty percent is near",
			settings:     baseSettings,
			usage:        70,
			candidate:    10,
			active:       true,
			status:       bankroll.LimitStatusNear,
			projected:    80,
			remaining:    20,
			percent:      80,
			headlinePart: "80% of your weekly spend limit",
		},
		{
			name:         "exactly at limit is near",
			settings:     baseSettings,
			usage:        95,
			candidate:    5,
			active:       true,
			status:       bankroll.LimitStatusNear,
			projected:    100,
			remaining:    0,
			percent:      100,
			headlinePart: "100% of your weekly spend limit",
		},
		{
			name:         "above limit is friendly over heads-up",
			settings:     baseSettings,
			usage:        100,
			candidate:    1,
			active:       true,
			status:       bankroll.LimitStatusOver,
			projected:    101,
			remaining:    -1,
			percent:      101,
			headlinePart: "$1 past your weekly spend limit",
		},
		{
			name: "loss limit copy names loss",
			settings: db.BankrollSettings{
				LimitPeriod: db.LimitPeriodWeek,
				LimitKind:   db.LimitKindLoss,
				LimitAmount: new(100.0),
			},
			usage:        90,
			candidate:    20,
			active:       true,
			status:       bankroll.LimitStatusOver,
			projected:    110,
			remaining:    -10,
			percent:      110,
			headlinePart: "weekly loss limit",
		},
		{
			name: "limit off is inactive",
			settings: db.BankrollSettings{
				LimitPeriod: db.LimitPeriodNone,
			},
			usage:     300,
			candidate: 20,
			active:    false,
			status:    bankroll.LimitStatusOK,
		},
		{
			name: "missing amount is inactive",
			settings: db.BankrollSettings{
				LimitPeriod: db.LimitPeriodWeek,
				LimitKind:   db.LimitKindSpend,
			},
			usage:     20,
			candidate: 20,
			active:    false,
			status:    bankroll.LimitStatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := bankroll.EvaluateLimit(tt.settings, tt.usage, tt.candidate)
			assert.Equal(t, tt.active, got.Active)
			assert.Equal(t, tt.status, got.Status)
			if !tt.active {
				assert.Empty(t, got.Headline)
				return
			}
			assert.InDelta(t, tt.projected, got.Projected, 1e-9)
			assert.InDelta(t, tt.remaining, got.Remaining, 1e-9)
			assert.InDelta(t, tt.percent, got.Percent, 1e-9)
			if tt.headlinePart != "" {
				assert.Contains(t, got.Headline, tt.headlinePart)
			}
			if tt.summaryPart != "" {
				assert.Contains(t, got.Summary, tt.summaryPart)
			}
		})
	}
}

func TestServiceSummarySetBalanceAndSizing(t *testing.T) {
	t.Parallel()

	store, _ := dbtest.OpenStore(t)
	svc := bankroll.New(store)
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)

	ada, err := store.CreateUserWithIdentity(ctx, "Ada", "", "", "")
	require.NoError(t, err)
	ben, err := store.CreateUserWithIdentity(ctx, "Ben", "", "", "")
	require.NoError(t, err)

	groupA, err := store.Create(ctx, ada.ID, "Club A")
	require.NoError(t, err)
	groupB, err := store.Create(ctx, ben.ID, "Club B")
	require.NoError(t, err)
	_, err = store.JoinByToken(ctx, ada.ID, groupB.InviteToken)
	require.NoError(t, err)

	week, err := store.UpsertWeek(ctx, 2026, 2, 9)
	require.NoError(t, err)

	slipA, err := store.CreateSlip(
		ctx,
		groupA.ID,
		week.ID,
		nil,
		"Week 9 A",
		db.SlateScopeSundayMain,
		1,
		[]int64{ada.ID},
	)
	require.NoError(t, err)
	slipB, err := store.CreateSlip(
		ctx,
		groupB.ID,
		week.ID,
		nil,
		"Week 9 B",
		db.SlateScopeSundayMain,
		1,
		[]int64{ada.ID},
	)
	require.NoError(t, err)

	depositAt := now.Add(-2 * time.Hour)
	_, err = store.CreateBankrollEntry(ctx, db.BankrollEntry{
		UserID:    ada.ID,
		Kind:      db.BankrollEntryDeposit,
		Amount:    120,
		Note:      "Week 9 stake",
		CreatedAt: depositAt,
	})
	require.NoError(t, err)
	_, err = store.CreateBankrollEntry(ctx, db.BankrollEntry{
		UserID:    ada.ID,
		Kind:      db.BankrollEntryWithdrawal,
		Amount:    -20,
		CreatedAt: depositAt.Add(time.Minute),
	})
	require.NoError(t, err)
	_, err = store.UpsertWager(ctx, db.Wager{
		SlipID: slipA.ID,
		UserID: ada.ID,
		Stake:  20,
		Odds:   200,
	})
	require.NoError(t, err)
	_, err = store.UpsertWager(ctx, db.Wager{
		SlipID: slipB.ID,
		UserID: ada.ID,
		Stake:  15,
		Odds:   200,
	})
	require.NoError(t, err)

	summary, err := svc.Summary(ctx, ada.ID, now)
	require.NoError(t, err)
	assert.True(t, summary.Configured)
	assert.Len(t, summary.Entries, 2)
	assert.InDelta(t, 100, summary.Balance.ManualTotal, 1e-9)
	assert.InDelta(t, 35, summary.Balance.InPlay, 1e-9, "wagers from both groups count")
	assert.InDelta(t, 65, summary.Balance.Available, 1e-9)
	assert.True(t, summary.Settings.TrackedSince.Equal(depositAt))

	sam, err := store.CreateUserWithIdentity(ctx, "Sam", "", "", "")
	require.NoError(t, err)
	_, err = store.CreateBankrollEntry(ctx, db.BankrollEntry{
		UserID:    sam.ID,
		Kind:      db.BankrollEntryDeposit,
		Amount:    50,
		CreatedAt: depositAt,
	})
	require.NoError(t, err)
	samSummary, err := svc.Summary(ctx, sam.ID, now)
	require.NoError(t, err)
	assert.InDelta(t, 50, samSummary.Balance.Available, 1e-9)
	assert.Len(t, samSummary.Entries, 1)

	kelly := svc.Suggest(summary, 3, 0, 0, bankroll.ConvictionInput{})
	assert.Equal(t, db.SizingModeKelly, kelly.Mode)
	assert.Positive(t, kelly.Amount)
	assert.LessOrEqual(t, kelly.Amount, summary.Balance.Available)

	settings, err := store.UpsertBankrollSettings(ctx, db.BankrollSettings{
		UserID:        ada.ID,
		SizingMode:    db.SizingModeHorizon,
		HorizonPeriod: db.HorizonPeriodSeason,
		BetsPerWeek:   2,
		LimitPeriod:   db.LimitPeriodWeek,
		LimitKind:     db.LimitKindSpend,
		LimitAmount:   new(1.0),
		UpdatedAt:     now,
	})
	require.NoError(t, err)
	assert.True(t, settings.TrackedSince.Equal(depositAt), "later updates preserve tracked_since")

	summary, err = svc.Summary(ctx, ada.ID, now)
	require.NoError(t, err)
	require.Len(t, summary.Weeks, 1)
	horizon := svc.Suggest(summary, 3, 0, 0, bankroll.ConvictionInput{})
	assert.Equal(t, db.SizingModeHorizon, horizon.Mode)
	assert.Equal(t, 10, horizon.WeeksLeft)

	limit := svc.LimitState(summary, 10, 0)
	assert.True(t, limit.Active)
	assert.Equal(t, bankroll.LimitStatusOver, limit.Status)
	assert.NotEmpty(t, limit.Headline)

	entry, changed, err := svc.SetBalance(ctx, ada.ID, 150, "", now)
	require.NoError(t, err)
	require.True(t, changed)
	assert.Equal(t, db.BankrollEntryAdjustment, entry.Kind)
	assert.InDelta(t, 85, entry.Amount, 1e-9)
	assert.Equal(t, bankroll.DefaultBalanceEditNote, entry.Note)

	summary, err = svc.Summary(ctx, ada.ID, now)
	require.NoError(t, err)
	assert.InDelta(t, 185, summary.Balance.ManualTotal, 1e-9)
	assert.InDelta(t, 35, summary.Balance.InPlay, 1e-9)
	assert.InDelta(t, 150, summary.Balance.Available, 1e-9)
	assert.Len(t, summary.Entries, 3)

	_, changed, err = svc.SetBalance(ctx, ada.ID, 150, "No-op", now)
	require.NoError(t, err)
	assert.False(t, changed, "setting the same balance records nothing")

	_, _, err = svc.SetBalance(ctx, ada.ID, math.NaN(), "", now)
	require.ErrorIs(t, err, db.ErrBankrollEntryInvalid)

	lastEntry, changed, err := svc.SetBalance(ctx, ada.ID, 140, "Move down", now)
	require.NoError(t, err)
	require.True(t, changed)
	assert.Equal(t, db.BankrollEntryAdjustment, lastEntry.Kind)
	assert.InDelta(t, -10, lastEntry.Amount, 1e-9)
	assert.Equal(t, "Move down", lastEntry.Note)
}

func TestServiceExcludesPreTrackingWagersFromBalanceAndLimits(t *testing.T) {
	t.Parallel()

	store, database := dbtest.OpenStore(t)
	svc := bankroll.New(store)
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)

	ada, err := store.CreateUserWithIdentity(ctx, "Ada", "", "", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, ada.ID, "Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(ctx, 2026, 2, 9)
	require.NoError(t, err)
	slip, err := store.CreateSlip(
		ctx,
		group.ID,
		week.ID,
		nil,
		"Week 9",
		db.SlateScopeSundayMain,
		1,
		[]int64{ada.ID},
	)
	require.NoError(t, err)

	_, err = store.CreateBankrollEntry(ctx, db.BankrollEntry{
		UserID:    ada.ID,
		Kind:      db.BankrollEntryDeposit,
		Amount:    100,
		CreatedAt: now.Add(-time.Hour),
	})
	require.NoError(t, err)
	_, err = store.UpsertWager(ctx, db.Wager{
		SlipID: slip.ID,
		UserID: ada.ID,
		Stake:  20,
		Odds:   200,
	})
	require.NoError(t, err)

	summary, err := svc.Summary(ctx, ada.ID, now)
	require.NoError(t, err)
	assert.InDelta(t, 80, summary.Balance.Available, 1e-9)

	_, err = database.ExecContext(ctx,
		"UPDATE wagers SET created_at = '' WHERE slip_id = ? AND user_id = ?",
		slip.ID, ada.ID)
	require.NoError(t, err)
	summary, err = svc.Summary(ctx, ada.ID, now)
	require.NoError(t, err)
	assert.InDelta(t, 100, summary.Balance.Available, 1e-9, "empty timestamp is pre-tracking")

	_, err = database.ExecContext(ctx,
		"UPDATE wagers SET created_at = '2020-01-01T00:00:00Z' WHERE slip_id = ? AND user_id = ?",
		slip.ID, ada.ID)
	require.NoError(t, err)
	_, err = store.UpsertBankrollSettings(ctx, db.BankrollSettings{
		UserID:      ada.ID,
		LimitPeriod: db.LimitPeriodWeek,
		LimitKind:   db.LimitKindSpend,
		LimitAmount: new(100.0),
		UpdatedAt:   now,
	})
	require.NoError(t, err)
	summary, err = svc.Summary(ctx, ada.ID, now)
	require.NoError(t, err)
	assert.InDelta(t, 100, summary.Balance.Available, 1e-9, "old timestamp is pre-tracking")
	limit := svc.LimitState(summary, 0, 0)
	assert.True(t, limit.Active)
	assert.Zero(t, limit.Used, "pre-tracking wagers never count toward limits")
	assert.Equal(t, bankroll.LimitStatusOK, limit.Status)
}

func TestComputeBalanceUnpricedWins(t *testing.T) {
	t.Parallel()

	trackedSince := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	entries := []db.BankrollEntry{{Kind: db.BankrollEntryDeposit, Amount: 100, CreatedAt: trackedSince}}
	wagers := []db.BankrollWager{
		{
			Wager:  db.Wager{SlipID: 1, UserID: 1, Stake: 20, Odds: 0, ProtectionFeePct: 3, CreatedAt: trackedSince},
			Mode:   db.SlipModeCoOp,
			Status: db.SlipGraded,
			Result: parlay.Won,
		},
		{
			Wager:  db.Wager{SlipID: 2, UserID: 1, Stake: 10, Odds: 0, ProtectionFeePct: 3, CreatedAt: trackedSince},
			Mode:   db.SlipModeCoOp,
			Status: db.SlipGraded,
			Result: parlay.Lost,
		},
		{
			Wager:  db.Wager{SlipID: 3, UserID: 1, Stake: 10, Odds: 0, CreatedAt: trackedSince},
			Mode:   db.SlipModeCoOp,
			Status: db.SlipOpen,
			Result: parlay.Pending,
		},
	}

	bal := bankroll.ComputeBalance(wagers, entries, trackedSince)
	// Unknown win returns stake at $0 profit (no fee deducted); unknown loss subtracts $10.30.
	assert.InDelta(t, -10.30, bal.SettledWagerPL, 1e-9)
	assert.InDelta(t, 10, bal.InPlay, 1e-9)
	assert.InDelta(t, 89.70, bal.TotalBalance, 1e-9)
	assert.InDelta(t, 79.70, bal.Available, 1e-9)
	assert.Equal(t, 1, bal.UnpricedWins)
}
