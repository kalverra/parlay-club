package board

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

const (
	defaultOptMaxParlays   = 2
	defaultOptMaxPerPlayer = 1
	defaultOptMaxPerGame   = 2

	minOptTargetLegs   = 2
	maxOptTargetLegs   = 6
	maxOptPool         = 16
	maxOptPoolPerGame  = 3
	maxLeafEvaluations = 2500

	optLongshotHoldFreePct = 0.25
)

// OptimizeOptions configures how OptimizeParlays builds multi-leg combos
// around optional existing open-slip legs. Zero values for MaxParlays,
// MaxPerPlayer, and MaxPerGame select defaults (2 parlays, 1 per player, 2 per
// game); negative values disable that cap.
type OptimizeOptions struct {
	TargetLegs    int // valid range [2, 6]; total legs including SlipLegs
	MaxParlays    int // default 2
	MaxPerPlayer  int // default 1
	MaxPerGame    int // default 2 (prevents Yellow one_game_pile unless SameGameOnly)
	SameGameOnly  bool
	ExcludePicked bool
	RiskMode      RiskMode
	SlipLegs      []analyzer.Leg // existing open-slip legs to build around
}

type optCandidate struct {
	highlight       ParlayHighlight
	score           float64
	yellowCount     int
	combinedDecimal float64
}

// OptimizeParlays builds up to MaxParlays Red-conflict-free multi-leg parlay
// suggestions of TargetLegs total size (2-6), completing SlipLegs when present.
// Returned ParlayHighlight.Legs contain only the newly suggested legs while
// Grade and CombinedOdds reflect the full combined ticket.
func OptimizeParlays(
	rows []Row,
	games map[string]analyzer.Game,
	opts OptimizeOptions,
) []ParlayHighlight {
	need := opts.TargetLegs - len(opts.SlipLegs)
	if opts.TargetLegs < minOptTargetLegs || opts.TargetLegs > maxOptTargetLegs || need <= 0 {
		return nil
	}

	maxParlays := resolveLimit(opts.MaxParlays, defaultOptMaxParlays)
	maxPerPlayer := resolveLimit(opts.MaxPerPlayer, defaultOptMaxPerPlayer)
	maxPerGame := resolveLimit(opts.MaxPerGame, defaultOptMaxPerGame)
	if opts.SameGameOnly {
		maxPerGame = 0
	}
	if maxParlays == 0 || len(rows) == 0 || len(games) == 0 {
		return nil
	}

	lockedGameID := ""
	if opts.SameGameOnly && len(opts.SlipLegs) > 0 {
		lockedGameID = opts.SlipLegs[0].GameID
		for _, leg := range opts.SlipLegs[1:] {
			if leg.GameID != lockedGameID {
				return nil
			}
		}
	}

	mode := ParseRiskMode(string(opts.RiskMode))
	scored := scoreOptimizerRows(rows, games, opts, lockedGameID)
	if len(scored) < need {
		return nil
	}

	modePool := selectModePool(scored, mode, need, false)
	pool := buildOptimizerPool(modePool, opts.SlipLegs, games, opts.SameGameOnly, maxPerPlayer, maxPerGame)
	if len(pool) < need {
		return nil
	}

	candidates := searchOptimizerCombos(pool, games, opts, mode, need, maxPerPlayer, maxPerGame)
	if len(candidates) == 0 {
		return nil
	}

	slices.SortStableFunc(candidates, compareOptCandidates)

	out := make([]ParlayHighlight, 0, min(maxParlays, len(candidates)))
	for _, cand := range candidates {
		if sharesMoreThanHalfLegs(cand.highlight.Legs, out) {
			continue
		}
		out = append(out, cand.highlight)
		if len(out) == maxParlays {
			break
		}
	}
	return out
}

func scoreOptimizerRows(
	rows []Row,
	games map[string]analyzer.Game,
	opts OptimizeOptions,
	lockedGameID string,
) []LegHighlight {
	scored := make([]LegHighlight, 0, len(rows))
	hasSlip := len(opts.SlipLegs) > 0
	for _, row := range rows {
		if opts.ExcludePicked && row.Picked != 0 {
			continue
		}
		if row.GameID == "" || row.Market == "OTHER" {
			continue
		}
		if lockedGameID != "" && row.GameID != lockedGameID {
			continue
		}
		game, ok := games[row.GameID]
		if !ok {
			continue
		}
		if hasSlip && matchesSlipLeg(row, opts.SlipLegs) {
			continue
		}
		report := analyzer.GradeLeg(RowToAnalyzerLeg(row), game, true)
		if report.Value.Tag == "" || report.Value.Tag == analyzer.PriceTagRipOff {
			continue
		}
		scored = append(scored, LegHighlight{
			Row:    row,
			Report: report,
			Reason: valueReason(report),
		})
	}
	return scored
}

