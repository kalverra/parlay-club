package web

import (
	"fmt"
	"math"

	"github.com/kalverra/parlay-club/internal/record"
)

// RecordConvictionView is the Pick conviction section on a member's Record
// Book page: its calibration plot, weekly confidence gap, rolling accuracy
// trend, and confidence-tier and reason-tag rows.
type RecordConvictionView struct {
	HasContent  bool
	Calibration RecordConvictionCalibrationView
	Confidence  RecordConfidenceByWeekView
	Accuracy    RecordAccuracyTrendView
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

// RecordConfidenceByWeekView is a template-ready weekly confidence-gap chart.
type RecordConfidenceByWeekView struct {
	Show       bool
	ViewBox    string
	Width      int
	Scrollable bool
	ZeroY      float64
	TopY       float64
	BottomY    float64
	PlotLeft   float64
	PlotRight  float64
	StartLabel string
	EndLabel   string
	Bars       []RecordConfidenceBarView
	AriaLabel  string
}

// RecordConfidenceBarView is one week's bar, Vegas tick, and popover.
type RecordConfidenceBarView struct {
	X         float64
	Y         float64
	Width     float64
	Height    float64
	HitX      float64
	HitY      float64
	HitWidth  float64
	HitHeight float64
	TickY     float64
	TickX1    float64
	TickX2    float64
	Faded     bool
	Title     string
	Subtitle  string
}

// RecordAccuracyTrendView is a template-ready rolling accuracy-vs-Vegas plot.
type RecordAccuracyTrendView struct {
	Show        bool
	Threshold   string
	ViewBox     string
	ZeroY       float64
	TopY        float64
	BottomY     float64
	PlotLeft    float64
	PlotRight   float64
	TopLabel    string
	BottomLabel string
	PathD       string
	ShowLine    bool
	Points      []RecordAccuracyTrendPointView
	Caption     string
	AriaLabel   string
}

// RecordAccuracyTrendPointView is one tappable rolling-window dot.
type RecordAccuracyTrendPointView struct {
	X        float64
	Y        float64
	Marked   bool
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

// RecordGroupConvictionView is the template-ready group conviction scatter
// shown beside Skill vs. Chalk on the group Record Book.
type RecordGroupConvictionView struct {
	Show      bool
	ViewBox   string
	XMinLabel string
	XMaxLabel string
	YMinLabel string
	YMaxLabel string
	Members   []RecordGroupConvictionMemberView
	AriaLabel string
}

// RecordGroupConvictionMemberView is one member's solid estimate dot, hollow
// Vegas dot, connecting line, initials label, and popovers.
type RecordGroupConvictionMemberView struct {
	X              float64
	Y              float64
	VegasX         float64
	VegasY         float64
	HasLine        bool
	Label          string
	LabelX         float64
	LabelY         float64
	Href           string
	PlayerTitle    string
	PlayerSubtitle string
	VegasTitle     string
	VegasSubtitle  string
}

func buildRecordGroupConvictionView(chart record.GroupConvictionChart) RecordGroupConvictionView {
	if !chart.Show {
		return RecordGroupConvictionView{}
	}
	view := RecordGroupConvictionView{
		Show:      true,
		ViewBox:   chart.ViewBox,
		XMinLabel: chart.XMinLabel,
		XMaxLabel: chart.XMaxLabel,
		YMinLabel: chart.YMinLabel,
		YMaxLabel: chart.YMaxLabel,
		AriaLabel: chart.AriaLabel,
	}
	view.Members = make([]RecordGroupConvictionMemberView, 0, len(chart.Members))
	for _, member := range chart.Members {
		view.Members = append(view.Members, RecordGroupConvictionMemberView{
			X:              member.X,
			Y:              member.Y,
			VegasX:         member.VegasX,
			VegasY:         member.VegasY,
			HasLine:        member.HasLine,
			Label:          member.Initials,
			LabelX:         member.LabelX,
			LabelY:         member.LabelY,
			Href:           member.Href,
			PlayerTitle:    member.PlayerTitle,
			PlayerSubtitle: member.PlayerSubtitle,
			VegasTitle:     member.VegasTitle,
			VegasSubtitle:  member.VegasSubtitle,
		})
	}
	return view
}

func buildRecordConvictionView(in record.ConvictionInput) RecordConvictionView {
	cal := record.BuildConvictionCalibration(in)
	rows := record.BuildConvictionRows(in)
	confidence := record.BuildConfidenceByWeek(in)
	accuracy := record.BuildAccuracyTrend(in)

	view := RecordConvictionView{
		HasContent: cal.RatedCount > 0 || len(rows.Tiers) > 0 || len(rows.Reasons) > 0,
		Confidence: buildRecordConfidenceByWeekView(confidence),
		Accuracy:   buildRecordAccuracyTrendView(accuracy),
		Threshold: fmt.Sprintf(
			"%d of %d rated picks so far",
			cal.RatedCount,
			cal.RequiredCount,
		),
		TierRows:   buildRecordConvictionRows(rows.Tiers),
		ReasonRows: buildRecordConvictionRows(rows.Reasons),
	}
	if cal.Show {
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
	}
	return view
}

func buildRecordConfidenceByWeekView(chart record.ConfidenceByWeekChart) RecordConfidenceByWeekView {
	view := RecordConfidenceByWeekView{
		Show:       chart.Show,
		ViewBox:    chart.ViewBox,
		Width:      chart.Width,
		Scrollable: chart.Scrollable,
		ZeroY:      chart.ZeroY,
		TopY:       chart.TopY,
		BottomY:    chart.BottomY,
		PlotLeft:   chart.PlotLeft,
		PlotRight:  chart.PlotRight,
		StartLabel: chart.StartLabel,
		EndLabel:   chart.EndLabel,
		AriaLabel:  chart.AriaLabel,
	}
	if !chart.Show {
		return view
	}
	view.Bars = make([]RecordConfidenceBarView, 0, len(chart.Bars))
	for _, bar := range chart.Bars {
		view.Bars = append(view.Bars, RecordConfidenceBarView{
			X:         bar.X,
			Y:         bar.Y,
			Width:     bar.Width,
			Height:    bar.Height,
			HitX:      bar.HitX,
			HitY:      bar.HitY,
			HitWidth:  bar.HitWidth,
			HitHeight: bar.HitHeight,
			TickY:     bar.TickY,
			TickX1:    bar.TickX1,
			TickX2:    bar.TickX2,
			Faded:     bar.Faded,
			Title:     bar.Title,
			Subtitle:  bar.Subtitle,
		})
	}
	return view
}

func buildRecordAccuracyTrendView(chart record.AccuracyTrendChart) RecordAccuracyTrendView {
	view := RecordAccuracyTrendView{
		Show:        chart.Show,
		ViewBox:     chart.ViewBox,
		ZeroY:       chart.ZeroY,
		TopY:        chart.TopY,
		BottomY:     chart.BottomY,
		PlotLeft:    chart.PlotLeft,
		PlotRight:   chart.PlotRight,
		TopLabel:    chart.TopLabel,
		BottomLabel: chart.BottomLabel,
		PathD:       chart.PathD,
		ShowLine:    chart.ShowLine,
		Caption:     chart.Caption,
		AriaLabel:   chart.AriaLabel,
	}
	if chart.Show {
		view.Points = make([]RecordAccuracyTrendPointView, 0, len(chart.Points))
		for _, point := range chart.Points {
			view.Points = append(view.Points, RecordAccuracyTrendPointView{
				X:        point.X,
				Y:        point.Y,
				Marked:   point.Marked,
				Title:    point.Title,
				Subtitle: point.Subtitle,
			})
		}
		return view
	}
	if chart.RatedCount > 0 {
		view.Threshold = fmt.Sprintf(
			"%d of %d rated picks so far",
			chart.RatedCount,
			chart.RequiredCount,
		)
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
