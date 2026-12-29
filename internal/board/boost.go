package board

import (
	"fmt"
	"math"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// BoostType describes the ticket shape a sportsbook profit boost requires.
type BoostType string

// Supported profit-boost ticket shapes.
const (
	BoostAny     BoostType = "any"
	BoostSGP     BoostType = "sgp"
	BoostSGPPlus BoostType = "sgp_plus"
)

const (
	boostFloatEps = 1e-9
	boostSGPNote  = "SGP odds on the book may be lower than straight math—leave a little cushion above the minimum."
)

// ParseBoostType normalizes s into a supported BoostType, defaulting to
// BoostAny for empty or unrecognized values.
func ParseBoostType(s string) BoostType {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(BoostSGP):
		return BoostSGP
	case string(BoostSGPPlus):
		return BoostSGPPlus
	default:
		return BoostAny
	}
}

// Label returns the short chip label for t.
func (t BoostType) Label() string {
	switch ParseBoostType(string(t)) {
	case BoostSGP:
		return "SGP"
	case BoostSGPPlus:
		return "SGP+"
	default:
		return "Any"
	}
}

// BoostGoal describes the rules of a personal DraftKings or FanDuel profit
// boost token carried through the pick board without blocking any pick.
type BoostGoal struct {
	Book           string    // "draftkings" or "fanduel" (empty = inactive)
	BoostPct       float64   // e.g. 25, 30, 50
	Type           BoostType // any | sgp | sgp_plus
	MinLegs        int       // e.g. 3 (0 = unset)
	MinCombinedOdd int       // American, e.g. +300 (0 = unset)
	MinLegOdd      int       // American floor, e.g. -200 (0 = unset)
	RequiredGameID string    // optional game ID that must appear on the ticket
}

// NormalizedBook returns "draftkings" or "fanduel" if g.Book matches one of
// the supported books, or "" otherwise.
func (g BoostGoal) NormalizedBook() string {
	switch strings.ToLower(strings.TrimSpace(g.Book)) {
	case "draftkings":
		return "draftkings"
	case "fanduel":
		return "fanduel"
	default:
		return ""
	}
}

// Active reports whether the boost goal has a supported sportsbook selected.
func (g BoostGoal) Active() bool {
	return g.NormalizedBook() != ""
}

// NormalizedType returns g.Type normalized to a valid BoostType.
func (g BoostGoal) NormalizedType() BoostType {
	return ParseBoostType(string(g.Type))
}

// BookLabel returns the full sportsbook name for g, or "" when inactive.
func (g BoostGoal) BookLabel() string {
	switch g.NormalizedBook() {
	case "draftkings":
		return "DraftKings"
	case "fanduel":
		return "FanDuel"
	default:
		return ""
	}
}

// BookShortLabel returns the abbreviated sportsbook badge ("DK" or "FD").
func (g BoostGoal) BookShortLabel() string {
	switch g.NormalizedBook() {
	case "draftkings":
		return "DK"
	case "fanduel":
		return "FD"
	default:
		return ""
	}
}

// BoostLeg is the minimal per-leg input needed by EvaluateBoostGoal.
type BoostLeg struct {
	GameID string
	Label  string
	Odds   int // stored/fallback American odds
	DKOdds int // optional DraftKings American odds (0 if unavailable)
	FDOdds int // optional FanDuel American odds (0 if unavailable)
}

// BookOdds returns the leg's American odds for book, falling back to l.Odds
// when a book-specific quote is unavailable.
func (l BoostLeg) BookOdds(book string) int {
	switch strings.ToLower(strings.TrimSpace(book)) {
	case "draftkings":
		if l.DKOdds != 0 {
			return l.DKOdds
		}
	case "fanduel":
		if l.FDOdds != 0 {
			return l.FDOdds
		}
	}
	return l.Odds
}

// BoostRule is one pass/fail eligibility check for display as a rule chip.
type BoostRule struct {
	Key    string
	Label  string
	Passed bool
	Detail string
}

