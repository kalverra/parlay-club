package board

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

const (
	defaultMaxLegs      = 3
	defaultMaxParlays   = 2
	defaultMaxPerPlayer = 1

	maxComboPoolA       = 12
	maxFitCandidatePool = 24

	safePreferredMinProb  = 0.55
	safeFallbackMinProb   = 0.45
	longshotPreferredMaxP = 0.40
	longshotFallbackMaxP  = 0.50
)

// RiskMode controls how SelectHighlights balances hit chance against payout.
type RiskMode string

// RiskMode values supported by HighlightOptions and ParseRiskMode.
const (
	RiskBalanced RiskMode = "balanced"
	RiskSafe     RiskMode = "safe"
	RiskLongshot RiskMode = "longshot"
)

// ParseRiskMode normalizes a raw risk mode string, falling back to RiskBalanced
// when empty or unrecognized.
func ParseRiskMode(raw string) RiskMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(RiskSafe):
		return RiskSafe
	case string(RiskLongshot):
		return RiskLongshot
	default:
		return RiskBalanced
	}
}

// LegHighlight is a clean pick-board row paired with its Value grade and a
// concise reason drawn from the analyzer's own copy.
type LegHighlight struct {
	Row      Row
	Report   analyzer.LegReport
	Reason   string
	green    bool // the candidate adds a Green lint finding to the open slip
	sameGame bool // the candidate is in a game already on the open slip
}

// ParlayHighlight is a 2- or 3-leg combo built from A Value legs that adds no
// Red construction finding.
type ParlayHighlight struct {
	Legs         []LegHighlight
	Build        analyzer.BuildScore
	Cut          analyzer.BookCut
	CombinedOdds int
	Label        string
	Reason       string
}

// HighlightOptions configures how SelectHighlights filters, bounds, and caps
// returned leg and parlay highlights. Zero values select defaults (3 legs,
// 2 parlays, 1 leg per player); negative values disable that cap (0 legs/parlays
// or unlimited per player).
type HighlightOptions struct {
	MaxLegs       int
	MaxParlays    int
	MaxPerPlayer  int
	SameGameOnly  bool
	ExcludePicked bool
	// RiskMode selects the risk-tolerance filter and ranking ("balanced",
	// "safe", or "longshot"). Zero value resolves to RiskBalanced.
	RiskMode RiskMode
	// SlipLegs are the legs already on the open slip. When set, single-leg
	// highlights rank by how each candidate fits those legs: a candidate that
	// adds a Red finding drops, one that adds a Green finding moves up, and the
	// rest rank by Value score. Legs already on the slip never surface.
	SlipLegs []analyzer.Leg
	// MinHitPct and MaxHitPct optionally filter candidate rows by whole-percent
	// Hit chance (1..99 inclusive). Zero leaves that side unbounded.
	MinHitPct int
	MaxHitPct int
	// Boost optionally filters candidate rows and combos to satisfy a
	// sportsbook profit-boost token's rules.
	Boost *BoostGoal
}

// HighlightSet holds the top single legs and parlay combos for a board slice.
type HighlightSet struct {
	Legs    []LegHighlight
	Parlays []ParlayHighlight
}

// RowToAnalyzerLeg converts a pick-board Row into an analyzer.Leg for scoring.
func RowToAnalyzerLeg(row Row) analyzer.Leg {
	return analyzer.Leg{
		ID:         row.Picked,
		GameID:     row.GameID,
		Market:     row.Market,
		Team:       row.Team,
		PlayerID:   row.PlayerID,
		PlayerName: row.PlayerName,
		Position:   row.Position,
		Side:       row.Side,
		Line:       row.Line,
		Odds:       row.Odds,
	}
}

