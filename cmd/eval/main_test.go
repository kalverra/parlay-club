package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/eval"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
)

func buildFixtureDB(t *testing.T) string {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "eval-fixture.db")
	database, err := db.Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = database.Close() }()

	ctx := t.Context()
	require.NoError(t, db.Migrate(ctx, database))

	store := db.NewStore(database)
	defer func() { _ = store.Close() }()

	week1, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)

	kickoff := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	homeScore := 27
	awayScore := 20
	oddsEventID := "evt-1"
	_, err = store.UpsertGame(ctx, db.Game{
		ID:          "g1",
		WeekID:      week1.ID,
		HomeTeam:    "BUF",
		AwayTeam:    "MIA",
		HomeName:    "Buffalo Bills",
		AwayName:    "Miami Dolphins",
		Kickoff:     kickoff,
		Status:      db.GameFinal,
		HomeScore:   &homeScore,
		AwayScore:   &awayScore,
		OddsEventID: &oddsEventID,
	})
	require.NoError(t, err)

	oddsPayload := []byte(`[{
		"id": "evt-1",
		"commence_time": "2025-09-07T17:00:00Z",
		"home_team": "Buffalo Bills",
		"away_team": "Miami Dolphins",
		"bookmakers": [
			{
				"key": "draftkings",
				"title": "DraftKings",
				"markets": [
					{
						"key": "spreads",
						"outcomes": [
							{"name": "Buffalo Bills", "price": -110, "point": -6.5},
							{"name": "Miami Dolphins", "price": -110, "point": 6.5}
						]
					},
					{
						"key": "totals",
						"outcomes": [
							{"name": "Over", "price": -110, "point": 46.5},
							{"name": "Under", "price": -110, "point": 46.5}
						]
					}
				]
			},
			{
				"key": "fanduel",
				"title": "FanDuel",
				"markets": [
					{
						"key": "spreads",
						"outcomes": [
							{"name": "Buffalo Bills", "price": -108, "point": -6.5},
							{"name": "Miami Dolphins", "price": -112, "point": 6.5}
						]
					},
					{
						"key": "totals",
						"outcomes": [
							{"name": "Over", "price": -112, "point": 46.5},
							{"name": "Under", "price": -108, "point": 46.5}
						]
					}
				]
			},
			{
				"key": "betmgm",
				"title": "BetMGM",
				"markets": [
					{
						"key": "spreads",
						"outcomes": [
							{"name": "Buffalo Bills", "price": -110, "point": -6.5},
							{"name": "Miami Dolphins", "price": -110, "point": 6.5}
						]
					},
					{
						"key": "totals",
						"outcomes": [
							{"name": "Over", "price": -110, "point": 46.5},
							{"name": "Under", "price": -110, "point": 46.5}
						]
					}
				]
			}
		]
	}]`)

	require.NoError(t, store.SaveAPIResponse(ctx, archive.Record{
		Source:    "odds",
		Key:       db.ArchiveOddsLinesKey,
		Method:    "GET",
		URL:       "https://example.test/odds/lines",
		Status:    200,
		FetchedAt: kickoff.Add(-2 * time.Hour),
		Body:      oddsPayload,
	}))

	return dbPath
}

