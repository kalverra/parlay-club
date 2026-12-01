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

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/modelv2"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/replay"
)

func seedEvalDB(t *testing.T) string {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "eval-test.db")
	database, err := db.Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = database.Close() }()

	ctx := t.Context()
	require.NoError(t, db.Migrate(ctx, database))
	store := db.NewStore(database)
	defer func() { _ = store.Close() }()

	user, err := store.CreateUserWithIdentity(ctx, "Ada", "ada@example.com", "sub-1", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, user.ID, "Sunday Club")
	require.NoError(t, err)

	week, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 4)
	require.NoError(t, err)

	kickoff := time.Date(2025, 10, 5, 17, 0, 0, 0, time.UTC)
	_, err = store.UpsertGame(ctx, db.Game{
		ID: "g1", WeekID: week.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		HomeName: "Buffalo Bills", AwayName: "Miami Dolphins",
		Kickoff: kickoff, Status: db.GameFinal, Indoor: true,
	})
	require.NoError(t, err)

	preGamelog := `{"names":["receivingYards"],"labels":["YDS"],"categories":[{"name":"receiving","count":1}],"seasonTypes":[{"displayName":"Regular Season","categories":[{"displayName":"Regular Season","splitType":"0","events":[{"eventId":"1","stats":["80"]},{"eventId":"2","stats":["75"]},{"eventId":"3","stats":["70"]},{"eventId":"4","stats":["65"]},{"eventId":"5","stats":["60"]}]}]}]}`
	require.NoError(t, store.SaveAPIResponse(ctx, archive.Record{
		Source:    "espn",
		Key:       "espn:gamelog:p1",
		Method:    "GET",
		URL:       "https://example.test/gamelog",
		Status:    200,
		FetchedAt: kickoff.Add(-1 * time.Hour),
		Body:      []byte(preGamelog),
	}))

	slip, err := store.CreateSlip(ctx, group.ID, week.ID, nil, "W4", db.SlateScopeFullWeek, 2, []int64{user.ID})
	require.NoError(t, err)
	leg, err := store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     user.ID,
		GameID:     new("g1"),
		MarketType: "REC_YDS",
		Selection:  "Player Over 55.5 Rec Yds",
		Team:       new("BUF"),
		PlayerName: new("Player One"),
		PlayerID:   new("p1"),
		Side:       new("OVER"),
		Line:       new(55.5),
		Odds:       100,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, leg.ID, parlay.Won, "test"))
	require.NoError(t, store.SetSlipGrade(ctx, slip.ID, parlay.Won, db.SlipGraded))

	return dbPath
}

