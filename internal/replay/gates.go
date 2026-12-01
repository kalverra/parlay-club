package replay

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/modelv2"
)

type marketGateAccum struct {
	beat      marketBeatAccum
	seasonSet map[int]bool
	weekSet   map[string]bool
	weeks     []string
	bookSet   map[string]bool
}

func newMarketGateAccum() *marketGateAccum {
	return &marketGateAccum{
		seasonSet: make(map[int]bool),
		weekSet:   make(map[string]bool),
		bookSet:   make(map[string]bool),
	}
}

func (a *marketGateAccum) addWeekMeta(season int, weekKey string, books []string) {
	if season > 0 {
		a.seasonSet[season] = true
	}
	if weekKey != "" && !a.weekSet[weekKey] {
		a.weekSet[weekKey] = true
		a.weeks = append(a.weeks, weekKey)
	}
	for _, b := range books {
		if b != "" {
			a.bookSet[b] = true
		}
	}
}

// EvaluateGates runs the gated-blend EngineV2 variant over dataset and builds
// a GateFile bound to bundle.SHA256. It refuses empty week ranges and any
// evaluation week that overlaps or precedes the artifact's CalWeeks.
func EvaluateGates(dataset ReplayDataset, bundle *modelv2.ArtifactBundle, now time.Time) (*modelv2.GateFile, error) {
	if bundle == nil {
		return nil, errors.New("write-gates: artifact bundle is nil")
	}
	if bundle.SHA256 == "" {
		return nil, errors.New("write-gates: artifact bundle sha256 is empty")
	}

	sortedWeeks, evalWeeks := sortAndCollectEvalWeeks(dataset.Weeks)
	if len(evalWeeks) == 0 {
		return nil, errors.New("write-gates: evaluation week range is empty")
	}
	if err := modelv2.ValidateEvalWeeksAfterCalWeeks("artifact", evalWeeks, bundle.AllCalWeeks()); err != nil {
		return nil, fmt.Errorf("write-gates: %w", err)
	}

	gatedBundle := cloneBundleWithAllGatesPassed(bundle)
	engine := analyzer.NewEngineV2WithBundle(analyzer.DefaultV2Config, gatedBundle)

	dataSource := dataset.DataSource
	if dataSource == "" {
		dataSource = inferDatasetSource(dataset)
	}
	datasetBooks := append([]string(nil), dataset.Books...)
	if len(datasetBooks) == 0 {
		datasetBooks = extractBooksFromDataset(dataset)
	}

	byMarket := scoreDatasetForGates(sortedWeeks, engine, datasetBooks)

	markets := make(map[string]modelv2.MarketGate, len(byMarket))
	marketKeys := make([]string, 0, len(byMarket))
	for m := range byMarket {
		marketKeys = append(marketKeys, m)
	}
	slices.Sort(marketKeys)

	for _, market := range marketKeys {
		mg, err := buildMarketGate(market, byMarket[market], dataSource, bundle)
		if err != nil {
			return nil, err
		}
		markets[market] = mg
	}

	if now.IsZero() {
		now = time.Now().UTC()
	}
	gf := &modelv2.GateFile{
		ArtifactSHA256: bundle.SHA256,
		GeneratedAt:    now.UTC().Format(time.RFC3339),
		Markets:        markets,
	}
	if err := modelv2.ValidateGateProvenance(gf, bundle.SHA256); err != nil {
		return nil, fmt.Errorf("write-gates: %w", err)
	}
	return gf, nil
}

func sortAndCollectEvalWeeks(weeks []ReplayedWeek) ([]ReplayedWeek, []string) {
	sortedWeeks := append([]ReplayedWeek(nil), weeks...)
	slices.SortFunc(sortedWeeks, func(a, b ReplayedWeek) int {
		if c := cmp.Compare(a.Season, b.Season); c != 0 {
			return c
		}
		if c := cmp.Compare(weekTypeRank(a.WeekType), weekTypeRank(b.WeekType)); c != 0 {
			return c
		}
		return cmp.Compare(a.WeekNum, b.WeekNum)
	})

	evalWeeks := make([]string, 0, len(sortedWeeks))
	seenWeek := make(map[string]bool, len(sortedWeeks))
	for _, w := range sortedWeeks {
		if w.Season <= 0 || w.WeekNum <= 0 {
			continue
		}
		wk := modelv2.FormatGateWeek(w.Season, w.WeekType, w.WeekNum)
		if !seenWeek[wk] {
			seenWeek[wk] = true
			evalWeeks = append(evalWeeks, wk)
		}
	}
	return sortedWeeks, evalWeeks
}

