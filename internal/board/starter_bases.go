package board

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// StarterStyle names one deterministic starter-parlay shelf style.
type StarterStyle string

// The five starter base styles in stable shelf order.
const (
	StyleCleanLines      StarterStyle = "clean_lines"
	StylePriceShopper    StarterStyle = "price_shopper"
	StyleGameScriptStack StarterStyle = "game_script_stack"
	StyleAllDaySweat     StarterStyle = "all_day_sweat"
	StyleHonestLongshot  StarterStyle = "honest_longshot"
)

const (
	defaultStarterMaxBases  = 4
	maxStarterLegs          = 6
	maxStarterLinesPool     = 12
	maxStarterValuePool     = 16
	maxStarterByGamePool    = 10
	maxStarterByWindowPool  = 4
	maxStarterSwingPool     = 12
	maxStarterValuePerGame  = 3
	maxStarterComboEvals    = 2500
	starterSGPTaxNote       = "Same-game legs pay less than straight math after the book's SGP tax."
	starterLongshotBandMax  = 45
	starterLongshotWidenMax = 50
	starterLongshotBandMin  = 20
)

var starterStyleOrder = []StarterStyle{
	StyleCleanLines,
	StylePriceShopper,
	StyleGameScriptStack,
	StyleAllDaySweat,
	StyleHonestLongshot,
}

var starterWindowPreference = []string{
	"Early", "Late", "SNF", "MNF", "TNF", "Sat", "Intl",
}

var starterGreenStackCodes = map[string]bool{
	"shootout_stack":    true,
	"pass_catch_stack":  true,
	"clock_drain_stack": true,
	"dog_passing_stack": true,
	"quiet_game_stack":  true,
}

// StarterBaseOptions configures BuildStarterBases.
type StarterBaseOptions struct {
	MaxBases        int    // default 4
	MaxLegs         int    // 0 => style natural length (2..3); >0 caps newly added legs (Co-Op remaining slots)
	ExactLegs       int    // >0 locks newly added leg count (Versus remaining slots)
	SameGameOnly    bool   // true on #pick-detail or SGP Boost
	LockedGameID    string // explicit single-game lock; SlipLegs may live in other games
	ExcludePicked   bool
	SlipLegs        []analyzer.Leg // existing viewer-visible legs to avoid Red conflicts against
	MinHitPct       int            // Versus per-leg min (0 = unbounded)
	MaxHitPct       int            // Versus per-leg max (0 = unbounded)
	TicketMinHitPct int            // Versus whole-ticket min (0 = unbounded)
	TicketMaxHitPct int            // Versus whole-ticket max (0 = unbounded)
	Boost           *BoostGoal
}

// StarterBase is one named, deterministic starter parlay shelf entry.
type StarterBase struct {
	Style          StarterStyle
	Name           string
	Tagline        string
	Legs           []LegHighlight // newly suggested legs only
	Grade          analyzer.ParlayGrade
	CombinedOdds   int
	CombinedProb   float64            // fair/implied joint Hit chance (0..1)
	CombinedChance analyzer.HitChance // ticket-wide Hit chance over SlipLegs + Legs
	SGPNote        string             // non-empty when legs share a game (SGP tax heads-up)
	PacingLine     string
}

// StarterBaseName returns the display name for style.
func StarterBaseName(style StarterStyle) string {
	switch style {
	case StyleCleanLines:
		return "Clean Lines"
	case StylePriceShopper:
		return "Price Shopper"
	case StyleGameScriptStack:
		return "Game-Script Stack"
	case StyleAllDaySweat:
		return "All-Day Sweat"
	case StyleHonestLongshot:
		return "Honest Longshot"
	default:
		return ""
	}
}

func starterStyleTagline(style StarterStyle) string {
	switch style {
	case StyleCleanLines:
		return "Game lines and moneylines with low hold and clean numbers."
	case StylePriceShopper:
		return "Best-priced legs across the board, with no heavy taxes."
	case StyleGameScriptStack:
		return "Same-game legs that move together on one script."
	case StyleAllDaySweat:
		return "One leg per kickoff window so the sweat lasts all day."
	case StyleHonestLongshot:
		return "Longer payouts that still clear a fair price."
	default:
		return ""
	}
}

type starterBoostCtx struct {
	active       bool
	book         string
	typ          BoostType
	reqGame      string
	minLegOdd    int
	minLegs      int
	goal         BoostGoal
	sameGameOnly bool
}

type starterCandidate struct {
	LegHighlight
	tag          analyzer.PriceTag
	valueScore   int
	hitProb      float64
	hitPct       int
	hitPctOK     bool
	decimal      float64
	fairFactor   float64
	fairOK       bool
	keyNumber    bool
	window       string
	evPositive   bool
	evPct        float64
	boostLeg     BoostLeg
	selectionKey db.SelectionKey
}

type starterSlipState struct {
	legs          []analyzer.Leg
	boostLegs     []BoostLeg
	gradedSum     int
	gradedCount   int
	pricedCount   int
	decimal       float64
	fairProduct   float64
	fairCount     int
	probProduct   float64
	probValid     bool
	hitPctProduct float64
	hitPctValid   bool
	evPositive    int
	evPctSum      float64
	sameGameOnly  bool
	lockedGameID  string
	lengthMin     int
	lengthMax     int
	boost         starterBoostCtx
}

type starterCombo struct {
	style           StarterStyle
	legs            []starterCandidate
	score           int
	hold            float64
	combinedDecimal float64
	combinedProb    float64
	evCount         int
	evPctSum        float64
}

