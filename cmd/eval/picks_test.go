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
	"github.com/kalverra/parlay-club/internal/eval/picks"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
)

func buildPicksFixtureDB(t *testing.T) string {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "picks-fixture.db")
	database, err := db.Open(dbPath)
	require.NoError(t, err)
	ctx := t.Context()
	require.NoError(t, db.Migrate(ctx, database))

	store := db.NewStore(database)

	week1, err := store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)

	kickoff := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	homeScore, awayScore := 31, 24
	_, err = store.UpsertGame(ctx, db.Game{
		ID:        "g1",
		WeekID:    week1.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		HomeName:  "Buffalo Bills",
		AwayName:  "Miami Dolphins",
		Kickoff:   kickoff,
		Status:    db.GameFinal,
		HomeScore: &homeScore,
		AwayScore: &awayScore,
	})
	require.NoError(t, err)

	bufRoster := `{"athletes":[{"items":[
		{"id":"espn-allen","fullName":"Josh Allen","position":{"abbreviation":"QB"},"injuries":[]},
		{"id":"espn-shakir","fullName":"Khalil Shakir","position":{"abbreviation":"WR"},"injuries":[]}
	]}]}`
	saveArchive(t, store, "espn", db.ArchiveRosterKey("2"), kickoff.Add(-2*time.Hour), []byte(bufRoster))

	preProps := `{
		"id":"evt-buf-mia",
		"bookmakers":[{
			"key":"pinnacle",
			"markets":[
				{"key":"player_pass_yds","outcomes":[
					{"name":"Over","description":"Josh Allen","price":-110,"point":245.5},
					{"name":"Under","description":"Josh Allen","price":-110,"point":245.5}
				]},
				{"key":"player_reception_yds","outcomes":[
					{"name":"Over","description":"Khalil Shakir","price":-115,"point":54.5},
					{"name":"Under","description":"Khalil Shakir","price":-105,"point":54.5}
				]}
			]
		}]
	}`
	saveArchive(t, store, "odds", db.ArchiveOddsPropsKey("g1"), kickoff.Add(-20*time.Minute), []byte(preProps))

	boxJSON := `{
		"header":{"competitions":[{"status":{"type":{"completed":true}}}]},
		"boxscore":{"players":[{
			"team":{"abbreviation":"BUF"},
			"statistics":[
				{"name":"passing","keys":["passingYards","passingTouchdowns"],"athletes":[
					{"athlete":{"id":"espn-allen","displayName":"Josh Allen"},"stats":["275","2"]}
				]},
				{"name":"receiving","keys":["receptions","receivingYards","receivingTouchdowns"],"athletes":[
					{"athlete":{"id":"espn-shakir","displayName":"Khalil Shakir"},"stats":["6","72","1"]}
				]}
			]
		}]}
	}`
	saveArchive(t, store, "espn", db.ArchiveSummaryKey("g1"), kickoff.Add(4*time.Hour), []byte(boxJSON))

	// Archive-free 2024 W1 row for nflverse fallback.
	_, err = store.UpsertNFLversePlayerWeeks(ctx, []db.NFLversePlayerWeek{
		{
			ESPNID:     "espn-old-qb",
			Season:     2024,
			SeasonType: 2,
			WeekNum:    1,
			Team:       "KC",
			Opponent:   "BAL",
			PlayerName: "Old QB",
			Position:   "QB",
			PassYds:    280,
			UpdatedAt:  time.Now().UTC(),
		},
	})
	require.NoError(t, err)

	require.NoError(t, store.Close())
	require.NoError(t, database.Close())
	return dbPath
}

func saveArchive(t *testing.T, store *db.Store, source, key string, fetchedAt time.Time, body []byte) {
	t.Helper()
	require.NoError(t, store.SaveAPIResponse(t.Context(), archive.Record{
		Source:    source,
		Key:       key,
		Method:    "GET",
		URL:       "https://example.test/" + key,
		Status:    200,
		FetchedAt: fetchedAt,
		Body:      body,
	}))
}

func writePicksCSV(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "picks.csv")
	require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	return p
}

