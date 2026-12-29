package replay

import (
	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
)

// SlipReviewSummary retains the slip-level replay grade, implied ticket hold,
// and Red/Green construction finding codes for Record Book transparency.
type SlipReviewSummary struct {
	ParlayLetter  string
	ParlayScore   int
	TicketHoldPct float64 // implied ticket hold from vig-stack math, 0 when unknown
	HasBloat      bool
	HighHoldLegs  int
	RedCodes      []string
	GreenCodes    []string
}

// LegReviewSummary retains the leg-level price tag and hit-chance snapshot
// from pre-kickoff replay for Record Book transparency.
type LegReviewSummary struct {
	PriceTag      string
	HitChanceProb float64 // fair-reference or implied chance in [0,1]
	HitChanceBand int     // 1..4 matching analyzer.HitChance.Band
	NoVig         bool
}

// RecordGrades holds the Record Book grades for one group and season. Slips
// carry the Parlay letter built from the replayed pre-kickoff legs, and Legs
// carry each leg's price tag. SlipSummaries and LegSummaries carry the fuller
// review snapshots used by Record Book transparency. A slip or leg with no
// grade is absent.
type RecordGrades struct {
	Slips         map[int64]string
	Legs          map[int64]string
	SlipSummaries map[int64]SlipReviewSummary
	LegSummaries  map[int64]LegReviewSummary
}

// LegHit returns the leg's replayed pre-kickoff chance, falling back to the
// stored price's implied chance when the replay has no summary.
func (g RecordGrades) LegHit(leg db.Leg) analyzer.HitChance {
	if summary, ok := g.LegSummaries[leg.ID]; ok {
		return analyzer.HitChanceFromReplay(summary.HitChanceProb, summary.NoVig, leg.Odds)
	}
	return analyzer.HitChanceFromPrice(leg.Odds)
}

// BuildRecordGrades grades every settled slip in the dataset with ReviewSlip,
// so the Record Book reads the same Parlay letters and leg price tags the slip
// showed before kickoff. Slips whose replay never loaded a settled leg are skipped.
func BuildRecordGrades(dataset ReplayDataset) RecordGrades {
	grades := RecordGrades{
		Slips:         make(map[int64]string, len(dataset.Weeks)),
		Legs:          make(map[int64]string),
		SlipSummaries: make(map[int64]SlipReviewSummary, len(dataset.Weeks)),
		LegSummaries:  make(map[int64]LegReviewSummary),
	}
	for _, week := range dataset.Weeks {
		for _, slip := range week.Slips {
			legs := make([]analyzer.Leg, 0, len(slip.Legs))
			for _, replayed := range slip.Legs {
				legs = append(legs, replayed.Leg)
			}
			analyzer.FillPositions(legs, week.Stats)
			review := analyzer.ReviewSlip(legs, week.Games)
			if review.Parlay.Letter != "" {
				grades.Slips[slip.SlipID] = review.Parlay.Letter
				var redCodes, greenCodes []string
				for _, finding := range review.Lints {
					switch finding.Severity {
					case analyzer.LintRed:
						redCodes = append(redCodes, finding.Code)
					case analyzer.LintGreen:
						greenCodes = append(greenCodes, finding.Code)
					}
				}
				var hasBloat bool
				for _, row := range review.Parlay.Rows {
					if row.Code == "bloat" {
						hasBloat = true
						break
					}
				}
				highHoldLegs := 0
				for _, leg := range legs {
					if analyzer.LegHold(leg, week.Games) >= analyzer.HighHoldThreshold {
						highHoldLegs++
					}
				}
				grades.SlipSummaries[slip.SlipID] = SlipReviewSummary{
					ParlayLetter:  review.Parlay.Letter,
					ParlayScore:   review.Parlay.Score,
					TicketHoldPct: analyzer.TicketHoldPct(legs, review.Legs, week.Games),
					HasBloat:      hasBloat,
					HighHoldLegs:  highHoldLegs,
					RedCodes:      redCodes,
					GreenCodes:    greenCodes,
				}
			}
			for _, report := range review.Legs {
				if report.Value.Tag != "" {
					grades.Legs[report.LegID] = string(report.Value.Tag)
				}
				if report.Value.Tag != "" || report.Hit.Prob > 0 {
					grades.LegSummaries[report.LegID] = LegReviewSummary{
						PriceTag:      string(report.Value.Tag),
						HitChanceProb: report.Hit.Prob,
						HitChanceBand: report.Hit.Band,
						NoVig:         report.Hit.NoVig,
					}
				}
			}
		}
	}
	return grades
}