// BuildStarterBases builds bounded, deterministic starter parlay bases for the
// five named styles from cached dual-book rows. It scores every candidate once
// with analyzer.GradeLeg, partitions Good Price (falling back to Fair Price
// only when a pool cannot fill its minimum length, never Rip Off) rows into
// small style pools, and validates each returned base with the analyzer.
func BuildStarterBases(
	rows []Row,
	games map[string]analyzer.Game,
	opts StarterBaseOptions,
) []StarterBase {
	if len(rows) == 0 || len(games) == 0 {
		return nil
	}
	maxBases := resolveLimit(opts.MaxBases, defaultStarterMaxBases)
	if maxBases == 0 {
		return nil
	}

	slip := prepareStarterSlip(games, opts)
	if slip == nil {
		return nil
	}

	candidates := scoreStarterRows(rows, games, opts, slip)
	if len(candidates) == 0 {
		return nil
	}

	pools := newStarterPools(candidates, slip)

	combos := make([]*starterCombo, 0, len(starterStyleOrder))
	combos = append(combos,
		buildCleanLinesCombo(pools, slip, opts, games),
		buildPriceShopperCombo(pools, slip, opts, games),
		buildGameScriptStackCombo(pools, slip, opts, games),
		buildAllDaySweatCombo(pools, slip, opts),
		buildHonestLongshotCombo(pools, slip, opts, games),
	)

	kept := make([]StarterBase, 0, min(maxBases, len(starterStyleOrder)))
	keptCombos := make([]*starterCombo, 0, min(maxBases, len(starterStyleOrder)))
	for _, combo := range combos {
		if combo == nil || len(combo.legs) == 0 {
			continue
		}
		if starterSharesMoreThanHalf(combo.legs, keptCombos) {
			continue
		}
		base, ok := buildStarterBase(combo, slip, games)
		if !ok {
			continue
		}
		kept = append(kept, base)
		keptCombos = append(keptCombos, combo)
		if len(kept) == maxBases {
			break
		}
	}
	return kept
}

func prepareStarterSlip(games map[string]analyzer.Game, opts StarterBaseOptions) *starterSlipState {
	boost := starterBoostCtx{
		book:         "",
		typ:          BoostAny,
		sameGameOnly: opts.SameGameOnly,
	}
	if opts.Boost != nil && opts.Boost.Active() {
		boost.active = true
		boost.book = opts.Boost.NormalizedBook()
		boost.typ = opts.Boost.NormalizedType()
		boost.reqGame = strings.TrimSpace(opts.Boost.RequiredGameID)
		boost.minLegOdd = opts.Boost.MinLegOdd
		boost.minLegs = opts.Boost.MinLegs
		boost.goal = *opts.Boost
		if boost.typ == BoostSGP {
			boost.sameGameOnly = true
		}
	}

	explicitLockedGameID := strings.TrimSpace(opts.LockedGameID)
	sameGameOnly := boost.sameGameOnly || explicitLockedGameID != ""
	lockedGameID, requireTicketSameGame, lockOK := resolveStarterLock(
		explicitLockedGameID, opts.SlipLegs, boost, sameGameOnly,
	)
	if !lockOK {
		return nil
	}
	if lockedGameID != "" && requireTicketSameGame {
		for _, leg := range opts.SlipLegs {
			if leg.GameID != lockedGameID {
				return nil
			}
		}
	}
	if boost.active && !slipLegsMeetBoostFloor(opts.SlipLegs, boost.goal) {
		return nil
	}

	minLen, maxLen, ok := resolveStarterLengths(opts, boost.active)
	if !ok {
		return nil
	}

	slip := &starterSlipState{
		legs:          slices.Clone(opts.SlipLegs),
		boostLegs:     make([]BoostLeg, 0, len(opts.SlipLegs)),
		decimal:       1.0,
		fairProduct:   1.0,
		probProduct:   1.0,
		probValid:     true,
		hitPctProduct: 1.0,
		hitPctValid:   true,
		sameGameOnly:  sameGameOnly,
		lockedGameID:  lockedGameID,
		lengthMin:     minLen,
		lengthMax:     maxLen,
		boost:         boost,
	}
	for i, leg := range opts.SlipLegs {
		leg.ID = int64(i + 1)
		slip.legs[i] = leg
		slip.boostLegs = append(slip.boostLegs, analyzerLegToBoostLeg(leg))
		game, hasGame := games[leg.GameID]
		report := analyzer.GradeLeg(leg, game, hasGame && leg.GameID != "")
		if report.Value.Tag != "" {
			slip.gradedSum += report.Value.Score
			slip.gradedCount++
		}
		if report.EV.Positive {
			slip.evPositive++
		}
		slip.evPctSum += report.EV.EVPct
		dec := parlay.AmericanToDecimal(leg.Odds)
		if dec > 1 {
			slip.decimal *= dec
			slip.pricedCount++
		}
		if factor, ok := starterFairFactor(leg, report, games); ok {
			slip.fairProduct *= factor
			slip.fairCount++
		}
		if !isStarterUnitProb(report.Hit.Prob) {
			slip.probValid = false
		} else {
			slip.probProduct *= report.Hit.Prob
		}
		if pct, ok := probToHitPct(report.Hit); ok {
			slip.hitPctProduct *= float64(pct) / 100.0
		} else {
			slip.hitPctValid = false
		}
	}
	return slip
}

func resolveStarterLock(
	explicitLockedGameID string,
	slipLegs []analyzer.Leg,
	boost starterBoostCtx,
	sameGameOnly bool,
) (lockedGameID string, requireTicketSameGame, ok bool) {
	switch {
	case boost.active && boost.typ == BoostSGP && boost.reqGame != "":
		if explicitLockedGameID != "" && explicitLockedGameID != boost.reqGame {
			return "", false, false
		}
		return boost.reqGame, true, true
	case explicitLockedGameID != "":
		return explicitLockedGameID, false, true
	case sameGameOnly && len(slipLegs) > 0:
		return slipLegs[0].GameID, true, true
	default:
		return "", false, true
	}
}

func resolveStarterLengths(opts StarterBaseOptions, boostActive bool) (int, int, bool) {
	minLen, maxLen := 2, 3
	if opts.ExactLegs > 0 {
		minLen, maxLen = opts.ExactLegs, opts.ExactLegs
	}
	if opts.MaxLegs > 0 && opts.MaxLegs < maxLen {
		maxLen = opts.MaxLegs
	}
	if boostActive && opts.Boost != nil {
		if opts.Boost.MinLegs > minLen {
			minLen = opts.Boost.MinLegs
		}
		if opts.ExactLegs == 0 && opts.Boost.MinLegs > maxLen {
			maxLen = opts.Boost.MinLegs
		}
	}
	if minLen < 2 {
		minLen = 2
	}
	if maxLen < minLen || maxLen < 2 || maxLen > maxStarterLegs {
		return 0, 0, false
	}
	return minLen, maxLen, true
}

func isStarterUnitProb(prob float64) bool {
	return prob > 0 && prob < 1 && !math.IsNaN(prob) && !math.IsInf(prob, 0)
}

