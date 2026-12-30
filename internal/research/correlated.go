package research

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/market"
)

// TrendDirection classifies a correlated stat's recent-3 mean against its season mean.
type TrendDirection string

// Supported correlated stat trend directions.
const (
	TrendUp   TrendDirection = "up"
	TrendDown TrendDirection = "down"
	TrendFlat TrendDirection = "flat"
)

// CorrelatedValue is one aligned game value under a chart bar.
type CorrelatedValue struct {
	Value   *float64
	Display string
}

// CorrelatedStat is one volume or opportunity metric aligned with the player chart bars.
type CorrelatedStat struct {
	Key              string
	Label            string
	Values           []CorrelatedValue
	RecentAvg        float64
	SeasonAvg        float64
	Delta            float64
	RecentAvgDisplay string
	SeasonAvgDisplay string
	DeltaDisplay     string
	Trend            TrendDirection
}

// ExpectedVsActual compares L5 actual production against FFOpportunity expected production.
type ExpectedVsActual struct {
	Label       string
	Unit        string
	Actual      float64
	Expected    float64
	Delta       float64
	GapPct      float64
	ActualPct   int
	ExpectedPct int
	Summary     string
}

type correlatedMetricDef struct {
	Key         string
	Label       string
	Extract     func(db.NFLversePlayerWeek) float64
	Format      func(float64) string
	FormatDelta func(float64) string
}

type expectedActualDef struct {
	Label    string
	Unit     string
	Actual   func(db.NFLversePlayerWeek) float64
	Expected func(db.NFLversePlayerWeek) float64
}

const (
	correlatedKeySnapPct     = "snap_pct"
	correlatedKeyTargets     = "targets"
	correlatedKeyTargetShare = "target_share"
	correlatedKeyCarries     = "carries"
	correlatedKeyCarryShare  = "carry_share"
	correlatedKeyPassAtt     = "pass_att"
	correlatedKeyCPOE        = "cpoe"
	correlatedKeyTotalEPA    = "total_epa"
	correlatedKeyRZOpps      = "rz_opps"
	correlatedKeyTouches     = "touches"
	correlatedKeyAirYards    = "air_yards"
	correlatedKeyYAC         = "yac"
	correlatedKeyExplosive20 = "explosive_plays"
	correlatedKeyDefSnapPct  = "def_snap_pct"
)

const expectedMeaningfulGapPct = 10.0

func buildCorrelatedStats(
	report *PlayerReport,
	weeks []db.NFLversePlayerWeek,
	entries []espn.GameLogEntry,
	activeMarket string,
) {
	if report == nil || len(weeks) == 0 || len(report.PlayerChart.Bars) == 0 {
		return
	}

	sortedWeeks := append([]db.NFLversePlayerWeek(nil), weeks...)
	slices.SortStableFunc(sortedWeeks, func(a, b db.NFLversePlayerWeek) int {
		if c := cmp.Compare(a.Season, b.Season); c != 0 {
			return c
		}
		if c := cmp.Compare(a.SeasonType, b.SeasonType); c != 0 {
			return c
		}
		return cmp.Compare(a.WeekNum, b.WeekNum)
	})

	defs := correlatedMetricDefs(activeMarket)
	if len(defs) == 0 {
		return
	}

	matched := matchChartEntriesToWeeks(report.PlayerChart.Bars, entries, sortedWeeks)
	recentWeeks := sortedWeeks[max(0, len(sortedWeeks)-3):]

	stats := make([]CorrelatedStat, 0, len(defs))
	for _, def := range defs {
		values := make([]CorrelatedValue, len(matched))
		for i, week := range matched {
			if week == nil {
				continue
			}
			v := def.Extract(*week)
			values[i] = CorrelatedValue{
				Value:   &v,
				Display: def.Format(v),
			}
		}

		seasonAvg := meanOfWeeks(sortedWeeks, def.Extract)
		recentAvg := meanOfWeeks(recentWeeks, def.Extract)
		delta := recentAvg - seasonAvg
		deltaDisplay := def.FormatDelta(delta)
		stats = append(stats, CorrelatedStat{
			Key:              def.Key,
			Label:            def.Label,
			Values:           values,
			RecentAvg:        recentAvg,
			SeasonAvg:        seasonAvg,
			Delta:            delta,
			RecentAvgDisplay: def.Format(recentAvg),
			SeasonAvgDisplay: def.Format(seasonAvg),
			DeltaDisplay:     deltaDisplay,
			Trend:            trendForMetricDelta(delta, seasonAvg, deltaDisplay),
		})
	}
	report.CorrelatedStats = stats
	report.ExpectedVsActual = buildExpectedVsActual(sortedWeeks, activeMarket)
}

