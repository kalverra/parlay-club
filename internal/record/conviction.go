package record

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

// Conviction chart thresholds and tolerances.
const (
	// MinConvictionCalibrationPicks is the rated-pick count needed to draw the
	// player-vs-Vegas calibration plot.
	MinConvictionCalibrationPicks = 10
	// MinConvictionBandPicks is the rated-pick count needed before a band joins
	// the calibration line. Thinner bands still draw a faded dot.
	MinConvictionBandPicks = 5
	// ConvictionBrierTie is the Brier-score gap below which the player and Vegas
	// are treated as too close to call.
	ConvictionBrierTie = 0.005
	// MinConfidenceByWeekWeeks is the number of weeks with rated picks needed to
	// draw the confidence-by-week bars.
	MinConfidenceByWeekWeeks = 2
	// MinConfidenceWeekPicks is the rated-pick count a week needs before its bar
	// stops fading.
	MinConfidenceWeekPicks = 5
	// ConfidenceGapAxisMax is the fixed vertical range, in points, for the
	// confidence-by-week bars and Vegas ticks.
	ConfidenceGapAxisMax = 60.0
	// MinConvictionAccuracyPicks is the rated-pick count needed to draw the
	// rolling accuracy-vs-Vegas trend.
	MinConvictionAccuracyPicks = 20
	// ConvictionAccuracyWindow is the rolling window of rated picks behind each
	// accuracy-trend point.
	ConvictionAccuracyWindow = 20
	// MinGroupConvictionPicks is the rated decided-leg count a member needs
	// before joining the group conviction comparison scatter.
	MinGroupConvictionPicks = 5
	// MinGroupConvictionMembers is the qualified-member count needed to draw
	// the group conviction comparison scatter.
	MinGroupConvictionMembers = 2
)

const (
	confidenceChartWidth       = 320.0
	confidenceChartHeight      = 156.0
	confidenceChartLeft        = 46.0
	confidenceChartRight       = 8.0
	confidenceChartTop         = 14.0
	confidenceChartBottom      = 132.0
	confidenceChartSlot        = 24.0
	confidenceChartBarWidth    = 14.0
	confidenceMaxInlineBars    = 12
	accuracyViewBox            = "0 0 320 156"
	accuracyWidth              = 320.0
	accuracyTop                = 26.0
	accuracyBottom             = 130.0
	accuracyLeft               = 14.0
	accuracyRight              = 10.0
	accuracyMinDomain          = 0.05
	accuracyDomainPaddingRatio = 1.25
)

const (
	calibrationPlotLeft   = 40.0
	calibrationPlotWidth  = 264.0
	calibrationPlotTop    = 16.0
	calibrationPlotBottom = 172.0
	calibrationPlotHeight = 156.0
)

// ConvictionInput selects one member's decided legs for the conviction charts.
// Exactly one matching slice is used: CoOpBets for Co-Op ("parlays") and
// VersusMatches for "versus".
type ConvictionInput struct {
	Mode          string
	Period        Period
	CoOpBets      []MemberBet
	VersusMatches []VersusMemberMatch
}

type convictionLeg struct {
	LegID          int64
	SlipID         int64
	SlipCreatedAt  time.Time
	Week           db.Week
	Result         parlay.Result
	EstHitPct      *int
	VegasHitPct    *int
	ConvictionTier string
	ReasonTags     string
}

type ratedConvictionLeg struct {
	LegID       int64
	Week        db.Week
	Won         bool
	EstHitPct   int
	VegasHitPct int
}

// ConvictionCalibration is the player-vs-Vegas calibration plot and summary
// for one member. Show is false until RatedCount reaches RequiredCount.
type ConvictionCalibration struct {
	Show           bool
	RatedCount     int
	RequiredCount  int
	PlayerPoints   []ConvictionCalibrationPoint
	VegasPoints    []ConvictionCalibrationPoint
	PlayerLine     string
	VegasLine      string
	ShowPlayerLine bool
	ShowVegasLine  bool
	SummaryLine    string
	Comparison     string
	AriaLabel      string
}

// ConvictionCalibrationPoint is one band's dot on a calibration series.
type ConvictionCalibrationPoint struct {
	Band      int
	X         float64
	Y         float64
	Count     int
	ChancePct float64
	ActualPct float64
	Faded     bool
	Title     string
	Subtitle  string
}

// ConvictionRows holds the tier and reason-tag tables under the conviction
// charts.
type ConvictionRows struct {
	Tiers   []ConvictionRow
	Reasons []ConvictionRow
}