// BoostStatus is the deterministic evaluation result for a BoostGoal against
// the current ticket's legs.
type BoostStatus struct {
	Active           bool
	Eligible         bool
	LegCount         int
	Rules            []BoostRule
	LegsPassed       bool
	TypePassed       bool
	GamePassed       bool
	MinLegOddPassed  bool
	CombinedPassed   bool
	BelowFloorLegs   []string
	CombinedAmerican int
	CombinedDecimal  float64
	Stake            float64
	StraightReturn   float64
	BoostedReturn    float64
	StraightProfit   float64
	BoostedProfit    float64
	HasSGP           bool
	SGPNote          string
}

// EvaluateBoostGoal checks legs against goal using the default preview stake.
func EvaluateBoostGoal(goal BoostGoal, legs []BoostLeg) BoostStatus {
	return EvaluateBoostGoalWithStake(goal, legs, parlay.DefaultPreviewStake)
}

// EvaluateBoostGoalWithStake checks legs against goal and computes straight vs.
// boosted payout previews for stake.
func EvaluateBoostGoalWithStake(goal BoostGoal, legs []BoostLeg, stake float64) BoostStatus {
	if !goal.Active() {
		return BoostStatus{}
	}

	book := goal.NormalizedBook()
	typ := goal.NormalizedType()
	legCount := len(legs)

	status := BoostStatus{
		Active:          true,
		LegCount:        legCount,
		LegsPassed:      true,
		TypePassed:      true,
		GamePassed:      true,
		MinLegOddPassed: true,
		CombinedPassed:  true,
	}

	gameCounts, maxInOneGame := countBoostGames(legs)
	status.HasSGP = maxInOneGame >= 2
	if status.HasSGP {
		status.SGPNote = boostSGPNote
	}

	if goal.MinLegs > 0 {
		status.LegsPassed = legCount >= goal.MinLegs
		status.Rules = append(status.Rules, BoostRule{
			Key:    "legs",
			Label:  fmt.Sprintf("%d/%d legs", legCount, goal.MinLegs),
			Passed: status.LegsPassed,
		})
	}

	if rule, passed, ok := evalBoostShape(typ, legCount, gameCounts, maxInOneGame); ok {
		status.TypePassed = passed
		status.Rules = append(status.Rules, rule)
	}

	if reqGame := strings.TrimSpace(goal.RequiredGameID); reqGame != "" {
		if typ == BoostSGP {
			status.GamePassed = legCount > 0 && len(gameCounts) == 1 && gameCounts[reqGame] == legCount
		} else {
			status.GamePassed = gameCounts[reqGame] > 0
		}
		status.Rules = append(status.Rules, BoostRule{
			Key:    "game",
			Label:  "Game req",
			Passed: status.GamePassed,
		})
	}

	if rule, below, passed, ok := evalBoostLegFloor(goal.MinLegOdd, book, legs); ok {
		status.BelowFloorLegs = below
		status.MinLegOddPassed = passed
		status.Rules = append(status.Rules, rule)
	}

	status.CombinedDecimal, status.CombinedAmerican = evalBoostCombinedOdds(book, legs)
	if rule, passed, ok := evalBoostMinCombined(
		goal.MinCombinedOdd,
		status.CombinedDecimal,
		status.CombinedAmerican,
	); ok {
		status.CombinedPassed = passed
		status.Rules = append(status.Rules, rule)
	}

	status.Eligible = legCount > 0 &&
		status.LegsPassed &&
		status.TypePassed &&
		status.GamePassed &&
		status.MinLegOddPassed &&
		status.CombinedPassed

	populateBoostPayout(&status, stake, goal.BoostPct)
	return status
}

func countBoostGames(legs []BoostLeg) (map[string]int, int) {
	gameCounts := make(map[string]int, len(legs))
	maxInOneGame := 0
	for _, leg := range legs {
		gameID := strings.TrimSpace(leg.GameID)
		if gameID == "" {
			continue
		}
		gameCounts[gameID]++
		if gameCounts[gameID] > maxInOneGame {
			maxInOneGame = gameCounts[gameID]
		}
	}
	return gameCounts, maxInOneGame
}