func starterFairFactor(leg analyzer.Leg, report analyzer.LegReport, games map[string]analyzer.Game) (float64, bool) {
	decimal := parlay.AmericanToDecimal(leg.Odds)
	if decimal <= 1 {
		return 0, false
	}
	fair := 0.0
	switch {
	case report.Hit.NoVig && isStarterUnitProb(report.Hit.Prob):
		fair = report.Hit.Prob
	default:
		implied := analyzer.HitChanceFromPrice(leg.Odds).Prob
		if implied <= 0 || implied >= 1 {
			return 0, false
		}
		hold := analyzer.LegHold(leg, games)
		if hold > 0 {
			fair = implied / (1 + hold)
		} else {
			fair = implied
		}
	}
	if !isStarterUnitProb(fair) {
		return 0, false
	}
	return fair * decimal, true
}

func scoreStarterRows(
	rows []Row,
	games map[string]analyzer.Game,
	opts StarterBaseOptions,
	slip *starterSlipState,
) []starterCandidate {
	candidates := make([]starterCandidate, 0, len(rows))
	for _, row := range rows {
		if row.IsAlt {
			continue
		}
		if opts.ExcludePicked && row.Picked != 0 {
			continue
		}
		if row.GameID == "" || row.Market == "OTHER" {
			continue
		}
		if slip.lockedGameID != "" && row.GameID != slip.lockedGameID {
			continue
		}
		if slip.boost.active && !meetsBoostMinLegOdd(rowBookOdds(row, slip.boost.book), slip.boost.minLegOdd) {
			continue
		}
		game, ok := games[row.GameID]
		if !ok {
			continue
		}
		if len(slip.legs) > 0 && matchesSlipLeg(row, slip.legs) {
			continue
		}
		report := analyzer.GradeLeg(RowToAnalyzerLeg(row), game, true)
		if report.Value.Tag == "" || report.Value.Tag == analyzer.PriceTagRipOff {
			continue
		}
		if !hitPctInBounds(report.Hit, opts.MinHitPct, opts.MaxHitPct) {
			continue
		}
		if len(slip.legs) > 0 {
			if red, _ := candidateLint(slip.legs, row, games); red {
				continue
			}
		}
		candidate := newStarterCandidate(row, report, game, games)
		candidates = append(candidates, candidate)
	}
	return candidates
}

func newStarterCandidate(
	row Row,
	report analyzer.LegReport,
	game analyzer.Game,
	games map[string]analyzer.Game,
) starterCandidate {
	leg := RowToAnalyzerLeg(row)
	cand := starterCandidate{
		Row:          row,
		Report:       report,
		Reason:       valueReason(report),
		tag:          report.Value.Tag,
		valueScore:   report.Value.Score,
		hitProb:      report.Hit.Prob,
		decimal:      parlay.AmericanToDecimal(row.Odds),
		keyNumber:    isStarterKeyNumber(row),
		window:       starterWindowLabel(game, row),
		evPositive:   report.EV.Positive,
		evPct:        report.EV.EVPct,
		boostLeg:     RowToBoostLeg(row),
		selectionKey: rowSelectionKey(row),
	}
	if pct, ok := probToHitPct(report.Hit); ok {
		cand.hitPct = pct
		cand.hitPctOK = true
	}
	if factor, ok := starterFairFactor(leg, report, games); ok {
		cand.fairFactor = factor
		cand.fairOK = true
	}
	return cand
}

func isStarterKeyNumber(row Row) bool {
	if row.Market != "SPREAD" || row.Line == nil {
		return false
	}
	line := *row.Line
	for _, keyLine := range []float64{-2.5, -6.5, 3.5, 7.5} {
		if math.Abs(line-keyLine) <= 1e-6 {
			return true
		}
	}
	return false
}

func starterWindowLabel(game analyzer.Game, row Row) string {
	kickoff := game.Kickoff
	if kickoff.IsZero() {
		kickoff = row.Kickoff
	}
	if kickoff.IsZero() {
		return ""
	}
	return analyzer.PacingLabel(kickoff)
}

type starterPools struct {
	lines   []starterCandidate
	value   []starterCandidate
	swing   []starterCandidate
	byGame  map[string][]starterCandidate
	gameIDs []string
	byWin   map[string][]starterCandidate
	windows []string
}

func newStarterPools(candidates []starterCandidate, slip *starterSlipState) starterPools {
	pools := starterPools{
		byGame: make(map[string][]starterCandidate),
		byWin:  make(map[string][]starterCandidate),
	}

	pools.lines = buildStarterPool(
		candidates,
		func(c starterCandidate) bool {
			switch c.Row.Market {
			case "SPREAD", "TOTAL", "ML":
				return true
			default:
				return false
			}
		},
		compareStarterLineCandidate,
		maxStarterLinesPool,
		0,
		slip.lengthMin,
	)

	pools.value = buildStarterPool(
		candidates,
		func(c starterCandidate) bool {
			if c.Row.Market == "ANYTIME_TD" && c.tag != analyzer.PriceTagGood {
				return false
			}
			return true
		},
		compareStarterValueCandidate,
		maxStarterValuePool,
		maxStarterValuePerGame,
		slip.lengthMin,
	)

	pools.swing = buildSwingPool(candidates, starterLongshotBandMax, slip.lengthMin)
	if len(pools.swing) < slip.lengthMin {
		pools.swing = buildSwingPool(candidates, starterLongshotWidenMax, slip.lengthMin)
	}

	if slip.boost.active && slip.boost.reqGame != "" && !slip.sameGameOnly {
		reqGame := slip.boost.reqGame
		lineMatch := func(c starterCandidate) bool {
			switch c.Row.Market {
			case "SPREAD", "TOTAL", "ML":
				return true
			default:
				return false
			}
		}
		valueMatch := func(c starterCandidate) bool {
			return c.Row.Market != "ANYTIME_TD" || c.tag == analyzer.PriceTagGood
		}
		swingMatch := func(c starterCandidate) bool {
			return c.hitPctOK &&
				c.hitPct >= starterLongshotBandMin &&
				c.hitPct <= starterLongshotWidenMax
		}
		pools.lines = seedStarterRequiredGamePool(
			pools.lines, candidates, reqGame, lineMatch, compareStarterLineCandidate,
			maxStarterLinesPool, 0,
		)
		pools.value = seedStarterRequiredGamePool(
			pools.value, candidates, reqGame, valueMatch, compareStarterValueCandidate,
			maxStarterValuePool, maxStarterValuePerGame,
		)
		pools.swing = seedStarterRequiredGamePool(
			pools.swing, candidates, reqGame, swingMatch, compareStarterSwingCandidate,
			maxStarterSwingPool, 0,
		)
	}

	groupedByGame := make(map[string][]starterCandidate)
	for _, cand := range candidates {
		groupedByGame[cand.Row.GameID] = append(groupedByGame[cand.Row.GameID], cand)
	}
	for gid, group := range groupedByGame {
		pool := buildStarterPool(
			group,
			func(starterCandidate) bool { return true },
			compareStarterValueCandidate,
			maxStarterByGamePool,
			0,
			slip.lengthMin,
		)
		if len(pool) == 0 {
			continue
		}
		pools.byGame[gid] = pool
		pools.gameIDs = append(pools.gameIDs, gid)
	}
	slices.Sort(pools.gameIDs)

	groupedByWindow := make(map[string][]starterCandidate)
	for _, cand := range candidates {
		if cand.window == "" {
			continue
		}
		groupedByWindow[cand.window] = append(groupedByWindow[cand.window], cand)
	}
	for label, group := range groupedByWindow {
		pool := buildStarterPool(
			group,
			func(starterCandidate) bool { return true },
			compareStarterValueCandidate,
			maxStarterByWindowPool,
			0,
			1,
		)
		if len(pool) == 0 {
			continue
		}
		pools.byWin[label] = pool
		pools.windows = append(pools.windows, label)
	}
	slices.SortFunc(pools.windows, compareStarterWindowLabel)
	return pools
}

