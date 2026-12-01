package replay

import "github.com/kalverra/parlay-club/internal/analyzer"

// RecordGrades holds the Record Book grades for one group and season. Slips
// carry the Parlay letter built from the replayed pre-kickoff legs, and Legs
// carry each leg's price tag. A slip or leg with no grade is absent.
type RecordGrades struct {
	Slips map[int64]string
	Legs  map[int64]string
}

// BuildRecordGrades grades every settled slip in the dataset with ReviewSlip,
// so the Record Book reads the same Parlay letters and leg price tags the slip
// showed before kickoff. Slips whose replay never loaded a settled leg are skipped.
func BuildRecordGrades(dataset ReplayDataset) RecordGrades {
	grades := RecordGrades{
		Slips: make(map[int64]string, len(dataset.Weeks)),
		Legs:  make(map[int64]string),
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
			}
			for _, report := range review.Legs {
				if report.Value.Tag == "" {
					continue
				}
				grades.Legs[report.LegID] = string(report.Value.Tag)
			}
		}
	}
	return grades
}