func correlatedMetricDefs(activeMarket string) []correlatedMetricDef {
	snapPct := correlatedMetricDef{
		Key:         correlatedKeySnapPct,
		Label:       "Snap %",
		Extract:     func(w db.NFLversePlayerWeek) float64 { return w.OffensePct },
		Format:      formatPercent,
		FormatDelta: formatSignedPercent,
	}
	targets := correlatedMetricDef{
		Key:         correlatedKeyTargets,
		Label:       "Targets",
		Extract:     func(w db.NFLversePlayerWeek) float64 { return float64(w.Targets) },
		Format:      formatWhole,
		FormatDelta: formatSignedWhole,
	}
	targetShare := correlatedMetricDef{
		Key:         correlatedKeyTargetShare,
		Label:       "Target Share",
		Extract:     func(w db.NFLversePlayerWeek) float64 { return w.TargetShare },
		Format:      formatPercent,
		FormatDelta: formatSignedPercent,
	}
	carries := correlatedMetricDef{
		Key:         correlatedKeyCarries,
		Label:       "Carries",
		Extract:     func(w db.NFLversePlayerWeek) float64 { return float64(w.Carries) },
		Format:      formatWhole,
		FormatDelta: formatSignedWhole,
	}
	carryShare := correlatedMetricDef{
		Key:         correlatedKeyCarryShare,
		Label:       "Carry Share",
		Extract:     func(w db.NFLversePlayerWeek) float64 { return w.CarryShare },
		Format:      formatPercent,
		FormatDelta: formatSignedPercent,
	}
	passAtt := correlatedMetricDef{
		Key:         correlatedKeyPassAtt,
		Label:       "Pass Att",
		Extract:     func(w db.NFLversePlayerWeek) float64 { return float64(w.PassAtt) },
		Format:      formatWhole,
		FormatDelta: formatSignedWhole,
	}
	cpoe := correlatedMetricDef{
		Key:         correlatedKeyCPOE,
		Label:       "CPOE",
		Extract:     func(w db.NFLversePlayerWeek) float64 { return w.CPOE },
		Format:      formatCPOE,
		FormatDelta: formatCPOE,
	}
	totalEPA := correlatedMetricDef{
		Key:         correlatedKeyTotalEPA,
		Label:       "Total EPA",
		Extract:     func(w db.NFLversePlayerWeek) float64 { return w.TotalEPA },
		Format:      formatSignedDecimal,
		FormatDelta: formatSignedDecimal,
	}
	rzOpps := correlatedMetricDef{
		Key:         correlatedKeyRZOpps,
		Label:       "RZ Opps",
		Extract:     func(w db.NFLversePlayerWeek) float64 { return float64(w.RZOpps) },
		Format:      formatWhole,
		FormatDelta: formatSignedWhole,
	}
	touches := correlatedMetricDef{
		Key:         correlatedKeyTouches,
		Label:       "Touches",
		Extract:     func(w db.NFLversePlayerWeek) float64 { return float64(w.Carries + w.Targets) },
		Format:      formatWhole,
		FormatDelta: formatSignedWhole,
	}
	receivingAirYards := correlatedMetricDef{
		Key:         correlatedKeyAirYards,
		Label:       "Air Yards",
		Extract:     func(w db.NFLversePlayerWeek) float64 { return float64(w.RecAirYards) },
		Format:      formatWhole,
		FormatDelta: formatSignedWhole,
	}
	passingAirYards := correlatedMetricDef{
		Key:         correlatedKeyAirYards,
		Label:       "Air Yards",
		Extract:     func(w db.NFLversePlayerWeek) float64 { return float64(w.PassAirYards) },
		Format:      formatWhole,
		FormatDelta: formatSignedWhole,
	}
	yac := correlatedMetricDef{
		Key:         correlatedKeyYAC,
		Label:       "YAC",
		Extract:     func(w db.NFLversePlayerWeek) float64 { return float64(w.RecYAC) },
		Format:      formatWhole,
		FormatDelta: formatSignedWhole,
	}
	receivingExplosive := correlatedMetricDef{
		Key:         correlatedKeyExplosive20,
		Label:       "20+ Yd Plays",
		Extract:     func(w db.NFLversePlayerWeek) float64 { return float64(w.Rec20) },
		Format:      formatWhole,
		FormatDelta: formatSignedWhole,
	}
	rushingExplosive := correlatedMetricDef{
		Key:         correlatedKeyExplosive20,
		Label:       "20+ Yd Runs",
		Extract:     func(w db.NFLversePlayerWeek) float64 { return float64(w.Rush20) },
		Format:      formatWhole,
		FormatDelta: formatSignedWhole,
	}
	defSnapPct := correlatedMetricDef{
		Key:         correlatedKeyDefSnapPct,
		Label:       "Def Snap %",
		Extract:     func(w db.NFLversePlayerWeek) float64 { return w.DefensePct },
		Format:      formatPercent,
		FormatDelta: formatSignedPercent,
	}

	switch strings.ToUpper(strings.TrimSpace(activeMarket)) {
	case market.RecYds, market.Receptions, market.Targets, market.LongestRec, market.RecTDs:
		return []correlatedMetricDef{
			snapPct, targets, targetShare, receivingAirYards, yac, receivingExplosive,
		}
	case market.RushYds, market.RushAtt, market.LongestRush, market.RushTDs:
		return []correlatedMetricDef{snapPct, carries, carryShare, rushingExplosive}
	case market.RushRecYds:
		return []correlatedMetricDef{snapPct, carries, targets, rushingExplosive}
	case market.PassYds, market.PassAtt, market.PassComp, market.PassTDs,
		market.PassInt, market.PassRushYds:
		return []correlatedMetricDef{passAtt, cpoe, totalEPA, passingAirYards}
	case market.AnytimeTD:
		return []correlatedMetricDef{rzOpps, snapPct, touches}
	case market.Sacks, market.SoloTackles, market.TacklesAssists:
		return []correlatedMetricDef{defSnapPct}
	default:
		return nil
	}
}

