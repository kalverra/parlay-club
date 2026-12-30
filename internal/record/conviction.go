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