func TestEvalCLI(t *testing.T) {
	t.Parallel()
	dbPath := seedEvalDB(t)

	t.Run("single rubric text format", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		err := run(t.Context(), []string{"--db", dbPath, "--rubric", "v1", "--format", "text"}, &out, &errBuf)
		require.NoError(t, err)

		text := out.String()
		assert.Contains(t, text, "Rubric: v1")
		assert.Contains(t, text, "Data Coverage: legs=1 gamelogs=1")
		assert.Contains(t, text, "Leg Calibration:")
		assert.Contains(t, text, "Factor Attribution:")
		assert.Contains(t, text, "Slip Calibration:")
		assert.NotContains(t, text, "Slip Factor Attribution:")
	})

	t.Run("single rubric json format", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		err := run(
			t.Context(),
			[]string{"--db", dbPath, "--season", "2025", "--from-week", "1", "--to-week", "12", "--format", "json"},
			&out,
			&errBuf,
		)
		require.NoError(t, err)

		var report replay.Report
		require.NoError(t, json.Unmarshal(out.Bytes(), &report))
		assert.Equal(t, "v1", report.RubricName)
		assert.Equal(t, 1, report.Coverage.TotalLegs)
		assert.Equal(t, 1, report.Coverage.WithGameLogs)
	})

	t.Run("baseline vs candidate-file diff", func(t *testing.T) {
		t.Parallel()
		cand := analyzer.RubricV1
		cand.Name = "v2-candidate"
		cand.HitRate = 0 // drops leg from Band A (85) to Band B (75)
		candBytes, err := json.Marshal(cand)
		require.NoError(t, err)

		candPath := filepath.Join(t.TempDir(), "rubric-v2.json")
		require.NoError(t, os.WriteFile(candPath, candBytes, 0o600))

		var out, errBuf bytes.Buffer
		err = run(
			t.Context(),
			[]string{"--db", dbPath, "--baseline", "v1", "--candidate-file", candPath},
			&out,
			&errBuf,
		)
		require.NoError(t, err)

		text := out.String()
		assert.Contains(t, text, "Comparison: v1 -> v2-candidate")
		assert.Contains(t, text, "Leg Calibration Diff:")
		assert.Contains(t, text, "Slip Calibration Diff:")
		assert.Contains(t, text, "Leg Band Migrations:")
	})

	t.Run("missing db and dataset flags returns error", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		err := run(t.Context(), []string{"--rubric", "v1"}, &out, &errBuf)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "--db or --dataset is required")
	})

	t.Run("db and dataset flags are mutually exclusive", func(t *testing.T) {
		t.Parallel()
		datasetPath := filepath.Join("..", "..", "internal", "replay", "testdata", "benchmark_dataset.json")
		var out, errBuf bytes.Buffer
		err := run(t.Context(), []string{"--db", dbPath, "--dataset", datasetPath}, &out, &errBuf)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "mutually exclusive")
	})

	t.Run("all cannot be combined with compare flags", func(t *testing.T) {
		t.Parallel()
		datasetPath := filepath.Join("..", "..", "internal", "replay", "testdata", "benchmark_dataset.json")
		var out, errBuf bytes.Buffer
		err := run(t.Context(), []string{"--dataset", datasetPath, "--all", "--baseline", "v1"}, &out, &errBuf)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "--all cannot be combined")
	})

	t.Run("unsupported format returns error", func(t *testing.T) {
		t.Parallel()
		datasetPath := filepath.Join("..", "..", "internal", "replay", "testdata", "benchmark_dataset.json")
		var out, errBuf bytes.Buffer
		err := run(t.Context(), []string{"--dataset", datasetPath, "--format", "xml"}, &out, &errBuf)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unsupported --format")
	})

	t.Run("missing dataset file returns error", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		err := run(t.Context(), []string{"--dataset", filepath.Join(t.TempDir(), "missing.json")}, &out, &errBuf)
		require.Error(t, err)
	})

	t.Run("dataset single rubric markdown format", func(t *testing.T) {
		t.Parallel()
		datasetPath := filepath.Join("..", "..", "internal", "replay", "testdata", "benchmark_dataset.json")
		var out, errBuf bytes.Buffer
		err := run(t.Context(), []string{"--dataset", datasetPath, "--format", "markdown"}, &out, &errBuf)
		require.NoError(t, err)

		md := out.String()
		assert.Contains(t, md, "## Grading Eval: v1")
		assert.Contains(t, md, "**Data Coverage:** legs=236")
		assert.Contains(t, md, "| Band | Total | Decided | W-L-P |")
		assert.Contains(t, md, "#### Slip Calibration")
		assert.Contains(t, md, "Slip Monotonic:")
		assert.Contains(t, md, "#### Price Bands")
		assert.Contains(t, md, "#### Top Factor Attribution")
		assert.Contains(t, md, "#### Slip Factor Attribution")
		assert.Contains(t, md, "blowout_passing")
	})

	t.Run("dataset single rubric text format", func(t *testing.T) {
		t.Parallel()
		datasetPath := filepath.Join("..", "..", "internal", "replay", "testdata", "benchmark_dataset.json")
		var out, errBuf bytes.Buffer
		err := run(t.Context(), []string{"--dataset", datasetPath, "--format", "text"}, &out, &errBuf)
		require.NoError(t, err)

		text := out.String()
		assert.Contains(t, text, "Slip Factor Attribution:")
		assert.Contains(t, text, "Slip Monotonic:")
		assert.Contains(t, text, "Price Bands:")
		assert.Contains(t, text, "blowout_passing")
	})

	t.Run("dataset all rubrics json format", func(t *testing.T) {
		t.Parallel()
		datasetPath := filepath.Join("..", "..", "internal", "replay", "testdata", "benchmark_dataset.json")
		var out, errBuf bytes.Buffer
		err := run(t.Context(), []string{"--dataset", datasetPath, "--all", "--format", "json"}, &out, &errBuf)
		require.NoError(t, err)

		var suite replay.SuiteReport
		require.NoError(t, json.Unmarshal(out.Bytes(), &suite))
		assert.Equal(t, analyzer.ActiveEngine.Name(), suite.ActiveRubric)
		assert.Equal(t, 236, suite.Coverage.TotalLegs)
		require.Len(t, suite.Reports, len(analyzer.BuiltInEngines()))
		assert.Equal(t, "v1", suite.Reports[0].RubricName)
		assert.Equal(t, "v2", suite.Reports[1].RubricName)
		assert.Greater(t, suite.Reports[1].Calibration.LogLoss, 0.0)
		assert.Len(t, suite.Reports[0].Weekly, 4)
	})

	t.Run("dataset all rubrics text format", func(t *testing.T) {
		t.Parallel()
		datasetPath := filepath.Join("..", "..", "internal", "replay", "testdata", "benchmark_dataset.json")
		var out, errBuf bytes.Buffer
		err := run(t.Context(), []string{"--dataset", datasetPath, "--all", "--format", "text"}, &out, &errBuf)
		require.NoError(t, err)

		text := out.String()
		assert.Contains(t, text, "Suite (active: v2)")
		assert.Contains(t, text, "Engine Calibration Comparison:")
		assert.Contains(t, text, "Rubric: v1")
		assert.Contains(t, text, "Rubric: v2")
		assert.Contains(t, text, "Probability Calibration:")
		assert.Contains(t, text, "Reliability Bins:")
		assert.Contains(t, text, "Data Coverage: legs=236")
	})

	t.Run("dataset all rubrics markdown format", func(t *testing.T) {
		t.Parallel()
		datasetPath := filepath.Join("..", "..", "internal", "replay", "testdata", "benchmark_dataset.json")
		var out, errBuf bytes.Buffer
		err := run(t.Context(), []string{"--dataset", datasetPath, "--all", "--format", "markdown"}, &out, &errBuf)
		require.NoError(t, err)

		md := out.String()
		assert.Contains(t, md, "## Grading Eval Suite (active: `v2`)")
		assert.Contains(t, md, "### Engine Calibration Comparison")
		assert.Contains(t, md, "### Rubric: `v1`")
		assert.Contains(t, md, "### Rubric: `v2`")
		assert.Contains(t, md, "#### Probability Calibration")
		assert.Contains(t, md, "##### Reliability Bins")
		assert.Contains(t, md, "#### Leg Calibration")
		assert.Contains(t, md, "#### Slip Calibration")
		assert.Contains(t, md, "#### Top Factor Attribution")
		assert.Contains(t, md, "#### Slip Factor Attribution")
		assert.Contains(t, md, "blowout_passing")
	})

	t.Run("dataset single v2 engine json, text, and markdown", func(t *testing.T) {
		t.Parallel()
		datasetPath := filepath.Join("..", "..", "internal", "replay", "testdata", "benchmark_dataset.json")

		var jsonOut, errBuf bytes.Buffer
		require.NoError(t, run(
			t.Context(),
			[]string{"--dataset", datasetPath, "--rubric", "v2", "--format", "json"},
			&jsonOut,
			&errBuf,
		))
		var rep replay.Report
		require.NoError(t, json.Unmarshal(jsonOut.Bytes(), &rep))
		assert.Equal(t, "v2", rep.RubricName)
		assert.Equal(t, 10, rep.Calibration.TotalBins)
		assert.Len(t, rep.Calibration.Reliability, 10)
		assert.Greater(t, rep.Calibration.LogLoss, 0.0)
		assert.Greater(t, rep.Calibration.MarketLogLoss, 0.0)

		var textOut bytes.Buffer
		require.NoError(t, run(
			t.Context(),
			[]string{"--dataset", datasetPath, "--rubric", "v2", "--format", "text"},
			&textOut,
			&errBuf,
		))
		assert.Contains(t, textOut.String(), "Rubric: v2")
		assert.Contains(t, textOut.String(), "LogLoss=")
		assert.Contains(t, textOut.String(), "ClasswiseECE=")
		assert.Contains(t, textOut.String(), "Price Bands:")
		assert.Contains(t, textOut.String(), "Slip Monotonic:")

		var mdOut bytes.Buffer
		require.NoError(t, run(
			t.Context(),
			[]string{"--dataset", datasetPath, "--rubric", "v2", "--format", "markdown"},
			&mdOut,
			&errBuf,
		))
		assert.Contains(t, mdOut.String(), "## Grading Eval: v2")
		assert.Contains(t, mdOut.String(), "#### Price Bands")
		assert.Contains(t, mdOut.String(), "Slip Monotonic:")
	})

	t.Run("dataset compare v1 vs v2 text and markdown", func(t *testing.T) {
		t.Parallel()
		datasetPath := filepath.Join("..", "..", "internal", "replay", "testdata", "benchmark_dataset.json")

		var textOut, errBuf bytes.Buffer
		require.NoError(t, run(
			t.Context(),
			[]string{"--dataset", datasetPath, "--baseline", "v1", "--candidate", "v2", "--format", "text"},
			&textOut,
			&errBuf,
		))
		assert.Contains(t, textOut.String(), "Comparison: v1 -> v2")
		assert.Contains(t, textOut.String(), "Engine Calibration Comparison:")

		var mdOut bytes.Buffer
		require.NoError(t, run(
			t.Context(),
			[]string{"--dataset", datasetPath, "--baseline", "v1", "--candidate", "v2", "--format", "markdown"},
			&mdOut,
			&errBuf,
		))
		assert.Contains(t, mdOut.String(), "## Grading Eval Comparison: `v1` -> `v2`")
		assert.Contains(t, mdOut.String(), "#### Engine Calibration Comparison")
	})

	t.Run("dataset compare markdown format", func(t *testing.T) {
		t.Parallel()
		datasetPath := filepath.Join("..", "..", "internal", "replay", "testdata", "benchmark_dataset.json")
		cand := analyzer.RubricV1
		cand.Name = "v2-candidate"
		cand.HitRate = 0
		candBytes, err := json.Marshal(cand)
		require.NoError(t, err)

		candPath := filepath.Join(t.TempDir(), "rubric-v2.json")
		require.NoError(t, os.WriteFile(candPath, candBytes, 0o600))

		var out, errBuf bytes.Buffer
		err = run(
			t.Context(),
			[]string{
				"--dataset", datasetPath,
				"--baseline", "v1",
				"--candidate-file", candPath,
				"--format", "markdown",
			},
			&out,
			&errBuf,
		)
		require.NoError(t, err)

		md := out.String()
		assert.Contains(t, md, "## Grading Eval Comparison: `v1` -> `v2-candidate`")
		assert.Contains(t, md, "#### Leg Calibration Diff")
		assert.Contains(t, md, "#### Slip Calibration Diff")
		assert.Contains(t, md, "#### Leg Band Migrations")
		assert.Contains(t, md, "### Candidate Factor Attribution (`v2-candidate`)")
		assert.Contains(t, md, "### Candidate Slip Factor Attribution (`v2-candidate`)")
	})
}

