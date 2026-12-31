package analyzer

import (
	"github.com/kalverra/parlay-club/internal/parlay"
)

// ProcessOutcome classifies a settled slip or leg along the Process (flagged
// vs. not flagged) and Outcome (Won vs. Lost) 2x2 matrix.
type ProcessOutcome struct {
	Key     string // "clean_hit", "tough_beat", "total_bailout", "book_donation", or ""
	Label   string // "Clean Hit", "Tough Beat", "Total Bailout", "Book Donation"
	Tone    string // "positive", "neutral", "warn", "bad"
	Summary string // plain-English takeaway
}

// ClassifyProcessOutcome maps whether a pre-kickoff slip was checked and
// whether its callout fired onto the 2x2 Process vs. Outcome matrix. Returns
// the zero value for an unchecked slip.
func ClassifyProcessOutcome(checked, flagged, won bool) ProcessOutcome {
	if !checked {
		return ProcessOutcome{}
	}
	if !flagged {
		if won {
			return ProcessOutcome{
				Key:     "clean_hit",
				Label:   "Clean Hit",
				Tone:    "positive",
				Summary: "Nothing flagged, and it paid.",
			}
		}
		return ProcessOutcome{
			Key:     "tough_beat",
			Label:   "Tough Beat",
			Tone:    "neutral",
			Summary: "Nothing flagged, and it missed. Most parlays do.",
		}
	}
	if won {
		return ProcessOutcome{
			Key:     "total_bailout",
			Label:   "Total Bailout",
			Tone:    "warn",
			Summary: "We flagged a problem, and it hit anyway.",
		}
	}
	return ProcessOutcome{
		Key:     "book_donation",
		Label:   "Book Donation",
		Tone:    "bad",
		Summary: "We flagged a problem, and it missed.",
	}
}

// ClassifyProcessResult maps whether a pre-kickoff slip was checked and whether
// its callout fired plus a settled parlay.Result onto the 2x2 Process vs.
// Outcome matrix. Pushed, voided, pending, and unchecked slips or legs return
// the zero value.
func ClassifyProcessResult(checked, flagged bool, result parlay.Result) ProcessOutcome {
	switch result {
	case parlay.Won:
		return ClassifyProcessOutcome(checked, flagged, true)
	case parlay.Lost:
		return ClassifyProcessOutcome(checked, flagged, false)
	default:
		return ProcessOutcome{}
	}
}
