package record

import (
	"cmp"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/replay"
)

const (
	// MinTransparencySlips is the minimum number of replay-graded slips needed
	// before transparency rollups clear the low-sample warning.
	MinTransparencySlips = 10

	// MinTransparencyLegs is the minimum number of replay-graded decided legs
	// needed before transparency rollups clear the low-sample warning.
	MinTransparencyLegs = 20
)

// TransparencySummary rolls up settled slips and legs by pre-kickoff Parlay
// grade, Price tag, Hit-chance band, and construction linter findings.
type TransparencySummary struct {
	GradedSlips    int
	DecidedLegs    int
	LowSample      bool
	ProcessOutcome ProcessOutcomeCounts
	ParlayGrades   []ParlayGradeRow
	PriceTags      []PriceTagRow
	HitChanceBands []HitChanceBandRow
	Linter         LinterSummary
}

// HasData reports whether any replay-graded slip or leg contributed to the
// transparency summary.
func (s TransparencySummary) HasData() bool {
	return s.GradedSlips > 0 || s.DecidedLegs > 0
}

// ProcessOutcomeCounts tallies the 2x2 Process vs. Outcome quadrants across
// decided replay-graded slips.
type ProcessOutcomeCounts struct {
	CleanHits     int
	ToughBeats    int
	TotalBailouts int
	BookDonations int
}

// ParlayGradeRow summarizes settled slips sharing a pre-kickoff Parlay letter.
type ParlayGradeRow struct {
	Grade            string
	Slips            int
	Wins             int
	Losses           int
	Pushes           int
	UnitsPL          float64
	AvgTicketHoldPct *float64
	ProcessOutcome   ProcessOutcomeCounts
}

// PriceTagRow summarizes decided legs sharing a pre-kickoff Price tag.
type PriceTagRow struct {
	Tag         analyzer.PriceTag
	DecidedLegs int
	WonLegs     int
	LostLegs    int
	HitPct      *float64
	UnitsPL     float64
	ROIPct      *float64
	AvgOdds     int
}

// HitChanceBandRow summarizes decided legs within one HitChance.Band bucket.
type HitChanceBandRow struct {
	Band           int
	Label          string
	DecidedLegs    int
	WonLegs        int
	LostLegs       int
	ExpectedHitPct *float64
	ActualHitPct   *float64
}

// LinterBucket summarizes settled slips matching a construction-linter group.
type LinterBucket struct {
	Slips   int
	Wins    int
	Losses  int
	Pushes  int
	UnitsPL float64
}

// LinterSummary compares settled slips with Red findings, clean slips (no Red
// findings), and slips with Green stacks.
type LinterSummary struct {
	RedSlips   LinterBucket
	CleanSlips LinterBucket
	GreenSlips LinterBucket
}

var parlayGradeOrder = []string{"A", "B", "C", "D", "F"}

var hitChanceBandLabels = map[int]string{
	1: "65%+",
	2: "45–65%",
	3: "25–45%",
	4: "<25%",
}