func seedMarketEvalDB(t *testing.T) string {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "eval-market-test.db")
	database, err := db.Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = database.Close() }()

	ctx := t.Context()
	require.NoError(t, db.Migrate(ctx, database))
	store := db.NewStore(database)
	defer func() { _ = store.Close() }()

	_, err = store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 3)
	require.NoError(t, err)
	week4, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 4)
	require.NoError(t, err)

	kickoff := time.Date(2025, 10, 5, 17, 0, 0, 0, time.UTC)
	homeScore, awayScore := 28, 20
	_, err = store.UpsertGame(ctx, db.Game{
		ID: "g1", WeekID: week4.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		HomeName: "Buffalo Bills", AwayName: "Miami Dolphins",
		Kickoff: kickoff, Status: db.GameFinal, Indoor: true,
		HomeScore: &homeScore, AwayScore: &awayScore,
	})
	require.NoError(t, err)

	// Prior-week nflverse row for L5 fallback on Player One.
	_, err = store.UpsertNFLversePlayerWeeks(ctx, []db.NFLversePlayerWeek{
		{
			ESPNID: "p1", Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 3,
			Team: "BUF", Opponent: "NYJ", PlayerName: "Player One", Position: "WR",
			Targets: 9, Receptions: 7, RecYds: 92,
		},
	})
	require.NoError(t, err)

	// Pre-kickoff odds:lines with Pinnacle (sharp) + DraftKings.
	linesBody := `[
		{
			"id": "evt-1",
			"commence_time": "2025-10-05T17:00:00Z",
			"home_team": "Buffalo Bills",
			"away_team": "Miami Dolphins",
			"bookmakers": [
				{
					"key": "pinnacle",
					"markets": [{
						"key": "spreads",
						"outcomes": [
							{"name": "Buffalo Bills", "price": -108, "point": -3.5},
							{"name": "Miami Dolphins", "price": -102, "point": 3.5}
						]
					}]
				},
				{
					"key": "draftkings",
					"markets": [{
						"key": "spreads",
						"outcomes": [
							{"name": "Buffalo Bills", "price": -110, "point": -3.5},
							{"name": "Miami Dolphins", "price": -110, "point": 3.5}
						]
					}]
				}
			]
		}
	]`
	require.NoError(t, store.SaveAPIResponse(ctx, archive.Record{
		Source:    "odds",
		Key:       db.ArchiveOddsLinesKey,
		Method:    "GET",
		URL:       "https://example.test/odds/lines",
		Status:    200,
		FetchedAt: kickoff.Add(-30 * time.Minute),
		Body:      []byte(linesBody),
	}))

	// Pre-kickoff odds:props for Player One (no ESPN gamelog archived -> triggers L5 fallback).
	propsBody := `{
		"id": "evt-1",
		"bookmakers": [{
			"key": "draftkings",
			"markets": [{
				"key": "player_reception_yds",
				"outcomes": [
					{"name": "Over", "description": "Player One", "price": -110, "point": 55.5}
				]
			}]
		}]
	}`
	require.NoError(t, store.SaveAPIResponse(ctx, archive.Record{
		Source:    "odds",
		Key:       db.ArchiveOddsPropsKey("g1"),
		Method:    "GET",
		URL:       "https://example.test/odds/props",
		Status:    200,
		FetchedAt: kickoff.Add(-20 * time.Minute),
		Body:      []byte(propsBody),
	}))

	// Same-week nflverse row for grading the Player One prop.
	_, err = store.UpsertNFLversePlayerWeeks(ctx, []db.NFLversePlayerWeek{
		{
			ESPNID: "p1", Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 4,
			Team: "BUF", Opponent: "MIA", PlayerName: "Player One", Position: "WR",
			Targets: 8, Receptions: 6, RecYds: 74,
		},
	})
	require.NoError(t, err)

	return dbPath
}