func TestRunPicksTextAndJSONReports(t *testing.T) {
	t.Parallel()
	dbPath := buildPicksFixtureDB(t)
	csvPath := writePicksCSV(t, strings.Join([]string{
		"# sample external picks",
		"source,picker,format,season,week,player,team,position,market,side,line,odds,modifier,slip_id,slip_type",
		"ffballers,Andy,start_of_week,2025,1,Josh Allen,BUF,QB,,,,,,,",
		"club,Adam,prizepicks,2025,1,Josh Allen,BUF,QB,PASS_YDS,MORE,240.5,,standard,pp1,power_2",
		"club,Adam,prizepicks,2025,1,Khalil Shakir,BUF,WR,REC_YDS,OVER,54.5,,standard,pp1,power_2",
		"club,Adam,prizepicks,2025,1,Josh Allen,BUF,QB,PASS_YDS,OVER,199.5,,goblin,pp2,power_2",
		"club,Adam,prizepicks,2024,1,Old QB,KC,QB,PASS_YDS,OVER,250.5,,standard,,",
	}, "\n")+"\n")

	var textOut, errOut bytes.Buffer
	err := run(t.Context(), []string{"--db", dbPath, "--picks", csvPath, "--format", "text"}, &textOut, &errOut)
	require.NoError(t, err)

	text := textOut.String()
	assert.Contains(t, text, "COVERAGE")
	assert.Contains(t, text, "Rows parsed:        5")
	assert.Contains(t, text, "Graded (archive):   3")
	assert.Contains(t, text, "Graded (nflverse):  1")
	assert.Contains(t, text, "Excluded modifiers: 1")
	assert.Contains(t, text, "Excluded slips:     1")
	assert.Contains(t, text, "LEGS (OVERALL)")
	assert.Contains(t, text, "LEGS BY SOURCE / FORMAT")
	assert.Contains(t, text, "LEGS BY SOURCE / PICKER / FORMAT")
	assert.Contains(t, text, "LEGS BY MARKET")
	assert.Contains(t, text, "SLIPS BY SOURCE / FORMAT / TYPE")
	assert.Contains(t, text, "SLIPS BY SOURCE / PICKER / TYPE")
	assert.Contains(t, text, "start_of_week")
	assert.Contains(t, text, "prizepicks")
	assert.Contains(t, text, "power_2")

	// Determinism: running twice produces byte-for-byte identical text output.
	var textOut2 bytes.Buffer
	errOut.Reset()
	err = run(t.Context(), []string{"--db", dbPath, "--picks", csvPath, "--format", "text"}, &textOut2, &errOut)
	require.NoError(t, err)
	assert.Equal(t, text, textOut2.String())

	var jsonOut bytes.Buffer
	errOut.Reset()
	err = run(t.Context(), []string{"--db", dbPath, "--picks", csvPath, "--format", "json"}, &jsonOut, &errOut)
	require.NoError(t, err)

	var report picks.Report
	require.NoError(t, json.Unmarshal(jsonOut.Bytes(), &report))
	assert.Equal(t, 5, report.Coverage.RowsParsed)
	assert.Equal(t, 3, report.Coverage.GradedArchive)
	assert.Equal(t, 1, report.Coverage.GradedNFLverse)
	assert.Equal(t, 1, report.Coverage.ExcludedModifiers)
	assert.Equal(t, 1, report.Coverage.ExcludedSlips)
	assert.Equal(t, 4, report.Overall.Decided)
	assert.Equal(t, 4, report.Overall.Won)
	require.Len(t, report.SlipsBySourceFormatType, 2)
	assert.Equal(t, "power_2", report.SlipsBySourceFormatType[0].SlipType)
	assert.InDelta(t, 2.0, report.SlipsBySourceFormatType[0].UnitsPL, 1e-6)
	assert.Equal(t, "start_of_week", report.SlipsBySourceFormatType[1].SlipType)
}

func TestRunPicksFilters(t *testing.T) {
	t.Parallel()
	dbPath := buildPicksFixtureDB(t)
	csvPath := writePicksCSV(t, strings.Join([]string{
		"source,picker,format,season,week,player,team,position,market,side,line,odds,modifier,slip_id,slip_type",
		"ffballers,Andy,start_of_week,2025,1,Josh Allen,BUF,QB,,,,,,,",
		"club,Adam,prizepicks,2025,1,Khalil Shakir,BUF,WR,REC_YDS,OVER,54.5,,standard,pp1,power_2",
	}, "\n")+"\n")

	var out, errOut bytes.Buffer
	err := run(
		t.Context(),
		[]string{
			"--db", dbPath,
			"--picks", csvPath,
			"--source", "ffballers",
			"--picker", "andy",
			"--pick-format", "start_of_week",
			"--format", "json",
		},
		&out,
		&errOut,
	)
	require.NoError(t, err)

	var report picks.Report
	require.NoError(t, json.Unmarshal(out.Bytes(), &report))
	assert.Equal(t, 1, report.Coverage.RowsParsed)
	assert.Equal(t, 1, report.Overall.Decided)
	assert.Equal(t, 1, report.Overall.Won)
}

