// Command eval runs an offline, leak-free calibration, payout-efficiency, and
// construction-linter audit over archived pre-kickoff NFL slates.
//
// Usage:
//
//	go run ./cmd/eval --db ./data/parlay.db --season 2025 --format text
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/eval"
)

// corePolicyMaxLegs is the largest leg count shown under core builds; every
// policy above it lands in the higher-leg group section.
const corePolicyMaxLegs = 3

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "eval: %v\n", err)
		os.Exit(1)
	}
}

type options struct {
	dbPath       string
	season       int
	fromWeek     int
	toWeek       int
	minSamples   int
	format       string
	outPath      string
	printVersion bool
	picksPath    string
	source       string
	picker       string
	pickFormat   string
}

func parseFlags(args []string, stderr io.Writer) (options, error) {
	fs := flag.NewFlagSet("eval", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var opts options
	fs.StringVar(&opts.dbPath, "db", "", "path to SQLite database (opened read-only)")
	fs.IntVar(&opts.season, "season", 0, "filter to season year (0 = all seasons)")
	fs.IntVar(&opts.fromWeek, "from-week", 0, "filter starting week number (0 = unbounded)")
	fs.IntVar(&opts.toWeek, "to-week", 0, "filter ending week number (0 = unbounded)")
	fs.IntVar(
		&opts.minSamples,
		"min-samples",
		eval.DefaultMinPairSamples,
		"minimum pair samples for correlation discovery",
	)
	fs.StringVar(&opts.format, "format", "text", "output format: text, json, or snapshot")
	fs.StringVar(&opts.outPath, "out", "", "write snapshot JSON to path instead of stdout (requires --format snapshot)")
	fs.BoolVar(&opts.printVersion, "print-version", false, "print the eval snapshot version and exit")
	fs.StringVar(
		&opts.picksPath,
		"picks",
		"",
		"path to external picks CSV (runs picks backtest instead of market eval)",
	)
	fs.StringVar(&opts.source, "source", "", "filter picks by source slug (requires --picks)")
	fs.StringVar(&opts.picker, "picker", "", "filter picks by picker name (requires --picks)")
	fs.StringVar(&opts.pickFormat, "pick-format", "", "filter picks by format key (requires --picks)")

	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	opts.picksPath = strings.TrimSpace(opts.picksPath)
	opts.source = strings.TrimSpace(opts.source)
	opts.picker = strings.TrimSpace(opts.picker)
	opts.pickFormat = strings.TrimSpace(opts.pickFormat)
	opts.outPath = strings.TrimSpace(opts.outPath)
	if opts.printVersion {
		return opts, nil
	}
	if strings.TrimSpace(opts.dbPath) == "" {
		return options{}, errors.New("--db is required")
	}
	if opts.picksPath == "" && (opts.source != "" || opts.picker != "" || opts.pickFormat != "") {
		return options{}, errors.New("--source, --picker, and --pick-format require --picks")
	}
	opts.format = strings.ToLower(strings.TrimSpace(opts.format))
	if opts.format != "text" && opts.format != "json" && opts.format != "snapshot" {
		return options{}, fmt.Errorf("invalid --format %q (want text, json, or snapshot)", opts.format)
	}
	if opts.outPath != "" && opts.format != "snapshot" {
		return options{}, errors.New("--out requires --format snapshot")
	}
	if opts.picksPath != "" && opts.format == "snapshot" {
		return options{}, errors.New("--format snapshot cannot be combined with --picks")
	}
	if opts.fromWeek > 0 && opts.toWeek > 0 && opts.fromWeek > opts.toWeek {
		return options{}, fmt.Errorf("--from-week (%d) cannot exceed --to-week (%d)", opts.fromWeek, opts.toWeek)
	}
	if opts.minSamples < 1 {
		return options{}, fmt.Errorf("--min-samples (%d) must be at least 1", opts.minSamples)
	}
	return opts, nil
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	opts, err := parseFlags(args, stderr)
	if err != nil {
		return err
	}
	if opts.printVersion {
		_, err := fmt.Fprintln(stdout, eval.SnapshotVersion)
		return err
	}

	database, err := db.OpenReadOnly(opts.dbPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = database.Close() }()

	store := db.NewStore(database)
	defer func() { _ = store.Close() }()

	if opts.picksPath != "" {
		return runPicksBacktest(ctx, store, opts, stdout)
	}

	slate, err := eval.LoadMarketSlate(ctx, store, eval.Filter{
		Season:   opts.season,
		FromWeek: opts.fromWeek,
		ToWeek:   opts.toWeek,
	})
	if err != nil {
		return fmt.Errorf("load market slate: %w", err)
	}

	report := eval.EvaluateSlateWithOptions(slate, eval.Options{
		MinPairSamples: opts.minSamples,
	})
	if opts.format == "snapshot" {
		return writeSnapshot(opts, eval.SnapshotPayload{
			Version:    eval.SnapshotVersion,
			ComputedAt: time.Now().UTC(),
			Report:     report,
		}, stdout)
	}
	if opts.format == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			return fmt.Errorf("encode json report: %w", err)
		}
		return nil
	}

	return writeTextReport(stdout, report)
}

