package web

import (
	"fmt"
	"math"

	"github.com/kalverra/parlay-club/internal/record"
)

// RecordConvictionView is the Pick conviction section on a member's Record
// Book page: its calibration card and confidence-tier and reason-tag rows.
type RecordConvictionView struct {
	HasContent  bool
	Calibration RecordConvictionCalibrationView
	Threshold   string
	TierRows    []RecordConvictionRowView
	ReasonRows  []RecordConvictionRowView
}

// RecordConvictionCalibrationView is a template-ready calibration plot.
type RecordConvictionCalibrationView struct {
	Show           bool
	PlayerPoints   []RecordConvictionPointView
	VegasPoints    []RecordConvictionPointView
	PlayerLine     string
	VegasLine      string
	ShowPlayerLine bool
	ShowVegasLine  bool
	SummaryLine    string
	Comparison     string
	AriaLabel      string
}

// RecordConvictionPointView is one tappable calibration dot and its popover.
type RecordConvictionPointView struct {
	X        float64
	Y        float64
	Faded    bool
	Title    string
	Subtitle string
}

// RecordConvictionRowView is one confidence-tier or reason-tag row.
type RecordConvictionRowView struct {
	Label    string
	Record   string
	YourAvg  string
	VegasAvg string
	Actual   string
}

func buildRecordConvictionView(in record.ConvictionInput) RecordConvictionView {
	cal := record.BuildConvictionCalibration(in)
	rows := record.BuildConvictionRows(in)

	view := RecordConvictionView{
		HasContent: cal.RatedCount > 0 || len(rows.Tiers) > 0 || len(rows.Reasons) > 0,
		Threshold: fmt.Sprintf(
			"%d of %d rated picks so far",
			cal.RatedCount,
			cal.RequiredCount,
		),
		TierRows:   buildRecordConvictionRows(rows.Tiers),
		ReasonRows: buildRecordConvictionRows(rows.Reasons),
	}
	if !cal.Show {
		return view
	}
	view.Calibration = RecordConvictionCalibrationView{
		Show:           true,
		PlayerPoints:   buildRecordConvictionPoints(cal.PlayerPoints),
		VegasPoints:    buildRecordConvictionPoints(cal.VegasPoints),
		PlayerLine:     cal.PlayerLine,
		VegasLine:      cal.VegasLine,
		ShowPlayerLine: cal.ShowPlayerLine,
		ShowVegasLine:  cal.ShowVegasLine,
		SummaryLine:    cal.SummaryLine,
		Comparison:     cal.Comparison,
		AriaLabel:      cal.AriaLabel,
	}
	return view
}

func buildRecordConvictionPoints(
	points []record.ConvictionCalibrationPoint,
) []RecordConvictionPointView {
	out := make([]RecordConvictionPointView, 0, len(points))
	for _, point := range points {
		out = append(out, RecordConvictionPointView{
			X:        point.X,
			Y:        point.Y,
			Faded:    point.Faded,
			Title:    point.Title,
			Subtitle: point.Subtitle,
		})
	}
	return out
}

func buildRecordConvictionRows(rows []record.ConvictionRow) []RecordConvictionRowView {
	out := make([]RecordConvictionRowView, 0, len(rows))
	for _, row := range rows {
		out = append(out, RecordConvictionRowView{
			Label:    row.Label,
			Record:   fmt.Sprintf("%d-%d", row.Wins, row.Losses),
			YourAvg:  formatConvictionPct(row.YourAvgPct),
			VegasAvg: formatConvictionPct(row.VegasAvgPct),
			Actual:   fmt.Sprintf("%.0f%%", math.Round(row.ActualPct)),
		})
	}
	return out
}

func formatConvictionPct(value *float64) string {
	if value == nil {
		return "–"
	}
	return fmt.Sprintf("%.0f%%", math.Round(*value))
}