// SelectHighlights scores cached board rows with analyzer.GradeLeg and
// analyzer.Lint, returning top Good Price legs (widening to Fair Price to fill
// and never Rip Off) and conflict-free 2- and 3-leg combos built from those
// legs. On multi-game slates
// (!opts.SameGameOnly && len(games) > 1), Auto combos stay cross-game and
// SlipLegs fit ranking puts cross-game legs ahead of same-game legs without
// promoting Green stacks. On single-game slates and SameGameOnly, Green-adding
// candidates lead. Combos are skipped on the fit path because they are not
// scored against the open slip.
func SelectHighlights(
	rows []Row,
	games map[string]analyzer.Game,
	_ map[string]analyzer.PlayerStats,
	opts HighlightOptions,
) HighlightSet {
	maxLegs := resolveLimit(opts.MaxLegs, defaultMaxLegs)
	maxParlays := resolveLimit(opts.MaxParlays, defaultMaxParlays)
	maxPerPlayer := resolveLimit(opts.MaxPerPlayer, defaultMaxPerPlayer)
	fitRanked := len(opts.SlipLegs) > 0
	if fitRanked {
		// Combos still price as standalone tickets. Showing one beside an open
		// slip would contradict "Best fits for this slip" when it fights the
		// slip's script, so the fit strip carries single-leg fits only.
		maxParlays = 0
	}

	mode := ParseRiskMode(string(opts.RiskMode))

	if len(rows) == 0 || len(games) == 0 || (maxLegs == 0 && maxParlays == 0) {
		return HighlightSet{}
	}

	boostCtx := resolveHighlightBoost(opts.Boost, opts.SameGameOnly)
	scored := scoreHighlightRows(rows, games, opts, fitRanked, boostCtx)

	targetCount := maxLegs
	if !fitRanked && maxParlays > 0 && targetCount < 2 {
		targetCount = 2
	}
	pool := selectModePool(scored, mode, targetCount, fitRanked)

	multiGame := !boostCtx.sameGameOnly && len(games) > 1
	if boostCtx.active && boostCtx.typ == BoostSGPPlus {
		multiGame = false
	}

	var selectedLegs []LegHighlight
	if fitRanked {
		if len(pool) > maxFitCandidatePool {
			pool = pool[:maxFitCandidatePool]
		}
		selectedLegs = selectTopFitLegs(pool, opts.SlipLegs, games, multiGame, maxLegs, maxPerPlayer, mode)
	} else {
		selectedLegs = selectTopLegs(pool, maxLegs, maxPerPlayer)
	}

	var selectedParlays []ParlayHighlight
	if maxParlays > 0 {
		allow3Leg := mode != RiskSafe || (boostCtx.active && (opts.Boost.MinLegs >= 3 || boostCtx.typ == BoostSGPPlus))
		selectedParlays = selectTopParlays(
			pool,
			games,
			boostCtx.sameGameOnly,
			multiGame,
			maxParlays,
			allow3Leg,
			opts.Boost,
		)
	}

	return HighlightSet{
		Legs:    selectedLegs,
		Parlays: selectedParlays,
	}
}

type highlightBoostCtx struct {
	active       bool
	book         string
	typ          BoostType
	reqGame      string
	minLegOdd    int
	sameGameOnly bool
}

func resolveHighlightBoost(boost *BoostGoal, sameGameOnly bool) highlightBoostCtx {
	ctx := highlightBoostCtx{sameGameOnly: sameGameOnly}
	if boost == nil || !boost.Active() {
		return ctx
	}
	ctx.active = true
	ctx.book = boost.NormalizedBook()
	ctx.typ = boost.NormalizedType()
	ctx.reqGame = strings.TrimSpace(boost.RequiredGameID)
	ctx.minLegOdd = boost.MinLegOdd
	if ctx.typ == BoostSGP {
		ctx.sameGameOnly = true
	}
	return ctx
}