func TestEvalCLIMarketMode(t *testing.T) {
	t.Parallel()
	dbPath := seedMarketEvalDB(t)

	t.Run("market mode text omits slip calibration and prints sharp + l5_fallback", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		err := run(t.Context(), []string{"--db", dbPath, "--mode", "market", "--format", "text"}, &out, &errBuf)
		require.NoError(t, err)

		text := out.String()
		assert.Contains(
			t,
			text,
			"Data Coverage: legs=3 gamelogs=0 injuries=0 nflverse=0 nfelo=0 odds=3 sharp=2 l5_fallback=1",
		)
		assert.Contains(t, text, "Leg Calibration:")
		assert.Contains(t, text, "Factor Attribution:")
		assert.NotContains(t, text, "Slip Calibration:")
	})

	t.Run("market mode markdown omits slip calibration and prints sharp + l5_fallback", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		err := run(t.Context(), []string{"--db", dbPath, "--mode", "market", "--format", "markdown"}, &out, &errBuf)
		require.NoError(t, err)

		md := out.String()
		assert.Contains(
			t,
			md,
			"**Data Coverage:** legs=3 | gamelogs=0 | injuries=0 | nflverse=0 | nfelo=0 | odds=3 | sharp=2 | l5_fallback=1",
		)
		assert.Contains(t, md, "#### Leg Calibration")
		assert.NotContains(t, md, "#### Slip Calibration")
	})

	t.Run("market mode json", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		err := run(t.Context(), []string{"--db", dbPath, "--mode", "market", "--format", "json"}, &out, &errBuf)
		require.NoError(t, err)

		var report replay.Report
		require.NoError(t, json.Unmarshal(out.Bytes(), &report))
		assert.Equal(t, 3, report.Coverage.TotalLegs)
		assert.Equal(t, 2, report.Coverage.WithSharp)
		assert.Equal(t, 1, report.Coverage.WithL5Fallback)
		for _, b := range report.SlipBands {
			assert.Equal(t, 0, b.Total)
		}
	})

	t.Run("market mode compare omits slip calibration diff", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		err := run(
			t.Context(),
			[]string{"--db", dbPath, "--mode", "market", "--baseline", "v1", "--candidate", "v1"},
			&out,
			&errBuf,
		)
		require.NoError(t, err)

		text := out.String()
		assert.Contains(t, text, "Leg Calibration Diff:")
		assert.NotContains(t, text, "Slip Calibration Diff:")
	})

	t.Run("invalid mode returns error", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		err := run(t.Context(), []string{"--db", dbPath, "--mode", "bogus"}, &out, &errBuf)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unsupported --mode")
	})

	t.Run("mode cannot be combined with dataset", func(t *testing.T) {
		t.Parallel()
		datasetPath := filepath.Join("..", "..", "internal", "replay", "testdata", "benchmark_dataset.json")
		var out, errBuf bytes.Buffer
		err := run(t.Context(), []string{"--dataset", datasetPath, "--mode", "market"}, &out, &errBuf)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "--mode cannot be combined with --dataset")
	})
}