func expectedActualDefForMarket(activeMarket string) (expectedActualDef, bool) {
	switch strings.ToUpper(strings.TrimSpace(activeMarket)) {
	case market.PassYds:
		return expectedActualDef{
			Label:    "xYds",
			Unit:     "yds",
			Actual:   func(w db.NFLversePlayerWeek) float64 { return float64(w.PassYds) },
			Expected: func(w db.NFLversePlayerWeek) float64 { return w.ExpPassYds },
		}, true
	case market.PassTDs:
		return expectedActualDef{
			Label:    "xTD",
			Unit:     "TD",
			Actual:   func(w db.NFLversePlayerWeek) float64 { return float64(w.PassTDs) },
			Expected: func(w db.NFLversePlayerWeek) float64 { return w.ExpPassTDs },
		}, true
	case market.PassRushYds:
		return expectedActualDef{
			Label: "xYds",
			Unit:  "yds",
			Actual: func(w db.NFLversePlayerWeek) float64 {
				return float64(w.PassYds + w.RushYds)
			},
			Expected: func(w db.NFLversePlayerWeek) float64 {
				return w.ExpPassYds + w.ExpRushYds
			},
		}, true
	case market.RushYds:
		return expectedActualDef{
			Label:    "xYds",
			Unit:     "yds",
			Actual:   func(w db.NFLversePlayerWeek) float64 { return float64(w.RushYds) },
			Expected: func(w db.NFLversePlayerWeek) float64 { return w.ExpRushYds },
		}, true
	case market.RushRecYds:
		return expectedActualDef{
			Label: "xYds",
			Unit:  "yds",
			Actual: func(w db.NFLversePlayerWeek) float64 {
				return float64(w.RushYds + w.RecYds)
			},
			Expected: func(w db.NFLversePlayerWeek) float64 {
				return w.ExpRushYds + w.ExpRecYds
			},
		}, true
	case market.RushTDs:
		return expectedActualDef{
			Label:    "xTD",
			Unit:     "TD",
			Actual:   func(w db.NFLversePlayerWeek) float64 { return float64(w.RushTDs) },
			Expected: func(w db.NFLversePlayerWeek) float64 { return w.ExpRushTDs },
		}, true
	case market.RecYds:
		return expectedActualDef{
			Label:    "xYds",
			Unit:     "yds",
			Actual:   func(w db.NFLversePlayerWeek) float64 { return float64(w.RecYds) },
			Expected: func(w db.NFLversePlayerWeek) float64 { return w.ExpRecYds },
		}, true
	case market.Receptions:
		return expectedActualDef{
			Label:    "xRec",
			Unit:     "rec",
			Actual:   func(w db.NFLversePlayerWeek) float64 { return float64(w.Receptions) },
			Expected: func(w db.NFLversePlayerWeek) float64 { return w.ExpReceptions },
		}, true
	case market.RecTDs:
		return expectedActualDef{
			Label:    "xTD",
			Unit:     "TD",
			Actual:   func(w db.NFLversePlayerWeek) float64 { return float64(w.RecTDs) },
			Expected: func(w db.NFLversePlayerWeek) float64 { return w.ExpRecTDs },
		}, true
	case market.AnytimeTD:
		return expectedActualDef{
			Label: "xTD",
			Unit:  "TD",
			Actual: func(w db.NFLversePlayerWeek) float64 {
				return float64(w.RushTDs + w.RecTDs)
			},
			Expected: func(w db.NFLversePlayerWeek) float64 {
				return w.ExpRushTDs + w.ExpRecTDs
			},
		}, true
	default:
		return expectedActualDef{}, false
	}
}