func TestRunTextAndJSONReports(t *testing.T) {
	t.Parallel()
	dbPath := buildFixtureDB(t)

	var textOut, errOut bytes.Buffer
	err := run(
		t.Context(),
		[]string{"--db", dbPath, "--season", "2025", "--from-week", "1", "--to-week", "1", "--format", "text"},
		&textOut,
		&errOut,
	)
	require.NoError(t, err)

	text := textOut.String()
	assert.Contains(t, text, "DATA COVERAGE")
	assert.Contains(t, text, "1 total, 1 final, 1 with pre-kickoff odds")
	assert.Contains(t, text, "HIT-CHANCE CALIBRATION (OVERALL)")
	assert.Contains(t, text, "HIT-CHANCE CALIBRATION (DECILES)")
	assert.Contains(t, text, "CALIBRATION BY MARKET FAMILY")
	assert.Contains(t, text, "PRICE TAG PAYOUT EFFICIENCY")
	assert.Contains(t, text, "LINTER CORRELATIONS (2-LEG SAME-GAME PAIRS)")
	assert.Contains(t, text, "fav_spread_under")
	assert.Contains(t, text, "PAIR CORRELATION DISCOVERY")
	assert.Contains(t, text, "POLICY BACKTESTING (WEEKLY CLOSING ODDS)")
	assert.Contains(t, text, "2-3 LEG POLICIES")
	assert.Contains(t, text, "4-6 LEG GROUP POLICIES")
	assert.Contains(t, text, "Red-conflict 2-leg")
	assert.Contains(t, text, "4-leg Safe (Good Price)")
	assert.Contains(t, text, "5-leg Green-stack Hybrid")
	assert.Contains(t, text, "BOOK CUT BANDS (SYNTHETIC 2-6 LEG SLIPS:")
	assert.Contains(t, text, "under $10")
	assert.Contains(t, text, "TICKET CALIBRATION (weeks=")
	assert.Greater(t, strings.Index(text, "TICKET CALIBRATION"), strings.Index(text, "BOOK CUT BANDS"))

	// Core <-> higher-leg boundary: the 4-leg Chalk Bloat policy sits with the
	// 4-6 leg group, not with the 2-3 leg builds.
	smallIdx := strings.Index(text, "2-3 LEG POLICIES")
	largeIdx := strings.Index(text, "4-6 LEG GROUP POLICIES")
	require.Positive(t, smallIdx)
	require.Greater(t, largeIdx, smallIdx)
	assert.Less(t, strings.Index(text, "Red-conflict 2-leg"), largeIdx)
	assert.Greater(t, strings.Index(text, "Chalk Bloat (Rip Off)"), largeIdx)
	assert.Greater(t, strings.Index(text, "4-leg Safe (Good Price)"), largeIdx)

	var jsonOut bytes.Buffer
	errOut.Reset()
	err = run(t.Context(), []string{"--db", dbPath, "--min-samples", "1", "--format", "json"}, &jsonOut, &errOut)
	require.NoError(t, err)

	var report eval.Report
	require.NoError(t, json.Unmarshal(jsonOut.Bytes(), &report))
	assert.Equal(t, 1, report.Coverage.FinalGames)
	assert.Equal(t, 4, report.Coverage.SettledLegs)
	assert.Equal(t, 4, report.OverallCalibration.N)
	assert.NotEmpty(t, report.PriceTagEfficiency)
	assert.Equal(t, 1, report.PairDiscovery.MinSamples)
	assert.Equal(t, eval.DefaultMinPairGames, report.PairDiscovery.MinGames)
	assert.Positive(t, report.PairDiscovery.SeenArchetypes)
	assert.Zero(t, report.PairDiscovery.EvaluatedArchetypes)
	assert.Len(t, report.PolicyBacktests, 17)
	wantPolicies := []string{
		"2leg_safe", "3leg_balanced", "3leg_longshot", "cross_game_2leg", "green_stack", "red_conflict",
		"low_hold_game_lines", "high_hold_props", "chalk_bloat", "4leg_safe", "5leg_safe", "6leg_safe",
		"5leg_balanced", "5leg_longshot", "5leg_low_hold_game_lines", "5leg_high_hold_props", "5leg_green_hybrid",
	}
	gotPolicies := make([]string, 0, len(report.PolicyBacktests))
	for _, row := range report.PolicyBacktests {
		gotPolicies = append(gotPolicies, row.Policy)
	}
	assert.Equal(t, wantPolicies, gotPolicies)
	assert.Len(t, report.CutBands.Rows, 4)
	assert.Equal(t, "under $10", report.CutBands.Rows[0].Band)
	assert.Equal(t, 1, report.TicketCalibration.WeeksEvaluated)
	assert.Len(t, report.TicketCalibration.Rows, 6)
	assert.Len(t, report.TicketCalibration.Buckets, 30)
	var codes []string
	for _, row := range report.LinterCorrelations {
		codes = append(codes, row.Code)
	}
	assert.Contains(t, codes, "fav_spread_under")

	var filteredOut bytes.Buffer
	errOut.Reset()
	err = run(t.Context(), []string{"--db", dbPath, "--season", "2024", "--format", "json"}, &filteredOut, &errOut)
	require.NoError(t, err)
	var filteredReport eval.Report
	require.NoError(t, json.Unmarshal(filteredOut.Bytes(), &filteredReport))
	assert.Equal(t, 0, filteredReport.Coverage.TotalGames)
}

