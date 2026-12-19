package picks

import (
	"cmp"
	"slices"

	"github.com/kalverra/parlay-club/internal/parlay"
)

// Options configures Evaluate filters and registry overrides.
type Options struct {
	Source   string    // Optional case-insensitive source filter.
	Picker   string    // Optional case-insensitive picker filter.
	Format   string    // Optional case-insensitive format filter.
	Registry *Registry // Defaults to DefaultRegistry() when nil.
}

// Coverage reports how CSV rows were routed, excluded, matched, and graded.
type Coverage struct {
	RowsParsed        int `json:"rows_parsed"`
	GradedArchive     int `json:"graded_archive"`
	GradedNFLverse    int `json:"graded_nflverse"`
	ExcludedModifiers int `json:"excluded_modifiers"`
	ExcludedSlips     int `json:"excluded_slips"`
	UnmatchedProxy    int `json:"unmatched_proxy"`
	UnmatchedPlayer   int `json:"unmatched_player"`
	UnpricedFallback  int `json:"unpriced_fallback"`
	Pending           int `json:"pending"`
	NeedsGrading      int `json:"needs_grading"`
	CLVLineSamples    int `json:"clv_line_samples"`
	CLVProbSamples    int `json:"clv_prob_samples"`
}

// LegSummary aggregates leg-level hit rate (with 95% Wilson CI), CLV, and
// flat 1-unit P/L metrics for one grouping slice.
type LegSummary struct {
	Source         string  `json:"source,omitempty"`
	Picker         string  `json:"picker,omitempty"`
	Format         string  `json:"format,omitempty"`
	Market         string  `json:"market,omitempty"`
	Decided        int     `json:"decided"`
	Won            int     `json:"won"`
	Lost           int     `json:"lost"`
	Push           int     `json:"push"`
	Void           int     `json:"void"`
	HitPct         float64 `json:"hit_pct"`
	HitCILowPct    float64 `json:"hit_ci_low_pct"`
	HitCIHighPct   float64 `json:"hit_ci_high_pct"`
	AvgLineCLV     float64 `json:"avg_line_clv,omitempty"`
	LineCLVSamples int     `json:"line_clv_samples,omitempty"`
	AvgProbCLV     float64 `json:"avg_prob_clv,omitempty"`
	ProbCLVSamples int     `json:"prob_clv_samples,omitempty"`
	UnitsPL        float64 `json:"units_pl"`
	ROIPct         float64 `json:"roi_pct"`
}

// SlipSummary aggregates settled ticket-level outcomes and payout-adjusted ROI.
type SlipSummary struct {
	Source          string  `json:"source,omitempty"`
	Picker          string  `json:"picker,omitempty"`
	Format          string  `json:"format,omitempty"`
	SlipType        string  `json:"slip_type,omitempty"`
	Slips           int     `json:"slips"`
	Won             int     `json:"won"`
	Partial         int     `json:"partial"`
	Lost            int     `json:"lost"`
	Refund          int     `json:"refund"`
	AvgReturn       float64 `json:"avg_return"`
	BreakEvenHitPct float64 `json:"break_even_hit_pct,omitempty"`
	ActualLegHitPct float64 `json:"actual_leg_hit_pct"`
	UnitsPL         float64 `json:"units_pl"`
	ROIPct          float64 `json:"roi_pct"`
}

// Report is the complete offline external-picks backtest output.
type Report struct {
	Coverage                Coverage      `json:"coverage"`
	Overall                 LegSummary    `json:"overall"`
	BySourceFormat          []LegSummary  `json:"by_source_format"`
	BySourcePickerFormat    []LegSummary  `json:"by_source_picker_format"`
	ByMarket                []LegSummary  `json:"by_market"`
	SlipsBySourceFormatType []SlipSummary `json:"slips_by_source_format_type"`
	SlipsBySourcePickerType []SlipSummary `json:"slips_by_source_picker_type"`
}