func scoreHighlightRows(
	rows []Row,
	games map[string]analyzer.Game,
	opts HighlightOptions,
	fitRanked bool,
	boostCtx highlightBoostCtx,
) []LegHighlight {
	scored := make([]LegHighlight, 0, len(rows))
	for _, row := range rows {
		if opts.ExcludePicked && row.Picked != 0 {
			continue
		}
		if row.GameID == "" || row.Market == "OTHER" {
			continue
		}
		if boostCtx.active && boostCtx.typ == BoostSGP && boostCtx.reqGame != "" && row.GameID != boostCtx.reqGame {
			continue
		}
		if boostCtx.active && !meetsBoostMinLegOdd(rowBookOdds(row, boostCtx.book), boostCtx.minLegOdd) {
			continue
		}
		game, ok := games[row.GameID]
		if !ok {
			continue
		}
		if fitRanked && matchesSlipLeg(row, opts.SlipLegs) {
			continue
		}
		report := analyzer.GradeLeg(RowToAnalyzerLeg(row), game, true)
		if report.Value.Tag == "" {
			continue
		}
		if !hitPctInBounds(report.Hit, opts.MinHitPct, opts.MaxHitPct) {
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

func rowBookOdds(row Row, book string) int {
	switch strings.ToLower(strings.TrimSpace(book)) {
	case "draftkings":
		if row.DK != nil && row.DK.Odds != 0 {
			return row.DK.Odds
		}
	case "fanduel":
		if row.FD != nil && row.FD.Odds != 0 {
			return row.FD.Odds
		}
	}
	return row.Odds
}

// RowToBoostLeg converts a board Row into a BoostLeg, safely reading optional
// DraftKings and FanDuel book quotes.
func RowToBoostLeg(row Row) BoostLeg {
	leg := BoostLeg{
		GameID: row.GameID,
		Label:  row.Text,
		Odds:   row.Odds,
	}
	if row.DK != nil {
		leg.DKOdds = row.DK.Odds
	}
	if row.FD != nil {
		leg.FDOdds = row.FD.Odds
	}
	return leg
}

func meetsBoostMinLegOdd(odds, minLegOdd int) bool {
	if minLegOdd == 0 {
		return true
	}
	floorDec := parlay.AmericanToDecimal(minLegOdd)
	if floorDec <= 1 {
		return true
	}
	dec := parlay.AmericanToDecimal(odds)
	return dec > 1 && dec+boostFloatEps >= floorDec
}

func selectModePool(scored []LegHighlight, mode RiskMode, targetCount int, fitRanked bool) []LegHighlight {
	switch mode {
	case RiskSafe:
		return selectSafePool(scored, targetCount)
	case RiskLongshot:
		return selectLongshotPool(scored, targetCount)
	default:
		return selectBalancedPool(scored, targetCount, fitRanked)
	}
}

func selectBalancedPool(scored []LegHighlight, targetCount int, fitRanked bool) []LegHighlight {
	pool := filterByTagAndProb(scored, analyzer.PriceTagGood, func(float64) bool { return true })
	if fitRanked || len(pool) < targetCount {
		pool = append(
			pool,
			filterByTagAndProb(scored, analyzer.PriceTagFair, func(float64) bool { return true })...,
		)
	}
	slices.SortStableFunc(pool, compareTaggedLegHighlights)
	return pool
}

func selectSafePool(scored []LegHighlight, targetCount int) []LegHighlight {
	pool := filterByTagAndProb(scored, analyzer.PriceTagGood, func(p float64) bool {
		return p >= safePreferredMinProb
	})
	if len(pool) < targetCount {
		pool = filterByTagAndProb(scored, analyzer.PriceTagGood, func(p float64) bool {
			return p >= safeFallbackMinProb
		})
	}
	if len(pool) < targetCount {
		fair := filterByTagAndProb(scored, analyzer.PriceTagFair, func(p float64) bool {
			return p >= safePreferredMinProb
		})
		if len(pool)+len(fair) < targetCount {
			fair = filterByTagAndProb(scored, analyzer.PriceTagFair, func(p float64) bool {
				return p >= safeFallbackMinProb
			})
		}
		pool = append(pool, fair...)
	}
	slices.SortStableFunc(pool, compareSafeLegHighlights)
	return pool
}

func selectLongshotPool(scored []LegHighlight, targetCount int) []LegHighlight {
	pool := filterByTagAndProb(scored, analyzer.PriceTagGood, func(p float64) bool {
		return p <= longshotPreferredMaxP
	})
	if len(pool) < targetCount {
		pool = filterByTagAndProb(scored, analyzer.PriceTagGood, func(p float64) bool {
			return p < longshotFallbackMaxP
		})
	}
	if len(pool) < targetCount {
		fair := filterByTagAndProb(scored, analyzer.PriceTagFair, func(p float64) bool {
			return p <= longshotPreferredMaxP
		})
		if len(pool)+len(fair) < targetCount {
			fair = filterByTagAndProb(scored, analyzer.PriceTagFair, func(p float64) bool {
				return p < longshotFallbackMaxP
			})
		}
		pool = append(pool, fair...)
	}
	slices.SortStableFunc(pool, compareTaggedLegHighlights)
	return pool
}

func filterByTagAndProb(scored []LegHighlight, tag analyzer.PriceTag, matchProb func(float64) bool) []LegHighlight {
	var out []LegHighlight
	for _, leg := range scored {
		if leg.Report.Value.Tag != tag {
			continue
		}
		if !matchProb(leg.Report.Hit.Prob) {
			continue
		}
		out = append(out, leg)
	}
	return out
}

func compareSafeLegHighlights(a, b LegHighlight) int {
	if c := cmp.Compare(priceTagRank(a.Report.Value.Tag), priceTagRank(b.Report.Value.Tag)); c != 0 {
		return c
	}
	if c := cmp.Compare(b.Report.Hit.Prob, a.Report.Hit.Prob); c != 0 {
		return c
	}
	return compareLegHighlights(a, b)
}

// compareTaggedLegHighlights ranks Good Price ahead of Fair Price before the
// score, so a widened shelf never lets an unmeasured 90 outrank an earned 88.
func compareTaggedLegHighlights(a, b LegHighlight) int {
	if c := cmp.Compare(priceTagRank(a.Report.Value.Tag), priceTagRank(b.Report.Value.Tag)); c != 0 {
		return c
	}
	return compareLegHighlights(a, b)
}

func priceTagRank(tag analyzer.PriceTag) int {
	switch tag {
	case analyzer.PriceTagGood:
		return 0
	case analyzer.PriceTagFair:
		return 1
	default:
		return 2
	}
}

func resolveLimit(val, fallback int) int {
	if val == 0 {
		return fallback
	}
	if val < 0 {
		return 0
	}
	return val
}

func compareLegHighlights(a, b LegHighlight) int {
	if c := cmp.Compare(b.Report.Value.Score, a.Report.Value.Score); c != 0 {
		return c
	}
	if c := cmp.Compare(parlay.AmericanToDecimal(b.Row.Odds), parlay.AmericanToDecimal(a.Row.Odds)); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Row.GameID, b.Row.GameID); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Row.Market, b.Row.Market); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Row.PlayerName, b.Row.PlayerName); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Row.Side, b.Row.Side); c != 0 {
		return c
	}
	return cmp.Compare(a.Row.Team, b.Row.Team)
}

