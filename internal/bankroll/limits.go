package bankroll

import (
	"fmt"
	"math"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/tz"
)

// LimitStatus says how close a candidate wager comes to a soft limit.
type LimitStatus string

// Soft limit states. None of them ever blocks a save.
const (
	LimitStatusOK   LimitStatus = "ok"
	LimitStatusNear LimitStatus = "near"
	LimitStatusOver LimitStatus = "over"
)

const (
	limitNearRatio = 0.80
	limitOverRatio = 1.0
)

// LimitState is the soft limit evaluation for one candidate outlay.
type LimitState struct {
	Active    bool
	Period    db.LimitPeriod
	Kind      db.LimitKind
	Name      string
	Limit     float64
	Used      float64
	Candidate float64
	Projected float64
	Remaining float64
	Percent   float64
	Status    LimitStatus
	Headline  string
	Summary   string
}

// EvaluateLimit compares a candidate outlay plus current window usage against
// the player's soft limit. Below 80% is ok, 80% through 100% is near, and
// above 100% is over. It only produces friendly heads-up copy and never rejects
// a wager.
func EvaluateLimit(settings db.BankrollSettings, usage, candidateOutlay float64) LimitState {
	state := LimitState{
		Period: settings.LimitPeriod,
		Kind:   settings.LimitKind,
		Status: LimitStatusOK,
	}
	if !settings.LimitPeriod.Valid() || settings.LimitPeriod == db.LimitPeriodNone ||
		settings.LimitAmount == nil || !(*settings.LimitAmount > 0) ||
		math.IsInf(*settings.LimitAmount, 0) || math.IsNaN(*settings.LimitAmount) {
		return state
	}

	state.Active = true
	state.Name = limitPeriodLabel(settings.LimitPeriod) + " " + limitKindLabel(settings.LimitKind) + " limit"
	state.Limit = *settings.LimitAmount
	if usage > 0 && !math.IsNaN(usage) && !math.IsInf(usage, 0) {
		state.Used = usage
	}
	if candidateOutlay > 0 && !math.IsNaN(candidateOutlay) && !math.IsInf(candidateOutlay, 0) {
		state.Candidate = candidateOutlay
	}
	state.Projected = state.Used + state.Candidate
	state.Remaining = state.Limit - state.Projected
	ratio := state.Projected / state.Limit
	state.Percent = ratio * 100

	switch {
	case ratio > limitOverRatio:
		state.Status = LimitStatusOver
	case ratio >= limitNearRatio:
		state.Status = LimitStatusNear
	default:
		state.Status = LimitStatusOK
	}

	state.Summary = fmt.Sprintf(
		"%s of %s %s",
		FormatDollars(state.Projected),
		FormatDollars(state.Limit),
		state.Name,
	)
	switch state.Status {
	case LimitStatusNear:
		state.Headline = fmt.Sprintf(
			"Heads up: that's %.0f%% of your %s (%s of %s).",
			state.Percent,
			state.Name,
			FormatDollars(state.Projected),
			FormatDollars(state.Limit),
		)
	case LimitStatusOver:
		state.Headline = fmt.Sprintf(
			"Heads up: that's %s past your %s (%s of %s).",
			FormatDollars(-state.Remaining),
			state.Name,
			FormatDollars(state.Projected),
			FormatDollars(state.Limit),
		)
	}
	return state
}

// ComputeLimitUsage sums the player's tracked usage over a period window. Spend
// counts every tracked wager's total outlay. Loss counts net settled losses plus
// in-play outlay, floored at zero. An optional slip ID is excluded when
// previewing an edit to that slip's wager.
func ComputeLimitUsage(
	wagers []db.BankrollWager,
	kind db.LimitKind,
	start, end, trackedSince time.Time,
	excludeSlipID int64,
) float64 {
	if !end.After(start) {
		return 0
	}
	var spent, settledPL, inPlay float64
	for _, wager := range wagers {
		if !IsTracked(wager, trackedSince) {
			continue
		}
		if excludeSlipID > 0 && wager.SlipID == excludeSlipID {
			continue
		}
		if wager.CreatedAt.Before(start) || !wager.CreatedAt.Before(end) {
			continue
		}
		outlay := parlay.TotalOutlay(wager.Stake, wager.ProtectionFeePct)
		spent += outlay
		if wager.Status == db.SlipGraded {
			result, ok := PersonalResult(wager)
			if !ok {
				continue
			}
			settledPL += parlay.WagerPL(
				result,
				wager.Stake,
				parlay.AmericanToDecimal(wager.Odds),
				wager.BoostPct,
				wager.ProtectionFeePct,
			)
			continue
		}
		inPlay += outlay
	}
	switch kind {
	case db.LimitKindSpend:
		return math.Max(spent, 0)
	case db.LimitKindLoss:
		return math.Max(-settledPL+inPlay, 0)
	default:
		return 0
	}
}

// LimitWindow returns the half-open [start, end) Eastern time window a limit
// period covers at now.
func LimitWindow(period db.LimitPeriod, now time.Time, weeks []db.Week) (time.Time, time.Time) {
	switch period {
	case db.LimitPeriodWeek:
		return WeekWindow(now)
	case db.LimitPeriodMonth:
		return MonthWindow(now)
	case db.LimitPeriodSeason:
		return SeasonWindow(now, weeks)
	default:
		return time.Time{}, time.Time{}
	}
}

// WeekWindow returns the NFL game week containing now: Tuesday 00:00 ET through
// the following Tuesday 00:00 ET.
func WeekWindow(now time.Time) (time.Time, time.Time) {
	et := now.In(tz.Eastern)
	dayStart := time.Date(et.Year(), et.Month(), et.Day(), 0, 0, 0, 0, tz.Eastern)
	daysBack := (int(dayStart.Weekday()) - int(time.Tuesday) + 7) % 7
	start := dayStart.AddDate(0, 0, -daysBack)
	return start, start.AddDate(0, 0, 7)
}

// MonthWindow returns the ET calendar month containing now.
func MonthWindow(now time.Time) (time.Time, time.Time) {
	et := now.In(tz.Eastern)
	start := time.Date(et.Year(), et.Month(), 1, 0, 0, 0, 0, tz.Eastern)
	return start, start.AddDate(0, 1, 0)
}

// SeasonWindow returns the current NFL season window. A known season from weeks
// spans March 1 ET of that season year through March 1 ET of the next year;
// with no known weeks it falls back to the ET calendar year of now.
func SeasonWindow(now time.Time, weeks []db.Week) (time.Time, time.Time) {
	et := now.In(tz.Eastern)
	if season := latestSeasonYear(weeks); season > 0 {
		return time.Date(season, time.March, 1, 0, 0, 0, 0, tz.Eastern),
			time.Date(season+1, time.March, 1, 0, 0, 0, 0, tz.Eastern)
	}
	year := et.Year()
	return time.Date(year, time.January, 1, 0, 0, 0, 0, tz.Eastern),
		time.Date(year+1, time.January, 1, 0, 0, 0, 0, tz.Eastern)
}

func latestSeasonYear(weeks []db.Week) int {
	latest := 0
	for _, week := range weeks {
		if week.Season > latest {
			latest = week.Season
		}
	}
	return latest
}

func limitPeriodLabel(period db.LimitPeriod) string {
	switch period {
	case db.LimitPeriodWeek:
		return "weekly"
	case db.LimitPeriodMonth:
		return "monthly"
	case db.LimitPeriodSeason:
		return "season"
	default:
		return ""
	}
}

func limitKindLabel(kind db.LimitKind) string {
	if kind == db.LimitKindLoss {
		return "loss"
	}
	return "spend"
}