type evaluatedLeg struct {
	pick          Pick
	market        string
	side          string
	line          *float64
	odds          int
	decimalOdds   float64
	result        parlay.Result
	hasLineCLV    bool
	lineCLV       float64
	hasProbCLV    bool
	probCLV       float64
	breakEvenProb float64
	hasBreakEven  bool
	priced        bool
	unitPL        float64
}

type legAccum struct {
	source         string
	picker         string
	format         string
	market         string
	won            int
	lost           int
	push           int
	void           int
	lineCLVSum     float64
	lineCLVSamples int
	probCLVSum     float64
	probCLVSamples int
	unitsPL        float64
	stakedLegs     int
}

func (a *legAccum) add(el evaluatedLeg) {
	switch el.result {
	case parlay.Won:
		a.won++
	case parlay.Lost:
		a.lost++
	case parlay.Push:
		a.push++
	case parlay.Void:
		a.void++
	}
	if el.hasLineCLV {
		a.lineCLVSum += el.lineCLV
		a.lineCLVSamples++
	}
	if el.hasProbCLV {
		a.probCLVSum += el.probCLV
		a.probCLVSamples++
	}
	if el.priced {
		a.unitsPL += el.unitPL
		a.stakedLegs++
	}
}

func (a *legAccum) summary() LegSummary {
	decided := a.won + a.lost
	s := LegSummary{
		Source:         a.source,
		Picker:         a.picker,
		Format:         a.format,
		Market:         a.market,
		Decided:        decided,
		Won:            a.won,
		Lost:           a.lost,
		Push:           a.push,
		Void:           a.void,
		LineCLVSamples: a.lineCLVSamples,
		ProbCLVSamples: a.probCLVSamples,
		UnitsPL:        a.unitsPL,
	}
	if decided > 0 {
		s.HitPct = float64(a.won) / float64(decided) * 100
		lo, hi := WilsonCI95(a.won, decided)
		s.HitCILowPct = lo * 100
		s.HitCIHighPct = hi * 100
	}
	if a.lineCLVSamples > 0 {
		s.AvgLineCLV = a.lineCLVSum / float64(a.lineCLVSamples)
	}
	if a.probCLVSamples > 0 {
		s.AvgProbCLV = a.probCLVSum / float64(a.probCLVSamples)
	}
	if a.stakedLegs > 0 {
		s.ROIPct = a.unitsPL / float64(a.stakedLegs) * 100
	}
	return s
}

type evaluatedSlip struct {
	source        string
	picker        string
	format        string
	slipType      string
	outcome       slipOutcome
	returnMult    float64
	breakEvenProb float64
	hasBreakEven  bool
	legWins       int
	legDecided    int
}

type slipOutcome int

const (
	slipOutcomeLost slipOutcome = iota
	slipOutcomePartial
	slipOutcomeWon
	slipOutcomeRefund
)

type slipAccum struct {
	source           string
	picker           string
	format           string
	slipType         string
	slips            int
	won              int
	partial          int
	lost             int
	refund           int
	returnSum        float64
	breakEvenSum     float64
	breakEvenSamples int
	legWins          int
	legDecided       int
}

func (a *slipAccum) add(es evaluatedSlip) {
	a.slips++
	switch es.outcome {
	case slipOutcomeWon:
		a.won++
	case slipOutcomePartial:
		a.partial++
	case slipOutcomeLost:
		a.lost++
	case slipOutcomeRefund:
		a.refund++
	}
	a.returnSum += es.returnMult
	if es.hasBreakEven {
		a.breakEvenSum += es.breakEvenProb
		a.breakEvenSamples++
	}
	a.legWins += es.legWins
	a.legDecided += es.legDecided
}