func TestWriteReportDualTrackScorecards(t *testing.T) {
	t.Parallel()

	report := replay.Report{
		RubricName: "v2",
		Coverage:   replay.DataCoverage{TotalLegs: 260, WithSharp: 260},
		MarketExplanation: replay.MarketExplanationMetrics{
			SampleCount:      260,
			MeanAbsError:     0.0234,
			RMSE:             0.0312,
			MeanKLDivergence: 0.0045,
			CorrelationR:     0.9412,
			Within5ppRate:    0.885,
		},
		MarketBeating: replay.MarketBeatingMetrics{
			SampleCount:     260,
			RawModelLogLoss: 0.6102,
			BlendedLogLoss:  0.6150,
			MarketLogLoss:   0.6250,
			LogLossSkill:    0.0148,
			BrierSkill:      0.0062,
			FlatROI:         0.0425,
			AlphaGatePassed: true,
		},
	}

	var textBuf bytes.Buffer
	require.NoError(t, writeReportText(&textBuf, report))
	text := textBuf.String()
	assert.Contains(t, text, "1. Explaining Vegas (Match First):")
	assert.Contains(t, text, "Samples=260  MAE=0.0234  RMSE=0.0312  KL=0.0045  PearsonR=0.9412  Within5pp=88.5%")
	assert.Contains(t, text, "2. Beating Vegas (Alpha Gate):")
	assert.Contains(
		t,
		text,
		"Samples=260  RawLL=0.6102  BlendedLL=0.6150  MarketLL=0.6250  LogLossSkill=+0.0148  BrierSkill=+0.0062  FlatROI=+4.25%  AlphaGate=PASS",
	)

	var mdBuf bytes.Buffer
	require.NoError(t, writeReportMarkdown(&mdBuf, report))
	md := mdBuf.String()
	assert.Contains(t, md, "#### 1. Explaining Vegas (Match First)")
	assert.Contains(t, md, "| MAE (Raw vs. Market) | 0.0234 |")
	assert.Contains(t, md, "| Within 5pp | 88.5% |")
	assert.Contains(t, md, "#### 2. Beating Vegas (Alpha Gate)")
	assert.Contains(t, md, "| Raw Model Log Loss | 0.6102 |")
	assert.Contains(t, md, "| Alpha Gate (n>=250, LL Skill>0, ROI>0) | PASS |")
}

