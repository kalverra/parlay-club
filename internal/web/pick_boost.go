package web

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// PickBoostPresetView is one quick-select DK/FD promo preset chip in the
// Boost Goal bar.
type PickBoostPresetView struct {
	Label   string
	Href    string
	PushURL string
	Active  bool
}

// PickBoostGameOption is one upcoming game option in the Required game select.
type PickBoostGameOption struct {
	ID       string
	Label    string
	Selected bool
}

// PickBoostBarView holds the collapsible Boost Goal bar above the pick board.
type PickBoostBarView struct {
	Show           bool
	OOB            bool
	Open           bool
	Active         bool
	SlipID         int64
	Summary        string
	Goal           board.BoostGoal
	SelectedBook   string
	SelectedType   string
	BoostPctInput  string
	MinLegsInput   string
	MinOddsInput   string
	MinLegOddInput string
	Presets        []PickBoostPresetView
	ClearHref      string
	ClearPushURL   string
	Games          []PickBoostGameOption
	NonBoostFields []PickHiddenField
}

func buildPickBoostBar(
	slip db.Slip,
	state pickState,
	games []db.Game,
	open bool,
	oob bool,
) PickBoostBarView {
	if !slip.Status.IsEditable() {
		return PickBoostBarView{}
	}

	goal := state.Boost
	active := goal.Active()
	presetBook := goal.NormalizedBook()
	if presetBook == "" {
		presetBook = "draftkings"
	}

	presetSpecs := []struct {
		label string
		goal  board.BoostGoal
	}{
		{
			label: "DK 25% SGP+",
			goal: board.BoostGoal{
				Book:           "draftkings",
				BoostPct:       25,
				Type:           board.BoostSGPPlus,
				MinLegs:        3,
				MinCombinedOdd: 300,
			},
		},
		{
			label: "FD 30% 3+ Leg",
			goal: board.BoostGoal{
				Book:           "fanduel",
				BoostPct:       30,
				Type:           board.BoostAny,
				MinLegs:        3,
				MinCombinedOdd: 300,
			},
		},
		{
			label: "50% SGP",
			goal: board.BoostGoal{
				Book:           presetBook,
				BoostPct:       50,
				Type:           board.BoostSGP,
				MinLegs:        3,
				MinCombinedOdd: 300,
			},
		},
	}

	presets := make([]PickBoostPresetView, 0, len(presetSpecs))
	for _, spec := range presetSpecs {
		target := state.WithBoost(spec.goal)
		presets = append(presets, PickBoostPresetView{
			Label:   spec.label,
			Href:    withBoostSyncParam(target.ResultsURL(slip.ID)),
			PushURL: target.PageURL(slip.ID),
			Active:  boostGoalsMatchPreset(goal, spec.goal),
		})
	}

	cleared := state.WithBoost(board.BoostGoal{})
	gameOptions := make([]PickBoostGameOption, 0, len(games))
	for _, game := range games {
		label := game.ID
		if strings.TrimSpace(game.AwayTeam) != "" && strings.TrimSpace(game.HomeTeam) != "" {
			label = game.AwayTeam + " @ " + game.HomeTeam
		}
		gameOptions = append(gameOptions, PickBoostGameOption{
			ID:       game.ID,
			Label:    label,
			Selected: goal.RequiredGameID != "" && goal.RequiredGameID == game.ID,
		})
	}

	return PickBoostBarView{
		Show:           true,
		OOB:            oob,
		Open:           open,
		Active:         active,
		SlipID:         slip.ID,
		Summary:        formatBoostGoalSummary(goal),
		Goal:           goal,
		SelectedBook:   goal.NormalizedBook(),
		SelectedType:   string(goal.NormalizedType()),
		BoostPctInput:  formatBoostPctInput(goal.BoostPct),
		MinLegsInput:   formatPositiveIntInput(goal.MinLegs),
		MinOddsInput:   formatBoostAmericanInput(goal.MinCombinedOdd),
		MinLegOddInput: formatBoostAmericanInput(goal.MinLegOdd),
		Presets:        presets,
		ClearHref:      withBoostSyncParam(cleared.ResultsURL(slip.ID)),
		ClearPushURL:   cleared.PageURL(slip.ID),
		Games:          gameOptions,
		NonBoostFields: state.NonBoostHiddenFields(),
	}
}

func boostGoalsMatchPreset(current, preset board.BoostGoal) bool {
	return current.NormalizedBook() == preset.NormalizedBook() &&
		current.BoostPct == preset.BoostPct &&
		current.NormalizedType() == preset.NormalizedType() &&
		current.MinLegs == preset.MinLegs &&
		current.MinCombinedOdd == preset.MinCombinedOdd &&
		current.MinLegOdd == 0 &&
		strings.TrimSpace(current.RequiredGameID) == ""
}