func writeSnapshot(opts options, payload eval.SnapshotPayload, stdout io.Writer) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode snapshot payload: %w", err)
	}
	if opts.outPath == "" {
		if _, err := stdout.Write(append(data, '\n')); err != nil {
			return fmt.Errorf("write snapshot payload: %w", err)
		}
		return nil
	}
	if err := os.WriteFile(opts.outPath, data, 0o600); err != nil {
		return fmt.Errorf("write snapshot file: %w", err)
	}
	return nil
}

func writeTextReport(w io.Writer, report eval.Report) error {
	writeCoverage(w, report.Coverage)
	writeCalibration(w, report.OverallCalibration, report.FamilyCalibrations)
	writePriceTagEfficiency(w, report.PriceTagEfficiency)
	writePromisingSummary(w, report.Promising)
	writeLinterCorrelations(w, report.LinterCorrelations)
	writePairDiscovery(w, report.PairDiscovery)
	writePolicyBacktests(w, report.PolicyBacktests)
	writeCutBands(w, report.CutBands)
	writeTicketCalibration(w, report.TicketCalibration)
	return nil
}

func writeCoverage(w io.Writer, cov eval.DataCoverage) {
	_, _ = fmt.Fprintln(w, "DATA COVERAGE")
	_, _ = fmt.Fprintf(w, "  Games: %d total, %d final, %d with pre-kickoff odds, %d with boxscore\n",
		cov.TotalGames, cov.FinalGames, cov.GamesWithPreKickoffOdds, cov.GamesWithBoxscore)
	_, _ = fmt.Fprintf(
		w,
		"  Legs:  %d raw odds rows, %d canonical, %d settled (won=%d lost=%d push=%d void=%d pending=%d needs_grading=%d)\n",
		cov.RawOddsRows,
		cov.CanonicalLegs,
		cov.SettledLegs,
		cov.WonLegs,
		cov.LostLegs,
		cov.PushLegs,
		cov.VoidLegs,
		cov.PendingLegs,
		cov.NeedsGradingLegs,
	)
	if len(cov.SettledByMarket) > 0 {
		markets := make([]string, 0, len(cov.SettledByMarket))
		for m := range cov.SettledByMarket {
			markets = append(markets, m)
		}
		slices.Sort(markets)
		parts := make([]string, 0, len(markets))
		for _, m := range markets {
			parts = append(parts, fmt.Sprintf("%s=%d", m, cov.SettledByMarket[m]))
		}
		_, _ = fmt.Fprintf(w, "  Settled by market: %s\n", strings.Join(parts, ", "))
	}
	_, _ = fmt.Fprintln(w)
}

