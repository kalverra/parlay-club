package analyzer

import (
	"fmt"
	"math"
	"strings"

	"github.com/kalverra/parlay-club/internal/parlay"
)

const vigDragMinDiff = 0.015

// ChanceStep is one priced leg's step in the pre-game hit-chance breakdown.
type ChanceStep struct {
	LegID          int64
	Label          string
	Odds           int
	LegProb        float64
	CumulativeProb float64
	DropRatio      float64
	Band           int // per-leg hitBand(LegProb) for dot tinting
	PriceScore     int // ValueGrade.Score; 0 when ungraded
	PriceTag       PriceTag
	PayoutShare    float64 // HitChance.PayoutShare (0..1)
	HasRedLint     bool    // leg appears in any LintRed finding
	IsSteepest     bool
}

// CompoundingStep is one leg-count entry in the compact compounding strip.
type CompoundingStep struct {
	Count   int
	Prob    float64
	Percent string // whole percent via formatBreakdownPct
	Band    int
	Current bool
}

// ChanceBreakdown summarizes a slip's pre-game hit chance, fair-vs-implied
// divergence, leg-count compounding, takeaway, and construction drivers.
type ChanceBreakdown struct {
	Steps               []ChanceStep
	FairCombinedProb    float64
	ImpliedCombinedProb float64
	AvgLegProb          float64 // geometric mean: FairCombinedProb^(1/N)
	CombinedBand        int
	HasVigDrag          bool
	RedCount            int
	GreenCount          int
	SteepestNote        string
	VigNote             string
	Compounding         []CompoundingStep
	Takeaway            string
}

// ChancePreview is a compact before/after hit-chance comparison for swapping
// or adding a leg on the pick board.
type ChancePreview struct {
	BeforeProb    float64
	AfterProb     float64
	BeforePercent string
	AfterPercent  string
	BeforeBand    int
	AfterBand     int
	DeltaPP       int
}

// BuildChanceBreakdown computes per-leg hit-chance and price-tag breakdown
// steps in display order, fair vs. book-implied combined probability,
// geometric-mean leg-count compounding, percentage-only takeaway copy, and
// vig/lint driver counts from an already-computed SlipReview.
func BuildChanceBreakdown(legs []Leg, review SlipReview) ChanceBreakdown {
	var out ChanceBreakdown
	redLegIDs := make(map[int64]bool)
	for _, lint := range review.Lints {
		switch lint.Severity {
		case LintRed:
			out.RedCount++
			for _, id := range lint.LegIDs {
				if id != 0 {
					redLegIDs[id] = true
				}
			}
		case LintGreen:
			out.GreenCount++
		}
	}

	reportsByID := make(map[int64]LegReport, len(review.Legs))
	for _, r := range review.Legs {
		if r.LegID != 0 {
			reportsByID[r.LegID] = r
		}
	}

	cumulative := 1.0
	impliedCombined := 1.0
	hasImplied := false
	steepestIdx := -1
	maxDrop := -1.0
	steepestPrev := 1.0
	steepestOdds := 0

	for i, leg := range legs {
		report, ok := matchLegReport(leg, i, reportsByID, review.Legs)
		if !ok {
			continue
		}
		prob := report.Hit.Prob
		if !isValidUnitProb(prob) {
			continue
		}

		prev := cumulative
		cumulative *= prob
		dropRatio := 1.0 - prob

		label := strings.TrimSpace(selection(leg))
		if label == "" {
			label = fmt.Sprintf("Leg %d", leg.ID)
		}

		step := ChanceStep{
			LegID:          leg.ID,
			Label:          label,
			Odds:           leg.Odds,
			LegProb:        prob,
			CumulativeProb: cumulative,
			DropRatio:      dropRatio,
			Band:           hitBand(prob),
			PriceScore:     report.Value.Score,
			PriceTag:       report.Value.Tag,
			PayoutShare:    report.Hit.PayoutShare,
			HasRedLint:     leg.ID != 0 && redLegIDs[leg.ID],
		}
		out.Steps = append(out.Steps, step)

		if dropRatio > maxDrop {
			maxDrop = dropRatio
			steepestIdx = len(out.Steps) - 1
			steepestPrev = prev
			steepestOdds = leg.Odds
		}

		if leg.Odds != 0 {
			imp := parlay.ImpliedProb(leg.Odds)
			if isValidUnitProb(imp) {
				impliedCombined *= imp
				hasImplied = true
			}
		}
	}

	n := len(out.Steps)
	if n == 0 {
		return out
	}

	out.FairCombinedProb = cumulative
	out.AvgLegProb = math.Pow(cumulative, 1.0/float64(n))
	out.CombinedBand = hitBand(cumulative)
	if hasImplied {
		out.ImpliedCombinedProb = impliedCombined
	}

	if n >= 2 && steepestIdx >= 0 {
		out.Steps[steepestIdx].IsSteepest = true
		s := out.Steps[steepestIdx]
		out.SteepestNote = formatSteepestNote(s.Label, steepestOdds, steepestPrev, s.CumulativeProb)
	}

	vigStackFired := hasExplanationCode(review.Parlay.Rows, explanationVigStack)
	out.HasVigDrag = (hasImplied && out.ImpliedCombinedProb-out.FairCombinedProb >= vigDragMinDiff) || vigStackFired
	if hasImplied && (math.Abs(out.ImpliedCombinedProb-out.FairCombinedProb) >= vigDragMinDiff || vigStackFired) {
		out.VigNote = fmt.Sprintf(
			"Fair %s · Book implied %s",
			formatBreakdownPct(out.FairCombinedProb),
			formatBreakdownPct(out.ImpliedCombinedProb),
		)
	}

	out.Compounding = buildCompoundingSteps(n, out.FairCombinedProb, out.AvgLegProb)
	out.Takeaway = buildBreakdownTakeaway(out.Steps, out.FairCombinedProb, out.AvgLegProb)

	return out
}

