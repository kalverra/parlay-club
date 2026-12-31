package analyzer

import (
	"fmt"
	"strings"
)

// Callout codes. Each names the one problem worth raising at the top of a slip.
const (
	CalloutConflict = "callout_conflict"
	CalloutRipOff   = "callout_rip_off"
	CalloutBloat    = "callout_bloat"
)

// Callout is the one problem worth raising. The zero value means none.
type Callout struct {
	Code, Short, Title, Detail string
	Kind                       LintKind
	LegIDs                     []int64
}

// pickCallout applies the fixed callout order: first Red finding, then the
// worst Rip Off leg, then bloat. It returns the zero value when nothing fires.
func pickCallout(legs []Leg, reports []LegReport, lints []LintFinding) Callout {
	if callout, ok := conflictCallout(lints); ok {
		return callout
	}
	if callout, ok := ripOffCallout(legs, reports); ok {
		return callout
	}
	if callout, ok := bloatCallout(legs); ok {
		return callout
	}
	return Callout{}
}

func conflictCallout(lints []LintFinding) (Callout, bool) {
	for _, finding := range lints {
		if finding.Severity != LintRed {
			continue
		}
		title := strings.TrimSpace(finding.Title)
		if title == "" {
			title = "Legs that fight"
		}
		short := strings.TrimSpace(finding.Short)
		if short == "" {
			short = title
		}
		return Callout{
			Code:   CalloutConflict,
			Short:  short,
			Title:  title,
			Detail: conflictCalloutDetail(finding),
			Kind:   finding.Kind,
			LegIDs: append([]int64(nil), finding.LegIDs...),
		}, true
	}
	return Callout{}, false
}

func conflictCalloutDetail(finding LintFinding) string {
	suggestion := "Drop one of the legs."
	switch finding.Code {
	case lintFavSpreadUnder:
		suggestion = "Drop the under or the favorite."
	case lintDogSpreadFavML:
		suggestion = "Pick one side of the game."
	case lintTrailingRB:
		suggestion = "Drop the rushing over or the underdog."
	case lintTotalContradiction:
		suggestion = "Drop the under or one of the overs."
	case lintTotalOverContradiction:
		suggestion = "Drop the over or one of the unders."
	case lintBlowoutPassing:
		suggestion = "Drop the passing over or the spread."
	case lintBookRefuses:
		suggestion = "Swap one of the legs."
	}
	detail := strings.TrimSpace(finding.Detail)
	if detail == "" {
		return suggestion
	}
	return detail + " " + suggestion
}

func ripOffCallout(legs []Leg, reports []LegReport) (Callout, bool) {
	bestIdx := -1
	bestScore := 0
	for i := range legs {
		if i >= len(reports) || reports[i].Value.Tag != PriceTagRipOff {
			continue
		}
		if bestIdx < 0 || reports[i].Value.Score < bestScore {
			bestIdx = i
			bestScore = reports[i].Value.Score
		}
	}
	if bestIdx < 0 {
		return Callout{}, false
	}
	others := countRipOff(legs, reports) - 1
	leg := legs[bestIdx]
	report := reports[bestIdx]
	detail := strings.TrimSpace(report.Value.Verdict)
	if detail == "" {
		detail = valueVerdictFallbacks[PriceTagRipOff]
	}
	if others == 1 {
		detail += " 1 other leg is also overpriced."
	} else if others > 1 {
		detail += fmt.Sprintf(" %d other legs are also overpriced.", others)
	}
	title := strings.TrimSpace(selection(leg))
	if title == "" {
		title = "Overpriced leg"
	}
	return Callout{
		Code:   CalloutRipOff,
		Short:  "Overpriced leg",
		Title:  title,
		Detail: detail,
		Kind:   LintBook,
		LegIDs: []int64{leg.ID},
	}, true
}

func countRipOff(legs []Leg, reports []LegReport) int {
	count := 0
	for i := range legs {
		if i < len(reports) && reports[i].Value.Tag == PriceTagRipOff {
			count++
		}
	}
	return count
}

func bloatCallout(legs []Leg) (Callout, bool) {
	detail, ok := bloatDetail(legs)
	if !ok {
		return Callout{}, false
	}
	detail = strings.TrimSpace(detail)
	if detail == "" {
		detail = "Long build, thin payout."
	}
	detail += " Trim a leg."
	ids := make([]int64, 0, len(legs))
	for _, leg := range legs {
		ids = append(ids, leg.ID)
	}
	return Callout{
		Code:   CalloutBloat,
		Short:  "Long build, thin pay",
		Title:  "Long build, thin payout",
		Detail: detail,
		Kind:   LintCrowded,
		LegIDs: ids,
	}, true
}