func writeCalibration(w io.Writer, overall eval.CalibrationSummary, families []eval.FamilyCalibration) {
	_, _ = fmt.Fprintln(w, "HIT-CHANCE CALIBRATION (OVERALL)")
	_, _ = fmt.Fprintf(w, "  N=%d  Expected=%.1f%%  Actual=%.1f%%  Error=%+.1f%%  Brier=%.4f\n",
		overall.N, overall.ExpectedHitPct, overall.ActualHitPct, overall.CalibrationErrorPct, overall.BrierScore)

	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "  Band\tN\tExpected\tActual\tError\tBrier")
	for _, b := range overall.Bands {
		_, _ = fmt.Fprintf(tw, "  %s\t%d\t%.1f%%\t%.1f%%\t%+.1f%%\t%.4f\n",
			b.Label, b.N, b.ExpectedHitPct, b.ActualHitPct, b.CalibrationErrorPct, b.BrierScore)
	}
	_ = tw.Flush()
	_, _ = fmt.Fprintln(w)

	_, _ = fmt.Fprintln(w, "HIT-CHANCE CALIBRATION (DECILES)")
	tw = tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "  Decile\tN\tExpected\tActual\tError\tBrier")
	for _, d := range overall.Deciles {
		_, _ = fmt.Fprintf(tw, "  %s\t%d\t%.1f%%\t%.1f%%\t%+.1f%%\t%.4f\n",
			d.Label, d.N, d.ExpectedHitPct, d.ActualHitPct, d.CalibrationErrorPct, d.BrierScore)
	}
	_ = tw.Flush()
	_, _ = fmt.Fprintln(w)

	_, _ = fmt.Fprintln(w, "CALIBRATION BY MARKET FAMILY")
	tw = tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "  Family\tN\tExpected\tActual\tError\tBrier")
	for _, fam := range families {
		s := fam.Summary
		_, _ = fmt.Fprintf(tw, "  %s\t%d\t%.1f%%\t%.1f%%\t%+.1f%%\t%.4f\n",
			fam.Family, s.N, s.ExpectedHitPct, s.ActualHitPct, s.CalibrationErrorPct, s.BrierScore)
	}
	_ = tw.Flush()
	_, _ = fmt.Fprintln(w)
}

func writePriceTagEfficiency(w io.Writer, rows []eval.PriceTagEfficiencyRow) {
	_, _ = fmt.Fprintln(w, "PRICE TAG PAYOUT EFFICIENCY")
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "  Tag\tDecided\tWon\tLost\tHit%\tAvgHold%\tAvgOdds\tUnitsP/L\tROI%")
	for _, r := range rows {
		holdStr := "-"
		if r.HoldSamples > 0 {
			holdStr = fmt.Sprintf("%.2f%%", r.AvgHoldPct)
		}
		oddsStr := "-"
		if r.AvgOdds != 0 {
			oddsStr = fmt.Sprintf("%+d", r.AvgOdds)
		}
		_, _ = fmt.Fprintf(tw, "  %s\t%d\t%d\t%d\t%.1f%%\t%s\t%s\t%+.2f\t%+.1f%%\n",
			r.Tag, r.DecidedLegs, r.WonLegs, r.LostLegs, r.HitPct, holdStr, oddsStr, r.UnitsPL, r.ROIPct)
	}
	_ = tw.Flush()
	_, _ = fmt.Fprintln(w)
}

func writePromisingSummary(w io.Writer, summary eval.PromisingSummary) {
	if len(summary.Tiers) == 0 && len(summary.Stories) == 0 && len(summary.Cues) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "PROMISING PICKS (min_samples=%d, min_games=%d, consensus>=2 books)\n",
		summary.MinSamples, summary.MinGames)
	writePromisingBucketGroup(w, "Tiers", summary.Tiers)
	writePromisingBucketGroup(w, "Stories", summary.Stories)
	writePromisingBucketGroup(w, "Cues", summary.Cues)
	_, _ = fmt.Fprintln(w)
}

func writePromisingBucketGroup(w io.Writer, heading string, rows []eval.PromisingBucketRow) {
	if len(rows) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "  %s:\n", heading)
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "    Bucket\tN\tGames\tLegs/G\tExp%\tAct%\tEdge%\t95% CI\tROI%")
	for _, r := range rows {
		ci := "too few"
		if r.Enough {
			ci = fmt.Sprintf("[%+.1f%%, %+.1f%%]", r.HitEdgeLowPct, r.HitEdgeHighPct)
		}
		_, _ = fmt.Fprintf(tw, "    %s\t%d\t%d\t%.1f\t%.1f%%\t%.1f%%\t%+.1f%%\t%s\t%+.1f%%\n",
			r.Label, r.N, r.Games, r.LegsPerGame,
			r.ExpectedHitPct, r.ActualHitPct, r.HitEdgePct, ci, r.ROIPct)
	}
	_ = tw.Flush()
}

func writeLinterCorrelations(w io.Writer, rows []eval.LinterCorrelationRow) {
	_, _ = fmt.Fprintln(w, "LINTER CORRELATIONS (2-LEG SAME-GAME PAIRS)")
	if len(rows) == 0 {
		_, _ = fmt.Fprintln(w, "  (none)")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "  Code\tSeverity\tPairs\tJointHits\tEmpJoint%\tExpJoint%\tLift%")
	for _, r := range rows {
		_, _ = fmt.Fprintf(tw, "  %s\t%s\t%d\t%d\t%.1f%%\t%.1f%%\t%+.1f%%\n",
			r.Code, r.Severity, r.Pairs, r.JointHits, r.EmpiricalJointPct, r.ExpectedJointPct, r.LiftPct)
	}
	_ = tw.Flush()
	_, _ = fmt.Fprintln(w)
}