func buildOptimizerPool(
	modePool []LegHighlight,
	slipLegs []analyzer.Leg,
	games map[string]analyzer.Game,
	sameGameOnly bool,
	maxPerPlayer, maxPerGame int,
) []LegHighlight {
	pool := make([]LegHighlight, 0, min(maxOptPool, len(modePool)))
	gameCounts := make(map[string]int)
	hasSlip := len(slipLegs) > 0

	for _, cand := range modePool {
		if cand.Report.Value.Tag == analyzer.PriceTagRipOff {
			continue
		}
		if !sameGameOnly && gameCounts[cand.Row.GameID] >= maxOptPoolPerGame {
			continue
		}
		key := rowSelectionKey(cand.Row)
		if inLineGroupPool(key, pool) {
			continue
		}
		if hasSlip {
			if conflictsWithSlip(cand.Row, slipLegs, maxPerPlayer, maxPerGame) {
				continue
			}
			if red, _ := candidateLint(slipLegs, cand.Row, games); red {
				continue
			}
		}
		pool = append(pool, cand)
		gameCounts[cand.Row.GameID]++
		if len(pool) == maxOptPool {
			break
		}
	}
	return pool
}

func inLineGroupPool(key db.SelectionKey, pool []LegHighlight) bool {
	for _, existing := range pool {
		if db.SameLineGroup(key, rowSelectionKey(existing.Row)) {
			return true
		}
	}
	return false
}

func conflictsWithSlip(row Row, slipLegs []analyzer.Leg, maxPerPlayer, maxPerGame int) bool {
	candKey := rowSelectionKey(row)
	isPlayer := db.IsPlayerMarket(row.Market) || row.PlayerID != "" || row.PlayerName != ""
	playerCount := 0
	gameCount := 0
	for _, leg := range slipLegs {
		legKey := analyzerLegSelectionKey(leg)
		if db.SameLineGroup(candKey, legKey) {
			return true
		}
		if isPlayer && maxPerPlayer > 0 && db.SamePlayer(candKey, legKey) {
			playerCount++
			if playerCount >= maxPerPlayer {
				return true
			}
		}
		if maxPerGame > 0 && leg.GameID == row.GameID {
			gameCount++
			if gameCount >= maxPerGame {
				return true
			}
		}
	}
	return false
}

func searchOptimizerCombos(
	pool []LegHighlight,
	games map[string]analyzer.Game,
	opts OptimizeOptions,
	mode RiskMode,
	need, maxPerPlayer, maxPerGame int,
) []optCandidate {
	ticketLegs := make([]analyzer.Leg, 0, opts.TargetLegs)
	for i, leg := range opts.SlipLegs {
		leg.ID = int64(i + 1)
		ticketLegs = append(ticketLegs, leg)
	}
	chosen := make([]LegHighlight, 0, need)

	var candidates []optCandidate
	leafEvaluations := 0

	var dfs func(start int)
	dfs = func(start int) {
		for i := start; i < len(pool); i++ {
			if leafEvaluations >= maxLeafEvaluations {
				return
			}
			if len(chosen)+(len(pool)-i) < need {
				return
			}
			cand := pool[i]
			if opts.SameGameOnly && len(chosen) > 0 && cand.Row.GameID != chosen[0].Row.GameID {
				continue
			}
			if conflictsWithSelected(cand.Row, chosen, maxPerPlayer) {
				continue
			}
			if maxPerPlayer > 0 && playerCountInTicket(cand.Row, opts.SlipLegs, chosen) >= maxPerPlayer {
				continue
			}
			if !opts.SameGameOnly && maxPerGame > 0 &&
				gameCountInTicket(cand.Row.GameID, opts.SlipLegs, chosen) >= maxPerGame {
				continue
			}

			al := RowToAnalyzerLeg(cand.Row)
			al.ID = int64(len(ticketLegs) + 1)
			ticketLegs = append(ticketLegs, al)

			if hasRedLint(analyzer.Lint(ticketLegs, games)) {
				ticketLegs = ticketLegs[:len(ticketLegs)-1]
				continue
			}

			chosen = append(chosen, cand)
			if len(chosen) == need {
				leafEvaluations++
				if scored, ok := scoreOptimizerCombo(chosen, ticketLegs, games, opts, mode); ok {
					candidates = append(candidates, scored)
				}
			} else {
				dfs(i + 1)
			}
			chosen = chosen[:len(chosen)-1]
			ticketLegs = ticketLegs[:len(ticketLegs)-1]
		}
	}

	dfs(0)
	return candidates
}

func playerCountInTicket(row Row, slipLegs []analyzer.Leg, chosen []LegHighlight) int {
	isPlayer := db.IsPlayerMarket(row.Market) || row.PlayerID != "" || row.PlayerName != ""
	if !isPlayer {
		return 0
	}
	candKey := rowSelectionKey(row)
	count := 0
	for _, leg := range slipLegs {
		if db.SamePlayer(candKey, analyzerLegSelectionKey(leg)) {
			count++
		}
	}
	for _, leg := range chosen {
		if db.SamePlayer(candKey, rowSelectionKey(leg.Row)) {
			count++
		}
	}
	return count
}

func gameCountInTicket(gameID string, slipLegs []analyzer.Leg, chosen []LegHighlight) int {
	count := 0
	for _, leg := range slipLegs {
		if leg.GameID == gameID {
			count++
		}
	}
	for _, leg := range chosen {
		if leg.Row.GameID == gameID {
			count++
		}
	}
	return count
}