// BuildTransparency aggregates settled slips and legs against their pre-kickoff
// replay summaries. Non-graded slips and legs on non-graded slips are ignored.
func BuildTransparency(slips []Slip, legs []Leg, grades replay.RecordGrades) TransparencySummary {
	summary := TransparencySummary{
		PriceTags:      initPriceTagRows(),
		HitChanceBands: initHitChanceBandRows(),
	}

	graded := filterAndSortSlips(slips)
	if len(graded) == 0 {
		summary.LowSample = true
		return summary
	}

	gradedByID, legsBySlip := indexGradedSlipsAndLegs(graded, legs)

	gradeAccs := make(map[string]*parlayGradeAcc, len(parlayGradeOrder))
	for _, s := range graded {
		slipSummary, hasSummary := resolveSlipSummary(s.ID, grades)
		if !hasSummary {
			continue
		}

		letter := normalizeParlayLetter(slipSummary.ParlayLetter)
		if letter == "" {
			continue
		}

		summary.GradedSlips++
		units := slipUnitsPL(s.Result, legsBySlip[s.ID])

		acc := gradeAccs[letter]
		if acc == nil {
			acc = &parlayGradeAcc{grade: letter}
			gradeAccs[letter] = acc
		}
		acc.addSlip(s.Result, units, slipSummary.TicketHoldPct)

		po := analyzer.ClassifyProcessResult(letter, s.Result)
		addProcessOutcome(&acc.processOutcome, po.Key)
		addProcessOutcome(&summary.ProcessOutcome, po.Key)

		if _, hasFullSummary := grades.SlipSummaries[s.ID]; hasFullSummary {
			if len(slipSummary.RedCodes) > 0 {
				summary.Linter.RedSlips.add(s.Result, units)
			} else {
				summary.Linter.CleanSlips.add(s.Result, units)
			}
			if len(slipSummary.GreenCodes) > 0 {
				summary.Linter.GreenSlips.add(s.Result, units)
			}
		}
	}

	summary.ParlayGrades = finalizeParlayGrades(gradeAccs)

	tagIndex := map[analyzer.PriceTag]int{
		analyzer.PriceTagGood:   0,
		analyzer.PriceTagFair:   1,
		analyzer.PriceTagRipOff: 2,
	}
	tagAccs := make([]priceTagAcc, len(summary.PriceTags))
	bandAccs := make([]hitBandAcc, len(summary.HitChanceBands))

	for _, leg := range legs {
		if _, ok := gradedByID[leg.SlipID]; !ok {
			continue
		}
		if leg.Result != parlay.Won && leg.Result != parlay.Lost {
			continue
		}
		legSummary, hasSummary := resolveLegSummary(leg.ID, grades)
		if !hasSummary {
			continue
		}

		won := leg.Result == parlay.Won
		counted := false

		if tag, ok := analyzer.ParsePriceTag(legSummary.PriceTag); ok {
			if idx, exists := tagIndex[tag]; exists {
				tagAccs[idx].add(leg, won)
				counted = true
			}
		}

		if legSummary.HitChanceProb > 0 && legSummary.HitChanceProb < 1 {
			band := resolveHitBand(legSummary.HitChanceBand, legSummary.HitChanceProb)
			if band >= 1 && band <= 4 {
				bandAccs[band-1].add(legSummary.HitChanceProb, won)
				counted = true
			}
		}

		if counted {
			summary.DecidedLegs++
		}
	}

	finalizePriceTags(summary.PriceTags, tagAccs)
	finalizeHitBands(summary.HitChanceBands, bandAccs)
	summary.LowSample = summary.GradedSlips < MinTransparencySlips || summary.DecidedLegs < MinTransparencyLegs
	return summary
}

func indexGradedSlipsAndLegs(graded []Slip, legs []Leg) (map[int64]Slip, map[int64][]Leg) {
	gradedByID := make(map[int64]Slip, len(graded))
	legsBySlip := make(map[int64][]Leg, len(graded))
	for _, s := range graded {
		gradedByID[s.ID] = s
	}
	for _, leg := range legs {
		if _, ok := gradedByID[leg.SlipID]; !ok {
			continue
		}
		legsBySlip[leg.SlipID] = append(legsBySlip[leg.SlipID], leg)
	}
	for slipID, slipLegs := range legsBySlip {
		slices.SortStableFunc(slipLegs, func(a, b Leg) int {
			return cmp.Compare(a.ID, b.ID)
		})
		legsBySlip[slipID] = slipLegs
	}
	return gradedByID, legsBySlip
}

func resolveSlipSummary(slipID int64, grades replay.RecordGrades) (replay.SlipReviewSummary, bool) {
	if s, ok := grades.SlipSummaries[slipID]; ok && s.ParlayLetter != "" {
		return s, true
	}
	if letter, ok := grades.Slips[slipID]; ok && letter != "" {
		return replay.SlipReviewSummary{ParlayLetter: letter}, true
	}
	return replay.SlipReviewSummary{}, false
}

func resolveLegSummary(legID int64, grades replay.RecordGrades) (replay.LegReviewSummary, bool) {
	if s, ok := grades.LegSummaries[legID]; ok {
		return s, true
	}
	if tag, ok := grades.Legs[legID]; ok && tag != "" {
		return replay.LegReviewSummary{PriceTag: tag}, true
	}
	return replay.LegReviewSummary{}, false
}

func normalizeParlayLetter(letter string) string {
	norm := strings.ToUpper(strings.TrimSpace(letter))
	norm = strings.TrimRight(norm, "+-")
	if slices.Contains(parlayGradeOrder, norm) {
		return norm
	}
	return ""
}

func slipUnitsPL(result parlay.Result, slipLegs []Leg) float64 {
	parlayLegs := make([]parlay.Leg, 0, len(slipLegs))
	for _, leg := range slipLegs {
		parlayLegs = append(parlayLegs, parlay.Leg{
			Decimal: parlay.AmericanToDecimal(leg.Odds),
			Result:  leg.Result,
		})
	}
	return parlay.Units(result, parlay.CombinedOdds(parlayLegs))
}

func addProcessOutcome(counts *ProcessOutcomeCounts, key string) {
	switch key {
	case "clean_hit":
		counts.CleanHits++
	case "tough_beat":
		counts.ToughBeats++
	case "total_bailout":
		counts.TotalBailouts++
	case "book_donation":
		counts.BookDonations++
	}
}

