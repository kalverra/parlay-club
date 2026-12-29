package research

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/market"
	"github.com/kalverra/parlay-club/internal/parlay"
)

const (
	// DefaultBestFitsLimit caps the initial Best Fits card list so phone pages
	// stay fast and under the 150 KB HTML cap.
	DefaultBestFitsLimit = 15
	// maxBestFitReviewPool caps per-request ReviewSlip delta calculations so
	// large slates stay well under the 100 ms target.
	maxBestFitReviewPool = 28
	bestFitLowVigHoldPct = 0.05
	bestFitL5MaxBars     = 5
)

// BestFitsFilter selects which slice of Best Fits cards to display.
type BestFitsFilter string

// Supported Best Fits filter chip values.
const (
	BestFitsFilterAll   BestFitsFilter = "all"
	BestFitsFilterEV    BestFitsFilter = "ev"
	BestFitsFilterStats BestFitsFilter = "stats"
	BestFitsFilterLines BestFitsFilter = "lines"
	BestFitsFilterProps BestFitsFilter = "props"
)

// ParseBestFitsFilter normalizes a raw filter string, defaulting to
// BestFitsFilterAll.
func ParseBestFitsFilter(raw string) BestFitsFilter {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(BestFitsFilterEV):
		return BestFitsFilterEV
	case string(BestFitsFilterStats):
		return BestFitsFilterStats
	case string(BestFitsFilterLines):
		return BestFitsFilterLines
	case string(BestFitsFilterProps):
		return BestFitsFilterProps
	default:
		return BestFitsFilterAll
	}
}

// BestFitsInput provides cached board rows, analyzed games, player stats, and
// the active slip legs for BuildBestFits.
type BestFitsInput struct {
	Rows     []board.Row
	Games    map[string]analyzer.Game
	Stats    map[string]analyzer.PlayerStats
	SlipLegs []analyzer.Leg
	Filter   BestFitsFilter
	Limit    int
	Now      time.Time
}

// BestFitsResult holds ranked visual proof cards and filter counts for the
// Best Fits view.
type BestFitsResult struct {
	Cards          []BestFitCard
	HasPositiveEV  bool
	TotalCount     int
	EVCount        int
	StatsCount     int
	GameLinesCount int
	PropsCount     int
	Filter         BestFitsFilter
	HasMore        bool
	RemainingCount int
}

// BestFitCard is one ranked candidate leg paired with its compact visual proof
// data and prefiltered ReviewSlip impact delta.
type BestFitCard struct {
	Row           board.Row
	Report        analyzer.LegReport
	IsGameLine    bool
	HasStatsProof bool
	CrossGame     bool
	SameGame      bool
	Score         int
	Price         PriceSpectrum
	L5            *L5Proof
	Opportunity   *OpportunityProof
	Defense       *DefenseProof
	Vacated       *VacatedUsageProof
	Impact        FitImpact
}

// PriceSpectrum holds the offered vs. market-median vs. fair price positions
// (0..100, higher = better price for the bettor), hold %, and strict +EV flags.
type PriceSpectrum struct {
	HasSpectrum bool
	OfferedOdds int
	MedianOdds  int
	FairOdds    int
	OfferedPct  int
	MedianPct   int
	FairPct     int
	HoldPct     float64 // percentage points (e.g. 4.5 for 4.5% hold)
	HasHold     bool
	BookCount   int
	PositiveEV  bool
	EVPct       float64
	FairLabel   string
	EVSource    analyzer.FairSource
	LowVig      bool
	PriceLabel  string
}

// L5Bar is one recent game box-score bar ordered chronologically.
type L5Bar struct {
	Value     float64
	HeightPct int    // 12..100
	Outcome   string // "hit", "miss", "push", "neutral"
}

// L5Proof holds the L5 mini-bar geometry against a prop line.
type L5Proof struct {
	Bars      []L5Bar
	Median    float64
	Line      float64
	LinePct   int
	Hits      int
	Total     int
	HitRate   string
	Favorable bool
}