func (a *slipAccum) summary() SlipSummary {
	s := SlipSummary{
		Source:   a.source,
		Picker:   a.picker,
		Format:   a.format,
		SlipType: a.slipType,
		Slips:    a.slips,
		Won:      a.won,
		Partial:  a.partial,
		Lost:     a.lost,
		Refund:   a.refund,
	}
	if a.slips > 0 {
		s.AvgReturn = a.returnSum / float64(a.slips)
		s.UnitsPL = a.returnSum - float64(a.slips)
		s.ROIPct = s.UnitsPL / float64(a.slips) * 100
	}
	if a.breakEvenSamples > 0 {
		s.BreakEvenHitPct = a.breakEvenSum / float64(a.breakEvenSamples) * 100
	}
	if a.legDecided > 0 {
		s.ActualLegHitPct = float64(a.legWins) / float64(a.legDecided) * 100
	}
	return s
}

func buildReport(coverage Coverage, legs []evaluatedLeg, slips []evaluatedSlip) Report {
	var overall legAccum
	bySF := make(map[[2]string]*legAccum)
	bySPF := make(map[[3]string]*legAccum)
	byMarket := make(map[string]*legAccum)

	for _, el := range legs {
		overall.add(el)

		sfKey := [2]string{el.pick.Source, el.pick.Format}
		if _, ok := bySF[sfKey]; !ok {
			bySF[sfKey] = &legAccum{source: el.pick.Source, format: el.pick.Format}
		}
		bySF[sfKey].add(el)

		spfKey := [3]string{el.pick.Source, el.pick.Picker, el.pick.Format}
		if _, ok := bySPF[spfKey]; !ok {
			bySPF[spfKey] = &legAccum{source: el.pick.Source, picker: el.pick.Picker, format: el.pick.Format}
		}
		bySPF[spfKey].add(el)

		if _, ok := byMarket[el.market]; !ok {
			byMarket[el.market] = &legAccum{market: el.market}
		}
		byMarket[el.market].add(el)
	}

	slipsBySFT := make(map[[3]string]*slipAccum)
	slipsBySPT := make(map[[3]string]*slipAccum)
	for _, es := range slips {
		sftKey := [3]string{es.source, es.format, es.slipType}
		if _, ok := slipsBySFT[sftKey]; !ok {
			slipsBySFT[sftKey] = &slipAccum{source: es.source, format: es.format, slipType: es.slipType}
		}
		slipsBySFT[sftKey].add(es)

		sptKey := [3]string{es.source, es.picker, es.slipType}
		if _, ok := slipsBySPT[sptKey]; !ok {
			slipsBySPT[sptKey] = &slipAccum{source: es.source, picker: es.picker, slipType: es.slipType}
		}
		slipsBySPT[sptKey].add(es)
	}

	return Report{
		Coverage:                coverage,
		Overall:                 overall.summary(),
		BySourceFormat:          sortedLegSummaries(bySF),
		BySourcePickerFormat:    sortedLegSummaries(bySPF),
		ByMarket:                sortedLegSummaries(byMarket),
		SlipsBySourceFormatType: sortedSlipSummaries(slipsBySFT),
		SlipsBySourcePickerType: sortedSlipSummaries(slipsBySPT),
	}
}

func sortedLegSummaries[K comparable](m map[K]*legAccum) []LegSummary {
	out := make([]LegSummary, 0, len(m))
	for _, acc := range m {
		out = append(out, acc.summary())
	}
	slices.SortFunc(out, func(a, b LegSummary) int {
		if c := cmp.Compare(a.Source, b.Source); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Picker, b.Picker); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Format, b.Format); c != 0 {
			return c
		}
		return cmp.Compare(a.Market, b.Market)
	})
	return out
}

func sortedSlipSummaries[K comparable](m map[K]*slipAccum) []SlipSummary {
	out := make([]SlipSummary, 0, len(m))
	for _, acc := range m {
		out = append(out, acc.summary())
	}
	slices.SortFunc(out, func(a, b SlipSummary) int {
		if c := cmp.Compare(a.Source, b.Source); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Picker, b.Picker); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Format, b.Format); c != 0 {
			return c
		}
		return cmp.Compare(a.SlipType, b.SlipType)
	})
	return out
}