func buildSwingPool(candidates []starterCandidate, maxBand, minNeed int) []starterCandidate {
	return buildStarterPool(
		candidates,
		func(c starterCandidate) bool {
			return c.hitPctOK &&
				c.hitPct >= starterLongshotBandMin &&
				c.hitPct <= maxBand
		},
		compareStarterSwingCandidate,
		maxStarterSwingPool,
		0,
		minNeed,
	)
}

func seedStarterRequiredGamePool(
	pool []starterCandidate,
	candidates []starterCandidate,
	reqGame string,
	match func(starterCandidate) bool,
	cmpFn func(a, b starterCandidate) int,
	maxCount, maxPerGame int,
) []starterCandidate {
	var group []starterCandidate
	for _, cand := range candidates {
		if cand.Row.GameID == reqGame {
			group = append(group, cand)
		}
	}
	if len(group) == 0 {
		return pool
	}
	required := buildStarterPool(group, match, cmpFn, maxCount, maxPerGame, 1)
	if len(required) == 0 {
		return pool
	}
	out := make([]starterCandidate, 0, min(maxCount, len(required)+len(pool)))
	counts := make(map[string]int, len(required)+len(pool))
	add := func(cand starterCandidate) {
		if len(out) >= maxCount {
			return
		}
		if maxPerGame > 0 && counts[cand.Row.GameID] >= maxPerGame {
			return
		}
		key := cand.selectionKey
		if key == (db.SelectionKey{}) {
			key = rowSelectionKey(cand.Row)
		}
		for _, existing := range out {
			ek := existing.selectionKey
			if ek == (db.SelectionKey{}) {
				ek = rowSelectionKey(existing.Row)
			}
			if db.SameSelection(key, ek) {
				return
			}
		}
		out = append(out, cand)
		counts[cand.Row.GameID]++
	}
	for _, cand := range required {
		add(cand)
	}
	for _, cand := range pool {
		add(cand)
	}
	return out
}

func buildStarterPool(
	candidates []starterCandidate,
	match func(starterCandidate) bool,
	cmpFn func(a, b starterCandidate) int,
	maxCount, maxPerGame, minNeed int,
) []starterCandidate {
	if maxCount <= 0 {
		return nil
	}
	good := make([]starterCandidate, 0, min(len(candidates), maxCount))
	for _, cand := range candidates {
		if cand.tag == analyzer.PriceTagGood && match(cand) {
			good = append(good, cand)
		}
	}
	slices.SortStableFunc(good, cmpFn)
	selected := appendStarterPoolLimited(nil, good, maxCount, maxPerGame)
	if len(selected) >= minNeed {
		return selected
	}

	fair := make([]starterCandidate, 0, min(len(candidates), maxCount))
	for _, cand := range candidates {
		if cand.tag == analyzer.PriceTagFair && match(cand) {
			fair = append(fair, cand)
		}
	}
	slices.SortStableFunc(fair, cmpFn)
	return appendStarterPoolLimited(selected, fair, maxCount, maxPerGame)
}

func appendStarterPoolLimited(
	base []starterCandidate,
	items []starterCandidate,
	maxCount, maxPerGame int,
) []starterCandidate {
	out := make([]starterCandidate, len(base), min(maxCount, len(base)+len(items)))
	copy(out, base)
	counts := make(map[string]int, len(out))
	for _, cand := range out {
		counts[cand.Row.GameID]++
	}
	for _, cand := range items {
		if len(out) >= maxCount {
			break
		}
		if maxPerGame > 0 && counts[cand.Row.GameID] >= maxPerGame {
			continue
		}
		out = append(out, cand)
		counts[cand.Row.GameID]++
	}
	return out
}

func compareStarterDeterministic(a, b starterCandidate) int {
	if c := cmp.Compare(a.Row.GameID, b.Row.GameID); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Row.Market, b.Row.Market); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Row.Team, b.Row.Team); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Row.PlayerID, b.Row.PlayerID); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Row.PlayerName, b.Row.PlayerName); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Row.Side, b.Row.Side); c != 0 {
		return c
	}
	if c := cmp.Compare(starterLineKey(a.Row.Line), starterLineKey(b.Row.Line)); c != 0 {
		return c
	}
	return cmp.Compare(a.Row.Odds, b.Row.Odds)
}

func starterLineKey(line *float64) float64 {
	if line == nil {
		return 0
	}
	return *line
}

func compareStarterValueCandidate(a, b starterCandidate) int {
	if c := cmp.Compare(b.valueScore, a.valueScore); c != 0 {
		return c
	}
	if a.evPositive != b.evPositive {
		if a.evPositive {
			return -1
		}
		return 1
	}
	if c := cmp.Compare(b.evPct, a.evPct); c != 0 {
		return c
	}
	if c := cmp.Compare(b.decimal, a.decimal); c != 0 {
		return c
	}
	return compareStarterDeterministic(a, b)
}

func compareStarterLineCandidate(a, b starterCandidate) int {
	if a.keyNumber != b.keyNumber {
		if a.keyNumber {
			return -1
		}
		return 1
	}
	if c := cmp.Compare(b.valueScore, a.valueScore); c != 0 {
		return c
	}
	if c := cmp.Compare(b.decimal, a.decimal); c != 0 {
		return c
	}
	return compareStarterDeterministic(a, b)
}