func writePairDiscovery(w io.Writer, summary eval.PairDiscoverySummary) {
	_, _ = fmt.Fprintf(w, "PAIR CORRELATION DISCOVERY (min_samples=%d, min_games=%d, evaluated=%d archetypes)\n",
		summary.MinSamples, summary.MinGames, summary.EvaluatedArchetypes)
	writePairDiscoveryGroup(w, "Candidate Red Conflicts", summary.RedCandidates())
	writePairDiscoveryGroup(w, "Candidate Green Stacks", summary.GreenCandidates())
	_, _ = fmt.Fprintln(w)
}

func writePolicyBacktests(w io.Writer, rows []eval.PolicyBacktestRow) {
	_, _ = fmt.Fprintln(w, "POLICY BACKTESTING (WEEKLY CLOSING ODDS)")
	if len(rows) == 0 {
		_, _ = fmt.Fprintln(w, "  (none)")
		return
	}
	small, large := partitionPolicyBacktests(rows)
	writePolicyBacktestGroup(w, "2-3 LEG POLICIES", small)
	writePolicyBacktestGroup(w, "4-6 LEG GROUP POLICIES", large)
}

// partitionPolicyBacktests splits rows into core 2-3 leg builds and the
// higher-leg group constructions so readers compare like with like.
func partitionPolicyBacktests(rows []eval.PolicyBacktestRow) (small, large []eval.PolicyBacktestRow) {
	for _, r := range rows {
		if r.LegCount <= corePolicyMaxLegs {
			small = append(small, r)
			continue
		}
		large = append(large, r)
	}
	return small, large
}

func writePolicyBacktestGroup(w io.Writer, heading string, rows []eval.PolicyBacktestRow) {
	_, _ = fmt.Fprintf(w, "  %s\n", heading)
	if len(rows) == 0 {
		_, _ = fmt.Fprintln(w, "    (none)")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "    Policy\tLegs\tSlips\tWon\tLost\tHit%\tAvgPayout\tAvgHold%\tUnitsP/L\tROI%")
	for _, r := range rows {
		payoutStr := "-"
		if r.Slips > 0 {
			payoutStr = fmt.Sprintf("%.2fx", r.AvgPayoutDecimal)
		}
		holdStr := "-"
		if r.HoldSamples > 0 {
			holdStr = fmt.Sprintf("%.2f%%", r.AvgTicketHoldPct)
		}
		_, _ = fmt.Fprintf(tw, "    %s\t%d\t%d\t%d\t%d\t%.1f%%\t%s\t%s\t%+.2f\t%+.1f%%\n",
			r.Label, r.LegCount, r.Slips, r.WonSlips, r.LostSlips, r.HitPct, payoutStr, holdStr, r.UnitsPL, r.ROIPct)
	}
	_ = tw.Flush()
	_, _ = fmt.Fprintln(w)
}

func writeCutBands(w io.Writer, summary eval.CutBandSummary) {
	_, _ = fmt.Fprintf(w, "BOOK CUT BANDS (SYNTHETIC 2-6 LEG SLIPS: weeks=%d, games=%d, slips=%d)\n",
		summary.WeeksEvaluated, summary.UniqueGames, summary.SampledSlips)
	if len(summary.Rows) == 0 {
		_, _ = fmt.Fprintln(w, "  (none)")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "  Cut band\tSlips\tWon\tLost\tHit%\tAvgPayout\tAvgHold%\tUnitsP/L\tROI%")
	for _, r := range summary.Rows {
		payoutStr := "-"
		if r.Slips > 0 {
			payoutStr = fmt.Sprintf("%.2fx", r.AvgPayoutDecimal)
		}
		holdStr := "-"
		if r.HoldSamples > 0 {
			holdStr = fmt.Sprintf("%.2f%%", r.AvgCutPct)
		}
		_, _ = fmt.Fprintf(tw, "  %s\t%d\t%d\t%d\t%.1f%%\t%s\t%s\t%+.2f\t%+.1f%%\n",
			r.Band, r.Slips, r.WonSlips, r.LostSlips, r.HitPct, payoutStr, holdStr, r.UnitsPL, r.ROIPct)
	}
	_ = tw.Flush()
	_, _ = fmt.Fprintln(w)
}