func formatBoostGoalSummary(goal board.BoostGoal) string {
	if !goal.Active() {
		return "Profit boost"
	}
	parts := []string{goal.BookShortLabel()}
	if goal.BoostPct > 0 {
		parts = append(parts, "+"+formatBoostPctInput(goal.BoostPct)+"%")
	}
	if typ := goal.NormalizedType(); typ != board.BoostAny {
		parts = append(parts, typ.Label())
	}
	summary := strings.Join(parts, " ")
	var extras []string
	if goal.MinLegs > 0 {
		extras = append(extras, fmt.Sprintf("%d+ legs", goal.MinLegs))
	}
	if goal.MinCombinedOdd != 0 {
		extras = append(extras, formatBoostAmericanInput(goal.MinCombinedOdd)+" min")
	}
	if len(extras) > 0 {
		summary += " · " + strings.Join(extras, " · ")
	}
	return summary
}

func formatBoostPctInput(pct float64) string {
	if pct <= 0 {
		return ""
	}
	return strconv.FormatFloat(pct, 'f', -1, 64)
}

func formatPositiveIntInput(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func formatBoostAmericanInput(odds int) string {
	if odds == 0 {
		return ""
	}
	if odds > 0 {
		return fmt.Sprintf("+%d", odds)
	}
	return strconv.Itoa(odds)
}

func withBoostSyncParam(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	q := parsed.Query()
	q.Set("boost_sync", "1")
	parsed.RawQuery = q.Encode()
	return parsed.String()
}

func boostQuerySuffix(goal board.BoostGoal) string {
	if !goal.Active() {
		return ""
	}
	s := (pickState{}).WithBoost(goal)
	q := s.values()
	if len(q) == 0 {
		return ""
	}
	return "&" + q.Encode()
}

func boostGoalPtr(goal board.BoostGoal) *board.BoostGoal {
	if !goal.Active() {
		return nil
	}
	g := goal
	return &g
}

func boostNeedsFullSlate(goal board.BoostGoal) bool {
	if !goal.Active() {
		return false
	}
	return goal.NormalizedType() != board.BoostSGP || goal.MinLegs >= 4
}

func boostSuggestionTargetLegs(goal board.BoostGoal) int {
	if !goal.Active() {
		return 0
	}
	typ := goal.NormalizedType()
	switch {
	case typ == board.BoostSGPPlus:
		return max(goal.MinLegs, 3)
	case goal.MinLegs >= 4:
		return goal.MinLegs
	case typ == board.BoostAny && goal.MinLegs >= 2:
		return goal.MinLegs
	default:
		return 0
	}
}

func attachDockBoost(dock *PickDockView, goal board.BoostGoal, mine []db.Leg, boardRows []board.Row) {
	if !goal.Active() {
		return
	}
	rowByLegID := make(map[int64]board.Row, len(mine))
	for _, row := range boardRows {
		if row.Picked != 0 {
			rowByLegID[row.Picked] = row
		}
	}
	boostLegs := make([]board.BoostLeg, 0, len(mine))
	for _, leg := range mine {
		gameID := ""
		if leg.GameID != nil {
			gameID = *leg.GameID
		}
		bl := board.BoostLeg{
			GameID: gameID,
			Label:  leg.Selection,
			Odds:   leg.Odds,
		}
		if row, ok := rowByLegID[leg.ID]; ok {
			converted := board.RowToBoostLeg(row)
			bl.DKOdds = converted.DKOdds
			bl.FDOdds = converted.FDOdds
		}
		boostLegs = append(boostLegs, bl)
	}
	stake := dock.PreviewStake
	if stake <= 0 {
		stake = parlay.DefaultPreviewStake
	}
	status := board.EvaluateBoostGoalWithStake(goal, boostLegs, stake)
	dock.BoostGoal = goal
	dock.BoostPctInput = formatBoostPctInput(goal.BoostPct)
	dock.BoostSummary = formatBoostGoalSummary(goal)
	dock.BoostStatus = status
	if status.BoostedReturn > 0 && goal.BoostPct > 0 {
		dock.BoostPreview = fmt.Sprintf(
			"%s \u2192 %s w/ +%s%%",
			parlay.FormatDollars(status.Stake),
			parlay.FormatDollars(status.BoostedReturn),
			formatBoostPctInput(goal.BoostPct),
		)
	} else if status.BoostedReturn > 0 {
		dock.BoostPreview = fmt.Sprintf(
			"%s \u2192 %s",
			parlay.FormatDollars(status.Stake),
			parlay.FormatDollars(status.BoostedReturn),
		)
	}
}

// SlimBoostLabel returns a compact single-line boost status label for the slim
// dock badge ("Boost ✓" when eligible, otherwise the first unmet rule label).
func (d PickDockView) SlimBoostLabel() string {
	if !d.BoostStatus.Active {
		return ""
	}
	if d.BoostStatus.Eligible {
		return "Boost \u2713"
	}
	for _, rule := range d.BoostStatus.Rules {
		if !rule.Passed && strings.TrimSpace(rule.Label) != "" {
			return rule.Label
		}
	}
	if s := strings.TrimSpace(d.BoostSummary); s != "" {
		return s
	}
	return "Boost"
}