func evalBoostShape(typ BoostType, legCount int, gameCounts map[string]int, maxInOneGame int) (BoostRule, bool, bool) {
	switch typ {
	case BoostSGP:
		passed := legCount >= 2 && len(gameCounts) == 1 && maxInOneGame == legCount
		return BoostRule{Key: "type", Label: typ.Label(), Passed: passed}, passed, true
	case BoostSGPPlus:
		passed := maxInOneGame >= 2 && len(gameCounts) >= 2
		return BoostRule{Key: "type", Label: typ.Label(), Passed: passed}, passed, true
	default:
		return BoostRule{}, true, false
	}
}

func evalBoostLegFloor(minLegOdd int, book string, legs []BoostLeg) (BoostRule, []string, bool, bool) {
	if minLegOdd == 0 {
		return BoostRule{}, nil, true, false
	}
	floorDec := parlay.AmericanToDecimal(minLegOdd)
	if floorDec <= 1 {
		return BoostRule{}, nil, true, false
	}
	var below []string
	for i, leg := range legs {
		dec := parlay.AmericanToDecimal(leg.BookOdds(book))
		if dec <= 1 || dec+boostFloatEps < floorDec {
			label := strings.TrimSpace(leg.Label)
			if label == "" {
				label = fmt.Sprintf("Leg %d", i+1)
			}
			below = append(below, label)
		}
	}
	passed := len(below) == 0
	rule := BoostRule{
		Key:    "leg_odds",
		Label:  fmt.Sprintf("Each %s+", formatOdds(minLegOdd)),
		Passed: passed,
		Detail: strings.Join(below, ", "),
	}
	return rule, below, passed, true
}

func evalBoostCombinedOdds(book string, legs []BoostLeg) (float64, int) {
	parlayLegs := make([]parlay.Leg, 0, len(legs))
	for _, leg := range legs {
		dec := parlay.AmericanToDecimal(leg.BookOdds(book))
		if dec > 0 {
			parlayLegs = append(parlayLegs, parlay.Leg{
				Decimal: dec,
				Result:  parlay.Pending,
			})
		}
	}
	if len(parlayLegs) == 0 {
		return 1, 0
	}
	combinedDec := parlay.CombinedOdds(parlayLegs)
	return combinedDec, parlay.DecimalToAmerican(combinedDec)
}

func evalBoostMinCombined(minCombinedOdd int, combinedDec float64, combinedAmerican int) (BoostRule, bool, bool) {
	if minCombinedOdd == 0 {
		return BoostRule{}, true, false
	}
	minDec := parlay.AmericanToDecimal(minCombinedOdd)
	if minDec <= 1 {
		return BoostRule{}, true, false
	}
	passed := combinedDec+boostFloatEps >= minDec
	label := fmt.Sprintf("— / %s min", formatOdds(minCombinedOdd))
	if combinedAmerican != 0 {
		label = fmt.Sprintf(
			"%s / %s min",
			analyzer.FormatOddsWithImplied(combinedAmerican),
			formatOdds(minCombinedOdd),
		)
	}
	return BoostRule{
		Key:    "combined_odds",
		Label:  label,
		Passed: passed,
	}, passed, true
}

func populateBoostPayout(status *BoostStatus, stake, boostPct float64) {
	if stake <= 0 || math.IsNaN(stake) || math.IsInf(stake, 0) || status.CombinedDecimal <= 1 {
		return
	}
	if boostPct < 0 || math.IsNaN(boostPct) || math.IsInf(boostPct, 0) {
		boostPct = 0
	}
	status.Stake = stake
	status.StraightReturn = parlay.Payout(stake, status.CombinedDecimal, 0)
	status.StraightProfit = status.StraightReturn - stake
	status.BoostedReturn = parlay.Payout(stake, status.CombinedDecimal, boostPct)
	status.BoostedProfit = status.BoostedReturn - stake
}
