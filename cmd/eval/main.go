// Command eval runs offline grading calibration and rubric comparison reports.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/modelv2"
	"github.com/kalverra/parlay-club/internal/replay"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "eval: %v\n", err)
		os.Exit(1)
	}
}

type diffJSONOutput struct {
	Baseline  replay.Report     `json:"baseline"`
	Candidate replay.Report     `json:"candidate"`
	Diff      replay.DiffReport `json:"diff"`
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("eval", flag.ContinueOnError)
	fs.SetOutput(stderr)

	dbPath := fs.String("db", "", "path to SQLite database (opened read-only)")
	datasetPath := fs.String("dataset", "", "path to replay dataset JSON file (mutually exclusive with --db)")
	allRubrics := fs.Bool(
		"all",
		false,
		"evaluate all built-in grading engines side-by-side and emit suite calibration + diffs",
	)
	rubricName := fs.String("rubric", analyzer.RubricV1.Name, "built-in grading engine or rubric name for single eval")
	baselineName := fs.String("baseline", "", "baseline built-in grading engine or rubric name for comparison")
	candidateName := fs.String("candidate", "", "candidate built-in grading engine or rubric name for comparison")
	candidateFile := fs.String("candidate-file", "", "path to candidate rubric JSON file for comparison")
	season := fs.Int("season", 0, "filter to season year (0 = all)")
	fromWeek := fs.Int("from-week", 0, "filter to week >= from-week (0 = unbounded)")
	toWeek := fs.Int("to-week", 0, "filter to week <= to-week (0 = unbounded)")
	mode := fs.String("mode", string(replay.ModeSlips), "replay mode: slips or market")
	exportLines := fs.String("export-lines", "", "export per-book pre-kickoff market lines as JSONL to path")
	writeGates := fs.String(
		"write-gates",
		"",
		"evaluate gated-blend engine after artifact cal_weeks and write gates.json to path",
	)
	format := fs.String("format", "text", "output format: text, json, or markdown")

	if err := fs.Parse(args); err != nil {
		return err
	}

	modeSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "mode" {
			modeSet = true
		}
	})

	hasDB := strings.TrimSpace(*dbPath) != ""
	hasDataset := strings.TrimSpace(*datasetPath) != ""
	if hasDB && hasDataset {
		return errors.New("--db and --dataset are mutually exclusive")
	}
	if !hasDB && !hasDataset {
		return errors.New("--db or --dataset is required")
	}
	if hasDataset && modeSet {
		return errors.New("--mode cannot be combined with --dataset")
	}
	replayMode := replay.ReplayMode(strings.TrimSpace(*mode))
	if replayMode != replay.ModeSlips && replayMode != replay.ModeMarket {
		return fmt.Errorf("unsupported --mode %q (want slips or market)", *mode)
	}
	if *format != "text" && *format != "json" && *format != "markdown" {
		return fmt.Errorf("unsupported --format %q (want text, json, or markdown)", *format)
	}

	compareMode := *baselineName != "" || *candidateName != "" || *candidateFile != ""
	if *allRubrics && compareMode {
		return errors.New("--all cannot be combined with --baseline, --candidate, or --candidate-file")
	}

	exportPath := strings.TrimSpace(*exportLines)
	writeGatesPath := strings.TrimSpace(*writeGates)
	if exportPath != "" && writeGatesPath != "" {
		return errors.New("--export-lines and --write-gates are mutually exclusive")
	}
	if exportPath != "" {
		if err := validateMarketDBFlag("--export-lines", hasDataset, replayMode, *allRubrics, compareMode); err != nil {
			return err
		}
		return runExportLines(ctx, stdout, *dbPath, replay.ReplayFilter{
			Season:   *season,
			FromWeek: *fromWeek,
			ToWeek:   *toWeek,
			Mode:     replayMode,
		}, exportPath, *format)
	}
	if writeGatesPath != "" {
		if err := validateMarketDBFlag("--write-gates", hasDataset, replayMode, *allRubrics, compareMode); err != nil {
			return err
		}
		return runWriteGates(ctx, stdout, *dbPath, replay.ReplayFilter{
			Season:   *season,
			FromWeek: *fromWeek,
			ToWeek:   *toWeek,
			Mode:     replayMode,
		}, writeGatesPath, *format)
	}

	var (
		dataset replay.ReplayDataset
		err     error
	)
	if hasDataset {
		dataset, err = replay.LoadDatasetJSON(*datasetPath)
		if err != nil {
			return err
		}
	} else {
		dataset, err = loadDatasetFromDB(ctx, *dbPath, replay.ReplayFilter{
			Season:   *season,
			FromWeek: *fromWeek,
			ToWeek:   *toWeek,
			Mode:     replayMode,
		})
		if err != nil {
			return err
		}
	}

	if *allRubrics {
		return runAll(stdout, dataset, *format)
	}
	if !compareMode {
		return runSingle(stdout, dataset, *rubricName, *format)
	}
	return runCompare(stdout, dataset, *baselineName, *candidateName, *candidateFile, *format)
}

func validateMarketDBFlag(
	flagName string,
	hasDataset bool,
	replayMode replay.ReplayMode,
	allRubrics, compareMode bool,
) error {
	if hasDataset {
		return fmt.Errorf("%s cannot be combined with --dataset", flagName)
	}
	if replayMode != replay.ModeMarket {
		return fmt.Errorf("%s requires --mode market", flagName)
	}
	if allRubrics || compareMode {
		return fmt.Errorf(
			"%s cannot be combined with --all, --baseline, --candidate, or --candidate-file",
			flagName,
		)
	}
	return nil
}

func runAll(stdout io.Writer, dataset replay.ReplayDataset, format string) error {
	suite := replay.EvaluateAllEngines(dataset, analyzer.BuiltInEngines())
	switch format {
	case "json":
		return writeJSON(stdout, suite)
	case "markdown":
		return writeSuiteMarkdown(stdout, suite)
	default:
		return writeSuiteText(stdout, suite)
	}
}