func hasRedLint(findings []analyzer.LintFinding) bool {
	for _, f := range findings {
		if f.Severity == analyzer.LintRed {
			return true
		}
	}
	return false
}

func scoreOptimizerCombo(
	added []LegHighlight,
	ticketLegs []analyzer.Leg,
	games map[string]analyzer.Game,
	opts OptimizeOptions,
	mode RiskMode,
) (optCandidate, bool) {
	review := analyzer.ReviewSlip(ticketLegs, games)
	if review.Parlay.Letter == "" || hasRedLint(review.Lints) {
		return optCandidate{}, false
	}

	jointHitProb := 1.0
	for _, lr := range review.Legs {
		if lr.Hit.Prob > 0 {
			jointHitProb *= lr.Hit.Prob
		}
	}
	ticketHold := analyzer.TicketHoldPct(ticketLegs, review.Legs, games)

	greenStacks := 0
	yellowCount := 0
	for _, f := range review.Lints {
		switch f.Severity {
		case analyzer.LintGreen:
			switch f.Code {
			case "shootout_stack", "clock_drain_stack", "pass_catch_stack", "fav_rb_td":
				greenStacks++
			}
		case analyzer.LintYellow:
			yellowCount++
		}
	}

	parlayLegs := make([]parlay.Leg, len(ticketLegs))
	for i, leg := range ticketLegs {
		parlayLegs[i] = parlay.Leg{
			Decimal: parlay.AmericanToDecimal(leg.Odds),
			Result:  parlay.Pending,
		}
	}
	combinedDecimal := parlay.CombinedOdds(parlayLegs)
	combinedOdds := parlay.DecimalToAmerican(combinedDecimal)

	score := optimizerObjectiveScore(
		mode,
		opts.TargetLegs,
		review.Parlay.Score,
		jointHitProb,
		ticketHold,
		combinedDecimal,
		greenStacks,
		yellowCount,
	)

	return optCandidate{
		score:           score,
		yellowCount:     yellowCount,
		combinedDecimal: combinedDecimal,
		highlight: ParlayHighlight{
			Legs:         slices.Clone(added),
			Grade:        review.Parlay,
			CombinedOdds: combinedOdds,
			Label:        optimizerComboLabel(opts.TargetLegs, len(opts.SlipLegs), mode),
			Reason:       review.Parlay.Verdict,
		},
	}, true
}

func optimizerObjectiveScore(
	mode RiskMode,
	targetLegs int,
	parlayScore int,
	jointHitProb, ticketHold, combinedDecimal float64,
	greenStacks, yellowCount int,
) float64 {
	switch mode {
	case RiskSafe:
		return jointHitProb*100 - ticketHold*20 + float64(parlayScore)*0.01 - float64(yellowCount)*0.1
	case RiskLongshot:
		holdPenalty := max(0.0, ticketHold-optLongshotHoldFreePct) * 200
		oddsBonus := math.Log10(max(combinedDecimal, 1.0)) * 20
		return float64(parlayScore) + float64(greenStacks)*8 + oddsBonus - holdPenalty
	default:
		geomHitPct := math.Pow(max(jointHitProb, 0.0), 1.0/float64(targetLegs)) * 100
		return float64(parlayScore) + geomHitPct - ticketHold*100 + float64(greenStacks)*6 - float64(yellowCount)*3
	}
}

func optimizerComboLabel(targetLegs, slipLegCount int, mode RiskMode) string {
	modeName := "Balanced"
	switch mode {
	case RiskSafe:
		modeName = "Safe"
	case RiskLongshot:
		modeName = "Longshot"
	}
	if slipLegCount > 0 {
		return fmt.Sprintf("Complete to %d legs · %s", targetLegs, modeName)
	}
	return fmt.Sprintf("%d-leg %s build", targetLegs, modeName)
}

func compareOptCandidates(a, b optCandidate) int {
	if c := cmp.Compare(b.score, a.score); c != 0 {
		return c
	}
	if c := cmp.Compare(b.highlight.Grade.Score, a.highlight.Grade.Score); c != 0 {
		return c
	}
	if c := cmp.Compare(a.yellowCount, b.yellowCount); c != 0 {
		return c
	}
	if c := cmp.Compare(b.combinedDecimal, a.combinedDecimal); c != 0 {
		return c
	}
	for i := range a.highlight.Legs {
		if i >= len(b.highlight.Legs) {
			return 1
		}
		if c := compareLegHighlights(a.highlight.Legs[i], b.highlight.Legs[i]); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(a.highlight.Legs), len(b.highlight.Legs))
}

func sharesMoreThanHalfLegs(legs []LegHighlight, selected []ParlayHighlight) bool {
	for _, existing := range selected {
		shared := 0
		for _, l := range legs {
			kl := rowSelectionKey(l.Row)
			for _, e := range existing.Legs {
				if db.SameSelection(kl, rowSelectionKey(e.Row)) {
					shared++
					if shared*2 > len(legs) {
						return true
					}
					break
				}
			}
		}
	}
	return false
}