func TestRunPrintVersion(t *testing.T) {
	t.Parallel()

	var out, errOut bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"--print-version"}, &out, &errOut))
	assert.Equal(t, eval.SnapshotVersion, strings.TrimSpace(out.String()))
	assert.Empty(t, errOut.String())
}

func TestRunSnapshotRoundTrip(t *testing.T) {
	t.Parallel()
	dbPath := buildFixtureDB(t)

	outPath := filepath.Join(t.TempDir(), "market-eval.json")
	var out, errOut bytes.Buffer
	err := run(
		t.Context(),
		[]string{"--db", dbPath, "--min-samples", "1", "--format", "snapshot", "--out", outPath},
		&out,
		&errOut,
	)
	require.NoError(t, err)
	assert.Empty(t, out.String())

	data, err := os.ReadFile(outPath) //nolint:gosec // test fixture written into t.TempDir
	require.NoError(t, err)
	assert.NotContains(t, string(data), "\n", "snapshot JSON should be compact")

	var payload eval.SnapshotPayload
	require.NoError(t, json.Unmarshal(data, &payload))
	assert.Equal(t, eval.SnapshotVersion, payload.Version)
	assert.WithinDuration(t, time.Now(), payload.ComputedAt, time.Minute)
	assert.Equal(t, time.UTC, payload.ComputedAt.Location())
	assert.Equal(t, 1, payload.Report.Coverage.FinalGames)
	assert.Equal(t, 4, payload.Report.Coverage.SettledLegs)

	source := eval.NewFileReportSource(outPath)
	snap, key, unchanged, err := source.Load(t.Context(), "")
	require.NoError(t, err)
	assert.False(t, unchanged)
	assert.NotEmpty(t, key)
	require.NotNil(t, snap)
	assert.Equal(t, eval.SnapshotVersion, snap.Version)
	assert.Equal(t, payload.ComputedAt, snap.ComputedAt)
	assert.Equal(t, payload.Report.Coverage, snap.Report.Coverage)
	assert.Equal(t, payload.Report.PolicyBacktests, snap.Report.PolicyBacktests)

	unchangedSnap, unchangedKey, unchanged, err := source.Load(t.Context(), key)
	require.NoError(t, err)
	assert.True(t, unchanged)
	assert.Nil(t, unchangedSnap)
	assert.Equal(t, key, unchangedKey)

	var stdoutBuf, stdoutErr bytes.Buffer
	err = run(
		t.Context(),
		[]string{"--db", dbPath, "--min-samples", "1", "--format", "snapshot"},
		&stdoutBuf,
		&stdoutErr,
	)
	require.NoError(t, err)
	var stdoutPayload eval.SnapshotPayload
	require.NoError(t, json.Unmarshal(stdoutBuf.Bytes(), &stdoutPayload))
	assert.Equal(t, eval.SnapshotVersion, stdoutPayload.Version)
	assert.Equal(t, 1, stdoutPayload.Report.Coverage.FinalGames)
}

func TestWritePairDiscovery(t *testing.T) {
	t.Parallel()

	summary := eval.PairDiscoverySummary{
		MinSamples:          30,
		MinGames:            20,
		EvaluatedArchetypes: 1,
		Estimates: []eval.PairEstimate{{
			Archetype:         "rec_yds_over+rec_over_same_player",
			Relationship:      "same_player",
			Pairs:             42,
			Games:             25,
			JointHits:         20,
			EmpiricalJointPct: 47.6,
			ExpectedJointPct:  30.1,
			LiftPct:           17.5,
			ShrunkLiftPct:     13.2,
			LiftCILowPct:      4.1,
			LiftCIHighPct:     22.3,
			CoveredCodes:      []string{"pass_catch_stack"},
		}},
	}

	var buf bytes.Buffer
	writePairDiscovery(&buf, summary)
	out := buf.String()
	assert.Contains(t, out, "min_samples=30, min_games=20, evaluated=1 archetypes")
	assert.Contains(t, out, "Games")
	assert.Contains(t, out, "ShrunkLift%")
	assert.Contains(t, out, "rec_yds_over+rec_over_same_player")
	assert.Contains(t, out, "+13.2%")
	assert.Contains(t, out, "[+4.1%, +22.3%]")
	assert.Contains(t, out, "covered (pass_catch_stack)")
}