// valueReason names why a leg ranks where it does. The sentence comes from the
// analyzer so the strip never writes grading copy of its own.
func valueReason(report analyzer.LegReport) string {
	if report.Value.Verdict != "" {
		return report.Value.Verdict
	}
	for _, row := range report.Value.Facts() {
		if row.Label != "" {
			return row.Label
		}
	}
	return ""
}

func selectTopLegs(aLegs []LegHighlight, maxLegs, maxPerPlayer int) []LegHighlight {
	if maxLegs == 0 || len(aLegs) == 0 {
		return nil
	}
	out := make([]LegHighlight, 0, min(maxLegs, len(aLegs)))
	for _, cand := range aLegs {
		if conflictsWithSelected(cand.Row, out, maxPerPlayer) {
			continue
		}
		out = append(out, cand)
		if len(out) == maxLegs {
			break
		}
	}
	return out
}

// matchesSlipLeg reports whether a board row is already on the open slip.
func matchesSlipLeg(row Row, slipLegs []analyzer.Leg) bool {
	for _, leg := range slipLegs {
		if rowMatchesAnalyzerLeg(row, leg) {
			return true
		}
	}
	return false
}

// selectTopFitLegs checks each prefiltered candidate against the open slip and
// keeps the candidates that add no Red finding. On multi-game slates it ranks
// cross-game legs ahead of same-game legs without Green promotion; on
// single-game slates and SameGameOnly it puts Green additions first.
func selectTopFitLegs(
	candidates []LegHighlight,
	slipLegs []analyzer.Leg,
	games map[string]analyzer.Game,
	multiGame bool,
	maxLegs, maxPerPlayer int,
	mode RiskMode,
) []LegHighlight {
	if maxLegs == 0 || len(candidates) == 0 || len(slipLegs) == 0 {
		return nil
	}
	slipGames := make(map[string]struct{}, len(slipLegs))
	for _, leg := range slipLegs {
		if leg.GameID != "" {
			slipGames[leg.GameID] = struct{}{}
		}
	}
	fitLegs := make([]LegHighlight, 0, len(candidates))
	for _, cand := range candidates {
		red, greenTitle := candidateLint(slipLegs, cand.Row, games)
		if red {
			continue
		}
		if multiGame {
			_, cand.sameGame = slipGames[cand.Row.GameID]
		} else {
			cand.green = greenTitle != ""
			if greenTitle != "" {
				cand.Reason = greenTitle
			}
		}
		fitLegs = append(fitLegs, cand)
	}
	slices.SortStableFunc(fitLegs, compareFitLegs(mode, multiGame))

	out := make([]LegHighlight, 0, min(maxLegs, len(fitLegs)))
	for _, cand := range fitLegs {
		if conflictsWithSelected(cand.Row, out, maxPerPlayer) {
			continue
		}
		out = append(out, cand)
		if len(out) == maxLegs {
			break
		}
	}
	return out
}

