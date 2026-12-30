package bankroll

import (
	"fmt"
	"math"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/tz"
)

const (
	minKellyScale   = 0.15
	maxBoostScale   = 1.25
	maxBoostPct     = 100.0
	boostScaleDiv   = 250.0
	defaultSeasonWk = 18
	postseasonWks   = 4

	convictionMarketWeight = 0.75
	convictionPlayerWeight = 0.25
	minConvictionRatio     = 0.75
	maxConvictionRatio     = 1.25
	vibesTrim              = 0.75
)

// ConvictionInput summarizes a pick ticket's player estimates for a bounded
// nudge to the market-based suggestion. PlayerCombinedProb is zero when no
// counting leg carries an estimate.
type ConvictionInput struct {
	RatedCount         int
	VibesCount         int
	TotalCount         int
	PlayerCombinedProb float64
}

// KellyInput holds the inputs for Kelly-inspired variance scaling.
type KellyInput struct {
	Available   float64
	BaseUnitPct float64
	FairProb    float64
	DecimalOdds float64
	BoostPct    float64
	Conviction  ConvictionInput
}

// HorizonInput holds the inputs for week, month, or season horizon pacing.
type HorizonInput struct {
	Available          float64
	Period             db.HorizonPeriod
	BetsPerWeek        int
	BetsPlacedThisWeek int
	Now                time.Time
	Weeks              []db.Week
	Conviction         ConvictionInput
}

// Suggestion is a deterministic suggested stake with display copy.
type Suggestion struct {
	Mode          db.SizingMode
	Amount        float64
	Units         float64
	BaseUnit      float64
	Scale         float64
	WeeklyBudget  float64
	WeeksLeft     int
	RemainingBets int
	Label         string
	Note          string
}

// SuggestKelly scales the player's base unit down smoothly as the hit chance
// drops, instead of cutting straight to zero on vigged parlays. A profit boost
// nudges the scale up, capped at 1.25 units. Player conviction shrinks toward
// the market chance and can shift the scale by at most 25%, while pure-vibes
// tickets are trimmed to 75% of the market-scaled stake.
func SuggestKelly(in KellyInput) Suggestion {
	baseUnitPct := in.BaseUnitPct
	if !(baseUnitPct > 0) || math.IsNaN(baseUnitPct) || math.IsInf(baseUnitPct, 0) {
		baseUnitPct = db.DefaultBaseUnitPct
	}
	suggestion := Suggestion{Mode: db.SizingModeKelly}
	if !(in.Available > 0) || math.IsNaN(in.Available) || math.IsInf(in.Available, 0) {
		suggestion.Label = FormatDollars(0)
		return suggestion
	}

	baseUnit := in.Available * (baseUnitPct / 100)
	suggestion.BaseUnit = baseUnit

	probability := in.FairProb
	if !(probability > 0 && probability < 1) || math.IsNaN(probability) || math.IsInf(probability, 0) {
		probability = parlay.DecimalImpliedProb(in.DecimalOdds)
	}
	if !(probability > 0 && probability < 1) || math.IsNaN(probability) || math.IsInf(probability, 0) {
		probability = 0.5
	}

	marketScale := kellyScale(probability, in.BoostPct)
	scale := convictionAdjustedScale(marketScale, probability, in.BoostPct, in.Conviction)
	suggestion.Scale = scale

	marketAmount := RoundFriendly(math.Min(baseUnit*marketScale, in.Available), in.Available)
	amount := RoundFriendly(math.Min(baseUnit*scale, in.Available), in.Available)
	suggestion.Amount = amount
	if baseUnit > 0 {
		suggestion.Units = amount / baseUnit
	}
	if amount <= 0 {
		suggestion.Label = FormatDollars(0)
		return suggestion
	}
	pureVibes := in.Conviction.VibesCount > 0 && in.Conviction.RatedCount == 0
	if pureVibes {
		if amount != marketAmount {
			suggestion.Note = fmt.Sprintf(
				"Vibes pick — kept light at %s (market-scaled %s).",
				FormatDollars(amount),
				FormatDollars(marketAmount),
			)
		}
		suggestion.Label = formatKellyLabel(amount, suggestion.Units)
		return suggestion
	}
	if amount != marketAmount {
		suggestion.Label = fmt.Sprintf(
			"%s · market %s, nudged for your read",
			FormatDollars(amount),
			FormatDollars(marketAmount),
		)
		return suggestion
	}
	suggestion.Label = formatKellyLabel(amount, suggestion.Units)
	return suggestion
}

func kellyScale(probability, boostPct float64) float64 {
	qOverP := (1 - probability) / probability
	scale := clampFloat(1/math.Sqrt(math.Max(qOverP, 1)), minKellyScale, 1)
	if boostPct > 0 {
		boost := math.Min(boostPct, maxBoostPct)
		scale = math.Min(scale*(1+boost/boostScaleDiv), maxBoostScale)
	}
	return scale
}