func (b *LinterBucket) add(result parlay.Result, units float64) {
	b.Slips++
	b.UnitsPL += units
	switch result {
	case parlay.Won:
		b.Wins++
	case parlay.Lost:
		b.Losses++
	case parlay.Push:
		b.Pushes++
	}
}

type parlayGradeAcc struct {
	grade          string
	slips          int
	wins           int
	losses         int
	pushes         int
	unitsPL        float64
	holdSum        float64
	holdCount      int
	processOutcome ProcessOutcomeCounts
}

func (a *parlayGradeAcc) addSlip(result parlay.Result, units, ticketHoldPct float64) {
	a.slips++
	a.unitsPL += units
	switch result {
	case parlay.Won:
		a.wins++
	case parlay.Lost:
		a.losses++
	case parlay.Push:
		a.pushes++
	}
	if ticketHoldPct > 0 {
		a.holdSum += ticketHoldPct
		a.holdCount++
	}
}

func finalizeParlayGrades(accs map[string]*parlayGradeAcc) []ParlayGradeRow {
	rows := make([]ParlayGradeRow, 0, len(accs))
	for _, grade := range parlayGradeOrder {
		acc := accs[grade]
		if acc == nil || acc.slips == 0 {
			continue
		}
		var avgHold *float64
		if acc.holdCount > 0 {
			pct := (acc.holdSum / float64(acc.holdCount)) * 100
			avgHold = &pct
		}
		rows = append(rows, ParlayGradeRow{
			Grade:            acc.grade,
			Slips:            acc.slips,
			Wins:             acc.wins,
			Losses:           acc.losses,
			Pushes:           acc.pushes,
			UnitsPL:          acc.unitsPL,
			AvgTicketHoldPct: avgHold,
			ProcessOutcome:   acc.processOutcome,
		})
	}
	return rows
}

func initPriceTagRows() []PriceTagRow {
	tags := analyzer.PriceTags()
	rows := make([]PriceTagRow, len(tags))
	for i, tag := range tags {
		rows[i] = PriceTagRow{Tag: tag}
	}
	return rows
}

type priceTagAcc struct {
	decided        int
	won            int
	lost           int
	unitsPL        float64
	oddsDecimalSum float64
	oddsCount      int
}

func (a *priceTagAcc) add(leg Leg, won bool) {
	a.decided++
	if won {
		a.won++
	} else {
		a.lost++
	}
	dec := parlay.AmericanToDecimal(leg.Odds)
	a.unitsPL += parlay.Units(leg.Result, dec)
	if dec > 1 {
		a.oddsDecimalSum += dec
		a.oddsCount++
	}
}

func finalizePriceTags(rows []PriceTagRow, accs []priceTagAcc) {
	for i := range rows {
		acc := accs[i]
		rows[i].DecidedLegs = acc.decided
		rows[i].WonLegs = acc.won
		rows[i].LostLegs = acc.lost
		rows[i].UnitsPL = acc.unitsPL
		if acc.decided > 0 {
			hit := float64(acc.won) / float64(acc.decided) * 100
			roi := acc.unitsPL / float64(acc.decided) * 100
			rows[i].HitPct = &hit
			rows[i].ROIPct = &roi
		}
		if acc.oddsCount > 0 {
			rows[i].AvgOdds = parlay.DecimalToAmerican(acc.oddsDecimalSum / float64(acc.oddsCount))
		}
	}
}

func initHitChanceBandRows() []HitChanceBandRow {
	rows := make([]HitChanceBandRow, 4)
	for band := 1; band <= 4; band++ {
		rows[band-1] = HitChanceBandRow{
			Band:  band,
			Label: hitChanceBandLabels[band],
		}
	}
	return rows
}

func resolveHitBand(band int, prob float64) int {
	if band >= 1 && band <= 4 {
		return band
	}
	switch {
	case prob >= 0.65:
		return 1
	case prob >= 0.45:
		return 2
	case prob >= 0.25:
		return 3
	default:
		return 4
	}
}

type hitBandAcc struct {
	decided int
	won     int
	lost    int
	probSum float64
}

func (a *hitBandAcc) add(prob float64, won bool) {
	a.decided++
	if won {
		a.won++
	} else {
		a.lost++
	}
	a.probSum += prob
}

func finalizeHitBands(rows []HitChanceBandRow, accs []hitBandAcc) {
	for i := range rows {
		acc := accs[i]
		rows[i].DecidedLegs = acc.decided
		rows[i].WonLegs = acc.won
		rows[i].LostLegs = acc.lost
		if acc.decided > 0 {
			exp := (acc.probSum / float64(acc.decided)) * 100
			act := float64(acc.won) / float64(acc.decided) * 100
			rows[i].ExpectedHitPct = &exp
			rows[i].ActualHitPct = &act
		}
	}
}
