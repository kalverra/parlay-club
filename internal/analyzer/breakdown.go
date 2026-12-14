package analyzer

import (
	"fmt"
	"math"
	"strings"

	"github.com/kalverra/parlay-club/internal/parlay"
)

const vigDragMinDiff = 0.015

// ChanceStep is one priced leg's step in the pre-game hit-chance waterfall.
type ChanceStep struct {
	LegID          int64
	Label          string
	LegProb        float64
	CumulativeProb float64
	DropRatio      float64
	Band           int
	IsSteepest     bool
}

// ChanceBreakdown summarizes a slip's cumulative pre-game hit chance,
// fair-vs-implied divergence, steepest drop-off, and construction drivers.
type ChanceBreakdown struct {
	Steps               []ChanceStep
	FairCombinedProb    float64
	ImpliedCombinedProb float64
	CombinedBand        int
	HasVigDrag          bool
	RedCount            int
	GreenCount          int
	SteepestNote        string
	VigNote             string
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

// BuildChanceBreakdown computes cumulative hit-chance steps in pick order,
// fair vs. book-implied combined probability, steepest drop-off callout, and
// vig/lint driver counts from an already-computed SlipReview.
func BuildChanceBreakdown(legs []Leg, review SlipReview) ChanceBreakdown {
	var out ChanceBreakdown
	for _, lint := range review.Lints {
		switch lint.Severity {
		case LintRed:
			out.RedCount++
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
			LegProb:        prob,
			CumulativeProb: cumulative,
			DropRatio:      dropRatio,
			Band:           hitBand(cumulative),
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

	if len(out.Steps) == 0 {
		return out
	}

	out.FairCombinedProb = cumulative
	out.CombinedBand = hitBand(cumulative)
	if hasImplied {
		out.ImpliedCombinedProb = impliedCombined
	}

	if len(out.Steps) >= 2 && steepestIdx >= 0 {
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

	return out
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
