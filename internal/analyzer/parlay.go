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
	parlayStandardLegDec = 2.0
)

// BuildScore ranks suggestions. No surface shows it.
type BuildScore struct {
	Scored bool // at least one leg had a Price tag
	Score  int
	Bloat  bool
}

// SlipReview is everything the slip surfaces render: one report per leg, the
// book's cut, the callout, the kickoff pacing, the construction findings, and
// the hidden build score that ranks suggestions.
type SlipReview struct {
	Legs    []LegReport
	Cut     BookCut
	Callout Callout
	Build   BuildScore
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
// Review.Callout are rebuilt from what is left. Build score and Sweat pacing
// stay attached to the shared slip context. Returns zero ReviewedSlip when no
// legs match or when the review's leg reports do not match the leg slice in
// length.
func (r ReviewedSlip) ForViewer(viewerLegs []db.Leg) ReviewedSlip {
	if len(viewerLegs) == 0 || len(r.Legs) == 0 {
		return ReviewedSlip{}
	}
	if len(r.Review.Legs) != len(r.Legs) {
		return ReviewedSlip{}
	}
	reportsByID := make(map[int64]LegReport, len(r.Review.Legs))
	for _, report := range r.Review.Legs {
		if report.LegID != 0 {
			reportsByID[report.LegID] = report
		}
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
		report, ok := matchLegReport(leg, i, reportsByID, r.Review.Legs)
		if !ok {
			continue
		}
		outLegs = append(outLegs, leg)
		outReports = append(outReports, report)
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

// ForTicket scopes a Versus player's reviewed slip to their own ticket. It
// starts from ForViewer and also drops findings that name a leg outside the
// ticket, so a callout can never name another player's leg. The cut and
// callout rebuild from what remains.
func (r ReviewedSlip) ForTicket(viewerLegs []db.Leg) ReviewedSlip {
	scoped := r.ForViewer(viewerLegs)
	if len(scoped.Legs) == 0 {
		return scoped
	}
	viewerIDs := make(map[int64]bool, len(scoped.Legs))
	for _, leg := range scoped.Legs {
		viewerIDs[leg.ID] = true
	}
	lints := make([]LintFinding, 0, len(scoped.Review.Lints))
	for _, lint := range scoped.Review.Lints {
		within := true
		for _, id := range lint.LegIDs {
			if !viewerIDs[id] {
				within = false
				break
			}
		}
		if within {
			lints = append(lints, lint)
		}
	}
	scoped.Review.Lints = lints
	scoped.Review.Callout = pickCallout(scoped.Legs, scoped.Review.Legs, lints)
	return scoped
}

// ReviewSlip grades every leg, builds the book's cut and callout, paces the
// kickoffs, runs the construction linter, and scores the hidden build score.
// games may miss a leg; that leg still gets a hit chance from its price and no
// Value grade.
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
	review.Build = buildTicketScore(legs, review.Legs, review.Lints, games)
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

// buildTicketScore computes the hidden build score that ranks suggestions. A
// slip with no graded legs is unscored. The numeric score matches ScoreParlay.
func buildTicketScore(legs []Leg, reports []LegReport, lints []LintFinding, games map[string]Game) BuildScore {
	gradedSum, gradedCount := 0, 0
	for _, report := range reports {
		if report.Value.Tag == "" {
			continue
		}
		gradedSum += report.Value.Score
		gradedCount++
	}
	if gradedCount == 0 {
		return BuildScore{}
	}
	ticket := ticketDecimal(legs)
	pricedCount := 0
	for _, leg := range legs {
		if parlay.AmericanToDecimal(leg.Odds) > 1 {
			pricedCount++
		}
	}
	hold, ok := ticketHoldStats(legs, reports, games)
	if !ok {
		hold = 0
	}
	reds := 0
	for _, lint := range lints {
		if lint.Severity == LintRed {
			reds++
		}
	}
	_, bloat := bloatImpact(pricedCount, ticket)
	return BuildScore{
		Scored: true,
		Score:  ScoreParlay(gradedSum, gradedCount, pricedCount, ticket, hold, reds),
		Bloat:  bloat,
	}
}

// ScoreParlay computes the numeric build score from precomputed leg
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

// bloatDetail describes a long ticket whose per-leg multiplier is small. It
// reads the legs' own prices, never a same-game discount.
func bloatDetail(legs []Leg) (string, bool) {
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
	if _, ok := bloatImpact(count, ticket); !ok {
		return "", false
	}
	return fmt.Sprintf("%d legs for %.1f×. That pays like %s.", count, ticket, standardLegPhrase(ticket)), true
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
	hold, ok := ticketHoldStats(legs, reports, games)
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

func ticketHoldStats(legs []Leg, reports []LegReport, games map[string]Game) (hold float64, ok bool) {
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
	}
	if counted == 0 {
		return 0, false
	}
	return 1 - product, true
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

func conflictsImpact(reds int) (int, bool) {
	if reds == 0 {
		return 0, false
	}
	return max(parlayRedPenalty*reds, parlayRedCap), true
}