// OpportunityProof holds actual vs. FFOpportunity expected production.
type OpportunityProof struct {
	Label       string // "xYds", "xRec", "xTD"
	Unit        string // "yds/g", "rec/g", "TD/g"
	Actual      float64
	Expected    float64
	Delta       float64
	ActualPct   int
	ExpectedPct int
	CPOE        *float64
	WOPR        *float64
	Favorable   bool
	Summary     string
}

// DefenseProof holds the opponent EPA rank bar for a leg's market split.
type DefenseProof struct {
	Team   string
	Split  string // "pass", "rush", "overall"
	Rank   int    // 1..32
	BarPct int    // 6..100
	Tone   string // "positive", "warning", ""
	Label  string // e.g. "#29 pass D"
}

// VacatedUsageProof flags same-position teammates listed Out or IR.
type VacatedUsageProof struct {
	Position     string
	OutTeammates []string
	Summary      string
}

// FitImpact summarizes the ReviewSlip delta of adding the candidate to the
// active slip.
type FitImpact struct {
	BaseGrade   string
	AfterGrade  string
	ScoreDelta  int
	CrossGame   bool
	SameGame    bool
	AddsWindow  string
	RedConflict bool
	Text        string
	Tone        string // "positive", "warning", "danger", ""
}

// BuildBestFits ranks cached board rows against input.SlipLegs (cross-game
// first on multi-game slates, strict +EV first when present, honest low-vig
// and statistical backing otherwise), drops already-picked legs and Red
// conflicts, and attaches compact visual proof data.
func BuildBestFits(input BestFitsInput) BestFitsResult {
	filter := ParseBestFitsFilter(string(input.Filter))
	limit := input.Limit
	if limit <= 0 {
		limit = DefaultBestFitsLimit
	}
	res := BestFitsResult{Filter: filter}
	if len(input.Rows) == 0 || len(input.Games) == 0 {
		return res
	}

	baseGameIDs, baseWindows := buildSlipContext(input.SlipLegs, input.Games)
	candidates := collectBestFitCandidates(input, baseGameIDs)
	if len(candidates) == 0 {
		return res
	}

	sortBestFitCandidates(candidates, len(input.Games) > 1, len(input.SlipLegs) > 0)
	counts := countBestFitCandidates(candidates)
	filtered := filterBestFitCandidates(candidates, filter)
	reviewed := reviewBestFitPool(filtered, input, baseWindows)
	return finalizeBestFitsResult(reviewed, counts, filter, limit)
}

func buildSlipContext(
	slipLegs []analyzer.Leg,
	games map[string]analyzer.Game,
) (map[string]bool, map[string]bool) {
	baseGameIDs := make(map[string]bool, len(slipLegs))
	baseWindows := make(map[string]bool, len(slipLegs))
	for _, leg := range slipLegs {
		if leg.GameID == "" {
			continue
		}
		baseGameIDs[leg.GameID] = true
		if g, ok := games[leg.GameID]; ok && !g.Kickoff.IsZero() {
			if label := analyzer.PacingLabel(g.Kickoff); label != "" {
				baseWindows[label] = true
			}
		}
	}
	return baseGameIDs, baseWindows
}

func collectBestFitCandidates(input BestFitsInput, baseGameIDs map[string]bool) []BestFitCard {
	hasSlip := len(input.SlipLegs) > 0
	candidates := make([]BestFitCard, 0, len(input.Rows))
	for _, row := range input.Rows {
		if row.GameID == "" || row.Market == "" || row.Market == "OTHER" || row.Odds == 0 {
			continue
		}
		game, ok := input.Games[row.GameID]
		if !ok || isBestFitRowKickedOff(row, game, input.Now) {
			continue
		}
		if matchesAnySlipLeg(row, input.SlipLegs) {
			continue
		}

		leg := board.RowToAnalyzerLeg(row)
		report := analyzer.GradeLeg(leg, game, true)
		quote, hasQuote := analyzer.MarketQuoteForLeg(game, leg)
		stats := lookupPlayerStats(row, input.Stats)

		price := buildPriceSpectrum(row.Odds, report, quote, hasQuote)
		l5 := buildL5Proof(row, stats)
		opp := buildOpportunityProof(row, stats)
		def := buildDefenseProof(row, game)
		vacated := buildVacatedUsageProof(row, game, stats)

		hasStats := (l5 != nil && l5.Favorable) ||
			(opp != nil && opp.Favorable) ||
			(def != nil && def.Tone == "positive") ||
			vacated != nil

		sameGame := hasSlip && baseGameIDs[row.GameID]
		candidates = append(candidates, BestFitCard{
			Row:           row,
			Report:        report,
			IsGameLine:    !db.IsPlayerMarket(row.Market),
			HasStatsProof: hasStats,
			CrossGame:     hasSlip && !sameGame,
			SameGame:      sameGame,
			Score:         computeBestFitScore(report, price, l5, opp, def, vacated),
			Price:         price,
			L5:            l5,
			Opportunity:   opp,
			Defense:       def,
			Vacated:       vacated,
		})
	}
	return candidates
}