func runSingle(stdout io.Writer, dataset replay.ReplayDataset, targetName, format string) error {
	report, ok := evaluateBuiltInTarget(dataset, targetName)
	if !ok {
		return fmt.Errorf(
			"unknown rubric or engine %q (available: %s)",
			targetName,
			strings.Join(availableTargetNames(), ", "),
		)
	}
	switch format {
	case "json":
		return writeJSON(stdout, report)
	case "markdown":
		return writeReportMarkdown(stdout, report)
	default:
		return writeReportText(stdout, report)
	}
}

func runCompare(
	stdout io.Writer,
	dataset replay.ReplayDataset,
	baselineName, candidateName, candidateFile, format string,
) error {
	baseName := baselineName
	if baseName == "" {
		baseName = analyzer.RubricV1.Name
	}
	baseReport, ok := evaluateBuiltInTarget(dataset, baseName)
	if !ok {
		return fmt.Errorf(
			"unknown baseline rubric or engine %q (available: %s)",
			baseName,
			strings.Join(availableTargetNames(), ", "),
		)
	}

	candReport, err := evaluateCandidateTarget(dataset, candidateName, candidateFile)
	if err != nil {
		return err
	}

	diff := replay.Compare(baseReport, candReport)

	switch format {
	case "json":
		return writeJSON(stdout, diffJSONOutput{
			Baseline:  baseReport,
			Candidate: candReport,
			Diff:      diff,
		})
	case "markdown":
		return writeDiffMarkdown(stdout, baseReport, candReport, diff)
	default:
		return writeDiffText(stdout, baseReport, candReport, diff)
	}
}

func evaluateBuiltInTarget(dataset replay.ReplayDataset, name string) (replay.Report, bool) {
	if engine, ok := analyzer.EngineByName(name); ok {
		return replay.EvaluateEngine(dataset, engine), true
	}
	if rubric, ok := analyzer.RubricByName(name); ok {
		return replay.Evaluate(dataset, rubric), true
	}
	return replay.Report{}, false
}

func evaluateCandidateTarget(dataset replay.ReplayDataset, name, file string) (replay.Report, error) {
	if file != "" {
		candRubric, err := loadCandidateRubricFile(file)
		if err != nil {
			return replay.Report{}, err
		}
		return replay.Evaluate(dataset, candRubric), nil
	}
	if name == "" {
		return replay.Report{}, errors.New("--candidate or --candidate-file is required when --baseline is set")
	}
	report, ok := evaluateBuiltInTarget(dataset, name)
	if !ok {
		return replay.Report{}, fmt.Errorf(
			"unknown candidate rubric or engine %q (available: %s)",
			name,
			strings.Join(availableTargetNames(), ", "),
		)
	}
	return report, nil
}