// ConvictionRow is one confidence-tier or reason-tag summary row.
type ConvictionRow struct {
	Key         string
	Label       string
	Wins        int
	Losses      int
	YourAvgPct  *float64
	VegasAvgPct *float64
	ActualPct   float64
}

func convictionLegsFromInput(in ConvictionInput) []convictionLeg {
	var out []convictionLeg
	switch in.Mode {
	case "versus":
		for _, match := range in.VersusMatches {
			for _, leg := range match.Legs {
				out = append(out, convictionLegFromDB(match.Week, match.Slip, leg))
			}
		}
	default:
		for _, bet := range in.CoOpBets {
			out = append(out, convictionLegFromDB(bet.Week, bet.Slip, bet.Leg))
		}
	}
	slices.SortStableFunc(out, func(a, b convictionLeg) int {
		if c := compareChartWeeksAsc(a.Week, b.Week); c != 0 {
			return c
		}
		if c := a.SlipCreatedAt.Compare(b.SlipCreatedAt); c != 0 {
			return c
		}
		if c := cmp.Compare(a.SlipID, b.SlipID); c != 0 {
			return c
		}
		return cmp.Compare(a.LegID, b.LegID)
	})
	return out
}

func convictionLegFromDB(week db.Week, slip db.Slip, leg db.Leg) convictionLeg {
	return convictionLeg{
		LegID:          leg.ID,
		SlipID:         slip.ID,
		SlipCreatedAt:  slip.CreatedAt,
		Week:           week,
		Result:         leg.Result,
		EstHitPct:      leg.EstHitPct,
		VegasHitPct:    leg.VegasHitPct,
		ConvictionTier: leg.ConvictionTier,
		ReasonTags:     leg.ReasonTags,
	}
}

// ratedLegs keeps decided (WON or LOST) legs that have both a player estimate
// and Vegas's saved chance, in week, slip, then leg order.
func ratedLegs(legs []convictionLeg) []ratedConvictionLeg {
	out := make([]ratedConvictionLeg, 0, len(legs))
	for _, leg := range legs {
		if leg.Result != parlay.Won && leg.Result != parlay.Lost {
			continue
		}
		if leg.EstHitPct == nil || leg.VegasHitPct == nil {
			continue
		}
		out = append(out, ratedConvictionLeg{
			LegID:       leg.LegID,
			Week:        leg.Week,
			Won:         leg.Result == parlay.Won,
			EstHitPct:   *leg.EstHitPct,
			VegasHitPct: *leg.VegasHitPct,
		})
	}
	return out
}

func decidedConvictionLegs(legs []convictionLeg) []convictionLeg {
	out := make([]convictionLeg, 0, len(legs))
	for _, leg := range legs {
		if leg.Result == parlay.Won || leg.Result == parlay.Lost {
			out = append(out, leg)
		}
	}
	return out
}

type calibrationBandAcc struct {
	count     int
	wins      int
	chanceSum float64
}

// BuildConvictionCalibration builds the member's calibration plot and summary
// line from the same rated picks for the player and Vegas. It hides the plot
// until MinConvictionCalibrationPicks rated picks exist.
func BuildConvictionCalibration(in ConvictionInput) ConvictionCalibration {
	rated := ratedLegs(convictionLegsFromInput(in))
	out := ConvictionCalibration{
		RatedCount:    len(rated),
		RequiredCount: MinConvictionCalibrationPicks,
	}
	if len(rated) < MinConvictionCalibrationPicks {
		return out
	}
	out.Show = true

	var estSum, vegasSum, actualSum, playerBrier, vegasBrier float64
	var playerBands, vegasBands [5]calibrationBandAcc
	for _, leg := range rated {
		est := float64(leg.EstHitPct)
		vegas := float64(leg.VegasHitPct)
		result := 0.0
		if leg.Won {
			result = 1.0
			actualSum++
		}
		estSum += est
		vegasSum += vegas
		pDiff := est/100.0 - result
		vDiff := vegas/100.0 - result
		playerBrier += pDiff * pDiff
		vegasBrier += vDiff * vDiff

		pBand := resolveHitBand(0, est/100.0)
		playerBands[pBand].count++
		playerBands[pBand].chanceSum += est
		vBand := resolveHitBand(0, vegas/100.0)
		vegasBands[vBand].count++
		vegasBands[vBand].chanceSum += vegas
		if leg.Won {
			playerBands[pBand].wins++
			vegasBands[vBand].wins++
		}
	}

	out.PlayerPoints, out.PlayerLine, out.ShowPlayerLine = buildCalibrationSeries(
		playerBands, "You",
	)
	out.VegasPoints, out.VegasLine, out.ShowVegasLine = buildCalibrationSeries(
		vegasBands, "Vegas",
	)

	n := float64(len(rated))
	youPct := math.Round(estSum / n)
	vegasPct := math.Round(vegasSum / n)
	hitPct := math.Round(actualSum / n * 100)
	out.SummaryLine = fmt.Sprintf(
		"You said %.0f%%, Vegas said %.0f%%, they hit %.0f%%.",
		youPct, vegasPct, hitPct,
	)

	playerAvgBrier := playerBrier / n
	vegasAvgBrier := vegasBrier / n
	switch {
	case math.Abs(playerAvgBrier-vegasAvgBrier) <= ConvictionBrierTie:
		out.Comparison = "Too close to call."
	case playerAvgBrier < vegasAvgBrier:
		out.Comparison = "You're closer so far."
	default:
		out.Comparison = "Vegas is closer so far."
	}
	out.AriaLabel = fmt.Sprintf(
		"Pick conviction calibration across %d rated picks: %s %s",
		len(rated), out.SummaryLine, out.Comparison,
	)
	return out
}