func TestWriteTicketCalibration(t *testing.T) {
	t.Parallel()

	cal := eval.TicketCalibration{
		WeeksEvaluated: 7,
		Rows: []eval.TicketCalibrationRow{
			{
				Lean: "over",
				Size: "2-3",
				Same: eval.TicketGap{
					Tickets: 120, Games: 30, Won: 40, ExpectedPct: 30, ActualPct: 33.3, GapPct: 3.3,
					LowPct: 0.5, HighPct: 6.1, Enough: true,
				},
				Cross: eval.TicketGap{
					Tickets: 240, Games: 30, Won: 72, ExpectedPct: 30, ActualPct: 30, GapPct: 0,
					LowPct: -1.5, HighPct: 1.5, Enough: true,
				},
				ExcessPct: 3.3, ExcessLow: 1, ExcessHigh: 5.6, Enough: true,
			},
			{
				Lean: "under",
				Size: "4-6",
				Same: eval.TicketGap{Tickets: 5, Games: 2, Won: 1},
			},
		},
		Buckets: []eval.TicketChanceBucket{{
			Lean: "over", Scope: "same", Label: "0–5%",
			Gap: eval.TicketGap{
				Tickets: 50, Games: 25, Won: 2, ExpectedPct: 2.5, ActualPct: 4, GapPct: 1.5,
				LowPct: -1, HighPct: 4, Enough: true,
			},
		}},
	}

	var buf bytes.Buffer
	writeTicketCalibration(&buf, cal)
	out := buf.String()
	assert.Contains(t, out, "TICKET CALIBRATION (weeks=7)")
	assert.Contains(t, out, "SameTickets")
	assert.Contains(t, out, "Excess95CI")
	assert.Contains(t, out, "over/2-3")
	assert.Contains(t, out, "+3.3%")
	assert.Contains(t, out, "[+1.0%, +5.6%]")
	assert.Contains(t, out, "under/4-6")
	assert.Contains(t, out, "too few")
	assert.Contains(t, out, "TICKET CALIBRATION CHANCE BUCKETS")
	assert.Contains(t, out, "0–5%")
	assert.Contains(t, out, "[-1.0%, +4.0%]")
}

func TestPartitionPolicyBacktests(t *testing.T) {
	t.Parallel()

	rows := []eval.PolicyBacktestRow{
		{Policy: "2leg_safe", Label: "2-leg Safe", LegCount: 2},
		{Policy: "3leg_balanced", Label: "3-leg Balanced", LegCount: 3},
		{Policy: "chalk_bloat", Label: "Chalk Bloat", LegCount: 4},
		{Policy: "6leg_safe", Label: "6-leg Safe", LegCount: 6},
	}

	small, large := partitionPolicyBacktests(rows)
	require.Len(t, small, 2)
	require.Len(t, large, 2)
	assert.Equal(t, []string{"2leg_safe", "3leg_balanced"}, []string{small[0].Policy, small[1].Policy})
	assert.Equal(t, []string{"chalk_bloat", "6leg_safe"}, []string{large[0].Policy, large[1].Policy})

	var buf bytes.Buffer
	writePolicyBacktests(&buf, rows)
	out := buf.String()
	assert.Contains(t, out, "2-3 LEG POLICIES")
	assert.Contains(t, out, "4-6 LEG GROUP POLICIES")
	assert.Less(t, strings.Index(out, "2-leg Safe"), strings.Index(out, "4-6 LEG GROUP POLICIES"))
	assert.Greater(t, strings.Index(out, "Chalk Bloat"), strings.Index(out, "4-6 LEG GROUP POLICIES"))

	// A group with no rows still gets a heading and an explicit "(none)".
	buf.Reset()
	writePolicyBacktests(&buf, rows[:2])
	assert.Contains(t, buf.String(), "4-6 LEG GROUP POLICIES")
	assert.Contains(t, buf.String(), "(none)")
}