func availableTargetNames() []string {
	seen := make(map[string]bool)
	var out []string
	for _, n := range analyzer.EngineNames() {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	for _, n := range analyzer.RubricNames() {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

func loadDatasetFromDB(ctx context.Context, dbPath string, filter replay.ReplayFilter) (replay.ReplayDataset, error) {
	database, err := db.OpenReadOnly(dbPath)
	if err != nil {
		return replay.ReplayDataset{}, err
	}
	defer func() { _ = database.Close() }()

	store := db.NewStore(database)
	defer func() { _ = store.Close() }()

	return replay.LoadDataset(ctx, store, filter)
}

func runExportLines(
	ctx context.Context,
	stdout io.Writer,
	dbPath string,
	filter replay.ReplayFilter,
	exportPath, format string,
) error {
	database, err := db.OpenReadOnly(dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = database.Close() }()

	store := db.NewStore(database)
	defer func() { _ = store.Close() }()

	cleanPath := filepath.Clean(exportPath)
	if err := os.MkdirAll(filepath.Dir(cleanPath), 0o750); err != nil {
		return fmt.Errorf("create export directory: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(cleanPath), ".export-lines-*.jsonl")
	if err != nil {
		return fmt.Errorf("create temp export file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	summary, exportErr := replay.ExportMarketLines(ctx, store, filter, tmp)
	if closeErr := tmp.Close(); closeErr != nil && exportErr == nil {
		exportErr = closeErr
	}
	if exportErr != nil {
		return exportErr
	}
	if err := os.Rename(tmpPath, cleanPath); err != nil {
		return fmt.Errorf("write export file %s: %w", cleanPath, err)
	}
	cleanupTmp = false

	if format == "json" {
		return writeJSON(stdout, summary)
	}
	if _, err := fmt.Fprintf(
		stdout,
		"Exported %d lines to %s (joined=%d, dropped=%d, weeks=%d, games=%d)\n",
		summary.Joined, cleanPath, summary.Joined, summary.Dropped, summary.Weeks, summary.Games,
	); err != nil {
		return err
	}
	if len(summary.DropReasons) > 0 {
		reasons := slices.Sorted(maps.Keys(summary.DropReasons))
		parts := make([]string, 0, len(reasons))
		for _, r := range reasons {
			parts = append(parts, fmt.Sprintf("%s=%d", r, summary.DropReasons[r]))
		}
		if _, err := fmt.Fprintf(stdout, "Drop reasons: %s\n", strings.Join(parts, ", ")); err != nil {
			return err
		}
	}
	return nil
}

func runWriteGates(
	ctx context.Context,
	stdout io.Writer,
	dbPath string,
	filter replay.ReplayFilter,
	gatesPath, format string,
) error {
	bundle, err := modelv2.LoadEmbedded()
	if err != nil {
		return fmt.Errorf("load embedded artifact: %w", err)
	}
	dataset, err := loadDatasetFromDB(ctx, dbPath, filter)
	if err != nil {
		return err
	}
	gf, err := replay.EvaluateGates(dataset, bundle, time.Now().UTC())
	if err != nil {
		return err
	}
	payload, err := json.MarshalIndent(gf, "", "  ")
	if err != nil {
		return fmt.Errorf("encode gates JSON: %w", err)
	}
	payload = append(payload, '\n')

	cleanPath := filepath.Clean(gatesPath)
	if err := os.MkdirAll(filepath.Dir(cleanPath), 0o750); err != nil {
		return fmt.Errorf("create gates directory: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(cleanPath), ".gates-*.json")
	if err != nil {
		return fmt.Errorf("create temp gates file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp gates file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp gates file: %w", err)
	}
	if err := os.Rename(tmpPath, cleanPath); err != nil {
		return fmt.Errorf("write gates file %s: %w", cleanPath, err)
	}
	cleanupTmp = false

	if format == "json" {
		return writeJSON(stdout, gf)
	}
	passedCount := 0
	for _, mg := range gf.Markets {
		if mg.Passed {
			passedCount++
		}
	}
	_, err = fmt.Fprintf(
		stdout,
		"Wrote %d market gates (%d passed) to %s (artifact=%s)\n",
		len(gf.Markets),
		passedCount,
		cleanPath,
		gf.ArtifactSHA256,
	)
	return err
}

func loadCandidateRubricFile(file string) (analyzer.Rubric, error) {
	cleanPath := filepath.Clean(file)
	// #nosec G304 -- CLI flag intentionally reads a user-specified rubric JSON file.
	raw, err := os.ReadFile(cleanPath)
	if err != nil {
		return analyzer.Rubric{}, fmt.Errorf("read candidate rubric %s: %w", cleanPath, err)
	}
	var r analyzer.Rubric
	if err := json.Unmarshal(raw, &r); err != nil {
		return analyzer.Rubric{}, fmt.Errorf("parse candidate rubric %s: %w", cleanPath, err)
	}
	if strings.TrimSpace(r.Name) == "" {
		r.Name = filepath.Base(cleanPath)
	}
	return r, nil
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

type errWriter struct {
	w   io.Writer
	err error
}

func (ew *errWriter) printf(format string, args ...any) {
	if ew.err != nil {
		return
	}
	_, ew.err = fmt.Fprintf(ew.w, format, args...)
}

func (ew *errWriter) println(args ...any) {
	if ew.err != nil {
		return
	}
	_, ew.err = fmt.Fprintln(ew.w, args...)
}

func writeReportText(w io.Writer, r replay.Report) error {
	ew := &errWriter{w: w}
	ew.printf("Rubric: %s\n", r.RubricName)
	writeProvenanceText(ew, r.Provenance)
	writeCoverage(ew, r.Coverage)

	ew.println("\nLeg Calibration:")
	if ew.err != nil {
		return ew.err
	}
	if err := writeBandsTable(w, r.LegBands); err != nil {
		return err
	}
	ew.printf("Monotonic: %v (win=%v, lift=%v)\n", r.LegMonotonic, r.LegMonotonicWin, r.LegMonotonicLift)

	if hasCalibrationData(r.Calibration) {
		ew.println("\nProbability Calibration:")
		if ew.err != nil {
			return ew.err
		}
		if err := writeCalibrationText(w, r.Calibration); err != nil {
			return err
		}
	}

	if r.MarketExplanation.SampleCount > 0 {
		ew.println("\n1. Explaining Vegas (Match First):")
		if ew.err != nil {
			return ew.err
		}
		if err := writeMarketExplanationText(w, r.MarketExplanation); err != nil {
			return err
		}
	}

	if r.MarketBeating.SampleCount > 0 {
		ew.println("\n2. Beating Vegas (Alpha Gate):")
		if ew.err != nil {
			return ew.err
		}
		if err := writeMarketBeatingText(w, r.MarketBeating); err != nil {
			return err
		}
	}

	ew.println("\nFactor Attribution:")
	if ew.err != nil {
		return ew.err
	}
	if err := writeFactorsTable(w, r.Factors); err != nil {
		return err
	}

	if hasBandTotals(r.SlipBands) {
		ew.println("\nSlip Calibration:")
		if ew.err != nil {
			return ew.err
		}
		if err := writeBandsTable(w, r.SlipBands); err != nil {
			return err
		}
	}
	ew.printf("\nSlip Monotonic: %v\n", r.SlipMonotonic)

	ew.println("\nPrice Bands:")
	ew.println("Legs:")
	if ew.err != nil {
		return ew.err
	}
	if err := writeBandsTable(w, r.PriceBands.LegBands); err != nil {
		return err
	}
	ew.println("Slips:")
	if ew.err != nil {
		return ew.err
	}
	if err := writeBandsTable(w, r.PriceBands.SlipBands); err != nil {
		return err
	}
	if len(r.TicketPrice) > 0 {
		ew.println("\nTicket Price Check (estimate vs. logged wagers):")
		if ew.err != nil {
			return ew.err
		}
		if err := writeTicketPriceTable(w, r.TicketPrice); err != nil {
			return err
		}
	}
	if len(r.SlipFactors) > 0 {
		ew.println("\nSlip Factor Attribution:")
		if ew.err != nil {
			return ew.err
		}
		return writeFactorsTable(w, r.SlipFactors)
	}
	return nil
}

func writeDiffText(w io.Writer, base, cand replay.Report, diff replay.DiffReport) error {
	ew := &errWriter{w: w}
	ew.printf("Comparison: %s -> %s\n", diff.BaselineName, diff.CandidateName)
	writeCoverage(ew, base.Coverage)

	if hasCalibrationData(base.Calibration) || hasCalibrationData(cand.Calibration) {
		ew.println("\nEngine Calibration Comparison:")
		if ew.err != nil {
			return ew.err
		}
		if err := writeEngineComparisonTable(w, []replay.Report{base, cand}); err != nil {
			return err
		}
	}

	ew.println("\nLeg Calibration Diff:")
	if ew.err != nil {
		return ew.err
	}
	if err := writeBandDiffsTable(w, diff.LegBandDiffs); err != nil {
		return err
	}

	if hasBandTotals(base.SlipBands) || hasBandTotals(cand.SlipBands) {
		ew.println("\nSlip Calibration Diff:")
		if ew.err != nil {
			return ew.err
		}
		if err := writeBandDiffsTable(w, diff.SlipBandDiffs); err != nil {
			return err
		}
	}

	ew.println("\nLeg Band Migrations:")
	if ew.err != nil {
		return ew.err
	}
	if err := writeMigrationsTable(w, diff.Migrations); err != nil {
		return err
	}

	ew.printf("\nCandidate Factor Attribution (%s):\n", cand.RubricName)
	if ew.err != nil {
		return ew.err
	}
	if err := writeFactorsTable(w, cand.Factors); err != nil {
		return err
	}
	if len(cand.SlipFactors) > 0 {
		ew.printf("\nCandidate Slip Factor Attribution (%s):\n", cand.RubricName)
		if ew.err != nil {
			return ew.err
		}
		return writeFactorsTable(w, cand.SlipFactors)
	}
	return nil
}

func writeCoverage(ew *errWriter, c replay.DataCoverage) {
	ew.printf(
		"Data Coverage: legs=%d gamelogs=%d injuries=%d nflverse=%d nfelo=%d odds=%d sharp=%d l5_fallback=%d\n",
		c.TotalLegs, c.WithGameLogs, c.WithInjuries, c.WithNFLVerse, c.WithNfelo, c.WithOdds,
		c.WithSharp, c.WithL5Fallback,
	)
}

func hasBandLineMove(bands []replay.BandStats) bool {
	for _, b := range bands {
		if b.LineMoveCount > 0 {
			return true
		}
	}
	return false
}

func formatBandLineMove(b replay.BandStats) string {
	if b.LineMoveCount == 0 {
		return "n/a"
	}
	return fmt.Sprintf("%+.1fpp", b.AvgLineMove*100)
}

func writeBandsTable(w io.Writer, bands []replay.BandStats) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	ew := &errWriter{w: tw}
	showLineMove := hasBandLineMove(bands)
	if showLineMove {
		ew.println("Band\tTotal\tDecided\tW-L-P\tWinRate\tImplied\tLift\tFlatROI\tBrier\tLineMove")
	} else {
		ew.println("Band\tTotal\tDecided\tW-L-P\tWinRate\tImplied\tLift\tFlatROI\tBrier")
	}
	for _, b := range bands {
		if showLineMove {
			ew.printf(
				"%s\t%d\t%d\t%d-%d-%d\t%.3f\t%.3f\t%+.3f\t%+.3f\t%.4f\t%s\n",
				b.Band, b.Total, b.Decided, b.Wins, b.Losses, b.Pushes,
				b.WinRate, b.AvgImpliedProb, b.Lift, b.FlatROI, b.BrierScore, formatBandLineMove(b),
			)
		} else {
			ew.printf(
				"%s\t%d\t%d\t%d-%d-%d\t%.3f\t%.3f\t%+.3f\t%+.3f\t%.4f\n",
				b.Band, b.Total, b.Decided, b.Wins, b.Losses, b.Pushes,
				b.WinRate, b.AvgImpliedProb, b.Lift, b.FlatROI, b.BrierScore,
			)
		}
	}
	if ew.err != nil {
		return ew.err
	}
	return tw.Flush()
}

func writeTicketPriceTable(w io.Writer, gaps []replay.TicketPriceGap) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	ew := &errWriter{w: tw}
	ew.println("SameGameLegs\tSlips\tWagers\tMedianGap")
	for _, g := range gaps {
		ew.printf("%d\t%d\t%d\t%+.1f%%\n", g.SameGameLegs, g.Slips, g.Wagers, g.MedianGapPct)
	}
	if ew.err != nil {
		return ew.err
	}
	return tw.Flush()
}

func writeFactorsTable(w io.Writer, factors []replay.FactorStats) error {
	if len(factors) == 0 {
		_, err := fmt.Fprintln(w, "(none)")
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	ew := &errWriter{w: tw}
	ew.println("Rule\tLabel\tCount\tW-L\tWinRate\tImplied\tLift\tAvgDelta")
	for _, f := range factors {
		ew.printf(
			"%s\t%s\t%d\t%d-%d\t%.3f\t%.3f\t%+.3f\t%+.2f\n",
			f.Rule, f.Label, f.Count, f.Wins, f.Losses,
			f.WinRate, f.AvgImpliedProb, f.Lift, f.AvgDelta,
		)
	}
	if ew.err != nil {
		return ew.err
	}
	return tw.Flush()
}

func writeBandDiffsTable(w io.Writer, diffs []replay.BandDiff) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	ew := &errWriter{w: tw}
	ew.println("Band\tBaseN\tCandN\tWinRateDelta\tLiftDelta\tFlatROIDelta")
	for _, d := range diffs {
		ew.printf(
			"%s\t%d\t%d\t%+.3f\t%+.3f\t%+.3f\n",
			d.Band, d.BaselineDecided, d.CandidateDecided,
			d.WinRateDelta, d.LiftDelta, d.FlatROIDelta,
		)
	}
	if ew.err != nil {
		return ew.err
	}
	return tw.Flush()
}

func writeMigrationsTable(w io.Writer, migrations []replay.MigrationCell) error {
	if len(migrations) == 0 {
		_, err := fmt.Fprintln(w, "(none)")
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	ew := &errWriter{w: tw}
	ew.println("From\tTo\tTotal\tDecided\tW-L\tWinRate")
	for _, m := range migrations {
		ew.printf(
			"%s\t%s\t%d\t%d\t%d-%d\t%.3f\n",
			m.FromBand, m.ToBand, m.Total, m.Decided, m.Wins, m.Losses, m.WinRate,
		)
	}
	if ew.err != nil {
		return ew.err
	}
	return tw.Flush()
}

func writeSuiteText(w io.Writer, suite replay.SuiteReport) error {
	ew := &errWriter{w: w}
	ew.printf("Suite (active: %s)\n", suite.ActiveRubric)
	writeProvenanceText(ew, suite.Provenance)
	if len(suite.Reports) > 1 {
		ew.println("\nEngine Calibration Comparison:")
		if ew.err != nil {
			return ew.err
		}
		if err := writeEngineComparisonTable(w, suite.Reports); err != nil {
			return err
		}
	}
	if ew.err != nil {
		return ew.err
	}
	for i, r := range suite.Reports {
		if i > 0 || len(suite.Reports) > 1 {
			ew.println()
			if ew.err != nil {
				return ew.err
			}
		}
		if err := writeReportText(w, r); err != nil {
			return err
		}
	}
	for _, d := range suite.Diffs {
		ew.println()
		if ew.err != nil {
			return ew.err
		}
		cand := findReportByName(suite.Reports, d.CandidateName)
		base := findReportByName(suite.Reports, d.BaselineName)
		if err := writeDiffText(w, base, cand, d); err != nil {
			return err
		}
	}
	return nil
}

func findReportByName(reports []replay.Report, name string) replay.Report {
	for _, r := range reports {
		if r.RubricName == name {
			return r
		}
	}
	return replay.Report{}
}

func writeReportMarkdown(w io.Writer, r replay.Report) error {
	ew := &errWriter{w: w}
	ew.printf("## Grading Eval: %s\n\n", r.RubricName)
	writeCoverageMarkdown(ew, r.Coverage)
	writeReportSectionsMarkdown(ew, r)
	return ew.err
}

func writeSuiteMarkdown(w io.Writer, suite replay.SuiteReport) error {
	ew := &errWriter{w: w}
	ew.printf("## Grading Eval Suite (active: `%s`)\n\n", suite.ActiveRubric)
	writeProvenanceMarkdown(ew, suite.Provenance)
	writeCoverageMarkdown(ew, suite.Coverage)

	if len(suite.Reports) > 0 {
		ew.printf("\n### Engine Calibration Comparison\n\n")
		writeEngineComparisonMarkdown(ew, suite.Reports)
	}

	for _, r := range suite.Reports {
		ew.printf("\n### Rubric: `%s`\n\n", r.RubricName)
		writeReportSectionsMarkdown(ew, r)
	}

	for _, d := range suite.Diffs {
		ew.printf("\n### Diff: `%s` -> `%s`\n\n", d.BaselineName, d.CandidateName)
		writeDiffSectionsMarkdown(ew, d)
	}
	return ew.err
}

func writeDiffMarkdown(w io.Writer, base, cand replay.Report, diff replay.DiffReport) error {
	ew := &errWriter{w: w}
	ew.printf("## Grading Eval Comparison: `%s` -> `%s`\n\n", diff.BaselineName, diff.CandidateName)
	writeCoverageMarkdown(ew, base.Coverage)
	if hasCalibrationData(base.Calibration) || hasCalibrationData(cand.Calibration) {
		ew.printf("\n#### Engine Calibration Comparison\n\n")
		writeEngineComparisonMarkdown(ew, []replay.Report{base, cand})
	}
	ew.println()
	writeDiffSectionsMarkdown(ew, diff)
	ew.printf("\n### Candidate Factor Attribution (`%s`)\n\n", cand.RubricName)
	writeFactorsMarkdown(ew, cand.Factors)
	if len(cand.SlipFactors) > 0 {
		ew.printf("\n### Candidate Slip Factor Attribution (`%s`)\n\n", cand.RubricName)
		writeFactorsMarkdown(ew, cand.SlipFactors)
	}
	return ew.err
}

func writeCoverageMarkdown(ew *errWriter, c replay.DataCoverage) {
	ew.printf(
		"**Data Coverage:** legs=%d | gamelogs=%d | injuries=%d | nflverse=%d | nfelo=%d | odds=%d | "+
			"sharp=%d | l5_fallback=%d\n",
		c.TotalLegs,
		c.WithGameLogs,
		c.WithInjuries,
		c.WithNFLVerse,
		c.WithNfelo,
		c.WithOdds,
		c.WithSharp,
		c.WithL5Fallback,
	)
}

func writeReportSectionsMarkdown(ew *errWriter, r replay.Report) {
	ew.printf("\n#### Leg Calibration\n\n")
	writeBandsMarkdown(ew, r.LegBands)
	ew.printf(
		"\nMonotonic: `%v` (win=`%v`, lift=`%v`)\n",
		r.LegMonotonic, r.LegMonotonicWin, r.LegMonotonicLift,
	)

	if hasCalibrationData(r.Calibration) {
		ew.printf("\n#### Probability Calibration\n\n")
		writeCalibrationMarkdown(ew, r.Calibration)
	}

	if r.MarketExplanation.SampleCount > 0 {
		ew.printf("\n#### 1. Explaining Vegas (Match First)\n\n")
		writeMarketExplanationMarkdown(ew, r.MarketExplanation)
	}

	if r.MarketBeating.SampleCount > 0 {
		ew.printf("\n#### 2. Beating Vegas (Alpha Gate)\n\n")
		writeMarketBeatingMarkdown(ew, r.MarketBeating)
	}

	if hasBandTotals(r.SlipBands) {
		ew.printf("\n#### Slip Calibration\n\n")
		writeBandsMarkdown(ew, r.SlipBands)
	}
	ew.printf("\nSlip Monotonic: `%v`\n", r.SlipMonotonic)

	ew.printf("\n#### Price Bands\n\n")
	ew.printf("**Legs**\n\n")
	writeBandsMarkdown(ew, r.PriceBands.LegBands)
	ew.printf("\n**Slips**\n\n")
	writeBandsMarkdown(ew, r.PriceBands.SlipBands)

	if len(r.TicketPrice) > 0 {
		ew.printf("\n#### Ticket Price Check\n\n")
		writeTicketPriceMarkdown(ew, r.TicketPrice)
	}

	ew.printf("\n#### Top Factor Attribution\n\n")
	writeFactorsMarkdown(ew, r.Factors)

	if len(r.SlipFactors) > 0 {
		ew.printf("\n#### Slip Factor Attribution\n\n")
		writeFactorsMarkdown(ew, r.SlipFactors)
	}
}

func writeDiffSectionsMarkdown(ew *errWriter, diff replay.DiffReport) {
	ew.printf("#### Leg Calibration Diff\n\n")
	writeBandDiffsMarkdown(ew, diff.LegBandDiffs)

	if hasBandDiffTotals(diff.SlipBandDiffs) {
		ew.printf("\n#### Slip Calibration Diff\n\n")
		writeBandDiffsMarkdown(ew, diff.SlipBandDiffs)
	}

	ew.printf("\n#### Leg Band Migrations\n\n")
	writeMigrationsMarkdown(ew, diff.Migrations)
}

func hasBandTotals(bands []replay.BandStats) bool {
	for _, b := range bands {
		if b.Total > 0 {
			return true
		}
	}
	return false
}

func hasBandDiffTotals(diffs []replay.BandDiff) bool {
	for _, d := range diffs {
		if d.BaselineDecided > 0 || d.CandidateDecided > 0 {
			return true
		}
	}
	return false
}

func writeBandsMarkdown(ew *errWriter, bands []replay.BandStats) {
	showLineMove := hasBandLineMove(bands)
	if showLineMove {
		ew.println("| Band | Total | Decided | W-L-P | Win Rate | Implied | Lift | Flat ROI | Brier | Line Move |")
		ew.println("| --- | ---: | ---: | --- | ---: | ---: | ---: | ---: | ---: | ---: |")
	} else {
		ew.println("| Band | Total | Decided | W-L-P | Win Rate | Implied | Lift | Flat ROI | Brier |")
		ew.println("| --- | ---: | ---: | --- | ---: | ---: | ---: | ---: | ---: |")
	}
	for _, b := range bands {
		if showLineMove {
			ew.printf(
				"| %s | %d | %d | %d-%d-%d | %.3f | %.3f | %+.3f | %+.3f | %.4f | %s |\n",
				b.Band, b.Total, b.Decided, b.Wins, b.Losses, b.Pushes,
				b.WinRate, b.AvgImpliedProb, b.Lift, b.FlatROI, b.BrierScore, formatBandLineMove(b),
			)
		} else {
			ew.printf(
				"| %s | %d | %d | %d-%d-%d | %.3f | %.3f | %+.3f | %+.3f | %.4f |\n",
				b.Band, b.Total, b.Decided, b.Wins, b.Losses, b.Pushes,
				b.WinRate, b.AvgImpliedProb, b.Lift, b.FlatROI, b.BrierScore,
			)
		}
	}
}

func writeTicketPriceMarkdown(ew *errWriter, gaps []replay.TicketPriceGap) {
	ew.println("| Same-Game Legs | Slips | Wagers | Median Gap |")
	ew.println("| ---: | ---: | ---: | ---: |")
	for _, g := range gaps {
		ew.printf("| %d | %d | %d | %+.1f%% |\n", g.SameGameLegs, g.Slips, g.Wagers, g.MedianGapPct)
	}
}

func writeFactorsMarkdown(ew *errWriter, factors []replay.FactorStats) {
	if len(factors) == 0 {
		ew.println("_None_")
		return
	}
	const maxFactors = 15
	limit := min(len(factors), maxFactors)
	ew.println("| Rule | Label | Count | W-L | Win Rate | Implied | Lift | Avg Delta |")
	ew.println("| --- | --- | ---: | --- | ---: | ---: | ---: | ---: |")
	for _, f := range factors[:limit] {
		ew.printf(
			"| `%s` | %s | %d | %d-%d | %.3f | %.3f | %+.3f | %+.2f |\n",
			f.Rule, f.Label, f.Count, f.Wins, f.Losses,
			f.WinRate, f.AvgImpliedProb, f.Lift, f.AvgDelta,
		)
	}
}

func writeBandDiffsMarkdown(ew *errWriter, diffs []replay.BandDiff) {
	ew.println("| Band | Base N | Cand N | Win Rate Delta | Lift Delta | Flat ROI Delta |")
	ew.println("| --- | ---: | ---: | ---: | ---: | ---: |")
	for _, d := range diffs {
		ew.printf(
			"| %s | %d | %d | %+.3f | %+.3f | %+.3f |\n",
			d.Band, d.BaselineDecided, d.CandidateDecided,
			d.WinRateDelta, d.LiftDelta, d.FlatROIDelta,
		)
	}
}

func writeMigrationsMarkdown(ew *errWriter, migrations []replay.MigrationCell) {
	if len(migrations) == 0 {
		ew.println("_None_")
		return
	}
	ew.println("| From | To | Total | Decided | W-L | Win Rate |")
	ew.println("| --- | --- | ---: | ---: | --- | ---: |")
	for _, m := range migrations {
		ew.printf(
			"| %s | %s | %d | %d | %d-%d | %.3f |\n",
			m.FromBand, m.ToBand, m.Total, m.Decided, m.Wins, m.Losses, m.WinRate,
		)
	}
}

func hasCalibrationData(c replay.CalibrationMetrics) bool {
	return len(c.Reliability) > 0 || c.MarketLogLoss > 0 || c.MarketBrier > 0 || c.SGPCount > 0
}

func hasModelCalibration(c replay.CalibrationMetrics) bool {
	return len(c.Reliability) > 0
}

func writeCalibrationText(w io.Writer, c replay.CalibrationMetrics) error {
	ew := &errWriter{w: w}
	if hasModelCalibration(c) {
		ew.printf(
			"  LogLoss=%.4f  Brier=%.4f  ClasswiseECE=%.4f  BinSpread=%d/%d (ok=%v)\n",
			c.LogLoss, c.BrierScore, c.ClasswiseECE, c.PopulatedBins, c.TotalBins, c.BinSpreadOK,
		)
	} else {
		ew.println("  ModelProbabilities: n/a (no calibrated probabilities emitted)")
	}
	if c.MarketLogLoss > 0 || c.MarketBrier > 0 {
		ew.printf("  MarketBaseline: LogLoss=%.4f  Brier=%.4f\n", c.MarketLogLoss, c.MarketBrier)
	}
	if c.SGPCount > 0 {
		ew.printf(
			"  SGP Joint (n=%d): CopulaLogLoss=%.4f  NaiveIndepLogLoss=%.4f\n",
			c.SGPCount, c.SGPLogLoss, c.NaiveIndepLogLoss,
		)
	}
	if ew.err != nil {
		return ew.err
	}
	if len(c.Reliability) == 0 {
		return nil
	}

	ew.println("\nReliability Bins:")
	if ew.err != nil {
		return ew.err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	tew := &errWriter{w: tw}
	tew.println("Bin\tCount\tMeanPred\tEmpiricalHit")
	for _, b := range c.Reliability {
		tew.printf("%.2f-%.2f\t%d\t%.3f\t%.3f\n", b.BinLow, b.BinHigh, b.Count, b.MeanPredProb, b.EmpiricalHit)
	}
	if tew.err != nil {
		return tew.err
	}
	return tw.Flush()
}

func writeMarketExplanationText(w io.Writer, m replay.MarketExplanationMetrics) error {
	ew := &errWriter{w: w}
	ew.printf(
		"  Samples=%d  MAE=%.4f  RMSE=%.4f  KL=%.4f  PearsonR=%.4f  Within5pp=%.1f%%\n",
		m.SampleCount,
		m.MeanAbsError,
		m.RMSE,
		m.MeanKLDivergence,
		m.CorrelationR,
		m.Within5ppRate*100,
	)
	return ew.err
}

func writeMarketBeatingText(w io.Writer, m replay.MarketBeatingMetrics) error {
	ew := &errWriter{w: w}
	gateStatus := "FAIL"
	if m.AlphaGatePassed {
		gateStatus = "PASS"
	}
	ew.printf(
		"  Samples=%d  RawLL=%.4f  BlendedLL=%.4f  MarketLL=%.4f  LogLossSkill=%+.4f  BrierSkill=%+.4f  FlatROI=%+.2f%%  AlphaGate=%s\n",
		m.SampleCount,
		m.RawModelLogLoss,
		m.BlendedLogLoss,
		m.MarketLogLoss,
		m.LogLossSkill,
		m.BrierSkill,
		m.FlatROI*100,
		gateStatus,
	)
	return ew.err
}

func writeEngineComparisonTable(w io.Writer, reports []replay.Report) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	ew := &errWriter{w: tw}
	ew.println(
		"Engine\tLogLoss\tBrier\tClasswiseECE\tBinSpread\t" +
			"MarketLL\tMarketBrier\tSGPLogLoss\tNaiveSGPLL\tSGPCount",
	)
	for _, r := range reports {
		c := r.Calibration
		ll := "-"
		brier := "-"
		ece := "-"
		if hasModelCalibration(c) {
			ll = fmt.Sprintf("%.4f", c.LogLoss)
			brier = fmt.Sprintf("%.4f", c.BrierScore)
			ece = fmt.Sprintf("%.4f", c.ClasswiseECE)
		}
		spread := fmt.Sprintf("%d/%d (%v)", c.PopulatedBins, c.TotalBins, c.BinSpreadOK)
		mktLL := "-"
		mktBrier := "-"
		if c.MarketLogLoss > 0 || c.MarketBrier > 0 {
			mktLL = fmt.Sprintf("%.4f", c.MarketLogLoss)
			mktBrier = fmt.Sprintf("%.4f", c.MarketBrier)
		}
		sgpLL := "-"
		naiveLL := "-"
		if c.SGPCount > 0 {
			sgpLL = fmt.Sprintf("%.4f", c.SGPLogLoss)
			naiveLL = fmt.Sprintf("%.4f", c.NaiveIndepLogLoss)
		}
		ew.printf(
			"%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%d\n",
			r.RubricName, ll, brier, ece, spread, mktLL, mktBrier, sgpLL, naiveLL, c.SGPCount,
		)
	}
	if ew.err != nil {
		return ew.err
	}
	return tw.Flush()
}

func writeCalibrationMarkdown(ew *errWriter, c replay.CalibrationMetrics) {
	ew.println("| Metric | Value |")
	ew.println("| --- | ---: |")
	if hasModelCalibration(c) {
		ew.printf("| Log Loss | %.4f |\n", c.LogLoss)
		ew.printf("| Brier Score | %.4f |\n", c.BrierScore)
		ew.printf("| Classwise ECE | %.4f |\n", c.ClasswiseECE)
		ew.printf("| Bin Spread (>=80%%) | %d/%d (`%v`) |\n", c.PopulatedBins, c.TotalBins, c.BinSpreadOK)
	} else {
		ew.println("| Model Probabilities | _n/a_ |")
	}
	if c.MarketLogLoss > 0 || c.MarketBrier > 0 {
		ew.printf("| Market Log Loss | %.4f |\n", c.MarketLogLoss)
		ew.printf("| Market Brier | %.4f |\n", c.MarketBrier)
	}
	if c.SGPCount > 0 {
		ew.printf("| SGP Joint Log Loss (n=%d) | %.4f |\n", c.SGPCount, c.SGPLogLoss)
		ew.printf("| SGP Naive Indep Log Loss | %.4f |\n", c.NaiveIndepLogLoss)
	}
	if len(c.Reliability) > 0 {
		ew.printf("\n##### Reliability Bins\n\n")
		ew.println("| Bin | Count | Mean Pred | Empirical Hit |")
		ew.println("| --- | ---: | ---: | ---: |")
		for _, b := range c.Reliability {
			ew.printf(
				"| %.2f-%.2f | %d | %.3f | %.3f |\n",
				b.BinLow,
				b.BinHigh,
				b.Count,
				b.MeanPredProb,
				b.EmpiricalHit,
			)
		}
	}
}

func writeMarketExplanationMarkdown(ew *errWriter, m replay.MarketExplanationMetrics) {
	ew.println("| Metric | Value |")
	ew.println("| --- | ---: |")
	ew.printf("| Samples | %d |\n", m.SampleCount)
	ew.printf("| MAE (Raw vs. Market) | %.4f |\n", m.MeanAbsError)
	ew.printf("| RMSE | %.4f |\n", m.RMSE)
	ew.printf("| KL Divergence | %.4f |\n", m.MeanKLDivergence)
	ew.printf("| Pearson r | %.4f |\n", m.CorrelationR)
	ew.printf("| Within 5pp | %.1f%% |\n", m.Within5ppRate*100)
}

func writeMarketBeatingMarkdown(ew *errWriter, m replay.MarketBeatingMetrics) {
	gateStatus := "FAIL"
	if m.AlphaGatePassed {
		gateStatus = "PASS"
	}
	ew.println("| Metric | Value |")
	ew.println("| --- | ---: |")
	ew.printf("| Samples | %d |\n", m.SampleCount)
	ew.printf("| Raw Model Log Loss | %.4f |\n", m.RawModelLogLoss)
	ew.printf("| Blended Log Loss | %.4f |\n", m.BlendedLogLoss)
	ew.printf("| Market Log Loss | %.4f |\n", m.MarketLogLoss)
	ew.printf("| Log Loss Skill | %+.4f |\n", m.LogLossSkill)
	ew.printf("| Brier Skill | %+.4f |\n", m.BrierSkill)
	ew.printf("| Flat ROI | %+.2f%% |\n", m.FlatROI*100)
	ew.printf("| Alpha Gate (n>=250, LL Skill>0, ROI>0) | %s |\n", gateStatus)
}

func writeEngineComparisonMarkdown(ew *errWriter, reports []replay.Report) {
	ew.println(
		"| Engine | Log Loss | Brier | Classwise ECE | Bin Spread | Market LL | Market Brier | SGP LL | Naive SGP LL | SGPs |",
	)
	ew.println("| --- | ---: | ---: | ---: | --- | ---: | ---: | ---: | ---: | ---: |")
	for _, r := range reports {
		c := r.Calibration
		ll := "–"
		brier := "–"
		ece := "–"
		if hasModelCalibration(c) {
			ll = fmt.Sprintf("%.4f", c.LogLoss)
			brier = fmt.Sprintf("%.4f", c.BrierScore)
			ece = fmt.Sprintf("%.4f", c.ClasswiseECE)
		}
		spread := fmt.Sprintf("%d/%d (`%v`)", c.PopulatedBins, c.TotalBins, c.BinSpreadOK)
		mktLL := "–"
		mktBrier := "–"
		if c.MarketLogLoss > 0 || c.MarketBrier > 0 {
			mktLL = fmt.Sprintf("%.4f", c.MarketLogLoss)
			mktBrier = fmt.Sprintf("%.4f", c.MarketBrier)
		}
		sgpLL := "–"
		naiveLL := "–"
		if c.SGPCount > 0 {
			sgpLL = fmt.Sprintf("%.4f", c.SGPLogLoss)
			naiveLL = fmt.Sprintf("%.4f", c.NaiveIndepLogLoss)
		}
		ew.printf(
			"| `%s` | %s | %s | %s | %s | %s | %s | %s | %s | %d |\n",
			r.RubricName, ll, brier, ece, spread, mktLL, mktBrier, sgpLL, naiveLL, c.SGPCount,
		)
	}
}

func formatProvenanceLine(p modelv2.Provenance) string {
	if p.DataSource == "" && p.Samples == 0 && len(p.Weeks) == 0 && len(p.Books) == 0 {
		return ""
	}
	parts := make([]string, 0, 4)
	if p.DataSource != "" {
		parts = append(parts, "source="+p.DataSource)
	}
	parts = append(parts, fmt.Sprintf("samples=%d", p.Samples))
	if len(p.Weeks) > 0 {
		parts = append(parts, "weeks="+strings.Join(p.Weeks, ","))
	}
	if len(p.Books) > 0 {
		parts = append(parts, "books="+strings.Join(p.Books, ","))
	}
	return strings.Join(parts, " | ")
}

func writeProvenanceText(ew *errWriter, p modelv2.Provenance) {
	if line := formatProvenanceLine(p); line != "" {
		ew.printf("Provenance: %s\n", line)
	}
}

func writeProvenanceMarkdown(ew *errWriter, p modelv2.Provenance) {
	if line := formatProvenanceLine(p); line != "" {
		ew.printf("Provenance: `%s`\n\n", line)
	}
}
