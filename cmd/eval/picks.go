package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/eval/picks"
)

func runPicksBacktest(ctx context.Context, store *db.Store, opts options, stdout io.Writer) error {
	f, err := os.Open(opts.picksPath)
	if err != nil {
		return fmt.Errorf("open picks csv: %w", err)
	}
	defer func() { _ = f.Close() }()

	parsed, err := picks.ParseCSV(f)
	if err != nil {
		return fmt.Errorf("parse picks csv: %w", err)
	}

	report, err := picks.Evaluate(ctx, store, parsed, picks.Options{
		Source: opts.source,
		Picker: opts.picker,
		Format: opts.pickFormat,
	})
	if err != nil {
		return fmt.Errorf("evaluate picks: %w", err)
	}

	if opts.format == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			return fmt.Errorf("encode json report: %w", err)
		}
		return nil
	}

	return writePicksTextReport(stdout, report)
}

func writePicksTextReport(w io.Writer, report picks.Report) error {
	writePicksCoverage(w, report.Coverage)
	writePicksLegTable(w, "LEGS (OVERALL)", []picks.LegSummary{report.Overall}, false, false, false, false)
	writePicksLegTable(w, "LEGS BY SOURCE / FORMAT", report.BySourceFormat, true, false, true, false)
	writePicksLegTable(w, "LEGS BY SOURCE / PICKER / FORMAT", report.BySourcePickerFormat, true, true, true, false)
	writePicksLegTable(w, "LEGS BY MARKET", report.ByMarket, false, false, false, true)
	writePicksSlipTable(w, "SLIPS BY SOURCE / FORMAT / TYPE", report.SlipsBySourceFormatType, false, true)
	writePicksSlipTable(w, "SLIPS BY SOURCE / PICKER / TYPE", report.SlipsBySourcePickerType, true, false)
	return nil
}

func writePicksCoverage(w io.Writer, cov picks.Coverage) {
	_, _ = fmt.Fprintln(w, "COVERAGE")
	_, _ = fmt.Fprintf(w, "  Rows parsed:        %d\n", cov.RowsParsed)
	_, _ = fmt.Fprintf(w, "  Graded (archive):   %d\n", cov.GradedArchive)
	_, _ = fmt.Fprintf(w, "  Graded (nflverse):  %d\n", cov.GradedNFLverse)
	_, _ = fmt.Fprintf(w, "  Excluded modifiers: %d\n", cov.ExcludedModifiers)
	_, _ = fmt.Fprintf(w, "  Excluded slips:     %d\n", cov.ExcludedSlips)
	_, _ = fmt.Fprintf(w, "  Unmatched proxy:    %d\n", cov.UnmatchedProxy)
	_, _ = fmt.Fprintf(w, "  Unmatched player:   %d\n", cov.UnmatchedPlayer)
	_, _ = fmt.Fprintf(w, "  Unpriced fallback:  %d\n", cov.UnpricedFallback)
	_, _ = fmt.Fprintf(w, "  Pending:            %d\n", cov.Pending)
	_, _ = fmt.Fprintf(w, "  Needs grading:      %d\n", cov.NeedsGrading)
	_, _ = fmt.Fprintf(w, "  CLV samples:        line=%d prob=%d\n", cov.CLVLineSamples, cov.CLVProbSamples)
	_, _ = fmt.Fprintln(w)
}

func writePicksLegTable(
	w io.Writer,
	heading string,
	rows []picks.LegSummary,
	showSource, showPicker, showFormat, showMarket bool,
) {
	_, _ = fmt.Fprintln(w, heading)
	if len(rows) == 0 {
		_, _ = fmt.Fprintln(w, "  (none)")
		_, _ = fmt.Fprintln(w)
		return
	}

	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	_, _ = fmt.Fprint(tw, "  ")
	if showSource {
		_, _ = fmt.Fprint(tw, "Source\t")
	}
	if showPicker {
		_, _ = fmt.Fprint(tw, "Picker\t")
	}
	if showFormat {
		_, _ = fmt.Fprint(tw, "Format\t")
	}
	if showMarket {
		_, _ = fmt.Fprint(tw, "Market\t")
	}
	_, _ = fmt.Fprintln(tw, "Decided\tWon\tLost\tPush\tVoid\tHit%\t95% CI\tLineCLV\tProbCLV\tUnitsP/L\tROI%")

	for _, r := range rows {
		ciStr := "-"
		if r.Decided > 0 {
			ciStr = fmt.Sprintf("[%.1f%%, %.1f%%]", r.HitCILowPct, r.HitCIHighPct)
		}
		lineCLVStr := "-"
		if r.LineCLVSamples > 0 {
			lineCLVStr = fmt.Sprintf("%+.2f", r.AvgLineCLV)
		}
		probCLVStr := "-"
		if r.ProbCLVSamples > 0 {
			probCLVStr = fmt.Sprintf("%+.2f%%", r.AvgProbCLV*100)
		}

		_, _ = fmt.Fprint(tw, "  ")
		if showSource {
			_, _ = fmt.Fprintf(tw, "%s\t", r.Source)
		}
		if showPicker {
			_, _ = fmt.Fprintf(tw, "%s\t", r.Picker)
		}
		if showFormat {
			_, _ = fmt.Fprintf(tw, "%s\t", r.Format)
		}
		if showMarket {
			_, _ = fmt.Fprintf(tw, "%s\t", r.Market)
		}
		_, _ = fmt.Fprintf(tw, "%d\t%d\t%d\t%d\t%d\t%.1f%%\t%s\t%s\t%s\t%+.2f\t%+.1f%%\n",
			r.Decided, r.Won, r.Lost, r.Push, r.Void,
			r.HitPct, ciStr, lineCLVStr, probCLVStr, r.UnitsPL, r.ROIPct)
	}
	_ = tw.Flush()
	_, _ = fmt.Fprintln(w)
}

func writePicksSlipTable(
	w io.Writer,
	heading string,
	rows []picks.SlipSummary,
	showPicker, showFormat bool,
) {
	_, _ = fmt.Fprintln(w, heading)
	if len(rows) == 0 {
		_, _ = fmt.Fprintln(w, "  (none)")
		_, _ = fmt.Fprintln(w)
		return
	}

	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	_, _ = fmt.Fprint(tw, "  Source\t")
	if showPicker {
		_, _ = fmt.Fprint(tw, "Picker\t")
	}
	if showFormat {
		_, _ = fmt.Fprint(tw, "Format\t")
	}
	_, _ = fmt.Fprintln(
		tw,
		"SlipType\tSlips\tWon\tPartial\tLost\tRefund\tAvgReturn\tBreakEven%\tLegHit%\tUnitsP/L\tROI%",
	)

	for _, r := range rows {
		beStr := "-"
		if r.BreakEvenHitPct > 0 {
			beStr = fmt.Sprintf("%.1f%%", r.BreakEvenHitPct)
		}
		_, _ = fmt.Fprint(tw, "  ")
		_, _ = fmt.Fprintf(tw, "%s\t", r.Source)
		if showPicker {
			_, _ = fmt.Fprintf(tw, "%s\t", r.Picker)
		}
		if showFormat {
			_, _ = fmt.Fprintf(tw, "%s\t", r.Format)
		}
		_, _ = fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%d\t%d\t%.2fx\t%s\t%.1f%%\t%+.2f\t%+.1f%%\n",
			r.SlipType, r.Slips, r.Won, r.Partial, r.Lost, r.Refund,
			r.AvgReturn, beStr, r.ActualLegHitPct, r.UnitsPL, r.ROIPct)
	}
	_ = tw.Flush()
	_, _ = fmt.Fprintln(w)
}