func scoreDatasetForGates(
	sortedWeeks []ReplayedWeek,
	engine analyzer.GradingEngine,
	datasetBooks []string,
) map[string]*marketGateAccum {
	byMarket := make(map[string]*marketGateAccum)
	recordLeg := func(rw ReplayedWeek, weekKey string, rl ReplayedLeg, lg analyzer.LegGrade) {
		if lg.Lean == nil || lg.Lean.Market == "" {
			return
		}
		market := lg.Lean.Market
		acc := byMarket[market]
		if acc == nil {
			acc = newMarketGateAccum()
			byMarket[market] = acc
		}
		before := acc.beat.count
		acc.beat.addLeg(rl, lg)
		if acc.beat.count > before {
			acc.addWeekMeta(rw.Season, weekKey, datasetBooks)
		}
	}

	for _, rw := range sortedWeeks {
		weekKey := modelv2.FormatGateWeek(rw.Season, rw.WeekType, rw.WeekNum)
		for _, rl := range rw.MarketLegs {
			lg := engine.ScoreLeg(rl.Leg, rw.Games, rw.Stats)
			recordLeg(rw, weekKey, rl, lg)
		}
		for _, rs := range rw.Slips {
			legs := make([]analyzer.Leg, len(rs.Legs))
			for i, rl := range rs.Legs {
				legs[i] = rl.Leg
			}
			sg := engine.EvaluateSlip(legs, rw.Games, rw.Stats).Grade
			for i, rl := range rs.Legs {
				if i < len(sg.LegGrades) {
					recordLeg(rw, weekKey, rl, sg.LegGrades[i])
				}
			}
		}
	}
	return byMarket
}

func buildMarketGate(
	market string,
	acc *marketGateAccum,
	dataSource string,
	bundle *modelv2.ArtifactBundle,
) (modelv2.MarketGate, error) {
	m := acc.beat.metrics()
	calWeeks := bundle.MarketCalWeeks(market)
	if len(acc.weeks) > 0 && len(calWeeks) > 0 {
		if err := modelv2.ValidateEvalWeeksAfterCalWeeks(market, acc.weeks, calWeeks); err != nil {
			return modelv2.MarketGate{}, fmt.Errorf("write-gates: %w", err)
		}
	}

	seasons := make([]int, 0, len(acc.seasonSet))
	for s := range acc.seasonSet {
		seasons = append(seasons, s)
	}
	slices.Sort(seasons)

	books := sortedSetKeys(acc.bookSet)
	passed := dataSource == "archive" &&
		m.SampleCount >= modelv2.MinGateSamples &&
		m.LogLossSkill > 0 &&
		m.FlatROI > 0

	return modelv2.MarketGate{
		Passed: passed,
		Provenance: modelv2.Provenance{
			DataSource: dataSource,
			Samples:    m.SampleCount,
			Seasons:    seasons,
			Weeks:      acc.weeks,
			Books:      books,
			CalWeeks:   calWeeks,
		},
		LogLossSkill: m.LogLossSkill,
		BrierSkill:   m.BrierSkill,
		FlatROI:      m.FlatROI,
	}, nil
}

func cloneBundleWithAllGatesPassed(bundle *modelv2.ArtifactBundle) *modelv2.ArtifactBundle {
	cloned := *bundle
	cloned.PropModels = maps.Clone(bundle.PropModels)
	markets := make(map[string]modelv2.MarketGate, len(bundle.PropModels)+2)
	for market := range bundle.PropModels {
		markets[market] = modelv2.MarketGate{Passed: true}
	}
	markets["nfelo:SPREAD"] = modelv2.MarketGate{Passed: true}
	markets["nfelo:ML"] = modelv2.MarketGate{Passed: true}
	cloned.Gates = &modelv2.GateFile{
		ArtifactSHA256: bundle.SHA256,
		Markets:        markets,
	}
	return &cloned
}