func compareFitLegs(mode RiskMode, multiGame bool) func(a, b LegHighlight) int {
	base := compareTaggedLegHighlights
	if mode == RiskSafe {
		base = compareSafeLegHighlights
	}
	return func(a, b LegHighlight) int {
		if multiGame {
			if a.sameGame != b.sameGame {
				if !a.sameGame {
					return -1
				}
				return 1
			}
		} else if a.green != b.green {
			if a.green {
				return -1
			}
			return 1
		}
		return base(a, b)
	}
}

// candidateLint evaluates the open slip plus one candidate and reports whether
// the candidate adds a Red finding or a Green one. IDs are normalized so
// finding matches stay unambiguous even when the caller built slip legs without
// stored IDs.
func candidateLint(
	slipLegs []analyzer.Leg,
	row Row,
	games map[string]analyzer.Game,
) (red bool, greenTitle string) {
	input := make([]analyzer.Leg, 0, len(slipLegs)+1)
	for i, leg := range slipLegs {
		leg.ID = int64(i + 1)
		input = append(input, leg)
	}
	candidate := RowToAnalyzerLeg(row)
	candidate.ID = int64(len(input) + 1)
	input = append(input, candidate)

	for _, finding := range analyzer.Lint(input, games) {
		if !slices.Contains(finding.LegIDs, candidate.ID) {
			continue
		}
		switch finding.Severity {
		case analyzer.LintRed:
			return true, ""
		case analyzer.LintGreen:
			if greenTitle == "" {
				greenTitle = finding.Title
			}
		}
	}
	return false, greenTitle
}

func conflictsWithSelected(row Row, selected []LegHighlight, maxPerPlayer int) bool {
	candKey := rowSelectionKey(row)
	isPlayer := db.IsPlayerMarket(row.Market) || row.PlayerID != "" || row.PlayerName != ""
	playerCount := 0
	for _, s := range selected {
		if db.SameLineGroup(candKey, rowSelectionKey(s.Row)) {
			return true
		}
		if isPlayer && maxPerPlayer > 0 && db.SamePlayer(candKey, rowSelectionKey(s.Row)) {
			playerCount++
			if playerCount >= maxPerPlayer {
				return true
			}
		}
	}
	return false
}

type parlayCandidate struct {
	highlight ParlayHighlight
	hasStack  bool
}