func TestWriteReportTicketPriceCheck(t *testing.T) {
	t.Parallel()

	report := replay.Report{
		RubricName: "v2",
		TicketPrice: []replay.TicketPriceGap{
			{SameGameLegs: 1, Slips: 12, Wagers: 15, MedianGapPct: 1.4},
			{SameGameLegs: 2, Slips: 4, Wagers: 5, MedianGapPct: -6.2},
		},
	}

	var textBuf bytes.Buffer
	require.NoError(t, writeReportText(&textBuf, report))
	text := textBuf.String()
	assert.Contains(t, text, "Ticket Price Check (estimate vs. logged wagers):")
	assert.Contains(t, text, "SameGameLegs")
	assert.Contains(t, text, "2")
	assert.Contains(t, text, "-6.2%")

	var mdBuf bytes.Buffer
	require.NoError(t, writeReportMarkdown(&mdBuf, report))
	md := mdBuf.String()
	assert.Contains(t, md, "#### Ticket Price Check")
	assert.Contains(t, md, "| Same-Game Legs | Slips | Wagers | Median Gap |")
	assert.Contains(t, md, "| 2 | 4 | 5 | -6.2% |")
}

func TestWriteReportPriceBandsAndSlipMonotonic(t *testing.T) {
	t.Parallel()

	report := replay.Report{
		RubricName: "v2",
		PriceBands: replay.PriceBands{
			LegBands: []replay.BandStats{
				{Band: "A", Total: 2, Decided: 2, Wins: 1, Losses: 1, FlatROI: 0.25},
				{Band: "C", Total: 1, Decided: 1, Wins: 1, FlatROI: 1.4},
			},
			SlipBands: []replay.BandStats{
				{Band: "B", Total: 1, Decided: 1, Losses: 1, FlatROI: -1.0},
			},
		},
		SlipMonotonic: false,
	}

	var textBuf bytes.Buffer
	require.NoError(t, writeReportText(&textBuf, report))
	text := textBuf.String()
	assert.Contains(t, text, "Price Bands:")
	assert.Contains(t, text, "Legs:")
	assert.Contains(t, text, "Slips:")
	assert.Contains(t, text, "Slip Monotonic: false")
	assert.Contains(t, text, "+1.400")

	var mdBuf bytes.Buffer
	require.NoError(t, writeReportMarkdown(&mdBuf, report))
	md := mdBuf.String()
	assert.Contains(t, md, "#### Price Bands")
	assert.Contains(t, md, "**Legs**")
	assert.Contains(t, md, "**Slips**")
	assert.Contains(t, md, "Slip Monotonic: `false`")
	assert.Contains(t, md, "| B | 1 | 1 |")
}