func buildCalibrationSeries(
	bands [5]calibrationBandAcc,
	series string,
) ([]ConvictionCalibrationPoint, string, bool) {
	points := make([]ConvictionCalibrationPoint, 0, 4)
	active := make([]string, 0, 4)
	for band := 1; band <= 4; band++ {
		acc := bands[band]
		if acc.count == 0 {
			continue
		}
		chance := acc.chanceSum / float64(acc.count)
		actual := float64(acc.wins) / float64(acc.count) * 100
		x := roundCoord(calibrationPlotLeft + clampFloat(chance, 0, 100)/100.0*calibrationPlotWidth)
		y := roundCoord(calibrationPlotBottom - clampFloat(actual, 0, 100)/100.0*calibrationPlotHeight)
		faded := acc.count < MinConvictionBandPicks
		point := ConvictionCalibrationPoint{
			Band:      band,
			X:         x,
			Y:         y,
			Count:     acc.count,
			ChancePct: chance,
			ActualPct: actual,
			Faded:     faded,
			Title:     fmt.Sprintf("%s · %s", series, hitChanceBandLabels[band]),
			Subtitle: fmt.Sprintf(
				"Said %.0f%% · hit %.0f%% · %d pick%s",
				math.Round(chance),
				math.Round(actual),
				acc.count,
				pluralS(acc.count),
			),
		}
		points = append(points, point)
		if !faded {
			active = append(active, fmt.Sprintf("%.1f,%.1f", x, y))
		}
	}
	if len(active) < 2 {
		return points, "", false
	}
	return points, strings.Join(active, " "), true
}

