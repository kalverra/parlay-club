package analyzer

import (
	"strings"

	"github.com/kalverra/parlay-club/internal/parlay"
)

// ProcessOutcome classifies a settled slip or leg along the Process (A-B vs C-F)
// and Outcome (Won vs Lost) 2x2 matrix.
type ProcessOutcome struct {
	Key     string // "clean_hit", "tough_beat", "total_bailout", "book_donation", or ""
	Label   string // "Clean Hit", "Tough Beat", "Total Bailout", "Book Donation"
	Tone    string // "positive", "neutral", "warn", "bad"
	Summary string // plain-English takeaway
}

// ClassifyProcessOutcome maps a pre-kickoff grade letter and settled outcome
// onto the 2x2 Process vs. Outcome matrix. Returns the zero value for
// ungraded letters.
func ClassifyProcessOutcome(letter string, won bool) ProcessOutcome {
	norm := strings.ToUpper(strings.TrimSpace(letter))
	norm = strings.TrimRight(norm, "+-")
	switch norm {
	case "A", "B":
		if won {
			return ProcessOutcome{
				Key:     "clean_hit",
				Label:   "Clean Hit",
				Tone:    "positive",
				Summary: "Good build, and it paid.",
			}
		}
		return ProcessOutcome{
			Key:     "tough_beat",
			Label:   "Tough Beat",
			Tone:    "neutral",
			Summary: "Good build, didn't land. That's variance.",
		}
	case "C", "D", "F":
		if won {
			return ProcessOutcome{
				Key:     "total_bailout",
				Label:   "Total Bailout",
				Tone:    "warn",
				Summary: "Shaky build, but it hit.",
			}
		}
		return ProcessOutcome{
			Key:     "book_donation",
			Label:   "Book Donation",
			Tone:    "bad",
			Summary: "Shaky build, and it didn't land.",
		}
	default:
		return ProcessOutcome{}
	}
}

// ClassifyProcessResult maps a pre-kickoff grade letter and settled parlay.Result
// onto the 2x2 Process vs. Outcome matrix. Pushed, voided, pending, and
// ungraded slips or legs return the zero value.
func ClassifyProcessResult(letter string, result parlay.Result) ProcessOutcome {
	switch result {
	case parlay.Won:
		return ClassifyProcessOutcome(letter, true)
	case parlay.Lost:
		return ClassifyProcessOutcome(letter, false)
	default:
		return ProcessOutcome{}
	}
}