func selectTopParlays(
	aLegs []LegHighlight,
	games map[string]analyzer.Game,
	sameGameOnly, multiGame bool,
	maxParlays int,
	allow3Leg bool,
	boost *BoostGoal,
) []ParlayHighlight {
	aPool := boundedUniqueLinePool(aLegs, maxComboPoolA)
	if len(aPool) < 2 {
		return nil
	}

	candidates := collectAParlayCandidates(aPool, games, sameGameOnly, multiGame, allow3Leg, boost)
	if len(candidates) == 0 {
		return nil
	}

	slices.SortStableFunc(candidates, compareParlayCandidates)

	out := make([]ParlayHighlight, 0, min(maxParlays, len(candidates)))
	for _, cand := range candidates {
		if sharesMoreThanOneLeg(cand.highlight.Legs, out) {
			continue
		}
		out = append(out, cand.highlight)
		if len(out) == maxParlays {
			break
		}
	}
	return out
}

func collectAParlayCandidates(
	aPool []LegHighlight,
	games map[string]analyzer.Game,
	sameGameOnly, multiGame bool,
	allow3Leg bool,
	boost *BoostGoal,
) []parlayCandidate {
	var candidates []parlayCandidate

	// 2-leg combos from the A Value pool.
	for i := range aPool {
		for j := i + 1; j < len(aPool); j++ {
			legs := []LegHighlight{aPool[i], aPool[j]}
			if !validCombo(legs, sameGameOnly, multiGame) {
				continue
			}
			if cand, ok := scoreCombo(legs, games, boost); ok {
				candidates = append(candidates, cand)
			}
		}
	}

	if !allow3Leg {
		return candidates
	}

	// 3-leg combos from the A Value pool.
	for i := range aPool {
		for j := i + 1; j < len(aPool); j++ {
			if sameGameOnly && aPool[i].Row.GameID != aPool[j].Row.GameID {
				continue
			}
			if multiGame && aPool[i].Row.GameID == aPool[j].Row.GameID {
				continue
			}
			if db.SameLineGroup(rowSelectionKey(aPool[i].Row), rowSelectionKey(aPool[j].Row)) {
				continue
			}
			for k := j + 1; k < len(aPool); k++ {
				legs := []LegHighlight{aPool[i], aPool[j], aPool[k]}
				if !validCombo(legs, sameGameOnly, multiGame) {
					continue
				}
				if cand, ok := scoreCombo(legs, games, boost); ok {
					candidates = append(candidates, cand)
				}
			}
		}
	}

	return candidates
}