func isBestFitRowKickedOff(row board.Row, game analyzer.Game, now time.Time) bool {
	if now.IsZero() {
		return false
	}
	kickoff := row.Kickoff
	if kickoff.IsZero() {
		kickoff = game.Kickoff
	}
	return !kickoff.IsZero() && !now.Before(kickoff)
}

func sortBestFitCandidates(candidates []BestFitCard, multiGame, hasSlip bool) {
	slices.SortStableFunc(candidates, func(a, b BestFitCard) int {
		if multiGame && hasSlip && a.SameGame != b.SameGame {
			if !a.SameGame {
				return -1
			}
			return 1
		}
		if a.Price.PositiveEV != b.Price.PositiveEV {
			if a.Price.PositiveEV {
				return -1
			}
			return 1
		}
		if a.Price.PositiveEV && b.Price.PositiveEV {
			if c := cmp.Compare(b.Price.EVPct, a.Price.EVPct); c != 0 {
				return c
			}
		}
		if c := cmp.Compare(b.Score, a.Score); c != 0 {
			return c
		}
		if c := cmp.Compare(b.Report.Value.Score, a.Report.Value.Score); c != 0 {
			return c
		}
		if a.Price.HasHold != b.Price.HasHold {
			if a.Price.HasHold {
				return -1
			}
			return 1
		}
		if a.Price.HasHold && b.Price.HasHold {
			if c := cmp.Compare(a.Price.HoldPct, b.Price.HoldPct); c != 0 {
				return c
			}
		}
		return compareBestFitRows(a.Row, b.Row)
	})
}

// reviewBestFitPool prefilters to the top maxBestFitReviewPool candidates
// before running per-candidate ReviewSlip deltas so latency stays well under
// 100 ms.
func reviewBestFitPool(
	candidates []BestFitCard,
	input BestFitsInput,
	baseWindows map[string]bool,
) []BestFitCard {
	poolSize := min(len(candidates), maxBestFitReviewPool)
	pool := candidates[:poolSize]

	baseReview := analyzer.ReviewSlip(input.SlipLegs, input.Games)
	baseRed := countBestFitRedLints(baseReview.Lints)
	nextBuf := make([]analyzer.Leg, len(input.SlipLegs)+1)
	copy(nextBuf, input.SlipLegs)

	reviewed := make([]BestFitCard, 0, poolSize)
	for _, card := range pool {
		cand := board.RowToAnalyzerLeg(card.Row)
		cand.ID = -1
		nextBuf[len(input.SlipLegs)] = cand
		after := analyzer.ReviewSlip(nextBuf, input.Games)
		if countBestFitRedLints(after.Lints) > baseRed {
			continue
		}

		kickoff := card.Row.Kickoff
		if kickoff.IsZero() {
			kickoff = input.Games[card.Row.GameID].Kickoff
		}
		card.Impact = buildFitImpact(
			baseReview,
			after,
			len(input.SlipLegs),
			card.CrossGame,
			card.SameGame,
			kickoff,
			baseWindows,
		)
		reviewed = append(reviewed, card)
	}
	return reviewed
}

func countBestFitCandidates(candidates []BestFitCard) BestFitsResult {
	var counts BestFitsResult
	for _, card := range candidates {
		counts.TotalCount++
		if card.Price.PositiveEV {
			counts.EVCount++
			counts.HasPositiveEV = true
		}
		if card.HasStatsProof {
			counts.StatsCount++
		}
		if card.IsGameLine {
			counts.GameLinesCount++
		} else {
			counts.PropsCount++
		}
	}
	return counts
}

