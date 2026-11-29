package analyzer

import "fmt"

// Canonical breakdown component keys, labels, and anchors. Rows always appear
// in key order: price efficiency, script, reach, cap.
const (
	ComponentKeyPriceEfficiency = "price_efficiency"
	ComponentKeyScript          = "script"
	ComponentKeyReach           = "reach"
	ComponentKeyCap             = "cap"

	ComponentLabelPriceEfficiency = "Price efficiency"
	ComponentLabelScript          = "Script"
	ComponentLabelReach           = "Reach"
	ComponentLabelCap             = "Cap"

	// Component anchors name the detail section a drawer row scrolls to.
	ComponentAnchorBookCut = "book_cut"
	ComponentAnchorHitRate = "hit_rate"
	ComponentAnchorSynergy = "synergy"
	ComponentAnchorContext = "context"
)

// GradeComponent is one row of a leg's or slip's grade breakdown. The points
// add up to the grade's Score exactly: every cap and clamp lands on the cap
// row, so a drawer can show each row and trust the total.
type GradeComponent struct {
	Key    string // price_efficiency | script | reach | cap
	Label  string // "Price efficiency", "Script", "Reach", "Cap"
	Points int    // signed points; cap and reach are <= 0
	Line   string // one roast-safe sentence
	Anchor string // drawer detail section: book_cut | hit_rate | synergy | context
}

// appendComponent adds a row when it has points, plus the price and reach rows
// that always appear. Script and cap stay out of the list when they are zero.
func appendComponent(components []GradeComponent, c GradeComponent, always bool) []GradeComponent {
	if c.Points == 0 && !always {
		return components
	}
	return append(components, c)
}

// buildLegBreakdown fills a leg's rows in key order: Price efficiency, Script
// when it paid, Reach, then Cap when a cap or clamp moved the score.
func buildLegBreakdown(
	price priceEval,
	scriptPoints int,
	scriptLine string,
	reachPoints int,
	reachLine string,
	score, subtotal int,
	capNote string,
	cfg V2Config,
) []GradeComponent {
	return buildBreakdown(
		price,
		false,
		"No retail odds listed to compare against fair value.",
		scriptPoints,
		scriptLine,
		reachPoints,
		reachLine,
		score,
		subtotal,
		capNote,
		cfg,
	)
}

// buildSlipBreakdown fills a slip's rows in key order: Price efficiency,
// Script when it paid, Reach, then Cap when a cap or clamp moved the score.
func buildSlipBreakdown(
	price priceEval,
	scriptPoints int,
	scriptLine string,
	reachPoints int,
	reachLine string,
	score, subtotal int,
	capNote string,
	cfg V2Config,
) []GradeComponent {
	return buildBreakdown(
		price,
		true,
		"Missing retail odds on one or more legs.",
		scriptPoints,
		scriptLine,
		reachPoints,
		reachLine,
		score,
		subtotal,
		capNote,
		cfg,
	)
}

// buildBreakdown assembles the rows once for both legs and slips so the order
// and the sum invariant stay the same everywhere.
func buildBreakdown(
	price priceEval,
	ticket bool,
	missingLine string,
	scriptPoints int,
	scriptLine string,
	reachPoints int,
	reachLine string,
	score, subtotal int,
	capNote string,
	cfg V2Config,
) []GradeComponent {
	components := make([]GradeComponent, 0, 4)
	components = appendComponent(components, priceComponent(price, ticket, missingLine), true)
	if scriptPoints != 0 {
		if scriptLine == "" {
			scriptLine = "The stack leans the same way, so it earns a small bonus."
		}
		components = appendComponent(components, GradeComponent{
			Key:    ComponentKeyScript,
			Label:  ComponentLabelScript,
			Points: scriptPoints,
			Line:   scriptLine,
			Anchor: ComponentAnchorSynergy,
		}, false)
	}
	components = appendComponent(components, GradeComponent{
		Key:    ComponentKeyReach,
		Label:  ComponentLabelReach,
		Points: reachPoints,
		Line:   reachLine,
		Anchor: ComponentAnchorHitRate,
	}, true)
	components = appendComponent(components, capComponent(score-subtotal, score, capNote, cfg), false)
	return components
}

// capComponent builds the Cap row. Its points absorb every cap and clamp, so
// the breakdown always sums to the score.
func capComponent(points, score int, note string, cfg V2Config) GradeComponent {
	if note == "" {
		note = "the points ran out of room."
	}
	return GradeComponent{
		Key:    ComponentKeyCap,
		Label:  ComponentLabelCap,
		Points: points,
		Line:   fmt.Sprintf("Capped at %s (%d): %s", letterForScore(score, cfg), score, note),
		Anchor: ComponentAnchorContext,
	}
}

// slipScriptLine explains the script credit with the stack warning when there
// is one, or a short neutral line for plain positive correlation.
func slipScriptLine(warnings []Warning, corrMult float64) string {
	for _, w := range warnings {
		if w.Rule == ruleStackShootout || w.Rule == ruleStackClockDrain {
			return w.Message
		}
	}
	if corrMult >= 1.05 {
		return "The legs lean the same way, so the same script cashes them."
	}
	return ""
}