func compareStarterSwingCandidate(a, b starterCandidate) int {
	if c := cmp.Compare(b.valueScore, a.valueScore); c != 0 {
		return c
	}
	if c := cmp.Compare(b.decimal, a.decimal); c != 0 {
		return c
	}
	return compareStarterDeterministic(a, b)
}

func compareStarterWindowLabel(a, b string) int {
	ai, aOK := starterWindowRank(a)
	bi, bOK := starterWindowRank(b)
	if aOK != bOK {
		if aOK {
			return -1
		}
		return 1
	}
	if ai != bi {
		return cmp.Compare(ai, bi)
	}
	return cmp.Compare(a, b)
}

func starterWindowRank(label string) (int, bool) {
	for i, want := range starterWindowPreference {
		if label == want {
			return i, true
		}
	}
	return len(starterWindowPreference), false
}

func buildCleanLinesCombo(
	pools starterPools,
	slip *starterSlipState,
	opts StarterBaseOptions,
	games map[string]analyzer.Game,
) *starterCombo {
	if len(pools.lines) < slip.lengthMin {
		return nil
	}
	return searchStarterCombos(
		StyleCleanLines, pools.lines, slip.lengthMin, slip.lengthMax,
		opts, slip, games,
	)
}

func buildPriceShopperCombo(
	pools starterPools,
	slip *starterSlipState,
	opts StarterBaseOptions,
	games map[string]analyzer.Game,
) *starterCombo {
	if len(pools.value) < slip.lengthMin {
		return nil
	}
	return searchStarterCombos(
		StylePriceShopper, pools.value, slip.lengthMin, slip.lengthMax,
		opts, slip, games,
	)
}

func buildHonestLongshotCombo(
	pools starterPools,
	slip *starterSlipState,
	opts StarterBaseOptions,
	games map[string]analyzer.Game,
) *starterCombo {
	if len(pools.swing) < slip.lengthMin {
		return nil
	}
	return searchStarterCombos(
		StyleHonestLongshot, pools.swing, slip.lengthMin, slip.lengthMax,
		opts, slip, games,
	)
}

type starterGameMode int

const (
	starterModeCrossGame starterGameMode = iota
	starterModeSameGame
	starterModeAny
)

func starterGameModeFor(slip *starterSlipState, games map[string]analyzer.Game) starterGameMode {
	switch {
	case slip.boost.active && slip.boost.typ == BoostSGPPlus:
		return starterModeAny
	case slip.sameGameOnly || len(games) == 1:
		return starterModeSameGame
	default:
		return starterModeCrossGame
	}
}

func searchStarterCombos(
	style StarterStyle,
	pool []starterCandidate,
	minLen, maxLen int,
	opts StarterBaseOptions,
	slip *starterSlipState,
	games map[string]analyzer.Game,
) *starterCombo {
	mode := starterGameModeFor(slip, games)
	var best *starterCombo
	evals := 0
	chosen := make([]starterCandidate, 0, maxLen)
	gameCounts := make(map[string]int, maxLen)

	var walk func(start, target int, firstGame string)
	walk = func(start, target int, firstGame string) {
		if len(chosen) == target {
			evals++
			if evals > maxStarterComboEvals {
				return
			}
			combo, ok := evaluateStarterLeaf(style, chosen, slip, opts, games, mode)
			if ok && betterStarterCombo(combo, best) {
				best = combo
			}
			return
		}
		need := target - len(chosen)
		for i := start; i <= len(pool)-need; i++ {
			if evals >= maxStarterComboEvals {
				return
			}
			cand := pool[i]
			if starterConflictsWith(cand, chosen) {
				continue
			}
			nextFirstGame := firstGame
			switch mode {
			case starterModeCrossGame:
				if gameCounts[cand.Row.GameID] > 0 {
					continue
				}
			case starterModeSameGame:
				if firstGame == "" {
					nextFirstGame = cand.Row.GameID
				} else if cand.Row.GameID != firstGame {
					continue
				}
			case starterModeAny:
			}
			chosen = append(chosen, cand)
			gameCounts[cand.Row.GameID]++
			walk(i+1, target, nextFirstGame)
			gameCounts[cand.Row.GameID]--
			chosen = chosen[:len(chosen)-1]
		}
	}

	for target := minLen; target <= maxLen; target++ {
		if evals >= maxStarterComboEvals {
			break
		}
		clear(gameCounts)
		walk(0, target, "")
	}
	return best
}

func evaluateStarterLeaf(
	style StarterStyle,
	chosen []starterCandidate,
	slip *starterSlipState,
	opts StarterBaseOptions,
	games map[string]analyzer.Game,
	mode starterGameMode,
) (*starterCombo, bool) {
	if slip.boost.active {
		if !starterBoostStatus(slip, chosen) {
			return nil, false
		}
	}
	if mode != starterModeCrossGame && starterNeedsLint(chosen) {
		if starterHasRedLint(chosen, slip, games) {
			return nil, false
		}
	}
	metrics := computeStarterMetrics(slip, chosen)
	if !starterTicketInBounds(metrics.ticketPct, metrics.ticketPctOK, opts) {
		return nil, false
	}
	return &starterCombo{
		style:           style,
		legs:            slices.Clone(chosen),
		score:           metrics.score,
		hold:            metrics.hold,
		combinedDecimal: metrics.combinedDecimal,
		combinedProb:    metrics.combinedProb,
		evCount:         metrics.evCount,
		evPctSum:        metrics.evPctSum,
	}, true
}

func starterNeedsLint(chosen []starterCandidate) bool {
	if len(chosen) < 2 {
		return false
	}
	seen := make(map[string]bool, len(chosen))
	for _, cand := range chosen {
		if seen[cand.Row.GameID] {
			return true
		}
		seen[cand.Row.GameID] = true
	}
	return false
}

func starterConflictsWith(cand starterCandidate, chosen []starterCandidate) bool {
	key := cand.selectionKey
	if key == (db.SelectionKey{}) {
		key = rowSelectionKey(cand.Row)
	}
	isPlayer := db.IsPlayerMarket(cand.Row.Market) || cand.Row.PlayerID != "" || cand.Row.PlayerName != ""
	for _, existing := range chosen {
		other := existing.selectionKey
		if other == (db.SelectionKey{}) {
			other = rowSelectionKey(existing.Row)
		}
		if db.SameLineGroup(key, other) {
			return true
		}
		if isPlayer && db.SamePlayer(key, other) {
			return true
		}
	}
	return false
}