func filterBestFitCandidates(candidates []BestFitCard, filter BestFitsFilter) []BestFitCard {
	if filter == BestFitsFilterAll {
		return candidates
	}
	filtered := make([]BestFitCard, 0, len(candidates))
	for _, card := range candidates {
		if matchesBestFitsFilter(card, filter) {
			filtered = append(filtered, card)
		}
	}
	return filtered
}

func finalizeBestFitsResult(
	reviewed []BestFitCard,
	counts BestFitsResult,
	filter BestFitsFilter,
	limit int,
) BestFitsResult {
	res := counts
	res.Filter = filter
	if len(reviewed) > limit {
		res.HasMore = true
		res.RemainingCount = len(reviewed) - limit
		res.Cards = reviewed[:limit]
	} else {
		res.Cards = reviewed
	}
	return res
}

func matchesBestFitsFilter(card BestFitCard, filter BestFitsFilter) bool {
	switch filter {
	case BestFitsFilterEV:
		return card.Price.PositiveEV
	case BestFitsFilterStats:
		return card.HasStatsProof
	case BestFitsFilterLines:
		return card.IsGameLine
	case BestFitsFilterProps:
		return !card.IsGameLine
	default:
		return true
	}
}

func matchesAnySlipLeg(row board.Row, slipLegs []analyzer.Leg) bool {
	if len(slipLegs) == 0 {
		return false
	}
	rowKey := db.SelectionKey{
		GameID:     row.GameID,
		MarketType: row.Market,
		Team:       row.Team,
		PlayerName: row.PlayerName,
		PlayerID:   row.PlayerID,
		Side:       row.Side,
	}
	for _, leg := range slipLegs {
		legKey := db.SelectionKey{
			GameID:     leg.GameID,
			MarketType: leg.Market,
			Team:       leg.Team,
			PlayerName: leg.PlayerName,
			PlayerID:   leg.PlayerID,
			Side:       leg.Side,
		}
		if db.SameSelection(rowKey, legKey) {
			return true
		}
	}
	return false
}

func lookupPlayerStats(row board.Row, all map[string]analyzer.PlayerStats) analyzer.PlayerStats {
	if len(all) == 0 {
		return analyzer.PlayerStats{}
	}
	if row.PlayerID != "" {
		if s, ok := all[row.PlayerID]; ok {
			return s
		}
	}
	if row.PlayerName != "" {
		if s, ok := all[db.NormalizePlayerName(row.PlayerName)]; ok {
			return s
		}
	}
	return analyzer.PlayerStats{}
}

func computeBestFitScore(
	report analyzer.LegReport,
	price PriceSpectrum,
	l5 *L5Proof,
	opp *OpportunityProof,
	def *DefenseProof,
	vacated *VacatedUsageProof,
) int {
	score := report.Value.Score
	if price.LowVig {
		score += 4
	}
	if l5 != nil && l5.Favorable {
		score += 5
	}
	if opp != nil && opp.Favorable {
		score += 4
	}
	if def != nil {
		switch def.Tone {
		case "positive":
			score += 3
		case "warning":
			score -= 2
		}
	}
	if vacated != nil {
		score += 3
	}
	return score
}

