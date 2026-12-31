package analyzer

import (
	"fmt"
	"math"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

const (
	parlayBloatMinLegs  = 4
	parlayBloatFreeLegs = 3
	parlayBloatPerLeg   = -3
	parlayBloatCap      = -15
	parlayBloatMaxMult  = 1.55
	parlayVigFreePct    = 25.0
	parlayVigCap        = -10
	parlayRedPenalty    = -8
	parlayRedCap        = -20
	// HighHoldThreshold is the minimum two-way hold (8%) counted as a high-hold leg.
	HighHoldThreshold    = 0.08
	parlayHighHoldPct    = HighHoldThreshold
	parlayStandardLegDec = 2.0
)

// ParlayGrade is the letter for a whole slip. It starts from the average Value
// score of the graded legs and then charges for a long build that pays little,
// a stacked hold, and every Red construction finding.
type ParlayGrade struct {
	Letter   string // "" when no leg has a Value grade
	Score    int
	Verdict  string
	Rows     []Explanation
	Ungraded int // legs without a Value grade
}

// SlipReview is everything the slip surfaces render: one report per leg, the
// book's cut, the callout, the parlay grade, the kickoff pacing, and the
// construction findings.
type SlipReview struct {
	Legs    []LegReport
	Cut     BookCut
	Callout Callout
	Parlay  ParlayGrade
	Pacing  SweatPacing
	Lints   []LintFinding
}

// ReviewedSlip pairs the position-enriched analyzer legs with their computed
// SlipReview so callers do not repeat signal loading, conversion, or filtering.
type ReviewedSlip struct {
	Legs   []Leg
	Review SlipReview
}

// ForViewer returns a ReviewedSlip scoped to viewerLegs: Legs keeps only the
// matching leg IDs in slip order, Review.Legs keeps their reports, Review.Lints
// keeps findings that mention at least one of those legs, and Review.Cut and
// Review.Callout are rebuilt from what is left. Parlay grade and Sweat pacing
// stay attached to the shared slip context. Returns zero ReviewedSlip when no
// legs match.
func (r ReviewedSlip) ForViewer(viewerLegs []db.Leg) ReviewedSlip {
	if len(viewerLegs) == 0 || len(r.Legs) == 0 {
		return ReviewedSlip{}
	}
	viewerIDs := make(map[int64]bool, len(viewerLegs))
	for _, m := range viewerLegs {
		if m.ID != 0 {
			viewerIDs[m.ID] = true
		}
	}
	outLegs := make([]Leg, 0, len(viewerLegs))
	outReports := make([]LegReport, 0, len(viewerLegs))
	for i, leg := range r.Legs {
		if !viewerIDs[leg.ID] {
			continue
		}
		outLegs = append(outLegs, leg)
		if i < len(r.Review.Legs) {
			outReports = append(outReports, r.Review.Legs[i])
		}
	}
	if len(outLegs) == 0 {
		return ReviewedSlip{}
	}
	filtered := r.Review
	filtered.Lints = nil
	for _, lint := range r.Review.Lints {
		for _, id := range lint.LegIDs {
			if viewerIDs[id] {
				filtered.Lints = append(filtered.Lints, lint)
				break
			}
		}
	}
	filtered.Legs = outReports
	filtered.Cut = buildBookCut(outLegs, outReports)
	filtered.Callout = pickCallout(outLegs, outReports, filtered.Lints)
	return ReviewedSlip{
		Legs:   outLegs,
		Review: filtered,
	}
}

// ReviewSlip grades every leg, builds the book's cut and callout, paces the
// kickoffs, runs the construction linter, and builds the parlay grade. games
// may miss a leg; that leg still gets a hit chance from its price and no Value
// grade.
func ReviewSlip(legs []Leg, games map[string]Game) SlipReview {
	review := SlipReview{
		Legs:  make([]LegReport, 0, len(legs)),
		Lints: Lint(legs, games),
	}
	for _, leg := range legs {
		game, ok := games[leg.GameID]
		review.Legs = append(review.Legs, GradeLeg(leg, game, ok && leg.GameID != ""))
	}
	fillLegCuts(legs, review.Legs, games)
	fillPayoutShares(legs, review.Legs)
	review.Cut = buildBookCut(legs, review.Legs)
	review.Callout = pickCallout(legs, review.Legs, review.Lints)
	review.Parlay = gradeParlay(legs, review.Legs, review.Lints, games)
	review.Pacing = sweatPacing(legs, games)
	return review
}

// fillPayoutShares gives each priced leg its share of the ticket's multiplier.
// The share is ln(leg decimal) / ln(ticket decimal), so the legs' shares always
// sum to one. A leg with no price, or a ticket at even money, keeps zero.
func fillPayoutShares(legs []Leg, reports []LegReport) {
	ticket := ticketDecimal(legs)
	if ticket <= 1 {
		return
	}
	denominator := math.Log(ticket)
	if denominator <= 0 {
		return
	}
	for i := range reports {
		decimal := parlay.AmericanToDecimal(legs[i].Odds)
		if decimal <= 1 {
			continue
		}
		reports[i].Hit.PayoutShare = math.Log(decimal) / denominator
	}
}

// ticketDecimal is the combined decimal payout of the legs that have a price.
func ticketDecimal(legs []Leg) float64 {
	combined := 1.0
	for _, leg := range legs {
		decimal := parlay.AmericanToDecimal(leg.Odds)
		if decimal <= 1 {
			continue
		}
		combined *= decimal
	}
	return combined
}

// gradeParlay builds the slip-level grade. A slip with no graded legs gets no
// letter and no rows, because the price is the story and there is none yet.
func gradeParlay(legs []Leg, reports []LegReport, lints []LintFinding, games map[string]Game) ParlayGrade {
	graded := make([]int, 0, len(reports))
	ungraded := 0
	for _, report := range reports {
		if report.Value.Tag == "" {
			ungraded++
			continue
		}
		graded = append(graded, report.Value.Score)
	}
	if len(graded) == 0 {
		return ParlayGrade{Ungraded: ungraded}
	}

	rows := make([]Explanation, 0, 6)
	rows = append(rows, legAverageRow(graded))
	if row, ok := bloatRow(legs); ok {
		rows = append(rows, row)
	}
	if row, ok := vigStackRow(legs, reports, games); ok {
		rows = append(rows, row)
	}
	if row, ok := conflictsRow(lints); ok {
		rows = append(rows, row)
	}
	if ungraded > 0 {
		rows = append(rows, unpricedRow(ungraded))
	}

	score := 0
	for _, row := range rows {
		score += row.Impact
	}
	if score < 0 {
		rows = append(rows, floorRow(score))
		score = 0
	}

	grade := ParlayGrade{
		Letter:   parlayLetter(score),
		Score:    score,
		Rows:     rows,
		Ungraded: ungraded,
	}
	grade.Verdict = parlayVerdict(grade.Letter, rows)
	return grade
}

func legAverageRow(scores []int) Explanation {
	sum := 0
	for _, score := range scores {
		sum += score
	}
	average := int(math.Round(float64(sum) / float64(len(scores))))
	noun := "legs"
	if len(scores) == 1 {
		noun = "leg"
	}
	return Explanation{
		Code:   explanationLegAverage,
		Label:  "Leg average",
		Impact: average,
		Detail: fmt.Sprintf("The %d graded %s average %d. That is the starting point.", len(scores), noun, average),
	}
}

// ScoreParlay computes the numeric parlay grade score from precomputed leg
// aggregates and ticket hold without allocating explanations or re-grading legs.
func ScoreParlay(
	gradedSum, gradedCount, pricedCount int,
	combinedDecimal, ticketHold float64,
	redCount int,
) int {
	if gradedCount == 0 {
		return 0
	}
	score := int(math.Round(float64(gradedSum) / float64(gradedCount)))
	if impact, ok := bloatImpact(pricedCount, combinedDecimal); ok {
		score += impact
	}
	if impact, ok := vigStackImpact(ticketHold); ok {
		score += impact
	}
	if impact, ok := conflictsImpact(redCount); ok {
		score += impact
	}
	return max(score, 0)
}

func bloatImpact(count int, ticket float64) (int, bool) {
	if count < parlayBloatMinLegs || ticket <= 1 {
		return 0, false
	}
	perLeg := math.Pow(ticket, 1/float64(count))
	if perLeg >= parlayBloatMaxMult {
		return 0, false
	}
	return max(parlayBloatPerLeg*(count-parlayBloatFreeLegs), parlayBloatCap), true
}

// bloatRow charges a long ticket whose per-leg multiplier is small. It reads the
// legs' own prices, never a same-game discount.
func bloatRow(legs []Leg) (Explanation, bool) {
	ticket := 1.0
	count := 0
	for _, leg := range legs {
		decimal := parlay.AmericanToDecimal(leg.Odds)
		if decimal <= 1 {
			continue
		}
		ticket *= decimal
		count++
	}
	impact, ok := bloatImpact(count, ticket)
	if !ok {
		return Explanation{}, false
	}
	return Explanation{
		Code:   explanationBloat,
		Label:  "Bloat",
		Impact: impact,
		Detail: fmt.Sprintf("%d legs for %.1f×. That pays like %s.", count, ticket, standardLegPhrase(ticket)),
	}, true
}

// standardLegPhrase names a payout in even-money legs, so a long ticket reads
// like the small payout it is.
func standardLegPhrase(ticket float64) string {
	legs := max(int(math.Round(ticket/parlayStandardLegDec)), 1)
	if legs == 1 {
		return "1 standard leg"
	}
	return fmt.Sprintf("%d standard legs", legs)
}

// TicketHoldPct returns the implied ticket hold as a decimal fraction from
// vig-stack math across priced legs, or 0 when no leg has both a price and a
// fair-chance estimate.
func TicketHoldPct(legs []Leg, reports []LegReport, games map[string]Game) float64 {
	hold, _, ok := ticketHoldStats(legs, reports, games)
	if !ok {
		return 0
	}
	return hold
}

func vigStackImpact(hold float64) (int, bool) {
	if hold*100 <= parlayVigFreePct {
		return 0, false
	}
	over := hold*100 - parlayVigFreePct
	impact := max(-int(math.Ceil(over/2)), parlayVigCap)
	if impact == 0 {
		return 0, false
	}
	return impact, true
}

// vigStackRow charges a ticket whose combined hold passes 25%. The hold is one
// minus the product of each leg's fair chance times its price, using the fair
// reference when it exists and a baseline-hold estimate otherwise.
func vigStackRow(legs []Leg, reports []LegReport, games map[string]Game) (Explanation, bool) {
	hold, highHold, ok := ticketHoldStats(legs, reports, games)
	if !ok {
		return Explanation{}, false
	}
	impact, ok := vigStackImpact(hold)
	if !ok {
		return Explanation{}, false
	}
	return Explanation{
		Code:   explanationVigStack,
		Label:  "Vig stack",
		Impact: impact,
		Detail: fmt.Sprintf("The book takes %.0f%% across the ticket. %s.", hold*100, highHoldPhrase(highHold)),
	}, true
}

func ticketHoldStats(legs []Leg, reports []LegReport, games map[string]Game) (hold float64, highHold int, ok bool) {
	product := 1.0
	counted := 0
	for i, leg := range legs {
		decimal := parlay.AmericanToDecimal(leg.Odds)
		if decimal <= 1 || i >= len(reports) {
			continue
		}
		h := LegHold(leg, games)
		fair := fairEstimate(leg, reports[i], h)
		if fair <= 0 || fair >= 1 {
			continue
		}
		product *= fair * decimal
		counted++
		if h >= parlayHighHoldPct {
			highHold++
		}
	}
	if counted == 0 {
		return 0, 0, false
	}
	return 1 - product, highHold, true
}

// LegHold is the measured two-way hold when the game carries a quote, else the
// market baseline. Zero means the market has no hold estimate.
func LegHold(leg Leg, games map[string]Game) float64 {
	hold, _ := legHold(leg, games)
	return hold
}

// legHold reports the hold estimate and whether it was measured from a
// two-way quote rather than guessed from the market baseline.
func legHold(leg Leg, games map[string]Game) (hold float64, measured bool) {
	if game, ok := games[leg.GameID]; ok {
		if quote, found := marketQuoteForLeg(game, leg); found && quote.HoldPct > 0 {
			return quote.HoldPct, true
		}
	}
	return baselineHold(leg.Market), false
}

// fairEstimate de-vigs a leg's price by its hold. A fair reference already is
// no-vig, so it wins outright.
func fairEstimate(leg Leg, report LegReport, hold float64) float64 {
	if report.Hit.NoVig && report.Hit.Prob > 0 && report.Hit.Prob < 1 {
		return report.Hit.Prob
	}
	implied := parlay.ImpliedProb(leg.Odds)
	if implied <= 0 || implied >= 1 {
		return 0
	}
	if hold > 0 {
		return implied / (1 + hold)
	}
	return implied
}

func highHoldPhrase(legs int) string {
	switch legs {
	case 0:
		return "No leg carries 8% hold or more"
	case 1:
		return "1 leg carries 8% hold or more"
	default:
		return fmt.Sprintf("%d legs carry 8%% hold or more", legs)
	}
}

func conflictsImpact(reds int) (int, bool) {
	if reds == 0 {
		return 0, false
	}
	return max(parlayRedPenalty*reds, parlayRedCap), true
}

// conflictsRow charges each Red construction finding, capped.
func conflictsRow(lints []LintFinding) (Explanation, bool) {
	reds := 0
	for _, lint := range lints {
		if lint.Severity == LintRed {
			reds++
		}
	}
	impact, ok := conflictsImpact(reds)
	if !ok {
		return Explanation{}, false
	}
	detail := "1 real conflict in the build."
	if reds > 1 {
		detail = fmt.Sprintf("%d real conflicts in the build.", reds)
	}
	return Explanation{
		Code:   explanationConflicts,
		Label:  "Construction conflicts",
		Impact: impact,
		Detail: detail,
		Anchor: "construction-review",
	}, true
}

func unpricedRow(ungraded int) Explanation {
	detail := "1 leg has no price yet."
	if ungraded > 1 {
		detail = fmt.Sprintf("%d legs have no price yet.", ungraded)
	}
	return Explanation{
		Code:   explanationNoPrice,
		Label:  "No price yet",
		Impact: 0,
		Detail: detail,
	}
}

func floorRow(score int) Explanation {
	return Explanation{
		Code:   explanationFloor,
		Label:  "Floor",
		Impact: -score,
		Detail: "A build this taxed cannot score below zero. It stops here.",
	}
}

// ParlayLetter maps a numeric parlay grade score to its A-F letter grade.
func ParlayLetter(score int) string {
	return parlayLetter(score)
}

func parlayLetter(score int) string {
	switch {
	case score >= 85:
		return "A"
	case score >= 73:
		return "B"
	case score >= 60:
		return "C"
	case score >= 48:
		return "D"
	default:
		return "F"
	}
}

type parlayVerdictKey struct {
	letter string
	code   string
}

var parlayVerdicts = map[parlayVerdictKey]string{
	{"B", explanationBloat}:     "A leg or two adds little payout. Still a fair build.",
	{"B", explanationVigStack}:  "The book takes a slice on every leg. Still fair.",
	{"B", explanationConflicts}: "One conflict is priced in. The rest is fine.",
	{"C", explanationBloat}:     "Too many legs for the payout. Trim one or own it.",
	{"C", explanationVigStack}:  "The hold stacks up across the ticket.",
	{"C", explanationConflicts}: "These legs want different games. That costs you.",
	{"D", explanationBloat}:     "Long ticket, thin payout. The math is uphill.",
	{"D", explanationVigStack}:  "The book's cut is the story here.",
	{"D", explanationConflicts}: "The legs fight each other. Fix the build first.",
	{"F", explanationBloat}:     "All those legs buy almost nothing.",
	{"F", explanationVigStack}:  "The hold buries this ticket.",
	{"F", explanationConflicts}: "This slip contradicts itself. Something has to give.",
}

var parlayVerdictFallbacks = map[string]string{
	"A": "Clean ticket. Let it ride.",
	"B": "Solid build. Nothing loud to fix.",
	"C": "The build is working against you.",
	"D": "The math is uphill here.",
	"F": "The build is fighting itself.",
}

// parlayVerdict keys off the letter and the row that moved it hardest. The leg
// average is the starting point, and the floor only rescues, so neither drives
// the line.
func parlayVerdict(letter string, rows []Explanation) string {
	code := ""
	best := 0
	for _, row := range rows {
		if row.Code == explanationLegAverage || row.Code == explanationFloor {
			continue
		}
		magnitude := absValueImpact(row.Impact)
		if magnitude > best {
			best = magnitude
			code = row.Code
		}
	}
	if verdict, ok := parlayVerdicts[parlayVerdictKey{letter: letter, code: code}]; ok {
		return verdict
	}
	return parlayVerdictFallbacks[letter]
}