func starterTicketLegs(slip *starterSlipState, chosen []starterCandidate) []analyzer.Leg {
	ticket := make([]analyzer.Leg, 0, len(slip.legs)+len(chosen))
	for i, leg := range slip.legs {
		copyLeg := leg
		copyLeg.ID = int64(i + 1)
		ticket = append(ticket, copyLeg)
	}
	for i, cand := range chosen {
		leg := RowToAnalyzerLeg(cand.Row)
		leg.ID = int64(len(slip.legs) + i + 1)
		ticket = append(ticket, leg)
	}
	return ticket
}

func starterHasRedLint(chosen []starterCandidate, slip *starterSlipState, games map[string]analyzer.Game) bool {
	for _, finding := range analyzer.Lint(starterTicketLegs(slip, chosen), games) {
		if finding.Severity == analyzer.LintRed {
			return true
		}
	}
	return false
}

// starterCouldGreenStack cheaply checks whether a same-game combination has
// the market shape to trigger one of the five allowed Green stack findings
// before paying for the full analyzer.Lint pass.
func starterCouldGreenStack(legs []starterCandidate) bool {
	for i := range legs {
		a := legs[i]
		for j := i + 1; j < len(legs); j++ {
			b := legs[j]
			if starterGreenStackPair(a, b) {
				return true
			}
		}
	}
	for i := range legs {
		for j := i + 1; j < len(legs); j++ {
			for k := j + 1; k < len(legs); k++ {
				if starterGreenStackTriple(legs[i], legs[j], legs[k]) {
					return true
				}
			}
		}
	}
	return false
}

func starterGreenStackPair(a, b starterCandidate) bool {
	if a.Row.GameID != b.Row.GameID {
		return false
	}
	sameTeam := a.Row.Team != "" && a.Row.Team == b.Row.Team
	if sameTeam && starterPassOver(a) && starterRecOver(b) {
		return true
	}
	if sameTeam && starterPassOver(b) && starterRecOver(a) {
		return true
	}
	if sameTeam && starterPassUnder(a) && starterRecUnder(b) {
		return true
	}
	if sameTeam && starterPassUnder(b) && starterRecUnder(a) {
		return true
	}
	return (starterDogSpread(a) && sameTeam && starterPassOrRecYardsOver(b)) ||
		(starterDogSpread(b) && sameTeam && starterPassOrRecYardsOver(a))
}

func starterGreenStackTriple(a, b, c starterCandidate) bool {
	if a.Row.GameID != b.Row.GameID || a.Row.GameID != c.Row.GameID {
		return false
	}
	legs := []starterCandidate{a, b, c}
	return starterHasShootoutTriple(legs) || starterHasClockDrainTriple(legs)
}

func starterHasTripleGreenStackShape(legs []starterCandidate) bool {
	for i := range legs {
		for j := i + 1; j < len(legs); j++ {
			for k := j + 1; k < len(legs); k++ {
				if starterGreenStackTriple(legs[i], legs[j], legs[k]) {
					return true
				}
			}
		}
	}
	return false
}

func starterHasShootoutTriple(legs []starterCandidate) bool {
	for _, pass := range legs {
		if pass.Row.Market != "PASS_YDS" || pass.Row.Side != "OVER" {
			continue
		}
		recOK := false
		totalOK := false
		for _, other := range legs {
			if other.Row.Market == "TOTAL" && other.Row.Side == "OVER" {
				totalOK = true
			}
			if other.Row.Team == pass.Row.Team && starterRecOver(other) &&
				(other.Row.PlayerID != pass.Row.PlayerID || other.Row.PlayerName != pass.Row.PlayerName) {
				recOK = true
			}
		}
		if recOK && totalOK {
			return true
		}
	}
	return false
}

func starterHasClockDrainTriple(legs []starterCandidate) bool {
	for _, spread := range legs {
		if spread.Row.Market != "SPREAD" || spread.Row.Line == nil || *spread.Row.Line >= 0 {
			continue
		}
		rushOK := false
		totalOK := false
		for _, other := range legs {
			if other.Row.GameID != spread.Row.GameID {
				continue
			}
			if other.Row.Team == spread.Row.Team && starterRushOver(other) {
				rushOK = true
			}
			if other.Row.Market == "TEAM_TOTAL" && other.Row.Side == "UNDER" &&
				other.Row.Team != spread.Row.Team {
				totalOK = true
			}
		}
		if rushOK && totalOK {
			return true
		}
	}
	return false
}

func starterPassOver(c starterCandidate) bool {
	return (c.Row.Market == "PASS_YDS" || c.Row.Market == "PASS_TDS") && c.Row.Side == "OVER"
}

func starterPassUnder(c starterCandidate) bool {
	return (c.Row.Market == "PASS_YDS" || c.Row.Market == "PASS_TDS") && c.Row.Side == "UNDER"
}

func starterRecOver(c starterCandidate) bool {
	return (c.Row.Market == "REC_YDS" || c.Row.Market == "RECEPTIONS") && c.Row.Side == "OVER"
}

func starterRecUnder(c starterCandidate) bool {
	return (c.Row.Market == "REC_YDS" || c.Row.Market == "RECEPTIONS") && c.Row.Side == "UNDER"
}

func starterPassOrRecYardsOver(c starterCandidate) bool {
	return (c.Row.Market == "PASS_YDS" || c.Row.Market == "REC_YDS") && c.Row.Side == "OVER"
}

func starterRushOver(c starterCandidate) bool {
	if c.Row.Side != "OVER" {
		return false
	}
	switch c.Row.Market {
	case "RUSH_YDS", "RUSH_REC_YDS", "RUSH_ATT":
		return true
	default:
		return false
	}
}

func starterDogSpread(c starterCandidate) bool {
	return c.Row.Market == "SPREAD" && c.Row.Line != nil && *c.Row.Line >= 6.5-1e-6
}

func starterHasGreenStack(chosen []starterCandidate, slip *starterSlipState, games map[string]analyzer.Game) bool {
	findings := analyzer.Lint(starterTicketLegs(slip, chosen), games)
	for _, finding := range findings {
		if finding.Severity == analyzer.LintRed {
			return false
		}
	}
	firstNew := int64(len(slip.legs) + 1)
	lastNew := int64(len(slip.legs) + len(chosen))
	for _, finding := range findings {
		if finding.Severity != analyzer.LintGreen || !starterGreenStackCodes[finding.Code] {
			continue
		}
		newLegs := 0
		for _, id := range finding.LegIDs {
			if id >= firstNew && id <= lastNew {
				newLegs++
			}
		}
		if newLegs >= 2 {
			return true
		}
	}
	return false
}