func buildPriceSpectrum(
	offeredOdds int,
	report analyzer.LegReport,
	quote analyzer.MarketQuote,
	hasQuote bool,
) PriceSpectrum {
	spec := PriceSpectrum{
		OfferedOdds: offeredOdds,
		PositiveEV:  report.EV.Positive,
		EVPct:       report.EV.EVPct,
		FairLabel:   report.EV.FairLabel,
		EVSource:    report.EV.Source,
	}
	if hasQuote {
		spec.BookCount = quote.BookCount
		if quote.HoldPct > 0 {
			spec.HasHold = true
			spec.HoldPct = quote.HoldPct * 100
			spec.LowVig = quote.HoldPct <= bestFitLowVigHoldPct
		}
		if quote.MedianImplied > 0 && quote.MedianImplied < 1 {
			spec.MedianOdds = parlay.DecimalToAmerican(1 / quote.MedianImplied)
		}
	}
	if report.EV.Valid && report.EV.FairOdds != 0 {
		spec.FairOdds = report.EV.FairOdds
	}

	switch {
	case spec.PositiveEV:
		spec.PriceLabel = "+EV"
	case spec.LowVig && report.Value.Tag == analyzer.PriceTagGood:
		spec.PriceLabel = "Good Price · Low Vig"
	case spec.LowVig:
		spec.PriceLabel = "Low Vig"
	case report.Value.Tag != "":
		spec.PriceLabel = string(report.Value.Tag)
	}

	// Orient spectrum so further right = better price for the bettor (lower
	// implied probability).
	type marker struct {
		prob float64
		kind string
	}
	markers := make([]marker, 0, 3)
	offeredProb := parlay.ImpliedProb(offeredOdds)
	if offeredProb > 0 && offeredProb < 1 {
		markers = append(markers, marker{prob: offeredProb, kind: "offered"})
	}
	if hasQuote && quote.MedianImplied > 0 && quote.MedianImplied < 1 {
		markers = append(markers, marker{prob: quote.MedianImplied, kind: "median"})
	}
	if report.EV.Valid && report.EV.FairOdds != 0 {
		fairProb := parlay.ImpliedProb(report.EV.FairOdds)
		if fairProb > 0 && fairProb < 1 {
			markers = append(markers, marker{prob: fairProb, kind: "fair"})
		}
	}
	if len(markers) < 2 {
		return spec
	}

	minProb, maxProb := markers[0].prob, markers[0].prob
	for _, m := range markers[1:] {
		minProb = min(minProb, m.prob)
		maxProb = max(maxProb, m.prob)
	}
	span := max(maxProb-minProb, 0.04)
	lo := minProb - span*0.35
	hi := maxProb + span*0.35
	scale := hi - lo
	if scale <= 0 {
		scale = 1
	}
	toPct := func(prob float64) int {
		// Lower implied probability sits further right.
		pct := int(math.Round(((hi - prob) / scale) * 100))
		return max(10, min(90, pct))
	}
	spec.HasSpectrum = true
	for _, m := range markers {
		switch m.kind {
		case "offered":
			spec.OfferedPct = toPct(m.prob)
		case "median":
			spec.MedianPct = toPct(m.prob)
		case "fair":
			spec.FairPct = toPct(m.prob)
		}
	}
	return spec
}

func buildL5Proof(row board.Row, stats analyzer.PlayerStats) *L5Proof {
	if row.Line == nil || len(stats.Games) == 0 {
		return nil
	}
	series := stats.Games[row.Market]
	if len(series) < 2 {
		return nil
	}
	n := min(len(series), bestFitL5MaxBars)
	// stats.Games is most-recent-first; reverse so bars render oldest -> newest.
	vals := make([]float64, n)
	for i := range n {
		vals[n-1-i] = series[i]
	}

	line := *row.Line
	isUnder := strings.EqualFold(row.Side, "UNDER")
	maxVal := max(line, 0)
	hits := 0
	for _, v := range vals {
		if v > maxVal {
			maxVal = v
		}
		if isUnder {
			if v < line {
				hits++
			}
		} else if v > line {
			hits++
		}
	}
	if maxVal <= 0 {
		maxVal = 1
	}

	bars := make([]L5Bar, n)
	for i, v := range vals {
		height := int(math.Round((max(v, 0) / maxVal) * 100))
		height = max(12, min(100, height))
		outcome := "push"
		switch {
		case v > line:
			if isUnder {
				outcome = "miss"
			} else {
				outcome = "hit"
			}
		case v < line:
			if isUnder {
				outcome = "hit"
			} else {
				outcome = "miss"
			}
		}
		bars[i] = L5Bar{
			Value:     v,
			HeightPct: height,
			Outcome:   outcome,
		}
	}

	med := medianFloat64(vals)
	linePct := int(math.Round((max(line, 0) / maxVal) * 100))
	linePct = max(8, min(92, linePct))
	favorable := med > line
	if isUnder {
		favorable = med < line
	}
	if !favorable && n >= 3 && hits >= (n+1)/2 {
		favorable = true
	}

	return &L5Proof{
		Bars:      bars,
		Median:    med,
		Line:      line,
		LinePct:   linePct,
		Hits:      hits,
		Total:     n,
		HitRate:   fmt.Sprintf("%d/%d", hits, n),
		Favorable: favorable,
	}
}