func seedExportLinesDB(t *testing.T) string {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "export-lines.db")
	database, err := db.Open(dbPath)
	require.NoError(t, err)
	defer func() { _ = database.Close() }()

	ctx := t.Context()
	require.NoError(t, db.Migrate(ctx, database))
	store := db.NewStore(database)
	defer func() { _ = store.Close() }()

	week, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 4)
	require.NoError(t, err)

	kickoff := time.Date(2025, 10, 5, 17, 0, 0, 0, time.UTC)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:          "g1",
		WeekID:      week.ID,
		HomeTeam:    "BUF",
		AwayTeam:    "MIA",
		HomeName:    "Buffalo Bills",
		AwayName:    "Miami Dolphins",
		Kickoff:     kickoff,
		Status:      db.GameFinal,
		HomeScore:   new(24),
		AwayScore:   new(21),
		OddsEventID: new("evt-1"),
	})
	require.NoError(t, err)

	preLines := `[{"id":"evt-1","commence_time":"2025-10-05T17:00:00Z","home_team":"Buffalo Bills","away_team":"Miami Dolphins","bookmakers":[{"key":"draftkings","markets":[{"key":"h2h","outcomes":[{"name":"Buffalo Bills","price":-140},{"name":"Miami Dolphins","price":120}]}]}]}]`
	postLines := `[{"id":"evt-1","commence_time":"2025-10-05T17:00:00Z","home_team":"Buffalo Bills","away_team":"Miami Dolphins","bookmakers":[{"key":"draftkings","markets":[{"key":"h2h","outcomes":[{"name":"Buffalo Bills","price":-900},{"name":"Miami Dolphins","price":600}]}]}]}]`
	require.NoError(t, store.SaveAPIResponse(ctx, archive.Record{
		Source:    "odds",
		Key:       db.ArchiveOddsLinesKey,
		Method:    "GET",
		URL:       "https://example.test/lines",
		Status:    200,
		FetchedAt: kickoff.Add(-30 * time.Minute),
		Body:      []byte(preLines),
	}))
	require.NoError(t, store.SaveAPIResponse(ctx, archive.Record{
		Source:    "odds",
		Key:       db.ArchiveOddsLinesKey,
		Method:    "GET",
		URL:       "https://example.test/lines",
		Status:    200,
		FetchedAt: kickoff.Add(15 * time.Minute),
		Body:      []byte(postLines),
	}))

	return dbPath
}