func TestWritePolicyBacktestsPrintsZeroSlipGoodPriceRows(t *testing.T) {
	t.Parallel()

	rows := []eval.PolicyBacktestRow{
		{Policy: "2leg_safe", Label: "2-leg Safe (Good Price)", LegCount: 2},
		{Policy: "5leg_safe", Label: "5-leg Safe (Good Price)", LegCount: 5},
	}

	var buf bytes.Buffer
	writePolicyBacktests(&buf, rows)
	out := buf.String()
	assert.Regexp(t, `2-leg Safe \(Good Price\)\s+2\s+0\b`, out)
	assert.Regexp(t, `5-leg Safe \(Good Price\)\s+5\s+0\b`, out)
}

func TestRunFlagValidation(t *testing.T) {
	t.Parallel()
	dbPath := buildFixtureDB(t)

	tests := []struct {
		name string
		args []string
	}{
		{name: "missing db", args: []string{}},
		{name: "bad format", args: []string{"--db", dbPath, "--format", "csv"}},
		{name: "out without snapshot", args: []string{"--db", dbPath, "--format", "text", "--out", "out.json"}},
		{
			name: "snapshot with picks",
			args: []string{"--db", dbPath, "--picks", "picks.csv", "--format", "snapshot"},
		},
		{name: "inverted weeks", args: []string{"--db", dbPath, "--from-week", "5", "--to-week", "2"}},
		{name: "invalid min-samples", args: []string{"--db", dbPath, "--min-samples", "0"}},
		{name: "missing db file", args: []string{"--db", filepath.Join(t.TempDir(), "missing.db")}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var out, errBuf bytes.Buffer
			err := run(t.Context(), tc.args, &out, &errBuf)
			require.Error(t, err)
		})
	}
}

func TestWritePromisingSummary(t *testing.T) {
	t.Parallel()

	summary := eval.PromisingSummary{
		MinSamples: 50,
		MinGames:   15,
		Tiers: []eval.PromisingBucketRow{{
			Key:            "2",
			Label:          "2 cues agree",
			N:              120,
			Games:          30,
			LegsPerGame:    4.0,
			ExpectedHitPct: 50.0,
			ActualHitPct:   53.3,
			HitEdgePct:     3.3,
			HitEdgeLowPct:  -1.2,
			HitEdgeHighPct: 7.8,
			ROIPct:         1.8,
			Enough:         true,
		}},
		Stories: []eval.PromisingBucketRow{{
			Key:            "bounce_back",
			Label:          "Bounce-back",
			N:              12,
			Games:          6,
			LegsPerGame:    2.0,
			ExpectedHitPct: 50.0,
			ActualHitPct:   58.3,
			HitEdgePct:     8.3,
			ROIPct:         11.4,
			Enough:         false,
		}},
		Cues: []eval.PromisingBucketRow{{
			Key:            "usage",
			Label:          "Usage",
			N:              90,
			Games:          25,
			LegsPerGame:    3.6,
			ExpectedHitPct: 48.0,
			ActualHitPct:   51.1,
			HitEdgePct:     3.1,
			HitEdgeLowPct:  -0.9,
			HitEdgeHighPct: 7.1,
			ROIPct:         -2.1,
			Enough:         true,
		}},
	}

	var buf bytes.Buffer
	writePromisingSummary(&buf, summary)
	out := buf.String()

	assert.Contains(t, out, "PROMISING PICKS")
	assert.Contains(t, out, "2 cues agree")
	assert.Contains(t, out, "[-1.2%, +7.8%]")
	assert.Contains(t, out, "Bounce-back")
	assert.Contains(t, out, "too few")
	assert.Contains(t, out, "Usage")
}