func buildCompoundingSteps(n int, fairCombined, avgLegProb float64) []CompoundingStep {
	start, end := 1, 4
	switch {
	case n == 4:
		start, end = 1, 5
	case n >= 5:
		start, end = n-3, n+1
	}
	steps := make([]CompoundingStep, 0, end-start+1)
	for count := start; count <= end; count++ {
		prob := math.Pow(avgLegProb, float64(count))
		if count == n {
			prob = fairCombined
		}
		steps = append(steps, CompoundingStep{
			Count:   count,
			Prob:    prob,
			Percent: formatBreakdownPct(prob),
			Band:    hitBand(prob),
			Current: count == n,
		})
	}
	return steps
}

func buildBreakdownTakeaway(steps []ChanceStep, fairCombined, avgLegProb float64) string {
	n := len(steps)
	if n <= 1 {
		return ""
	}

	for _, s := range steps {
		isChalk := (s.LegProb >= 0.72 && s.PayoutShare > 0 && s.PayoutShare < 0.15) ||
			(s.PriceTag == PriceTagRipOff && s.LegProb >= 0.65)
		if isChalk {
			return fmt.Sprintf(
				"%s adds %s of the payout while still carrying %s bust risk.",
				s.Label,
				formatBreakdownPct(s.PayoutShare),
				formatBreakdownPct(1.0-s.LegProb),
			)
		}
	}

	for _, s := range steps {
		if s.PriceTag == PriceTagRipOff {
			return s.Label + " is priced as a Rip Off — swapping it trims book hold."
		}
	}

	lowest := steps[0]
	for _, s := range steps[1:] {
		if s.LegProb < lowest.LegProb {
			lowest = s
		}
	}
	if lowest.LegProb <= 0.35 && lowest.LegProb < avgLegProb-0.12 {
		withoutProb := fairCombined / lowest.LegProb
		return fmt.Sprintf(
			"%s carries %s of the payout — without it the ticket jumps from %s to %s.",
			lowest.Label,
			formatBreakdownPct(lowest.PayoutShare),
			formatBreakdownPct(fairCombined),
			formatBreakdownPct(withoutProb),
		)
	}

	if n >= 4 {
		return fmt.Sprintf(
			"%d legs averaging %s each lands at %s — every extra leg compounds the risk.",
			n,
			formatBreakdownPct(avgLegProb),
			formatBreakdownPct(fairCombined),
		)
	}

	withoutOne := math.Pow(avgLegProb, float64(n-1))
	return fmt.Sprintf(
		"Balanced %d-leg slip (~%s each) — cutting 1 leg lifts hit chance to %s.",
		n,
		formatBreakdownPct(avgLegProb),
		formatBreakdownPct(withoutOne),
	)
}

// PreviewChanceStep computes the before/after hit-chance summary when adding
// or swapping a leg onto a ticket whose remaining legs combine to currentProb.
func PreviewChanceStep(currentProb, candidateProb float64) ChancePreview {
	if math.IsNaN(currentProb) || math.IsInf(currentProb, 0) || currentProb <= 0 || currentProb > 1 {
		return ChancePreview{}
	}
	if !isValidUnitProb(candidateProb) {
		return ChancePreview{}
	}
	afterProb := currentProb * candidateProb
	beforeBand := 1
	if currentProb < 1 {
		beforeBand = hitBand(currentProb)
	}
	return ChancePreview{
		BeforeProb:    currentProb,
		AfterProb:     afterProb,
		BeforePercent: formatBreakdownPct(currentProb),
		AfterPercent:  formatBreakdownPct(afterProb),
		BeforeBand:    beforeBand,
		AfterBand:     hitBand(afterProb),
		DeltaPP:       int(math.Round((afterProb - currentProb) * 100)),
	}
}

func matchLegReport(leg Leg, idx int, byID map[int64]LegReport, ordered []LegReport) (LegReport, bool) {
	if leg.ID != 0 {
		if r, ok := byID[leg.ID]; ok {
			return r, true
		}
	}
	if idx >= 0 && idx < len(ordered) && ordered[idx].LegID == leg.ID {
		return ordered[idx], true
	}
	return LegReport{}, false
}

func isValidUnitProb(p float64) bool {
	return !math.IsNaN(p) && !math.IsInf(p, 0) && p > 0 && p < 1
}

func hasExplanationCode(rows []Explanation, code string) bool {
	for _, r := range rows {
		if r.Code == code {
			return true
		}
	}
	return false
}

func formatBreakdownPct(prob float64) string {
	if prob >= 1 {
		return "100%"
	}
	return formatHitPercent(prob)
}

func formatSteepestNote(label string, odds int, prevProb, currProb float64) string {
	subject := label
	if odds != 0 {
		subject = fmt.Sprintf("%s (%+d)", label, odds)
	}
	return fmt.Sprintf(
		"%s drops the ticket from %s to %s.",
		subject,
		formatBreakdownPct(prevProb),
		formatBreakdownPct(currProb),
	)
}