func buildExpectedVsActual(
	sortedWeeks []db.NFLversePlayerWeek,
	activeMarket string,
) *ExpectedVsActual {
	def, ok := expectedActualDefForMarket(activeMarket)
	if !ok {
		return nil
	}
	l5Weeks := sortedWeeks[max(0, len(sortedWeeks)-5):]
	var (
		actualSum float64
		expSum    float64
		count     int
	)
	for _, week := range l5Weeks {
		exp := def.Expected(week)
		if exp <= 0 {
			continue
		}
		actualSum += def.Actual(week)
		expSum += exp
		count++
	}
	if count == 0 {
		return nil
	}

	actual := actualSum / float64(count)
	expected := expSum / float64(count)
	if expected <= 0 {
		return nil
	}
	gapPct := math.Abs(actual-expected) / expected * 100
	if gapPct < expectedMeaningfulGapPct {
		return nil
	}

	maxVal := max(actual, expected)
	if maxVal <= 0 {
		maxVal = 1
	}
	actualPct := clampPercent(max(actual, 0) / maxVal * 100)
	expectedPct := clampPercent(max(expected, 0) / maxVal * 100)
	return &ExpectedVsActual{
		Label:       def.Label,
		Unit:        def.Unit,
		Actual:      actual,
		Expected:    expected,
		Delta:       actual - expected,
		GapPct:      gapPct,
		ActualPct:   actualPct,
		ExpectedPct: expectedPct,
		Summary:     formatExpectedVsActualSummary(def.Unit, actual, expected),
	}
}