func TestEvalCLI_ExportLines(t *testing.T) {
	t.Parallel()
	dbPath := seedExportLinesDB(t)

	t.Run("requires market mode and rejects dataset", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		err := run(
			t.Context(),
			[]string{"--db", dbPath, "--mode", "slips", "--export-lines", filepath.Join(t.TempDir(), "out.jsonl")},
			&out,
			&errBuf,
		)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "--export-lines requires --mode market")

		datasetPath := filepath.Join("..", "..", "internal", "replay", "testdata", "benchmark_dataset.json")
		err = run(
			t.Context(),
			[]string{"--dataset", datasetPath, "--export-lines", filepath.Join(t.TempDir(), "out.jsonl")},
			&out,
			&errBuf,
		)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "--export-lines cannot be combined with --dataset")
	})

	t.Run("exports JSONL and reports counts", func(t *testing.T) {
		t.Parallel()
		exportPath := filepath.Join(t.TempDir(), "nested", "lines.jsonl")
		var out, errBuf bytes.Buffer
		err := run(
			t.Context(),
			[]string{"--db", dbPath, "--mode", "market", "--export-lines", exportPath},
			&out,
			&errBuf,
		)
		require.NoError(t, err)
		assert.Contains(t, out.String(), "joined=2, dropped=0")

		raw, err := os.ReadFile(exportPath) // #nosec G304 -- test temp path
		require.NoError(t, err)
		lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
		require.Len(t, lines, 2)

		var row replay.ExportedLine
		require.NoError(t, json.Unmarshal([]byte(lines[0]), &row))
		assert.Equal(t, "ML", row.Market)
		assert.NotEqual(t, -900, row.Price)
		assert.NotEqual(t, 600, row.Price)
		assert.True(t, row.FetchedAt.Before(row.Kickoff))
	})

	t.Run("json format outputs ExportLinesSummary", func(t *testing.T) {
		t.Parallel()
		exportPath := filepath.Join(t.TempDir(), "lines.jsonl")
		var out, errBuf bytes.Buffer
		err := run(
			t.Context(),
			[]string{"--db", dbPath, "--mode", "market", "--export-lines", exportPath, "--format", "json"},
			&out,
			&errBuf,
		)
		require.NoError(t, err)

		var summary replay.ExportLinesSummary
		require.NoError(t, json.Unmarshal(out.Bytes(), &summary))
		assert.Equal(t, 2, summary.Joined)
		assert.Equal(t, 0, summary.Dropped)
		assert.Equal(t, 1, summary.Weeks)
		assert.Equal(t, 1, summary.Games)
	})
}

func TestEvalCLI_WriteGates(t *testing.T) {
	t.Parallel()
	dbPath := seedExportLinesDB(t)

	t.Run("requires market mode and rejects dataset and export-lines", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		err := run(
			t.Context(),
			[]string{"--db", dbPath, "--mode", "slips", "--write-gates", filepath.Join(t.TempDir(), "gates.json")},
			&out,
			&errBuf,
		)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "--write-gates requires --mode market")

		datasetPath := filepath.Join("..", "..", "internal", "replay", "testdata", "benchmark_dataset.json")
		err = run(
			t.Context(),
			[]string{"--dataset", datasetPath, "--write-gates", filepath.Join(t.TempDir(), "gates.json")},
			&out,
			&errBuf,
		)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "--write-gates cannot be combined with --dataset")

		err = run(
			t.Context(),
			[]string{
				"--db", dbPath, "--mode", "market",
				"--export-lines", filepath.Join(t.TempDir(), "lines.jsonl"),
				"--write-gates", filepath.Join(t.TempDir(), "gates.json"),
			},
			&out,
			&errBuf,
		)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "--export-lines and --write-gates are mutually exclusive")
	})

	t.Run("writes gates.json with artifact hash", func(t *testing.T) {
		t.Parallel()
		gatesPath := filepath.Join(t.TempDir(), "nested", "gates.json")
		var out, errBuf bytes.Buffer
		err := run(
			t.Context(),
			[]string{"--db", dbPath, "--mode", "market", "--write-gates", gatesPath},
			&out,
			&errBuf,
		)
		require.NoError(t, err)
		assert.Contains(t, out.String(), "Wrote ")
		assert.Contains(t, out.String(), gatesPath)

		raw, err := os.ReadFile(gatesPath) // #nosec G304 -- test temp path
		require.NoError(t, err)
		gf, err := modelv2.ParseGateFile(raw)
		require.NoError(t, err)
		assert.NotEmpty(t, gf.ArtifactSHA256)
		assert.NotEmpty(t, gf.GeneratedAt)
	})
}

func TestEvalCLI_SuiteProvenance(t *testing.T) {
	t.Parallel()
	dbPath := seedExportLinesDB(t)

	var textOut, errBuf bytes.Buffer
	err := run(
		t.Context(),
		[]string{"--db", dbPath, "--mode", "market", "--all", "--format", "text"},
		&textOut,
		&errBuf,
	)
	require.NoError(t, err)
	assert.Contains(t, textOut.String(), "Provenance: source=archive")
	assert.Contains(t, textOut.String(), "weeks=2025-REG-4")

	var mdOut bytes.Buffer
	err = run(
		t.Context(),
		[]string{"--db", dbPath, "--mode", "market", "--all", "--format", "markdown"},
		&mdOut,
		&errBuf,
	)
	require.NoError(t, err)
	assert.Contains(t, mdOut.String(), "Provenance: `source=archive")
}