func convictionAdjustedScale(
	marketScale, marketProb, boostPct float64,
	conviction ConvictionInput,
) float64 {
	if conviction.PlayerCombinedProb > 0 && conviction.RatedCount > 0 && marketScale > 0 {
		blendedProb := clampFloat(
			convictionMarketWeight*marketProb+convictionPlayerWeight*conviction.PlayerCombinedProb,
			0.01,
			0.99,
		)
		blendedScale := kellyScale(blendedProb, boostPct)
		ratio := clampFloat(blendedScale/marketScale, minConvictionRatio, maxConvictionRatio)
		return marketScale * ratio
	}
	if conviction.VibesCount > 0 && conviction.RatedCount == 0 {
		return math.Max(marketScale*vibesTrim, minKellyScale)
	}
	return marketScale
}

func formatKellyLabel(amount, units float64) string {
	if formatted := formatUnits(units); formatted != "" {
		return fmt.Sprintf("%s · %s", FormatDollars(amount), formatted)
	}
	return FormatDollars(amount)
}

// SuggestHorizon spreads the remaining available bankroll across the horizon's
// remaining weeks and bets, returning a per-bet stake and a headline budget.
// High conviction never raises the horizon budget, while pure-vibes tickets
// trim the per-bet amount to 75% of the paced stake.
func SuggestHorizon(in HorizonInput) Suggestion {
	period := in.Period
	if !period.Valid() {
		period = db.DefaultHorizonPeriod
	}
	betsPerWeek := in.BetsPerWeek
	if betsPerWeek < 1 {
		betsPerWeek = db.DefaultBetsPerWeek
	}

	weeksLeft := HorizonWeeksLeft(period, in.Now, in.Weeks)
	placed := max(in.BetsPlacedThisWeek, 0)
	remainingBets := (weeksLeft-1)*betsPerWeek + max(betsPerWeek-placed, 1)
	remainingBets = max(remainingBets, 1)

	available := in.Available
	if !(available > 0) || math.IsNaN(available) || math.IsInf(available, 0) {
		available = 0
	}
	weeklyBudget := available / float64(weeksLeft)
	marketAmount := RoundFriendly(math.Min(available/float64(remainingBets), available), available)
	amount := marketAmount
	note := ""
	if in.Conviction.VibesCount > 0 && in.Conviction.RatedCount == 0 {
		amount = RoundFriendly(
			math.Min(available/float64(remainingBets)*vibesTrim, available),
			available,
		)
		if amount != marketAmount {
			note = fmt.Sprintf(
				"Vibes pick — kept light at %s (market-scaled %s).",
				FormatDollars(amount),
				FormatDollars(marketAmount),
			)
		}
	}

	return Suggestion{
		Mode:          db.SizingModeHorizon,
		Amount:        amount,
		WeeklyBudget:  weeklyBudget,
		WeeksLeft:     weeksLeft,
		RemainingBets: remainingBets,
		Label: fmt.Sprintf(
			"%s/bet · %s/wk to last %d %s",
			FormatDollars(amount),
			FormatDollars(weeklyBudget),
			weeksLeft,
			weeksWord(weeksLeft),
		),
		Note: note,
	}
}

// PlacedThisWeek counts tracked wagers created in the NFL game week containing
// now (Tuesday 00:00 ET through the following Tuesday 00:00 ET).
func PlacedThisWeek(wagers []db.BankrollWager, trackedSince, now time.Time) int {
	start, end := WeekWindow(now)
	placed := 0
	for _, wager := range wagers {
		if !IsTracked(wager, trackedSince) {
			continue
		}
		if !wager.CreatedAt.Before(start) && wager.CreatedAt.Before(end) {
			placed++
		}
	}
	return placed
}

// HorizonWeeksLeft returns how many weeks the horizon covers from now: one for
// the current week, remaining weeks in the ET calendar month, or remaining NFL
// weeks in the latest known season.
func HorizonWeeksLeft(period db.HorizonPeriod, now time.Time, weeks []db.Week) int {
	switch period {
	case db.HorizonPeriodMonth:
		return monthWeeksLeft(now)
	case db.HorizonPeriodSeason:
		return seasonWeeksLeft(weeks)
	default:
		return 1
	}
}

func monthWeeksLeft(now time.Time) int {
	et := now.In(tz.Eastern)
	daysInMonth := time.Date(et.Year(), et.Month()+1, 0, 0, 0, 0, 0, tz.Eastern).Day()
	daysLeft := daysInMonth - et.Day() + 1
	weeksLeft := (daysLeft + 6) / 7
	return max(1, min(weeksLeft, 5))
}

func seasonWeeksLeft(weeks []db.Week) int {
	latest, ok := latestWeek(weeks)
	if !ok {
		return defaultSeasonWk
	}
	switch latest.SeasonType {
	case 2:
		return max(18-latest.WeekNum+1, 1)
	case 3:
		return max(postseasonWks-latest.WeekNum+1, 1)
	default:
		return defaultSeasonWk
	}
}

func latestWeek(weeks []db.Week) (db.Week, bool) {
	if len(weeks) == 0 {
		return db.Week{}, false
	}
	latest := weeks[0]
	for _, week := range weeks[1:] {
		switch {
		case week.Season != latest.Season:
			if week.Season > latest.Season {
				latest = week
			}
		case week.SeasonType != latest.SeasonType:
			if week.SeasonType > latest.SeasonType {
				latest = week
			}
		case week.WeekNum > latest.WeekNum:
			latest = week
		}
	}
	return latest, true
}

func weeksWord(weeks int) string {
	if weeks == 1 {
		return "wk"
	}
	return "wks"
}