func formatExpectedVsActualSummary(unit string, actual, expected float64) string {
	switch unit {
	case "yds":
		return fmt.Sprintf("Actual %.0f vs %.0f exp yds", actual, expected)
	case "rec":
		return fmt.Sprintf("Actual %.1f vs %.1f exp rec", actual, expected)
	default:
		return fmt.Sprintf("Actual %.1f vs %.1f exp %s", actual, expected, unit)
	}
}

func matchChartEntriesToWeeks(
	bars []HitBar,
	entries []espn.GameLogEntry,
	weeks []db.NFLversePlayerWeek,
) []*db.NFLversePlayerWeek {
	used := make([]bool, len(weeks))
	matched := make([]*db.NFLversePlayerWeek, len(bars))
	for i := range bars {
		entryIdx := len(bars) - 1 - i
		if entryIdx < 0 || entryIdx >= len(entries) {
			continue
		}
		entry := entries[entryIdx]
		if idx := matchEntryToWeek(entry, weeks, used); idx >= 0 {
			used[idx] = true
			matched[i] = &weeks[idx]
		}
	}
	return matched
}

func matchEntryToWeek(entry espn.GameLogEntry, weeks []db.NFLversePlayerWeek, used []bool) int {
	if entry.Week <= 0 {
		return -1
	}
	opp := strings.TrimSpace(entry.Opponent)
	if opp != "" {
		for i, week := range slices.Backward(weeks) {
			if used[i] {
				continue
			}
			if week.WeekNum == entry.Week && strings.EqualFold(strings.TrimSpace(week.Opponent), opp) {
				return i
			}
		}
	}
	for i, week := range slices.Backward(weeks) {
		if used[i] {
			continue
		}
		if week.WeekNum == entry.Week {
			return i
		}
	}
	return -1
}

func meanOfWeeks(weeks []db.NFLversePlayerWeek, extract func(db.NFLversePlayerWeek) float64) float64 {
	if len(weeks) == 0 {
		return 0
	}
	var sum float64
	for _, w := range weeks {
		sum += extract(w)
	}
	return sum / float64(len(weeks))
}

func trendForMetricDelta(delta, seasonAvg float64, deltaDisplay string) TrendDirection {
	if isZeroDeltaDisplay(deltaDisplay) {
		return TrendFlat
	}
	return trendForDelta(delta, seasonAvg)
}

func trendForDelta(delta, seasonAvg float64) TrendDirection {
	threshold := math.Max(0.02*math.Abs(seasonAvg), 0.001)
	switch {
	case delta > threshold:
		return TrendUp
	case delta < -threshold:
		return TrendDown
	default:
		return TrendFlat
	}
}

// isZeroDeltaDisplay reports whether a formatted delta renders as zero, so
// trend arrows never point up or down beside a displayed "0" value.
func isZeroDeltaDisplay(display string) bool {
	trimmed := strings.TrimLeft(display, "+-")
	if trimmed == "" {
		return false
	}
	for _, r := range trimmed {
		if r != '0' && r != '.' && r != '%' {
			return false
		}
	}
	return true
}

func formatPercent(v float64) string {
	return fmt.Sprintf("%.0f%%", v*100)
}

func formatWhole(v float64) string {
	return fmt.Sprintf("%.0f", v)
}

func formatSignedPercent(v float64) string {
	pts := math.Round(v * 100)
	if pts == 0 {
		return "0%"
	}
	return fmt.Sprintf("%+.0f%%", pts)
}

func formatSignedWhole(v float64) string {
	n := math.Round(v)
	if n == 0 {
		return "0"
	}
	return fmt.Sprintf("%+.0f", n)
}

func formatCPOE(v float64) string {
	return fmt.Sprintf("%+.1f%%", v)
}

func formatSignedDecimal(v float64) string {
	return fmt.Sprintf("%+.1f", v)
}

func clampPercent(pct float64) int {
	return max(8, min(100, int(math.Round(pct))))
}