func writeTicketCalibration(w io.Writer, cal eval.TicketCalibration) {
	_, _ = fmt.Fprintf(w, "TICKET CALIBRATION (weeks=%d)\n", cal.WeeksEvaluated)
	if len(cal.Rows) == 0 {
		_, _ = fmt.Fprintln(w, "  (none)")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	_, _ = fmt.Fprintln(
		tw,
		"  Ticket\tSameTickets\tSameGames\tSameWon\tSameExp%\tSameAct%\tSameGap%\tSame95CI\tCrossTickets\tCrossGames\tCrossWon\tCrossExp%\tCrossAct%\tCrossGap%\tCross95CI\tExcess%\tExcess95CI",
	)
	for _, r := range cal.Rows {
		sameCI := ticketGapCI(r.Same)
		crossCI := ticketGapCI(r.Cross)
		excess, excessCI := "too few", "too few"
		if r.Enough {
			excess = fmt.Sprintf("%+.1f%%", r.ExcessPct)
			excessCI = fmt.Sprintf("[%+.1f%%, %+.1f%%]", r.ExcessLow, r.ExcessHigh)
		}
		_, _ = fmt.Fprintf(
			tw,
			"  %s/%s\t%d\t%d\t%d\t%.1f%%\t%.1f%%\t%+.1f%%\t%s\t%d\t%d\t%d\t%.1f%%\t%.1f%%\t%+.1f%%\t%s\t%s\t%s\n",
			r.Lean, r.Size,
			r.Same.Tickets, r.Same.Games, r.Same.Won,
			r.Same.ExpectedPct, r.Same.ActualPct, r.Same.GapPct, sameCI,
			r.Cross.Tickets, r.Cross.Games, r.Cross.Won,
			r.Cross.ExpectedPct, r.Cross.ActualPct, r.Cross.GapPct, crossCI,
			excess, excessCI,
		)
	}
	_ = tw.Flush()
	_, _ = fmt.Fprintln(w)

	if len(cal.Buckets) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, "TICKET CALIBRATION CHANCE BUCKETS")
	tw = tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "  Lean\tScope\tBucket\tTickets\tGames\tWon\tExpected%\tActual%\tGap%\t95% CI")
	for _, b := range cal.Buckets {
		_, _ = fmt.Fprintf(
			tw,
			"  %s\t%s\t%s\t%d\t%d\t%d\t%.1f%%\t%.1f%%\t%+.1f%%\t%s\n",
			b.Lean, b.Scope, b.Label,
			b.Gap.Tickets, b.Gap.Games, b.Gap.Won,
			b.Gap.ExpectedPct, b.Gap.ActualPct, b.Gap.GapPct, ticketGapCI(b.Gap),
		)
	}
	_ = tw.Flush()
	_, _ = fmt.Fprintln(w)
}

func ticketGapCI(g eval.TicketGap) string {
	if !g.Enough {
		return "too few"
	}
	return fmt.Sprintf("[%+.1f%%, %+.1f%%]", g.LowPct, g.HighPct)
}

func writePairDiscoveryGroup(w io.Writer, label string, rows []eval.PairEstimate) {
	_, _ = fmt.Fprintf(w, "  %s:\n", label)
	if len(rows) == 0 {
		_, _ = fmt.Fprintln(w, "    (none)")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	_, _ = fmt.Fprintln(
		tw,
		"    Archetype\tRel\tPairs\tGames\tJointHits\tEmpJoint%\tExpJoint%\tLift%\tShrunkLift%\t95% CI\tLinter",
	)
	for _, r := range rows {
		linterStatus := "UNCOVERED"
		if len(r.CoveredCodes) > 0 {
			linterStatus = fmt.Sprintf("covered (%s)", strings.Join(r.CoveredCodes, ","))
		}
		_, _ = fmt.Fprintf(tw, "    %s\t%s\t%d\t%d\t%d\t%.1f%%\t%.1f%%\t%+.1f%%\t%+.1f%%\t[%+.1f%%, %+.1f%%]\t%s\n",
			r.Archetype, r.Relationship, r.Pairs, r.Games, r.JointHits, r.EmpiricalJointPct, r.ExpectedJointPct,
			r.LiftPct, r.ShrunkLiftPct, r.LiftCILowPct, r.LiftCIHighPct, linterStatus)
	}
	_ = tw.Flush()
}
