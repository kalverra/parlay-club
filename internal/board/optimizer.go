package board

import (
	"cmp"
	"fmt"
	"math"
	"math/bits"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

const (
	defaultOptMaxParlays          = 2
	defaultOptMaxPerPlayer        = 1
	defaultOptMaxPerGame          = 2
	defaultOptMultiGameMaxPerGame = 1

	minOptTargetLegs   = 2
	maxOptTargetLegs   = 6
	maxOptPool         = 16
	maxOptPoolPerGame  = 3
	maxLeafEvaluations = 2500
	maxTopOptLeaves    = 64

	optLongshotHoldFreePct = 0.25
)

// OptimizeOptions configures how OptimizeParlays builds multi-leg combos
// around optional existing open-slip legs. Zero values for MaxParlays and
// MaxPerPlayer select defaults (2 parlays, 1 per player); MaxPerGame == 0
// defaults to 1 per game on multi-game slates (falling back to 2 when the
// slate cannot fill TargetLegs) and disables the cap on single-game slates or
// when SameGameOnly is true. Negative values disable that cap.
type OptimizeOptions struct {
	TargetLegs    int // valid range [2, 6]; total legs including SlipLegs
	MaxParlays    int // default 2
	MaxPerPlayer  int // default 1
	MaxPerGame    int // default 1 on multi-game slates (fallback 2); 0 disables on single-game/SameGameOnly
	SameGameOnly  bool
	ExcludePicked bool
	RiskMode      RiskMode
	SlipLegs      []analyzer.Leg // existing open-slip legs to build around
	// MinHitPct and MaxHitPct optionally filter candidate rows by whole-percent
	// Hit chance (1..99 inclusive). Zero leaves that side unbounded.
	MinHitPct int
	MaxHitPct int
	// Boost optionally constrains candidate rows and returned combos to
	// satisfy a sportsbook profit-boost token's rules.
	Boost *BoostGoal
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
// Grade, Cut, and CombinedOdds reflect the full combined ticket.
func OptimizeParlays(
	rows []Row,
	games map[string]analyzer.Game,
	opts OptimizeOptions,
) []ParlayHighlight {
	boostActive := opts.Boost != nil && opts.Boost.Active()
	boostType := BoostAny
	reqGame := ""
	if boostActive {
		boostType = opts.Boost.NormalizedType()
		reqGame = strings.TrimSpace(opts.Boost.RequiredGameID)
		opts.TargetLegs = resolveBoostTargetLegs(opts.TargetLegs, *opts.Boost)
		if boostType == BoostSGP {
			opts.SameGameOnly = true
		}
		if !slipLegsMeetBoostFloor(opts.SlipLegs, *opts.Boost) {
			return nil
		}
	}

	need := opts.TargetLegs - len(opts.SlipLegs)
	if opts.TargetLegs < minOptTargetLegs || opts.TargetLegs > maxOptTargetLegs || need <= 0 {
		return nil
	}

	maxParlays := resolveLimit(opts.MaxParlays, defaultOptMaxParlays)
	maxPerPlayer := resolveLimit(opts.MaxPerPlayer, defaultOptMaxPerPlayer)
	if maxParlays == 0 || len(rows) == 0 || len(games) == 0 {
		return nil
	}

	multiGame := !opts.SameGameOnly && len(games) > 1
	maxPerGame := resolveOptimizerMaxPerGame(opts.MaxPerGame, opts.SameGameOnly, multiGame)
	if boostActive && boostType == BoostSGPPlus && opts.MaxPerGame == 0 {
		maxPerGame = defaultOptMaxPerGame
	}

	lockedGameID, ok := resolveLockedGameID(opts.SameGameOnly, boostActive, boostType, reqGame, opts.SlipLegs)
	if !ok {
		return nil
	}

	mode := ParseRiskMode(string(opts.RiskMode))
	scored := scoreOptimizerRows(rows, games, opts, lockedGameID)
	if len(scored) < need {
		return nil
	}

	modePool := selectModePool(scored, mode, need, false)
	candidates := runOptimizerSearch(modePool, games, opts, mode, need, maxPerPlayer, maxPerGame)
	if len(candidates) == 0 && opts.MaxPerGame == 0 && multiGame && (!boostActive || boostType != BoostSGPPlus) {
		candidates = runOptimizerSearch(modePool, games, opts, mode, need, maxPerPlayer, defaultOptMaxPerGame)
	}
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

func resolveBoostTargetLegs(requested int, goal BoostGoal) int {
	if requested == 0 {
		minForType := minOptTargetLegs
		if goal.NormalizedType() == BoostSGPPlus {
			minForType = 3
		}
		return max(goal.MinLegs, minForType)
	}
	return max(requested, goal.MinLegs)
}

func resolveLockedGameID(
	sameGameOnly, boostActive bool,
	boostType BoostType,
	reqGame string,
	slipLegs []analyzer.Leg,
) (string, bool) {
	lockedGameID := ""
	if boostActive && boostType == BoostSGP && reqGame != "" {
		lockedGameID = reqGame
	} else if sameGameOnly && len(slipLegs) > 0 {
		lockedGameID = slipLegs[0].GameID
	}
	if lockedGameID != "" {
		for _, leg := range slipLegs {
			if leg.GameID != lockedGameID {
				return "", false
			}
		}
	}
	if boostActive && sameGameOnly && reqGame != "" && lockedGameID != "" && lockedGameID != reqGame {
		return "", false
	}
	return lockedGameID, true
}

func slipLegsMeetBoostFloor(slipLegs []analyzer.Leg, goal BoostGoal) bool {
	if len(slipLegs) == 0 || goal.MinLegOdd == 0 {
		return true
	}
	for _, leg := range slipLegs {
		if !meetsBoostMinLegOdd(leg.Odds, goal.MinLegOdd) {
			return false
		}
	}
	return true
}

func analyzerLegToBoostLeg(leg analyzer.Leg) BoostLeg {
	return BoostLeg{
		GameID: leg.GameID,
		Odds:   leg.Odds,
	}
}

func resolveOptimizerMaxPerGame(requested int, sameGameOnly, multiGame bool) int {
	if sameGameOnly {
		return 0
	}
	if requested == 0 {
		if multiGame {
			return defaultOptMultiGameMaxPerGame
		}
		return 0
	}
	return resolveLimit(requested, 0)
}

func runOptimizerSearch(
	modePool []LegHighlight,
	games map[string]analyzer.Game,
	opts OptimizeOptions,
	mode RiskMode,
	need, maxPerPlayer, maxPerGame int,
) []optCandidate {
	pool := buildOptimizerPool(modePool, opts.SlipLegs, games, opts.SameGameOnly, maxPerPlayer, maxPerGame, opts.Boost)
	if len(pool) < need {
		return nil
	}
	return searchOptimizerCombos(pool, games, opts, mode, need, maxPerPlayer, maxPerGame)
}

func scoreOptimizerRows(
	rows []Row,
	games map[string]analyzer.Game,
	opts OptimizeOptions,
	lockedGameID string,
) []LegHighlight {
	scored := make([]LegHighlight, 0, len(rows))
	hasSlip := len(opts.SlipLegs) > 0
	boostActive := opts.Boost != nil && opts.Boost.Active()
	boostBook := ""
	if boostActive {
		boostBook = opts.Boost.NormalizedBook()
	}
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
		if boostActive && !meetsBoostMinLegOdd(rowBookOdds(row, boostBook), opts.Boost.MinLegOdd) {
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

func buildOptimizerPool(
	modePool []LegHighlight,
	slipLegs []analyzer.Leg,
	games map[string]analyzer.Game,
	sameGameOnly bool,
	maxPerPlayer, maxPerGame int,
	boost *BoostGoal,
) []LegHighlight {
	pool := make([]LegHighlight, 0, min(maxOptPool, len(modePool)))
	gameCounts := make(map[string]int)
	hasSlip := len(slipLegs) > 0

	canAdd := func(cand LegHighlight) bool {
		if cand.Report.Value.Tag == analyzer.PriceTagRipOff {
			return false
		}
		if !sameGameOnly && gameCounts[cand.Row.GameID] >= maxOptPoolPerGame {
			return false
		}
		if inLineGroupPool(rowSelectionKey(cand.Row), pool) {
			return false
		}
		if hasSlip {
			if conflictsWithSlip(cand.Row, slipLegs, maxPerPlayer, maxPerGame) {
				return false
			}
			if red, _ := candidateLint(slipLegs, cand.Row, games); red {
				return false
			}
		}
		return true
	}

	addFromGame := func(targetGame string, limit int) {
		for _, cand := range modePool {
			if len(pool) == maxOptPool || gameCounts[targetGame] >= limit {
				return
			}
			if cand.Row.GameID != targetGame || !canAdd(cand) {
				continue
			}
			pool = append(pool, cand)
			gameCounts[targetGame]++
		}
	}

	if boost != nil && boost.Active() && !sameGameOnly {
		reqGame := strings.TrimSpace(boost.RequiredGameID)
		if reqGame != "" && !slipLegsHaveGame(slipLegs, reqGame) {
			addFromGame(reqGame, maxOptPoolPerGame)
		}
		if boost.NormalizedType() == BoostSGPPlus {
			if sgpGame := pickSGPPlusSeedGame(modePool, slipLegs, canAdd, reqGame); sgpGame != "" {
				addFromGame(sgpGame, 2)
			}
		}
	}

	for _, cand := range modePool {
		if len(pool) == maxOptPool {
			break
		}
		if !canAdd(cand) {
			continue
		}
		pool = append(pool, cand)
		gameCounts[cand.Row.GameID]++
	}
	return pool
}

func slipLegsHaveGame(slipLegs []analyzer.Leg, gameID string) bool {
	for _, leg := range slipLegs {
		if leg.GameID == gameID {
			return true
		}
	}
	return false
}

func pickSGPPlusSeedGame(
	modePool []LegHighlight,
	slipLegs []analyzer.Leg,
	canAdd func(LegHighlight) bool,
	reqGame string,
) string {
	slipCounts := make(map[string]int, len(slipLegs))
	for _, leg := range slipLegs {
		if leg.GameID != "" {
			slipCounts[leg.GameID]++
			if slipCounts[leg.GameID] >= 2 {
				return ""
			}
		}
	}
	candCounts := make(map[string]int)
	for _, cand := range modePool {
		if !canAdd(cand) {
			continue
		}
		gid := cand.Row.GameID
		candCounts[gid]++
		if candCounts[gid]+slipCounts[gid] >= 2 && (reqGame == "" || gid == reqGame) {
			return gid
		}
	}
	for _, cand := range modePool {
		gid := cand.Row.GameID
		if candCounts[gid]+slipCounts[gid] >= 2 {
			return gid
		}
	}
	return ""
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

type optPoolItem struct {
	leg             analyzer.Leg
	boostLeg        BoostLeg
	report          analyzer.LegReport
	decimal         float64
	hitProb         float64
	gameIdx         int
	isPlayer        bool
	slipPlayerCount int
	samePlayerMask  uint32
	redMask         uint32
}

type optLeaf struct {
	indices  [maxOptTargetLegs]int
	preScore float64
}

type optSearchState struct {
	items           []optPoolItem
	ticketLegs      []analyzer.Leg
	ticketBoostLegs []BoostLeg
	ticketReports   []analyzer.LegReport
	gameCounts      [maxOptPool + maxOptTargetLegs]int
	pairGreen       [maxOptPool][maxOptPool]int
	pairYellow      [maxOptPool][maxOptPool]int
	itemYellow      []int
	slipGreen       [maxOptPool]int
	slipYellow      [maxOptPool]int
	slipGradedSum   int
	slipGradedCount int
	slipPricedCount int
	slipDec         float64
	slipProb        float64
}

func newOptSearchState(
	pool []LegHighlight,
	games map[string]analyzer.Game,
	slipLegs []analyzer.Leg,
	need int,
) *optSearchState {
	poolLen := len(pool)
	s := &optSearchState{
		items:           make([]optPoolItem, poolLen),
		ticketLegs:      make([]analyzer.Leg, len(slipLegs)+need),
		ticketBoostLegs: make([]BoostLeg, len(slipLegs)+need),
		ticketReports:   make([]analyzer.LegReport, len(slipLegs)+need),
		slipDec:         1.0,
		slipProb:        1.0,
	}
	gameIndex := make(map[string]int, poolLen+len(slipLegs))

	getGameIdx := func(gameID string) int {
		if idx, ok := gameIndex[gameID]; ok {
			return idx
		}
		idx := len(gameIndex)
		gameIndex[gameID] = idx
		return idx
	}

	s.initSlipLegs(slipLegs, games, getGameIdx)
	s.initPoolItems(pool, slipLegs, getGameIdx)
	s.precomputeLintMasks(slipLegs, games)
	return s
}

func (s *optSearchState) initSlipLegs(
	slipLegs []analyzer.Leg,
	games map[string]analyzer.Game,
	getGameIdx func(string) int,
) {
	for i, leg := range slipLegs {
		leg.ID = int64(i + 1)
		s.ticketLegs[i] = leg
		s.ticketBoostLegs[i] = analyzerLegToBoostLeg(leg)
		game, ok := games[leg.GameID]
		rep := analyzer.GradeLeg(leg, game, ok && leg.GameID != "")
		s.ticketReports[i] = rep
		if rep.Value.Tag != "" {
			s.slipGradedSum += rep.Value.Score
			s.slipGradedCount++
		}
		if dec := parlay.AmericanToDecimal(leg.Odds); dec > 1 {
			s.slipDec *= dec
			s.slipPricedCount++
		}
		if rep.Hit.Prob > 0 {
			s.slipProb *= rep.Hit.Prob
		}
		if gIdx := getGameIdx(leg.GameID); gIdx < len(s.gameCounts) {
			s.gameCounts[gIdx]++
		}
	}
}

func (s *optSearchState) initPoolItems(
	pool []LegHighlight,
	slipLegs []analyzer.Leg,
	getGameIdx func(string) int,
) {
	poolKeys := make([]db.SelectionKey, len(pool))
	slipKeys := make([]db.SelectionKey, len(slipLegs))
	for i, leg := range slipLegs {
		slipKeys[i] = analyzerLegSelectionKey(leg)
	}

	for i, cand := range pool {
		al := RowToAnalyzerLeg(cand.Row)
		prob := cand.Report.Hit.Prob
		if prob <= 0 {
			prob = 1.0
		}
		isPlayer := db.IsPlayerMarket(cand.Row.Market) || cand.Row.PlayerID != "" || cand.Row.PlayerName != ""
		poolKeys[i] = rowSelectionKey(cand.Row)
		slipCount := 0
		if isPlayer {
			for _, sk := range slipKeys {
				if db.SamePlayer(poolKeys[i], sk) {
					slipCount++
				}
			}
		}
		s.items[i] = optPoolItem{
			leg:             al,
			boostLeg:        RowToBoostLeg(cand.Row),
			report:          cand.Report,
			decimal:         parlay.AmericanToDecimal(al.Odds),
			hitProb:         prob,
			gameIdx:         getGameIdx(cand.Row.GameID),
			isPlayer:        isPlayer,
			slipPlayerCount: slipCount,
		}
	}

	for i := range pool {
		if !s.items[i].isPlayer {
			continue
		}
		for j := i + 1; j < len(pool); j++ {
			if !s.items[j].isPlayer {
				continue
			}
			if db.SamePlayer(poolKeys[i], poolKeys[j]) {
				s.items[i].samePlayerMask |= uint32(1) << j
				s.items[j].samePlayerMask |= uint32(1) << i
			}
		}
	}
}

func (s *optSearchState) precomputeLintMasks(slipLegs []analyzer.Leg, games map[string]analyzer.Game) {
	poolLen := len(s.items)
	s.itemYellow = make([]int, poolLen)
	var singleLeg [1]analyzer.Leg
	for i := range poolLen {
		singleLeg[0] = s.items[i].leg
		singleLeg[0].ID = 1
		_, yCount := countLintStacksAndYellows(analyzer.Lint(singleLeg[:], games))
		s.itemYellow[i] = yCount
	}

	var pairLegs [2]analyzer.Leg
	for i := range poolLen {
		for j := i + 1; j < poolLen; j++ {
			if s.items[i].gameIdx != s.items[j].gameIdx {
				continue
			}
			pairLegs[0] = s.items[i].leg
			pairLegs[0].ID = 1
			pairLegs[1] = s.items[j].leg
			pairLegs[1].ID = 2
			findings := analyzer.Lint(pairLegs[:], games)
			gCount, yCount := countLintStacksAndYellows(findings)
			if hasRedLint(findings) {
				s.items[i].redMask |= uint32(1) << j
				s.items[j].redMask |= uint32(1) << i
			}
			s.pairGreen[i][j] = gCount
			s.pairGreen[j][i] = gCount
			pairY := max(0, yCount-s.itemYellow[i]-s.itemYellow[j])
			s.pairYellow[i][j] = pairY
			s.pairYellow[j][i] = pairY
		}
	}

	if len(slipLegs) == 0 {
		return
	}
	baseG, baseY := countLintStacksAndYellows(analyzer.Lint(s.ticketLegs[:len(slipLegs)], games))
	buf := make([]analyzer.Leg, len(slipLegs)+1)
	copy(buf, s.ticketLegs[:len(slipLegs)])
	for i := range poolLen {
		buf[len(slipLegs)] = s.items[i].leg
		buf[len(slipLegs)].ID = int64(len(slipLegs) + 1)
		g, y := countLintStacksAndYellows(analyzer.Lint(buf, games))
		if g > baseG {
			s.slipGreen[i] = g - baseG
		}
		s.slipYellow[i] = max(0, y-baseY-s.itemYellow[i])
	}
}

func (s *optSearchState) leafPairCounts(chosenIdx *[maxOptTargetLegs]int, need int) (greenStacks, yellowCount int) {
	for a := range need {
		ia := chosenIdx[a]
		greenStacks += s.slipGreen[ia]
		yellowCount += s.itemYellow[ia] + s.slipYellow[ia]
		for b := a + 1; b < need; b++ {
			ib := chosenIdx[b]
			greenStacks += s.pairGreen[ia][ib]
			yellowCount += s.pairYellow[ia][ib]
		}
	}
	return greenStacks, yellowCount
}

func recordTopOptLeaf(
	topLeaves []optLeaf,
	minIdx *int,
	minScore *float64,
	chosenIdx [maxOptTargetLegs]int,
	preScore float64,
) []optLeaf {
	if len(topLeaves) < maxTopOptLeaves {
		topLeaves = append(topLeaves, optLeaf{indices: chosenIdx, preScore: preScore})
		if preScore < *minScore {
			*minScore = preScore
			*minIdx = len(topLeaves) - 1
		}
		return topLeaves
	}
	if preScore <= *minScore {
		return topLeaves
	}
	topLeaves[*minIdx] = optLeaf{indices: chosenIdx, preScore: preScore}
	*minIdx = 0
	*minScore = topLeaves[0].preScore
	for k := 1; k < len(topLeaves); k++ {
		if topLeaves[k].preScore < *minScore {
			*minScore = topLeaves[k].preScore
			*minIdx = k
		}
	}
	return topLeaves
}

func searchOptimizerCombos(
	pool []LegHighlight,
	games map[string]analyzer.Game,
	opts OptimizeOptions,
	mode RiskMode,
	need, maxPerPlayer, maxPerGame int,
) []optCandidate {
	s := newOptSearchState(pool, games, opts.SlipLegs, need)
	poolLen := len(pool)
	slipLen := len(opts.SlipLegs)

	topLeaves := make([]optLeaf, 0, maxTopOptLeaves)
	minLeafIdx := 0
	minLeafScore := math.Inf(1)

	var chosenIdx [maxOptTargetLegs]int
	var chosenMask uint32
	leafEvaluations := 0

	var dfs func(
		start, depth, firstGameIdx, gradedSum, gradedCount, pricedCount int,
		dec, prob float64,
	)
	dfs = func(
		start, depth, firstGameIdx, gradedSum, gradedCount, pricedCount int,
		dec, prob float64,
	) {
		for i := start; i < poolLen; i++ {
			if leafEvaluations >= maxLeafEvaluations || depth+(poolLen-i) < need {
				return
			}
			item := &s.items[i]
			if chosenMask&item.redMask != 0 {
				continue
			}
			if opts.SameGameOnly && depth > 0 && item.gameIdx != firstGameIdx {
				continue
			}
			if maxPerPlayer > 0 && item.isPlayer &&
				(bits.OnesCount32(chosenMask&item.samePlayerMask)+item.slipPlayerCount) >= maxPerPlayer {
				continue
			}
			if !opts.SameGameOnly && maxPerGame > 0 && s.gameCounts[item.gameIdx] >= maxPerGame {
				continue
			}

			chosenMask |= uint32(1) << i
			chosenIdx[depth] = i
			s.gameCounts[item.gameIdx]++

			nextLeg := item.leg
			nextLeg.ID = int64(slipLen + depth + 1)
			s.ticketLegs[slipLen+depth] = nextLeg
			s.ticketBoostLegs[slipLen+depth] = item.boostLeg
			s.ticketReports[slipLen+depth] = item.report

			nextGradedSum, nextGradedCount := gradedSum, gradedCount
			if item.report.Value.Tag != "" {
				nextGradedSum += item.report.Value.Score
				nextGradedCount++
			}
			nextDec, nextPriced := dec, pricedCount
			if item.decimal > 1 {
				nextDec *= item.decimal
				nextPriced++
			}
			nextProb := prob * item.hitProb
			nextFirstGame := firstGameIdx
			if depth == 0 {
				nextFirstGame = item.gameIdx
			}

			if depth+1 == need {
				leafEvaluations++
				if opts.Boost != nil && opts.Boost.Active() &&
					!EvaluateBoostGoal(*opts.Boost, s.ticketBoostLegs).Eligible {
					goto backtrack
				}
				greenStacks, yellowCount := s.leafPairCounts(&chosenIdx, need)
				ticketHold := analyzer.TicketHoldPct(s.ticketLegs, s.ticketReports, games)
				parlayScore := analyzer.ScoreParlay(
					nextGradedSum, nextGradedCount, nextPriced,
					nextDec, ticketHold, 0,
				)
				preScore := optimizerObjectiveScore(
					mode, opts.TargetLegs, parlayScore, nextProb,
					ticketHold, nextDec, greenStacks, yellowCount,
				)
				topLeaves = recordTopOptLeaf(topLeaves, &minLeafIdx, &minLeafScore, chosenIdx, preScore)
			} else {
				dfs(
					i+1, depth+1, nextFirstGame,
					nextGradedSum, nextGradedCount, nextPriced,
					nextDec, nextProb,
				)
			}

		backtrack:
			s.gameCounts[item.gameIdx]--
			chosenMask &^= uint32(1) << i
		}
	}

	dfs(0, 0, -1, s.slipGradedSum, s.slipGradedCount, s.slipPricedCount, s.slipDec, s.slipProb)

	chosen := make([]LegHighlight, need)
	candidates := make([]optCandidate, 0, len(topLeaves))
	for _, leaf := range topLeaves {
		for d := range need {
			idx := leaf.indices[d]
			chosen[d] = pool[idx]
			al := s.items[idx].leg
			al.ID = int64(slipLen + d + 1)
			s.ticketLegs[slipLen+d] = al
			s.ticketBoostLegs[slipLen+d] = s.items[idx].boostLeg
		}
		if scored, ok := scoreOptimizerCombo(chosen, s.ticketLegs, s.ticketBoostLegs, games, opts, mode); ok {
			candidates = append(candidates, scored)
		}
	}
	return candidates
}

func countLintStacksAndYellows(findings []analyzer.LintFinding) (greenStacks, yellowCount int) {
	for _, f := range findings {
		switch f.Severity {
		case analyzer.LintGreen:
			switch f.Code {
			case "shootout_stack", "clock_drain_stack", "pass_catch_stack",
				"fav_rb_td", "quiet_game_stack", "dog_passing_stack":
				greenStacks++
			}
		case analyzer.LintYellow, analyzer.LintNote:
			yellowCount++
		}
	}
	return greenStacks, yellowCount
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
	ticketBoostLegs []BoostLeg,
	games map[string]analyzer.Game,
	opts OptimizeOptions,
	mode RiskMode,
) (optCandidate, bool) {
	boostActive := opts.Boost != nil && opts.Boost.Active()
	var boostStatus BoostStatus
	if boostActive {
		boostStatus = EvaluateBoostGoal(*opts.Boost, ticketBoostLegs)
		if !boostStatus.Eligible {
			return optCandidate{}, false
		}
	}

	review := analyzer.ReviewSlip(ticketLegs, games)
	if !review.Build.Scored || hasRedLint(review.Lints) {
		return optCandidate{}, false
	}

	jointHitProb := 1.0
	for _, lr := range review.Legs {
		if lr.Hit.Prob > 0 {
			jointHitProb *= lr.Hit.Prob
		}
	}
	ticketHold := analyzer.TicketHoldPct(ticketLegs, review.Legs, games)
	greenStacks, yellowCount := countLintStacksAndYellows(review.Lints)

	var combinedDecimal float64
	var combinedOdds int
	if boostActive {
		combinedDecimal = boostStatus.CombinedDecimal
		combinedOdds = boostStatus.CombinedAmerican
	} else {
		parlayLegs := make([]parlay.Leg, len(ticketLegs))
		for i, leg := range ticketLegs {
			parlayLegs[i] = parlay.Leg{
				Decimal: parlay.AmericanToDecimal(leg.Odds),
				Result:  parlay.Pending,
			}
		}
		combinedDecimal = parlay.CombinedOdds(parlayLegs)
		combinedOdds = parlay.DecimalToAmerican(combinedDecimal)
	}

	score := optimizerObjectiveScore(
		mode,
		opts.TargetLegs,
		review.Build.Score,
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
			Build:        review.Build,
			Cut:          review.Cut,
			CombinedOdds: combinedOdds,
			Label:        optimizerComboLabel(opts.TargetLegs, len(opts.SlipLegs), mode),
			Reason:       review.Cut.Headline,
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
	if c := cmp.Compare(b.highlight.Build.Score, a.highlight.Build.Score); c != 0 {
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