func boundedUniqueLinePool(legs []LegHighlight, limit int) []LegHighlight {
	if limit <= 0 || len(legs) == 0 {
		return nil
	}
	pool := make([]LegHighlight, 0, min(limit, len(legs)))
	for _, leg := range legs {
		key := rowSelectionKey(leg.Row)
		dup := false
		for _, existing := range pool {
			if db.SameLineGroup(key, rowSelectionKey(existing.Row)) {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		pool = append(pool, leg)
		if len(pool) == limit {
			break
		}
	}
	return pool
}

func validCombo(legs []LegHighlight, sameGameOnly, multiGame bool) bool {
	if len(legs) < 2 {
		return false
	}
	firstGame := legs[0].Row.GameID
	for i := range legs {
		if sameGameOnly && legs[i].Row.GameID != firstGame {
			return false
		}
		ki := rowSelectionKey(legs[i].Row)
		for j := i + 1; j < len(legs); j++ {
			if multiGame && legs[i].Row.GameID == legs[j].Row.GameID {
				return false
			}
			if db.SameLineGroup(ki, rowSelectionKey(legs[j].Row)) {
				return false
			}
		}
	}
	return true
}

func scoreCombo(
	legs []LegHighlight,
	games map[string]analyzer.Game,
	boost *BoostGoal,
) (parlayCandidate, bool) {
	boostActive := boost != nil && boost.Active()
	var combinedOdds int
	if boostActive {
		boostLegs := make([]BoostLeg, len(legs))
		for i, leg := range legs {
			boostLegs[i] = RowToBoostLeg(leg.Row)
		}
		status := EvaluateBoostGoal(*boost, boostLegs)
		if !status.Eligible {
			return parlayCandidate{}, false
		}
		combinedOdds = status.CombinedAmerican
	}

	analyzerLegs := make([]analyzer.Leg, len(legs))
	parlayLegs := make([]parlay.Leg, len(legs))
	for i, leg := range legs {
		al := RowToAnalyzerLeg(leg.Row)
		al.ID = int64(i + 1)
		analyzerLegs[i] = al
		parlayLegs[i] = parlay.Leg{
			Decimal: parlay.AmericanToDecimal(leg.Row.Odds),
			Result:  parlay.Pending,
		}
	}

	review := analyzer.ReviewSlip(analyzerLegs, games)
	if !review.Build.Scored {
		return parlayCandidate{}, false
	}
	for _, finding := range review.Lints {
		if finding.Severity == analyzer.LintRed {
			return parlayCandidate{}, false
		}
	}

	stackRule := ""
	for _, finding := range review.Lints {
		if finding.Severity != analyzer.LintGreen {
			continue
		}
		switch finding.Code {
		case "shootout_stack", "clock_drain_stack":
			stackRule = finding.Code
		}
	}

	label := fmt.Sprintf("%d-leg combo", len(legs))
	switch stackRule {
	case "shootout_stack":
		label = "Shootout stack"
	case "clock_drain_stack":
		label = "Clock-drain stack"
	}

	if !boostActive {
		combinedOdds = parlay.DecimalToAmerican(parlay.CombinedOdds(parlayLegs))
	}

	return parlayCandidate{
		hasStack: stackRule != "",
		highlight: ParlayHighlight{
			Legs:         legs,
			Build:        review.Build,
			Cut:          review.Cut,
			CombinedOdds: combinedOdds,
			Label:        label,
			Reason:       review.Cut.Headline,
		},
	}, true
}

func compareParlayCandidates(a, b parlayCandidate) int {
	if c := cmp.Compare(b.highlight.Build.Score, a.highlight.Build.Score); c != 0 {
		return c
	}
	if a.hasStack != b.hasStack {
		if a.hasStack {
			return -1
		}
		return 1
	}
	if c := cmp.Compare(
		parlay.AmericanToDecimal(b.highlight.CombinedOdds),
		parlay.AmericanToDecimal(a.highlight.CombinedOdds),
	); c != 0 {
		return c
	}
	if c := cmp.Compare(len(a.highlight.Legs), len(b.highlight.Legs)); c != 0 {
		return c
	}
	for i := range a.highlight.Legs {
		if c := compareLegHighlights(a.highlight.Legs[i], b.highlight.Legs[i]); c != 0 {
			return c
		}
	}
	return 0
}

func sharesMoreThanOneLeg(legs []LegHighlight, selected []ParlayHighlight) bool {
	for _, existing := range selected {
		shared := 0
		for _, l := range legs {
			kl := rowSelectionKey(l.Row)
			for _, e := range existing.Legs {
				if db.SameSelection(kl, rowSelectionKey(e.Row)) {
					shared++
					if shared > 1 {
						return true
					}
					break
				}
			}
		}
	}
	return false
}

// RowHitPct returns a board row's whole-percent Hit chance (1..99) from its
// analyzer report. Unpriced OTHER rows return (0, false).
func RowHitPct(row Row) (int, bool) {
	if row.Market == "OTHER" && row.Odds == 0 {
		return 0, false
	}
	return probToHitPct(row.Report.Hit)
}

func probToHitPct(hit analyzer.HitChance) (int, bool) {
	if !(hit.Prob > 0 && hit.Prob < 1) || math.IsNaN(hit.Prob) || math.IsInf(hit.Prob, 0) {
		return 0, false
	}
	pct := min(max(int(math.Round(hit.Prob*100)), 1), 99)
	return pct, true
}

func hitPctInBounds(hit analyzer.HitChance, minPct, maxPct int) bool {
	if minPct <= 0 && maxPct <= 0 {
		return true
	}
	pct, ok := probToHitPct(hit)
	if !ok {
		return false
	}
	if minPct > 0 && pct < minPct {
		return false
	}
	if maxPct > 0 && pct > maxPct {
		return false
	}
	return true
}