func buildOpportunityProof(row board.Row, stats analyzer.PlayerStats) *OpportunityProof {
	ewma := stats.EWMA
	if ewma == nil || ewma.GamesPlayed < 3 {
		return nil
	}

	var actual, exp float64
	var label, unit string
	var isTD, includeCPOE, includeWOPR bool

	switch strings.ToUpper(strings.TrimSpace(row.Market)) {
	case market.PassYds:
		actual, exp, label, unit, includeCPOE = ewma.PassYds, ewma.ExpPassYds, "xYds", "yds/g", true
	case market.RushYds:
		actual, exp, label, unit = ewma.RushYds, ewma.ExpRushYds, "xYds", "yds/g"
	case market.RecYds:
		actual, exp, label, unit, includeWOPR = ewma.RecYds, ewma.ExpRecYds, "xYds", "yds/g", true
	case market.RushRecYds:
		actual, exp, label, unit = ewma.RushYds+ewma.RecYds, ewma.ExpRushYds+ewma.ExpRecYds, "xYds", "yds/g"
	case market.Receptions:
		actual, exp, label, unit, includeWOPR = ewma.Receptions, ewma.ExpReceptions, "xRec", "rec/g", true
	case market.PassTDs:
		actual, exp, label, unit, isTD, includeCPOE = ewma.PassTDs, ewma.ExpPassTDs, "xTD", "TD/g", true, true
	case market.RushTDs:
		actual, exp, label, unit, isTD = ewma.RushTDs, ewma.ExpRushTDs, "xTD", "TD/g", true
	case market.RecTDs:
		actual, exp, label, unit, isTD, includeWOPR = ewma.RecTDs, ewma.ExpRecTDs, "xTD", "TD/g", true, true
	case market.AnytimeTD:
		actual, exp, label, unit, isTD = ewma.RushTDs+ewma.RecTDs, ewma.ExpRushTDs+ewma.ExpRecTDs, "xTD", "TD/g", true
	default:
		return nil
	}
	if exp <= 0 {
		return nil
	}

	maxVal := max(actual, exp)
	if maxVal <= 0 {
		maxVal = 1
	}
	delta := actual - exp
	isUnder := strings.EqualFold(row.Side, "UNDER")
	favorable := exp > actual
	if isUnder {
		favorable = actual > exp
	}

	var summary string
	if isTD || label == "xRec" {
		summary = fmt.Sprintf("%.1f vs %.1f %s", actual, exp, label)
	} else {
		summary = fmt.Sprintf("%.0f vs %.0f %s", actual, exp, label)
	}

	proof := &OpportunityProof{
		Label:       label,
		Unit:        unit,
		Actual:      actual,
		Expected:    exp,
		Delta:       delta,
		ActualPct:   max(8, min(100, int(math.Round((max(actual, 0)/maxVal)*100)))),
		ExpectedPct: max(8, min(100, int(math.Round((max(exp, 0)/maxVal)*100)))),
		Favorable:   favorable,
		Summary:     summary,
	}
	if includeCPOE && ewma.CPOE != 0 {
		cpoe := ewma.CPOE
		proof.CPOE = &cpoe
	}
	if includeWOPR && stats.Usage != nil {
		if wopr := stats.Usage.RecentWOPR(); wopr > 0 {
			proof.WOPR = &wopr
		}
	}
	return proof
}