func starterBoostStatus(slip *starterSlipState, chosen []starterCandidate) bool {
	boostLegs := make([]BoostLeg, 0, len(slip.boostLegs)+len(chosen))
	boostLegs = append(boostLegs, slip.boostLegs...)
	for _, cand := range chosen {
		boostLegs = append(boostLegs, cand.boostLeg)
	}
	return EvaluateBoostGoal(slip.boost.goal, boostLegs).Eligible
}

type starterMetrics struct {
	score           int
	hold            float64
	combinedDecimal float64
	combinedProb    float64
	ticketPct       int
	ticketPctOK     bool
	evCount         int
	evPctSum        float64
}

func computeStarterMetrics(slip *starterSlipState, chosen []starterCandidate) starterMetrics {
	gradedSum := slip.gradedSum
	gradedCount := slip.gradedCount
	pricedCount := slip.pricedCount
	decimal := slip.decimal
	fairProduct := slip.fairProduct
	fairCount := slip.fairCount
	probProduct := slip.probProduct
	probValid := slip.probValid
	pctProduct := slip.hitPctProduct
	pctValid := slip.hitPctValid
	evCount := slip.evPositive
	evPctSum := slip.evPctSum

	for _, cand := range chosen {
		gradedSum += cand.valueScore
		gradedCount++
		if cand.decimal > 1 {
			decimal *= cand.decimal
			pricedCount++
		}
		if cand.fairOK {
			fairProduct *= cand.fairFactor
			fairCount++
		}
		if !isStarterUnitProb(cand.hitProb) {
			probValid = false
		} else {
			probProduct *= cand.hitProb
		}
		if cand.hitPctOK {
			pctProduct *= float64(cand.hitPct) / 100.0
		} else {
			pctValid = false
		}
		if cand.evPositive {
			evCount++
		}
		evPctSum += cand.evPct
	}

	hold := 0.0
	if fairCount > 0 {
		hold = 1 - fairProduct
	}
	combinedProb := 0.0
	if probValid {
		combinedProb = probProduct
	}
	ticketPct, ticketOK := 0, false
	if pctValid {
		ticketPct = clampStarterPct(int(math.Round(pctProduct * 100)))
		ticketOK = true
	}
	score := analyzer.ScoreParlay(gradedSum, gradedCount, pricedCount, decimal, hold, 0)
	return starterMetrics{
		score:           score,
		hold:            hold,
		combinedDecimal: decimal,
		combinedProb:    combinedProb,
		ticketPct:       ticketPct,
		ticketPctOK:     ticketOK,
		evCount:         evCount,
		evPctSum:        evPctSum,
	}
}

func clampStarterPct(pct int) int {
	return min(max(pct, 1), 99)
}

func starterTicketInBounds(pct int, ok bool, opts StarterBaseOptions) bool {
	if opts.TicketMinHitPct <= 0 && opts.TicketMaxHitPct <= 0 {
		return true
	}
	if !ok {
		return false
	}
	if opts.TicketMinHitPct > 0 && pct < opts.TicketMinHitPct {
		return false
	}
	if opts.TicketMaxHitPct > 0 && pct > opts.TicketMaxHitPct {
		return false
	}
	return true
}

func betterStarterCombo(cand, best *starterCombo) bool {
	if cand == nil {
		return false
	}
	if best == nil {
		return true
	}
	switch cand.style {
	case StyleCleanLines:
		if cand.score != best.score {
			return cand.score > best.score
		}
		if cand.hold != best.hold {
			return cand.hold < best.hold
		}
		return compareStarterComboLegs(cand, best) < 0
	case StylePriceShopper:
		if cand.score != best.score {
			return cand.score > best.score
		}
		if cand.evCount != best.evCount {
			return cand.evCount > best.evCount
		}
		if cand.evPctSum != best.evPctSum {
			return cand.evPctSum > best.evPctSum
		}
		if cand.hold != best.hold {
			return cand.hold < best.hold
		}
		return compareStarterComboLegs(cand, best) < 0
	case StyleHonestLongshot:
		if cand.score != best.score {
			return cand.score > best.score
		}
		if cand.combinedDecimal != best.combinedDecimal {
			return cand.combinedDecimal > best.combinedDecimal
		}
		if cand.hold != best.hold {
			return cand.hold < best.hold
		}
		return compareStarterComboLegs(cand, best) < 0
	default:
		if cand.score != best.score {
			return cand.score > best.score
		}
		if cand.hold != best.hold {
			return cand.hold < best.hold
		}
		if cand.combinedDecimal != best.combinedDecimal {
			return cand.combinedDecimal > best.combinedDecimal
		}
		return compareStarterComboLegs(cand, best) < 0
	}
}

func compareStarterComboLegs(a, b *starterCombo) int {
	if len(a.legs) != len(b.legs) {
		return cmp.Compare(len(a.legs), len(b.legs))
	}
	for i := range a.legs {
		if c := compareStarterDeterministic(a.legs[i], b.legs[i]); c != 0 {
			return c
		}
	}
	return 0
}