func TestRunPicksFlagValidation(t *testing.T) {
	t.Parallel()
	dbPath := buildPicksFixtureDB(t)
	badCSV := writePicksCSV(t, "source,picker,bogus\nff,Andy,1\n")

	tests := []struct {
		name string
		args []string
	}{
		{name: "source without picks", args: []string{"--db", dbPath, "--source", "ffballers"}},
		{name: "picker without picks", args: []string{"--db", dbPath, "--picker", "Andy"}},
		{name: "pick-format without picks", args: []string{"--db", dbPath, "--pick-format", "prizepicks"}},
		{name: "missing picks file", args: []string{"--db", dbPath, "--picks", filepath.Join(t.TempDir(), "nope.csv")}},
		{name: "invalid csv", args: []string{"--db", dbPath, "--picks", badCSV}},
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

func TestRunPicksExpandedMarkets(t *testing.T) {
	t.Parallel()
	dbPath := filepath.Join(t.TempDir(), "picks-expanded.db")
	database, err := db.Open(dbPath)
	require.NoError(t, err)
	ctx := t.Context()
	require.NoError(t, db.Migrate(ctx, database))

	store := db.NewStore(database)
	week1, err := store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)

	kickoff := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	homeScore, awayScore := 28, 17
	_, err = store.UpsertGame(ctx, db.Game{
		ID:        "g1",
		WeekID:    week1.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "MIA",
		HomeName:  "Buffalo Bills",
		AwayName:  "Miami Dolphins",
		Kickoff:   kickoff,
		Status:    db.GameFinal,
		HomeScore: &homeScore,
		AwayScore: &awayScore,
	})
	require.NoError(t, err)

	bufRoster := `{"athletes":[{"items":[
		{"id":"espn-allen","fullName":"Josh Allen","position":{"abbreviation":"QB"},"injuries":[]},
		{"id":"espn-cook","fullName":"James Cook","position":{"abbreviation":"RB"},"injuries":[]},
		{"id":"espn-shakir","fullName":"Khalil Shakir","position":{"abbreviation":"WR"},"injuries":[]},
		{"id":"espn-rousseau","fullName":"Greg Rousseau","position":{"abbreviation":"DE"},"injuries":[]}
	]}]}`
	saveArchive(t, store, "espn", db.ArchiveRosterKey("2"), kickoff.Add(-2*time.Hour), []byte(bufRoster))

	boxJSON := `{
		"header":{"competitions":[{"status":{"type":{"completed":true}}}]},
		"boxscore":{"players":[{
			"team":{"abbreviation":"BUF"},
			"statistics":[
				{"name":"passing","keys":["completions/passingAttempts","passingYards","passingTouchdowns","interceptions"],"athletes":[
					{"athlete":{"id":"espn-allen","displayName":"Josh Allen"},"stats":["24/36","275","2","1"]}
				]},
				{"name":"rushing","keys":["rushingAttempts","rushingYards","rushingTouchdowns","longRushing"],"athletes":[
					{"athlete":{"id":"espn-cook","displayName":"James Cook"},"stats":["16","78","1","23"]}
				]},
				{"name":"receiving","keys":["receptions","receivingYards","receivingTouchdowns","longReception","receivingTargets"],"athletes":[
					{"athlete":{"id":"espn-shakir","displayName":"Khalil Shakir"},"stats":["7","84","1","28","9"]}
				]},
				{"name":"defensive","keys":["totalTackles","soloTackles","sacks"],"athletes":[
					{"athlete":{"id":"espn-rousseau","displayName":"Greg Rousseau"},"stats":["5","3","0.5"]}
				]}
			]
		}]}
	}`
	saveArchive(t, store, "espn", db.ArchiveSummaryKey("g1"), kickoff.Add(4*time.Hour), []byte(boxJSON))

	_, err = store.UpsertNFLversePlayerWeeks(ctx, []db.NFLversePlayerWeek{
		{
			ESPNID:     "espn-old-wr",
			Season:     2024,
			SeasonType: 2,
			WeekNum:    1,
			Team:       "KC",
			Opponent:   "BAL",
			PlayerName: "Old WR",
			Position:   "WR",
			Targets:    8,
			RecTDs:     1,
			UpdatedAt:  time.Now().UTC(),
		},
	})
	require.NoError(t, err)
	require.NoError(t, store.Close())
	require.NoError(t, database.Close())

	csvPath := writePicksCSV(t, strings.Join([]string{
		"source,picker,format,season,week,player,team,position,market,side,line,odds,modifier",
		"club,Adam,straight,2025,1,Josh Allen,BUF,QB,PASS_COMP,OVER,21.5,-110,standard",
		"club,Adam,straight,2025,1,James Cook,BUF,RB,LONGEST_RUSH,OVER,19.5,-110,standard",
		"club,Adam,straight,2025,1,Khalil Shakir,BUF,WR,TARGETS,OVER,7.5,-110,standard",
		"club,Adam,straight,2025,1,Greg Rousseau,BUF,DE,SACKS,OVER,0.5,-110,standard",
		"club,Adam,straight,2024,1,Old WR,KC,WR,TARGETS,OVER,6.5,-110,standard",
		"club,Adam,straight,2024,1,Old WR,KC,WR,REC_TDS,OVER,0.5,-110,standard",
	}, "\n")+"\n")

	var out, errOut bytes.Buffer
	err = run(t.Context(), []string{"--db", dbPath, "--picks", csvPath, "--format", "json"}, &out, &errOut)
	require.NoError(t, err)

	var report picks.Report
	require.NoError(t, json.Unmarshal(out.Bytes(), &report))
	assert.Equal(t, 6, report.Coverage.RowsParsed)
	assert.Equal(t, 4, report.Coverage.GradedArchive)
	assert.Equal(t, 2, report.Coverage.GradedNFLverse)
	assert.Equal(t, 5, report.Overall.Won)
	assert.Equal(t, 1, report.Overall.Push)
	assert.Equal(t, 0, report.Overall.Lost)
}