func pluralS(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// BuildConvictionRows builds the confidence-tier and reason-tag tables from a
// member's decided legs. Pure vibes legs keep their W-L and actual hit rate
// without an average estimate, and reason tags need two decided legs.
func BuildConvictionRows(in ConvictionInput) ConvictionRows {
	decided := decidedConvictionLegs(convictionLegsFromInput(in))

	type rowAcc struct {
		wins       int
		losses     int
		estSum     float64
		estCount   int
		vegasSum   float64
		vegasCount int
	}

	tierSpecs := []struct {
		code  string
		label string
	}{
		{slips.ConvictionStrong, "Strong"},
		{slips.ConvictionSlight, "Slight"},
		{slips.ConvictionSame, "Same as Vegas"},
		{slips.ConvictionLess, "Less likely"},
		{slips.ConvictionCustom, "Custom"},
		{slips.ConvictionVibes, "Pure vibes"},
	}
	tierAccs := make(map[string]*rowAcc, len(tierSpecs))
	reasonAccs := make(map[string]*rowAcc)
	addLeg := func(acc *rowAcc, leg convictionLeg) {
		if leg.Result == parlay.Won {
			acc.wins++
		} else {
			acc.losses++
		}
		if leg.EstHitPct != nil {
			acc.estSum += float64(*leg.EstHitPct)
			acc.estCount++
		}
		if leg.VegasHitPct != nil {
			acc.vegasSum += float64(*leg.VegasHitPct)
			acc.vegasCount++
		}
	}

	for _, leg := range decided {
		if leg.ConvictionTier != slips.ConvictionUnset {
			acc, ok := tierAccs[leg.ConvictionTier]
			if !ok {
				acc = &rowAcc{}
				tierAccs[leg.ConvictionTier] = acc
			}
			addLeg(acc, leg)
		}
		seen := make(map[string]bool)
		for part := range strings.SplitSeq(leg.ReasonTags, ",") {
			code := strings.ToLower(strings.TrimSpace(part))
			if code == "" || seen[code] || slips.ReasonTagLabel(code) == "" {
				continue
			}
			seen[code] = true
			acc, ok := reasonAccs[code]
			if !ok {
				acc = &rowAcc{}
				reasonAccs[code] = acc
			}
			addLeg(acc, leg)
		}
	}

	toRow := func(key, label string, acc *rowAcc) ConvictionRow {
		decidedCount := acc.wins + acc.losses
		row := ConvictionRow{
			Key:    key,
			Label:  label,
			Wins:   acc.wins,
			Losses: acc.losses,
		}
		if acc.estCount > 0 {
			avg := acc.estSum / float64(acc.estCount)
			row.YourAvgPct = &avg
		}
		if acc.vegasCount > 0 {
			avg := acc.vegasSum / float64(acc.vegasCount)
			row.VegasAvgPct = &avg
		}
		if decidedCount > 0 {
			row.ActualPct = float64(acc.wins) / float64(decidedCount) * 100
		}
		return row
	}

	var rows ConvictionRows
	for _, spec := range tierSpecs {
		acc, ok := tierAccs[spec.code]
		if !ok {
			continue
		}
		rows.Tiers = append(rows.Tiers, toRow(spec.code, spec.label, acc))
	}
	for _, code := range slips.ReasonTagCodes() {
		acc, ok := reasonAccs[code]
		if !ok || acc.wins+acc.losses < 2 {
			continue
		}
		rows.Reasons = append(rows.Reasons, toRow(code, slips.ReasonTagLabel(code), acc))
	}
	return rows
}

// ConfidenceByWeekChart is the weekly confidence-gap bar chart: one bar per
// week with a rated pick, showing average player estimate minus actual hit
// rate in points. Show is false until MinConfidenceByWeekWeeks weeks qualify.
type ConfidenceByWeekChart struct {
	Show          bool
	WeekCount     int
	RatedCount    int
	RequiredWeeks int
	ViewBox       string
	Width         int
	Scrollable    bool
	ZeroY         float64
	TopY          float64
	BottomY       float64
	PlotLeft      float64
	PlotRight     float64
	AxisMax       float64
	StartLabel    string
	EndLabel      string
	Bars          []ConfidenceWeekBar
	AriaLabel     string
}

// ConfidenceWeekBar is one week's bar, its Vegas tick, and popover metadata.
type ConfidenceWeekBar struct {
	Label       string
	X           float64
	Y           float64
	Width       float64
	Height      float64
	HitX        float64
	HitY        float64
	HitWidth    float64
	HitHeight   float64
	TickY       float64
	TickX1      float64
	TickX2      float64
	Faded       bool
	Clamped     bool
	YourGap     float64
	VegasGap    float64
	YourAvgPct  float64
	VegasAvgPct float64
	ActualPct   float64
	Count       int
	Wins        int
	Title       string
	Subtitle    string
}

type convictionWeekKey struct {
	Season     int
	SeasonType int
	WeekNum    int
}

type confidenceWeekAcc struct {
	week     db.Week
	count    int
	wins     int
	estSum   float64
	vegasSum float64
}

// BuildConfidenceByWeek builds the weekly confidence-gap bars from the same
// rated picks for the player and Vegas. It hides the chart until two weeks
// have rated picks, fades weeks under five picks, and clamps bar and tick
// geometry to the fixed ±60 point axis while the popover keeps the true gaps.
func BuildConfidenceByWeek(in ConvictionInput) ConfidenceByWeekChart {
	rated := ratedLegs(convictionLegsFromInput(in))
	out := ConfidenceByWeekChart{
		RatedCount:    len(rated),
		RequiredWeeks: MinConfidenceByWeekWeeks,
		AxisMax:       ConfidenceGapAxisMax,
	}

	var groups []*confidenceWeekAcc
	index := make(map[convictionWeekKey]int)
	for _, leg := range rated {
		key := convictionWeekKey{
			Season:     leg.Week.Season,
			SeasonType: leg.Week.SeasonType,
			WeekNum:    leg.Week.WeekNum,
		}
		idx, ok := index[key]
		if !ok {
			idx = len(groups)
			index[key] = idx
			groups = append(groups, &confidenceWeekAcc{week: leg.Week})
		}
		acc := groups[idx]
		acc.count++
		if leg.Won {
			acc.wins++
		}
		acc.estSum += float64(leg.EstHitPct)
		acc.vegasSum += float64(leg.VegasHitPct)
	}
	slices.SortStableFunc(groups, func(a, b *confidenceWeekAcc) int {
		return compareChartWeeksAsc(a.week, b.week)
	})

	out.WeekCount = len(groups)
	if len(groups) < MinConfidenceByWeekWeeks {
		return out
	}
	out.Show = true

	n := len(groups)
	out.Scrollable = n > confidenceMaxInlineBars
	width := confidenceChartWidth
	if out.Scrollable {
		width = confidenceChartLeft + confidenceChartRight +
			float64(n)*confidenceChartSlot
	}
	out.Width = int(math.Round(width))
	out.ViewBox = fmt.Sprintf("0 0 %.0f %.0f", width, confidenceChartHeight)
	out.ZeroY = roundCoord((confidenceChartTop + confidenceChartBottom) / 2)
	out.TopY = confidenceChartTop
	out.BottomY = confidenceChartBottom
	out.PlotLeft = confidenceChartLeft
	out.PlotRight = roundCoord(width - confidenceChartRight)
	out.StartLabel = shortWeekLabelFor(groups[0].week, in.Period)
	out.EndLabel = shortWeekLabelFor(groups[n-1].week, in.Period)

	slot := (width - confidenceChartLeft - confidenceChartRight) / float64(n)
	barWidth := math.Min(20, slot*0.55)
	if out.Scrollable {
		slot = confidenceChartSlot
		barWidth = confidenceChartBarWidth
	}
	halfHeight := (confidenceChartBottom - confidenceChartTop) / 2
	mapGap := func(gap float64) float64 {
		return clampFloat(gap, -ConfidenceGapAxisMax, ConfidenceGapAxisMax) /
			ConfidenceGapAxisMax * halfHeight
	}

	out.Bars = make([]ConfidenceWeekBar, 0, n)
	for i, acc := range groups {
		count := float64(acc.count)
		yourAvg := acc.estSum / count
		vegasAvg := acc.vegasSum / count
		actual := float64(acc.wins) / count * 100
		yourGap := yourAvg - actual
		vegasGap := vegasAvg - actual

		drawGap := mapGap(yourGap)
		barHeight := math.Abs(drawGap)
		barY := out.ZeroY
		if drawGap > 0 {
			barY = out.ZeroY - barHeight
		}
		slotLeft := confidenceChartLeft + float64(i)*slot
		barX := slotLeft + (slot-barWidth)/2
		tickY := out.ZeroY - mapGap(vegasGap)

		weekLabel := weekLabelFor(acc.week, in.Period)
		title := weekLabel
		if title == "" {
			title = fmt.Sprintf("Week %d", acc.week.WeekNum)
		}
		subtitle := fmt.Sprintf(
			"you said %.0f%%, Vegas said %.0f%%, they hit %.0f%% (%d of %d picks). You %+.0f pts, Vegas %+.0f pts.",
			math.Round(yourAvg),
			math.Round(vegasAvg),
			math.Round(actual),
			acc.wins,
			acc.count,
			roundSignedPts(yourGap),
			roundSignedPts(vegasGap),
		)
		bar := ConfidenceWeekBar{
			Label:       title,
			X:           roundCoord(barX),
			Y:           roundCoord(barY),
			Width:       roundCoord(barWidth),
			Height:      roundCoord(barHeight),
			HitX:        roundCoord(slotLeft),
			HitY:        confidenceChartTop,
			HitWidth:    roundCoord(slot),
			HitHeight:   confidenceChartBottom - confidenceChartTop,
			TickY:       roundCoord(tickY),
			TickX1:      roundCoord(barX - 2),
			TickX2:      roundCoord(barX + barWidth + 2),
			Faded:       acc.count < MinConfidenceWeekPicks,
			Clamped:     math.Abs(yourGap) > ConfidenceGapAxisMax,
			YourGap:     yourGap,
			VegasGap:    vegasGap,
			YourAvgPct:  yourAvg,
			VegasAvgPct: vegasAvg,
			ActualPct:   actual,
			Count:       acc.count,
			Wins:        acc.wins,
			Title:       title,
			Subtitle:    subtitle,
		}
		out.Bars = append(out.Bars, bar)
	}

	out.AriaLabel = fmt.Sprintf(
		"Confidence by week across %d weeks: up is too confident, down is not confident enough, and zero is spot on.",
		n,
	)
	return out
}

func roundSignedPts(v float64) float64 {
	rounded := math.Round(v)
	if rounded == 0 {
		return 0
	}
	return rounded
}

// AccuracyTrendChart is the rolling accuracy-vs-Vegas chart. Each point is
// Vegas's average Brier score minus the player's over the latest 20 rated
// picks, so up is better than Vegas and zero is level. Show is false until
// MinConvictionAccuracyPicks rated picks exist.
type AccuracyTrendChart struct {
	Show          bool
	RatedCount    int
	RequiredCount int
	Window        int
	ViewBox       string
	ZeroY         float64
	TopY          float64
	BottomY       float64
	PlotLeft      float64
	PlotRight     float64
	TopLabel      string
	BottomLabel   string
	PathD         string
	ShowLine      bool
	Points        []AccuracyTrendPoint
	Caption       string
	AriaLabel     string
}

// AccuracyTrendPoint is one rolling-window dot and its popover metadata.
type AccuracyTrendPoint struct {
	X        float64
	Y        float64
	Delta    float64
	Marked   bool
	Title    string
	Subtitle string
}

type accuracyWindowAcc struct {
	delta     float64
	estAvg    float64
	vegasAvg  float64
	actualPct float64
	wins      int
	lastWeek  db.Week
}

// BuildAccuracyTrend builds the rolling 20-pick accuracy comparison against
// Vegas. It hides the line until 20 rated picks exist, and judges the caption
// only on the latest window.
func BuildAccuracyTrend(in ConvictionInput) AccuracyTrendChart {
	rated := ratedLegs(convictionLegsFromInput(in))
	out := AccuracyTrendChart{
		RatedCount:    len(rated),
		RequiredCount: MinConvictionAccuracyPicks,
		Window:        ConvictionAccuracyWindow,
		ViewBox:       accuracyViewBox,
		ZeroY:         roundCoord((accuracyTop + accuracyBottom) / 2),
		TopY:          accuracyTop,
		BottomY:       accuracyBottom,
		PlotLeft:      accuracyLeft,
		PlotRight:     accuracyWidth - accuracyRight,
		TopLabel:      "better than Vegas",
		BottomLabel:   "worse than Vegas",
	}
	if len(rated) < MinConvictionAccuracyPicks {
		return out
	}
	out.Show = true

	windows := make([]accuracyWindowAcc, 0, len(rated)-ConvictionAccuracyWindow+1)
	maxAbs := 0.0
	for end := ConvictionAccuracyWindow - 1; end < len(rated); end++ {
		window := rated[end-ConvictionAccuracyWindow+1 : end+1]
		var playerBrier, vegasBrier, estSum, vegasSum float64
		var wins int
		for _, leg := range window {
			result := 0.0
			if leg.Won {
				result = 1.0
				wins++
			}
			pDiff := float64(leg.EstHitPct)/100.0 - result
			vDiff := float64(leg.VegasHitPct)/100.0 - result
			playerBrier += pDiff * pDiff
			vegasBrier += vDiff * vDiff
			estSum += float64(leg.EstHitPct)
			vegasSum += float64(leg.VegasHitPct)
		}
		delta := (vegasBrier - playerBrier) / float64(ConvictionAccuracyWindow)
		maxAbs = math.Max(maxAbs, math.Abs(delta))
		windows = append(windows, accuracyWindowAcc{
			delta:     delta,
			estAvg:    estSum / float64(ConvictionAccuracyWindow),
			vegasAvg:  vegasSum / float64(ConvictionAccuracyWindow),
			actualPct: float64(wins) / float64(ConvictionAccuracyWindow) * 100,
			wins:      wins,
			lastWeek:  window[len(window)-1].Week,
		})
	}

	domain := math.Max(accuracyMinDomain, maxAbs*accuracyDomainPaddingRatio)
	minX := accuracyLeft
	maxX := accuracyWidth - accuracyRight
	halfHeight := (accuracyBottom - accuracyTop) / 2
	coords := make([]chartCoord, len(windows))
	points := make([]AccuracyTrendPoint, len(windows))
	for i, w := range windows {
		x := (minX + maxX) / 2
		if len(windows) > 1 {
			x = minX + float64(i)/float64(len(windows)-1)*(maxX-minX)
		}
		y := out.ZeroY - clampFloat(w.delta/domain, -1, 1)*halfHeight
		coords[i] = chartCoord{x: x, y: y}

		title := "Last 20 picks"
		if weekLabel := weekLabelFor(w.lastWeek, in.Period); weekLabel != "" {
			title += " through " + weekLabel
		}
		comparison := "Too close to call."
		if math.Abs(w.delta) > ConvictionBrierTie {
			if w.delta > 0 {
				comparison = "You're closer."
			} else {
				comparison = "Vegas is closer."
			}
		}
		subtitle := fmt.Sprintf(
			"You said %.0f%%, Vegas said %.0f%%, they hit %.0f%% (%d of %d picks). %s",
			math.Round(w.estAvg),
			math.Round(w.vegasAvg),
			math.Round(w.actualPct),
			w.wins,
			ConvictionAccuracyWindow,
			comparison,
		)
		points[i] = AccuracyTrendPoint{
			X:        roundCoord(x),
			Y:        roundCoord(y),
			Delta:    w.delta,
			Title:    title,
			Subtitle: subtitle,
		}
	}

	if len(coords) >= 2 {
		out.ShowLine = true
		out.PathD = formatSmoothPath(coords, accuracyTop, accuracyBottom)
	}
	markAccuracyPoints(points)
	out.Points = points

	lastDelta := points[len(points)-1].Delta
	switch {
	case math.Abs(lastDelta) <= ConvictionBrierTie:
		out.Caption = "Last 20 picks: Too close to call."
	case lastDelta > 0:
		out.Caption = "Ahead of Vegas over these 20 picks. That's too few to prove anything."
	default:
		out.Caption = "Last 20 picks: Vegas is still closer."
	}
	out.AriaLabel = fmt.Sprintf(
		"Accuracy vs. Vegas across %d rated picks: %s",
		len(rated), out.Caption,
	)
	return out
}

func markAccuracyPoints(points []AccuracyTrendPoint) {
	if len(points) <= 40 {
		for i := range points {
			points[i].Marked = true
		}
		return
	}
	high, low := 0, 0
	for i, point := range points {
		if point.Delta > points[high].Delta {
			high = i
		}
		if point.Delta < points[low].Delta {
			low = i
		}
	}
	points[high].Marked = true
	points[low].Marked = true
	points[len(points)-1].Marked = true
}

// GroupConvictionInput selects every member's decided Co-Op legs for the group
// conviction comparison scatter.
type GroupConvictionInput struct {
	Period  Period
	Members []GroupConvictionMember
}

// GroupConvictionMember is one member's decided legs for the group conviction
// comparison chart.
type GroupConvictionMember struct {
	UserID int64
	Name   string
	Bets   []MemberBet
}

// GroupConvictionChart is the group comparison scatter shown beside Skill vs.
// Chalk on the group Record Book. Each qualified member's solid dot sits at
// their average estimate and actual hit rate, joined by a faint line to a
// hollow dot at Vegas's average for the same picks.
type GroupConvictionChart struct {
	Show        bool
	MemberCount int
	ViewBox     string
	XMinLabel   string
	XMaxLabel   string
	YMinLabel   string
	YMaxLabel   string
	Members     []GroupConvictionPoint
	AriaLabel   string
}

// GroupConvictionPoint is one member's solid estimate dot, hollow Vegas dot,
// connecting line, initials label, and popover metadata.
type GroupConvictionPoint struct {
	UserID         int64
	Name           string
	Initials       string
	Href           string
	X              float64
	Y              float64
	VegasX         float64
	VegasY         float64
	HasLine        bool
	LabelX         float64
	LabelY         float64
	Count          int
	Won            int
	Lost           int
	PlayerAvgPct   float64
	VegasAvgPct    float64
	ActualPct      float64
	PlayerTitle    string
	PlayerSubtitle string
	VegasTitle     string
	VegasSubtitle  string
}

// BuildGroupConvictionScatter builds the group conviction comparison scatter
// from members with at least MinGroupConvictionPicks rated decided legs each.
// It hides the chart until MinGroupConvictionMembers members qualify.
func BuildGroupConvictionScatter(in GroupConvictionInput) GroupConvictionChart {
	type memberItem struct {
		member    GroupConvictionMember
		count     int
		wins      int
		playerAvg float64
		vegasAvg  float64
		actual    float64
	}

	items := make([]memberItem, 0, len(in.Members))
	minVal := math.Inf(1)
	maxVal := math.Inf(-1)
	for _, member := range in.Members {
		rated := ratedLegs(convictionLegsFromInput(ConvictionInput{
			Mode:     "parlays",
			Period:   in.Period,
			CoOpBets: member.Bets,
		}))
		if len(rated) < MinGroupConvictionPicks {
			continue
		}
		var estSum, vegasSum float64
		wins := 0
		for _, leg := range rated {
			estSum += float64(leg.EstHitPct)
			vegasSum += float64(leg.VegasHitPct)
			if leg.Won {
				wins++
			}
		}
		count := float64(len(rated))
		it := memberItem{
			member:    member,
			count:     len(rated),
			wins:      wins,
			playerAvg: estSum / count,
			vegasAvg:  vegasSum / count,
			actual:    float64(wins) / count * 100,
		}
		items = append(items, it)
		for _, v := range []float64{it.playerAvg, it.vegasAvg, it.actual} {
			minVal = math.Min(minVal, v)
			maxVal = math.Max(maxVal, v)
		}
	}
	if len(items) < MinGroupConvictionMembers {
		return GroupConvictionChart{}
	}

	span := maxVal - minVal
	pad := math.Max(6.0, span*0.18)
	domMin := clampFloat(minVal-pad, 0, 100-scatterMinSpan)
	domMax := clampFloat(maxVal+pad, domMin+scatterMinSpan, 100)
	if domMax-domMin < scatterMinSpan {
		domMin = 0
		domMax = 100
	}

	minX := scatterPadLeft
	maxX := scatterWidth - scatterPadRight
	topY := scatterPadTop
	botY := scatterHeight - scatterPadBot
	mapX := func(v float64) float64 {
		frac := (v - domMin) / (domMax - domMin)
		return clampFloat(minX+frac*(maxX-minX), minX, maxX)
	}
	mapY := func(v float64) float64 {
		frac := (v - domMin) / (domMax - domMin)
		return clampFloat(botY-frac*(botY-topY), topY, botY)
	}

	points := make([]GroupConvictionPoint, len(items))
	labelPositions := make([]chartCoord, 0, len(items))
	for i, it := range items {
		x := mapX(it.playerAvg)
		vegasX := mapX(it.vegasAvg)
		y := mapY(it.actual)
		dx, dy := resolveScatterLabelOffset(x, y, minX, maxX, topY, botY, labelPositions)
		labelPositions = append(labelPositions, chartCoord{x: x + dx, y: y + dy})

		href := fmt.Sprintf("/record/members/%d", it.member.UserID)
		if in.Period.Season > 0 {
			href = fmt.Sprintf("%s?season=%d", href, in.Period.Season)
		}
		playerRounded := math.Round(it.playerAvg)
		vegasRounded := math.Round(it.vegasAvg)
		actualRounded := math.Round(it.actual)
		points[i] = GroupConvictionPoint{
			UserID:       it.member.UserID,
			Name:         it.member.Name,
			Initials:     memberInitials(it.member.Name),
			Href:         href,
			X:            roundCoord(x),
			Y:            roundCoord(y),
			VegasX:       roundCoord(vegasX),
			VegasY:       roundCoord(y),
			HasLine:      roundCoord(x) != roundCoord(vegasX),
			LabelX:       roundCoord(x + dx),
			LabelY:       roundCoord(y + dy),
			Count:        it.count,
			Won:          it.wins,
			Lost:         it.count - it.wins,
			PlayerAvgPct: it.playerAvg,
			VegasAvgPct:  it.vegasAvg,
			ActualPct:    it.actual,
			PlayerTitle:  it.member.Name,
			VegasTitle:   it.member.Name + " · Vegas",
			PlayerSubtitle: fmt.Sprintf(
				"Said %.0f%%, Vegas said %.0f%%, hit %.0f%% (%d of %d picks).",
				playerRounded, vegasRounded, actualRounded, it.wins, it.count,
			),
			VegasSubtitle: fmt.Sprintf(
				"Said %.0f%%, hit %.0f%% (%d of %d picks).",
				vegasRounded, actualRounded, it.wins, it.count,
			),
		}
	}

	return GroupConvictionChart{
		Show:        true,
		MemberCount: len(items),
		ViewBox:     scatterViewBox,
		XMinLabel:   fmt.Sprintf("%.0f%%", math.Round(domMin)),
		XMaxLabel:   fmt.Sprintf("%.0f%%", math.Round(domMax)),
		YMinLabel:   fmt.Sprintf("%.0f%%", math.Round(domMin)),
		YMaxLabel:   fmt.Sprintf("%.0f%%", math.Round(domMax)),
		Members:     points,
		AriaLabel: fmt.Sprintf(
			"Group conviction vs. Vegas across %d members: solid dots are each member's average estimate and actual hit rate, hollow dots are Vegas's average on the same picks.",
			len(items),
		),
	}
}