func buildGameScriptStackCombo(
	pools starterPools,
	slip *starterSlipState,
	opts StarterBaseOptions,
	games map[string]analyzer.Game,
) *starterCombo {
	if slip.boost.active && slip.boost.typ == BoostSGPPlus {
		// SGP+ needs legs in two games, so an all-same-game stack cannot fit.
		return nil
	}
	if slip.lengthMin < 2 || slip.lengthMax < 2 {
		return nil
	}

	gameIDs := pools.gameIDs
	if slip.lockedGameID != "" {
		if _, ok := pools.byGame[slip.lockedGameID]; !ok {
			return nil
		}
		gameIDs = []string{slip.lockedGameID}
	}
	var best *starterCombo
	evals := 0
	chosen := make([]starterCandidate, 0, slip.lengthMax)

	for _, gid := range gameIDs {
		if evals >= maxStarterComboEvals {
			break
		}
		pool := pools.byGame[gid]
		if len(pool) < slip.lengthMin {
			continue
		}
		for target := slip.lengthMin; target <= slip.lengthMax; target++ {
			if len(pool) < target || evals >= maxStarterComboEvals {
				break
			}
			optionalLength := target > slip.lengthMin
			var walk func(start int)
			walk = func(start int) {
				if len(chosen) == target {
					evals++
					if evals > maxStarterComboEvals {
						return
					}
					if slip.boost.active {
						if !starterBoostStatus(slip, chosen) {
							return
						}
					}
					if optionalLength && !starterHasTripleGreenStackShape(chosen) {
						return
					}
					if !starterCouldGreenStack(chosen) || !starterHasGreenStack(chosen, slip, games) {
						return
					}
					metrics := computeStarterMetrics(slip, chosen)
					if !starterTicketInBounds(metrics.ticketPct, metrics.ticketPctOK, opts) {
						return
					}
					combo := &starterCombo{
						style:           StyleGameScriptStack,
						legs:            slices.Clone(chosen),
						score:           metrics.score,
						hold:            metrics.hold,
						combinedDecimal: metrics.combinedDecimal,
						combinedProb:    metrics.combinedProb,
						evCount:         metrics.evCount,
						evPctSum:        metrics.evPctSum,
					}
					if betterStarterCombo(combo, best) {
						best = combo
					}
					return
				}
				need := target - len(chosen)
				for i := start; i <= len(pool)-need; i++ {
					if evals >= maxStarterComboEvals {
						return
					}
					cand := pool[i]
					if starterConflictsWith(cand, chosen) {
						continue
					}
					chosen = append(chosen, cand)
					walk(i + 1)
					chosen = chosen[:len(chosen)-1]
				}
			}
			walk(0)
		}
	}
	return best
}

func buildAllDaySweatCombo(
	pools starterPools,
	slip *starterSlipState,
	opts StarterBaseOptions,
) *starterCombo {
	if slip.sameGameOnly || len(pools.windows) < 2 {
		return nil
	}
	target := min(len(pools.windows), max(min(3, slip.lengthMax), slip.lengthMin))
	if target < slip.lengthMin || target < 2 {
		return nil
	}

	ordered := append([]string(nil), pools.windows...)
	slices.SortFunc(ordered, compareStarterWindowLabel)
	if len(ordered) > target {
		ordered = ordered[:target]
	}

	var best *starterCombo
	evals := 0
	chosen := make([]starterCandidate, 0, target)

	var walk func(windowIdx int)
	walk = func(windowIdx int) {
		if windowIdx == len(ordered) {
			evals++
			if evals > maxStarterComboEvals {
				return
			}
			if slip.boost.active {
				if !starterBoostStatus(slip, chosen) {
					return
				}
			}
			metrics := computeStarterMetrics(slip, chosen)
			if !starterTicketInBounds(metrics.ticketPct, metrics.ticketPctOK, opts) {
				return
			}
			combo := &starterCombo{
				style:           StyleAllDaySweat,
				legs:            slices.Clone(chosen),
				score:           metrics.score,
				hold:            metrics.hold,
				combinedDecimal: metrics.combinedDecimal,
				combinedProb:    metrics.combinedProb,
				evCount:         metrics.evCount,
				evPctSum:        metrics.evPctSum,
			}
			if betterStarterCombo(combo, best) {
				best = combo
			}
			return
		}
		window := ordered[windowIdx]
		for _, cand := range pools.byWin[window] {
			if evals >= maxStarterComboEvals {
				return
			}
			if starterConflictsWith(cand, chosen) {
				continue
			}
			chosen = append(chosen, cand)
			walk(windowIdx + 1)
			chosen = chosen[:len(chosen)-1]
		}
	}
	walk(0)
	return best
}

func starterSharesMoreThanHalf(legs []starterCandidate, kept []*starterCombo) bool {
	for _, existing := range kept {
		shared := 0
		for _, l := range legs {
			kl := l.selectionKey
			if kl == (db.SelectionKey{}) {
				kl = rowSelectionKey(l.Row)
			}
			for _, e := range existing.legs {
				el := e.selectionKey
				if el == (db.SelectionKey{}) {
					el = rowSelectionKey(e.Row)
				}
				if db.SameSelection(kl, el) {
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

func buildStarterBase(combo *starterCombo, slip *starterSlipState, games map[string]analyzer.Game) (StarterBase, bool) {
	ticketLegs := starterTicketLegs(slip, combo.legs)
	review := analyzer.ReviewSlip(ticketLegs, games)
	if review.Parlay.Letter == "" || hasRedLint(review.Lints) {
		return StarterBase{}, false
	}

	var combinedOdds int
	if slip.boost.active {
		boostLegs := make([]BoostLeg, 0, len(slip.boostLegs)+len(combo.legs))
		boostLegs = append(boostLegs, slip.boostLegs...)
		for _, cand := range combo.legs {
			boostLegs = append(boostLegs, cand.boostLeg)
		}
		status := EvaluateBoostGoal(slip.boost.goal, boostLegs)
		if !status.Eligible {
			return StarterBase{}, false
		}
		combinedOdds = status.CombinedAmerican
	} else {
		parlayLegs := make([]parlay.Leg, 0, len(ticketLegs))
		for _, leg := range ticketLegs {
			parlayLegs = append(parlayLegs, parlay.Leg{
				Decimal: parlay.AmericanToDecimal(leg.Odds),
				Result:  parlay.Pending,
			})
		}
		combinedOdds = parlay.DecimalToAmerican(parlay.CombinedOdds(parlayLegs))
	}

	chances := make([]analyzer.HitChance, 0, len(review.Legs))
	for _, report := range review.Legs {
		chances = append(chances, report.Hit)
	}
	combinedChance := analyzer.CombineHitChances(chances)
	combinedProb := combinedChance.Prob

	legs := make([]LegHighlight, 0, len(combo.legs))
	for _, cand := range combo.legs {
		legs = append(legs, cand.LegHighlight)
	}
	sgpNote := ""
	if starterTicketSharesGame(ticketLegs) {
		sgpNote = starterSGPTaxNote
	}
	return StarterBase{
		Style:          combo.style,
		Name:           StarterBaseName(combo.style),
		Tagline:        starterStyleTagline(combo.style),
		Legs:           legs,
		Grade:          review.Parlay,
		CombinedOdds:   combinedOdds,
		CombinedProb:   combinedProb,
		CombinedChance: combinedChance,
		SGPNote:        sgpNote,
		PacingLine:     review.Pacing.Line,
	}, true
}

func starterTicketSharesGame(legs []analyzer.Leg) bool {
	seen := make(map[string]bool, len(legs))
	for _, leg := range legs {
		if leg.GameID == "" {
			continue
		}
		if seen[leg.GameID] {
			return true
		}
		seen[leg.GameID] = true
	}
	return false
}
