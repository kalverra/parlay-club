package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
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
	assert.Contains(t, text, "Red-conflict 2-leg")
	assert.Contains(t, text, "PARLAY GRADES (SYNTHETIC 2-6 LEG SLIPS:")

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
	assert.Positive(t, report.PairDiscovery.EvaluatedArchetypes)
	assert.NotEmpty(t, report.PolicyBacktests)
	assert.Len(t, report.ParlayGrades.Rows, 5)
	assert.Equal(t, "A", report.ParlayGrades.Rows[0].Grade)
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

func TestRunFlagValidation(t *testing.T) {
	t.Parallel()
	dbPath := buildFixtureDB(t)

	tests := []struct {
		name string
		args []string
	}{
		{name: "missing db", args: []string{}},
		{name: "bad format", args: []string{"--db", dbPath, "--format", "csv"}},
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