func buildDefenseProof(row board.Row, game analyzer.Game) *DefenseProof {
	if row.Team == "" {
		return nil
	}
	split, rank, ok := analyzer.MatchupDefenseRank(row.Market, game.OpponentEPA(row.Team))
	if !ok || rank <= 0 {
		return nil
	}
	opp := ""
	switch row.Team {
	case game.Home:
		opp = game.Away
	case game.Away:
		opp = game.Home
	}
	barPct := max(6, min(100, int(math.Round((float64(rank)/32.0)*100))))
	tone := ""
	if strings.EqualFold(row.Side, "UNDER") {
		switch {
		case rank <= 12:
			tone = "positive"
		case rank >= 21:
			tone = "warning"
		}
	} else {
		switch {
		case rank >= 21:
			tone = "positive"
		case rank <= 12:
			tone = "warning"
		}
	}
	label := fmt.Sprintf("#%d %s D", rank, split)
	if opp != "" {
		label = fmt.Sprintf("vs %s #%d %s D", opp, rank, split)
	}
	return &DefenseProof{
		Team:   opp,
		Split:  split,
		Rank:   rank,
		BarPct: barPct,
		Tone:   tone,
		Label:  label,
	}
}

func buildVacatedUsageProof(
	row board.Row,
	game analyzer.Game,
	stats analyzer.PlayerStats,
) *VacatedUsageProof {
	if !db.IsPlayerMarket(row.Market) || row.Team == "" || strings.EqualFold(row.Side, "UNDER") {
		return nil
	}
	pos := db.NormalizePosition(row.Position)
	if pos == "" {
		pos = db.NormalizePosition(stats.Position)
	}
	names := outSamePosTeammates(game, row.Team, pos, row.PlayerID, row.PlayerName)
	if len(names) == 0 {
		return nil
	}
	summary := fmt.Sprintf("%s out (%s)", strings.Join(names, ", "), pos)
	return &VacatedUsageProof{
		Position:     pos,
		OutTeammates: names,
		Summary:      summary,
	}
}

func buildFitImpact(
	baseReview, after analyzer.SlipReview,
	baseCount int,
	crossGame, sameGame bool,
	kickoff time.Time,
	baseWindows map[string]bool,
) FitImpact {
	impact := FitImpact{
		BaseGrade:  baseReview.Parlay.Letter,
		AfterGrade: after.Parlay.Letter,
		ScoreDelta: after.Parlay.Score - baseReview.Parlay.Score,
		CrossGame:  crossGame,
		SameGame:   sameGame,
	}

	var parts []string
	if impact.BaseGrade != "" && impact.AfterGrade != "" && impact.BaseGrade != impact.AfterGrade {
		parts = append(
			parts,
			fmt.Sprintf("Your slip goes from Grade %s to Grade %s", impact.BaseGrade, impact.AfterGrade),
		)
		if impact.ScoreDelta > 0 {
			impact.Tone = "positive"
		}
	} else if baseCount == 0 && impact.AfterGrade != "" {
		parts = append(parts, "Starts your slip at Grade "+impact.AfterGrade)
	}

	switch {
	case sameGame:
		parts = append(parts, "Same game as another leg, so the book trims the payout")
		impact.Tone = "warning"
	case crossGame:
		parts = append(parts, "Different game from your other legs")
		if impact.Tone == "" {
			impact.Tone = "positive"
		}
	}

	if baseCount > 0 && !kickoff.IsZero() {
		if label := analyzer.PacingLabel(kickoff); label != "" && !baseWindows[label] {
			impact.AddsWindow = label
			if plain := analyzer.PacingPlainLabel(label); plain != "" {
				parts = append(parts, "Adds "+plain)
			}
		}
	}

	impact.Text = strings.Join(parts, " · ")
	return impact
}

func countBestFitRedLints(lints []analyzer.LintFinding) int {
	n := 0
	for _, l := range lints {
		if l.Severity == analyzer.LintRed {
			n++
		}
	}
	return n
}

func compareBestFitRows(a, b board.Row) int {
	if c := cmp.Compare(a.GameID, b.GameID); c != 0 {
		return c
	}
	if c := cmp.Compare(a.PlayerName, b.PlayerName); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Market, b.Market); c != 0 {
		return c
	}
	if c := cmp.Compare(a.Side, b.Side); c != 0 {
		return c
	}
	var la, lb float64
	if a.Line != nil {
		la = *a.Line
	}
	if b.Line != nil {
		lb = *b.Line
	}
	return cmp.Compare(la, lb)
}
