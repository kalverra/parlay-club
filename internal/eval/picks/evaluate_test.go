package picks_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/eval/picks"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
)

func TestEvaluateDualGradingProxyCLVAndModifiers(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)
	seedDualGradingFixture(t, store)

	csvData := strings.Join([]string{
		"source,picker,format,season,week,player,team,position,market,side,line,odds,modifier,slip_id,slip_type",
		// Start of the Week proxies on archived week 2025 W1 (all 5 positions).
		"ffballers,Andy,start_of_week,2025,1,Josh Allen,BUF,QB,,,,,,,",
		"ffballers,Andy,start_of_week,2025,1,James Cook,BUF,RB,,,,,,,",
		"ffballers,Mike,start_of_week,2025,1,Khalil Shakir,BUF,WR,,,,,,,",
		"ffballers,Mike,start_of_week,2025,1,Dalton Kincaid,BUF,TE,,,,,,,",
		"ffballers,Jason,start_of_week,2025,1,Tyler Bass,BUF,K,,,,,,,",
		// Start of the Week on archive-free 2024 W1 -> UnmatchedProxy (never fabricated).
		"ffballers,Andy,start_of_week,2024,1,Old QB,KC,QB,,,,,,,",
		// PrizePicks standard 2-pick Power slip (both legs win -> 3.0x return = +2.0u).
		"club,Adam,prizepicks,2025,1,Josh Allen,BUF,QB,PASS_YDS,MORE,240.5,,standard,pp1,power_2",
		"club,Adam,prizepicks,2025,1,Khalil Shakir,BUF,WR,REC_YDS,LESS,60.5,,standard,pp1,power_2",
		// PrizePicks slip containing a goblin modifier -> leg excluded & entire slip excluded.
		"club,Adam,prizepicks,2025,1,Josh Allen,BUF,QB,PASS_YDS,OVER,199.5,,goblin,pp2,power_2",
		"club,Adam,prizepicks,2025,1,James Cook,BUF,RB,RUSH_YDS,OVER,64.5,,standard,pp2,power_2",
		// Sportsbook straight bet with matching closing line -> fair-prob CLV computed.
		"action,Sam,straight,2025,1,Khalil Shakir,BUF,WR,REC_YDS,OVER,54.5,-110,standard,,straight",
		// Team spread bet on archived week.
		"action,Sam,straight,2025,1,,BUF,,SPREAD,TEAM,-3.5,-110,standard,,straight",
		// Archive-free 2024 W1 graded via nflverse_player_weeks fallback (including alias!).
		"club,Adam,prizepicks,2024,1,Old QB,KC,QB,PASS_YDS,OVER,250.5,,standard,pp3,power_2",
		"club,Adam,prizepicks,2024,1,M. Nabers,NYG,WR,ANYTIME_TD,YES,,,standard,pp3,power_2",
		// Unknown player.
		"club,Adam,straight,2025,1,Ghost Player,BUF,WR,REC_YDS,OVER,10.5,-110,standard,,straight",
	}, "\n")

	parsed, err := picks.ParseCSV(strings.NewReader(csvData))
	require.NoError(t, err)

	report, err := picks.Evaluate(ctx, store, parsed, picks.Options{})
	require.NoError(t, err)

	// Coverage checks.
	assert.Equal(t, len(parsed), report.Coverage.RowsParsed)
	assert.Equal(t, 1, report.Coverage.ExcludedModifiers)
	assert.Equal(t, 1, report.Coverage.ExcludedSlips)
	assert.Equal(t, 1, report.Coverage.UnmatchedProxy)
	assert.Equal(t, 1, report.Coverage.UnmatchedPlayer)
	assert.Equal(
		t,
		10,
		report.Coverage.GradedArchive,
	) // 5 SOW + 2 pp1 + 1 pp2 standard leg + 1 straight prop + 1 spread
	assert.Equal(t, 2, report.Coverage.GradedNFLverse) // Old QB + M. Nabers alias
	assert.Equal(t, 0, report.Coverage.Pending)
	assert.Equal(t, 0, report.Coverage.NeedsGrading)

	// Overall leg counts: 10 archive + 2 nflverse = 12 decided.
	// Wins:
	//   Josh Allen SOW PASS_YDS O245.5 (275) -> W
	//   James Cook SOW RUSH_REC_YDS O89.5 (68+24=92) -> W
	//   Khalil Shakir SOW REC_YDS O54.5 (72) -> W
	//   Dalton Kincaid SOW RECEPTIONS O4.5 (4) -> L
	//   Tyler Bass SOW KICKER_PTS O7.5 (9) -> W
	//   pp1 Allen O240.5 (275) -> W
	//   pp1 Shakir U60.5 (72) -> L
	//   pp2 Cook O64.5 (68) -> W
	//   straight Shakir O54.5 (72) -> W
	//   straight BUF -3.5 (31-24=7) -> W
	//   pp3 Old QB O250.5 (280) -> W
	//   pp3 M. Nabers ANYTIME_TD YES (1 rec TD) -> W
	// Total: 10W, 2L.
	assert.Equal(t, 12, report.Overall.Decided)
	assert.Equal(t, 10, report.Overall.Won)
	assert.Equal(t, 2, report.Overall.Lost)
	assert.InDelta(t, 10.0/12.0*100, report.Overall.HitPct, 1e-6)
	assert.Greater(t, report.Overall.HitCILowPct, 0.0)
	assert.Less(t, report.Overall.HitCIHighPct, 100.0)
	assert.Less(t, report.Overall.HitCILowPct, report.Overall.HitPct)
	assert.Greater(t, report.Overall.HitCIHighPct, report.Overall.HitPct)

	// Check line CLV signs:
	//   pp1 Allen OVER 240.5 vs closing 245.5 => +5.0
	//   pp1 Shakir UNDER 60.5 vs closing 54.5 => +6.0
	//   pp2 Cook OVER 64.5 vs closing 64.5 => 0.0
	//   straight Shakir OVER 54.5 vs closing 54.5 => 0.0
	//   5 SOW proxies have lineCLV = 0.0
	assert.Positive(t, report.Coverage.CLVLineSamples)
	ppSummary := findLegSummary(t, report.BySourceFormat, "club", "", "prizepicks")
	assert.Equal(t, 5, ppSummary.Decided) // pp1 (2) + pp2 standard leg (1) + pp3 (2)
	assert.Equal(t, 4, ppSummary.Won)
	assert.Equal(t, 1, ppSummary.Lost)
	// Line CLV samples for club/prizepicks: Allen (+5.0), Shakir (+6.0), Cook (0.0) -> avg = 11/3.
	assert.Equal(t, 3, ppSummary.LineCLVSamples)
	assert.InDelta(t, 11.0/3.0, ppSummary.AvgLineCLV, 1e-6)

	// Check fair-probability CLV was recorded for archived legs matching closing line / proxies.
	assert.Positive(t, report.Coverage.CLVProbSamples)

	// Check PrizePicks slips: pp2 is excluded (goblin), pp1 is 1W-1L (Lost, 0x), pp3 is 2W (Won, 3.0x).
	ppSlips := findSlipSummary(t, report.SlipsBySourceFormatType, "club", "", "prizepicks", "power_2")
	assert.Equal(t, 2, ppSlips.Slips)
	assert.Equal(t, 1, ppSlips.Won)
	assert.Equal(t, 1, ppSlips.Lost)
	assert.InDelta(t, 1.5, ppSlips.AvgReturn, 1e-6)
	assert.InDelta(t, 1.0, ppSlips.UnitsPL, 1e-6) // (0 + 3) - 2 = +1.0u
	assert.InDelta(t, 50.0, ppSlips.ROIPct, 1e-6)
	assert.InDelta(t, 57.735027, ppSlips.BreakEvenHitPct, 1e-4)

	// Check source/picker filters.
	filteredReport, err := picks.Evaluate(ctx, store, parsed, picks.Options{
		Source: "ffballers",
		Picker: "andy",
		Format: "start_of_week",
	})
	require.NoError(t, err)
	assert.Equal(t, 3, filteredReport.Coverage.RowsParsed)
	assert.Equal(t, 2, filteredReport.Overall.Decided) // Josh Allen + James Cook
	assert.Equal(t, 1, filteredReport.Coverage.UnmatchedProxy)
}

func TestEvaluateWorksOnReadOnlySQLite(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "backtest.db")

	rwDB, err := db.Open(dbPath)
	require.NoError(t, err)
	require.NoError(t, db.Migrate(t.Context(), rwDB))
	rwStore := db.NewStore(rwDB)
	seedDualGradingFixture(t, rwStore)
	require.NoError(t, rwStore.Close())
	require.NoError(t, rwDB.Close())

	roDB, err := db.OpenReadOnly(dbPath)
	require.NoError(t, err)
	defer func() { _ = roDB.Close() }()
	roStore := db.NewStore(roDB)
	defer func() { _ = roStore.Close() }()

	parsed, err := picks.ParseCSV(strings.NewReader(
		"source,picker,format,season,week,player,team,position\nffballers,Andy,start_of_week,2025,1,Josh Allen,BUF,QB\n",
	))
	require.NoError(t, err)

	report, err := picks.Evaluate(t.Context(), roStore, parsed, picks.Options{})
	require.NoError(t, err)
	assert.Equal(t, 1, report.Overall.Decided)
	assert.Equal(t, 1, report.Overall.Won)
	assert.Equal(t, 1, report.Coverage.GradedArchive)
}

func TestEvaluateIncompleteSlipsAndRefunds(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)
	seedDualGradingFixture(t, store)

	// Add an alias for Josh Allen so an aliased start_of_week pick maps to his prop proxy.
	_, err := store.UpsertNFLversePlayerAliases(ctx, []db.NFLversePlayerAlias{
		{
			ESPNID:    "espn-allen",
			NormName:  db.NormalizePlayerName("J. Allen"),
			UpdatedAt: time.Now().UTC(),
		},
	})
	require.NoError(t, err)

	csvData := strings.Join([]string{
		"source,picker,format,season,week,player,team,position,market,side,line,odds,modifier,slip_id,slip_type",
		// Incomplete PrizePicks power_3: 2 settled wins + 1 unmatched player -> must NOT settle as power_2 win.
		"club,Adam,prizepicks,2025,1,Josh Allen,BUF,QB,PASS_YDS,OVER,240.5,,standard,inc_pp3,power_3",
		"club,Adam,prizepicks,2025,1,James Cook,BUF,RB,RUSH_YDS,OVER,64.5,,standard,inc_pp3,power_3",
		"club,Adam,prizepicks,2025,1,Ghost Player,BUF,WR,REC_YDS,OVER,10.5,,standard,inc_pp3,power_3",
		// Incomplete PrizePicks power_2: 1 settled win + 1 unmatched proxy -> must NOT settle as refund.
		"club,Adam,prizepicks,2025,1,Josh Allen,BUF,QB,PASS_YDS,OVER,240.5,,standard,inc_pp2,power_2",
		"club,Adam,prizepicks,2024,1,Old QB,KC,QB,,,,,standard,inc_pp2,power_2",
		// Incomplete 2-leg parlay: 1 settled win + 1 unmatched player -> must NOT settle as 1-leg win.
		"action,Sam,parlay,2025,1,Josh Allen,BUF,QB,PASS_YDS,OVER,240.5,-110,standard,inc_parlay,parlay",
		"action,Sam,parlay,2025,1,Ghost Player,BUF,WR,REC_YDS,OVER,10.5,-110,standard,inc_parlay,parlay",
		// Stepped-down 1-active-leg PrizePicks refund: 1 Won + 1 Void -> Refund (not Won).
		"club,Bob,prizepicks,2025,1,Josh Allen,BUF,QB,PASS_YDS,OVER,240.5,,standard,ref_win,power_2",
		"club,Bob,prizepicks,2025,1,Khalil Shakir,BUF,WR,REC_YDS,OVER,72.0,,standard,ref_win,power_2",
		// Stepped-down 1-active-leg PrizePicks refund: 1 Lost + 1 Void -> Refund (not Partial).
		"club,Bob,prizepicks,2025,1,Dalton Kincaid,BUF,TE,RECEPTIONS,OVER,4.5,,standard,ref_loss,power_2",
		"club,Bob,prizepicks,2025,1,Khalil Shakir,BUF,WR,REC_YDS,OVER,72.0,,standard,ref_loss,power_2",
		// Aliased start_of_week pick -> resolves to Josh Allen and maps to PASS_YDS OVER 245.5.
		"ffballers,Andy,start_of_week,2025,1,J. Allen,BUF,QB,,,,,,,",
	}, "\n")

	parsed, err := picks.ParseCSV(strings.NewReader(csvData))
	require.NoError(t, err)

	report, err := picks.Evaluate(ctx, store, parsed, picks.Options{})
	require.NoError(t, err)

	// None of the incomplete slips should appear in slip summaries.
	for _, s := range report.SlipsBySourceFormatType {
		if s.Format == picks.FormatParlay || (s.Format == picks.FormatPrizePicks && s.SlipType == "power_3") {
			t.Fatalf("unexpected settled incomplete slip summary: %+v", s)
		}
	}

	// Only the two stepped-down 1-active-leg refunds should be settled for club/prizepicks power_2.
	ppSlips := findSlipSummary(t, report.SlipsBySourceFormatType, "club", "", "prizepicks", "power_2")
	assert.Equal(t, 2, ppSlips.Slips)
	assert.Equal(t, 2, ppSlips.Refund)
	assert.Equal(t, 0, ppSlips.Won)
	assert.Equal(t, 0, ppSlips.Partial)
	assert.Equal(t, 0, ppSlips.Lost)
	assert.InDelta(t, 1.0, ppSlips.AvgReturn, 1e-9)
	assert.InDelta(t, 0.0, ppSlips.UnitsPL, 1e-9)

	// Aliased start_of_week pick should resolve and win (Josh Allen 275 > 245.5).
	sowSummary := findLegSummary(t, report.BySourceFormat, "ffballers", "", "start_of_week")
	assert.Equal(t, 1, sowSummary.Decided)
	assert.Equal(t, 1, sowSummary.Won)
}

func TestEvaluateExpandedMarketsArchiveAndNFLverse(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)

	week1, err := store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)

	kickoff := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	homeScore, awayScore := 28, 17
	_, err = store.UpsertGame(ctx, db.Game{
		ID:         "g-exp",
		WeekID:     week1.ID,
		HomeTeam:   "BUF",
		HomeESPNID: "2",
		AwayTeam:   "MIA",
		HomeName:   "Buffalo Bills",
		AwayName:   "Miami Dolphins",
		Kickoff:    kickoff,
		Status:     db.GameFinal,
		HomeScore:  &homeScore,
		AwayScore:  &awayScore,
	})
	require.NoError(t, err)

	rosterJSON := `{"athletes":[{"items":[
		{"id":"espn-allen","fullName":"Josh Allen","position":{"abbreviation":"QB"},"injuries":[]},
		{"id":"espn-cook","fullName":"James Cook","position":{"abbreviation":"RB"},"injuries":[]},
		{"id":"espn-shakir","fullName":"Khalil Shakir","position":{"abbreviation":"WR"},"injuries":[]},
		{"id":"espn-bass","fullName":"Tyler Bass","position":{"abbreviation":"K"},"injuries":[]},
		{"id":"espn-rousseau","fullName":"Greg Rousseau","position":{"abbreviation":"DE"},"injuries":[]},
		{"id":"espn-bernard","fullName":"Terrel Bernard","position":{"abbreviation":"LB"},"injuries":[]}
	]}]}`
	mustArchive(t, store, "espn", db.ArchiveRosterKey("2"), kickoff.Add(-2*time.Hour), []byte(rosterJSON))

	// Pre-kickoff Parlay-style props so CLV can be checked on new markets.
	preProps := `{
		"id":"evt-exp",
		"bookmakers":[{
			"key":"draftkings",
			"markets":[
				{"key":"player_passing_completions","outcomes":[
					{"name":"Over","description":"Josh Allen","price":-110,"point":21.5},
					{"name":"Under","description":"Josh Allen","price":-110,"point":21.5}
				]},
				{"key":"player_sacks","outcomes":[
					{"name":"Over","description":"Greg Rousseau","price":-110,"point":0.5},
					{"name":"Under","description":"Greg Rousseau","price":-110,"point":0.5}
				]}
			]
		}]
	}`
	mustArchive(t, store, "odds", db.ArchiveOddsPropsKey("g-exp"), kickoff.Add(-20*time.Minute), []byte(preProps))

	// Real-shaped ESPN box score including passing vs. defensive interceptions and half-sacks.
	boxJSON := `{
		"header":{"competitions":[{"status":{"type":{"completed":true}}}]},
		"boxscore":{"players":[{
			"team":{"abbreviation":"BUF"},
			"statistics":[
				{"name":"passing","keys":["completions/passingAttempts","passingYards","passingTouchdowns","interceptions"],"athletes":[
					{"athlete":{"id":"espn-allen","displayName":"Josh Allen"},"stats":["24/36","275","2","1"]}
				]},
				{"name":"rushing","keys":["rushingAttempts","rushingYards","rushingTouchdowns","longRushing"],"athletes":[
					{"athlete":{"id":"espn-allen","displayName":"Josh Allen"},"stats":["6","42","0","14"]},
					{"athlete":{"id":"espn-cook","displayName":"James Cook"},"stats":["16","78","2","23"]}
				]},
				{"name":"receiving","keys":["receptions","receivingYards","receivingTouchdowns","longReception","receivingTargets"],"athletes":[
					{"athlete":{"id":"espn-shakir","displayName":"Khalil Shakir"},"stats":["7","84","1","28","9"]}
				]},
				{"name":"kicking","keys":["fieldGoalsMade/fieldGoalAttempts","extraPointsMade/extraPointAttempts","totalKickingPoints"],"athletes":[
					{"athlete":{"id":"espn-bass","displayName":"Tyler Bass"},"stats":["2/2","4/4","10"]}
				]},
				{"name":"defensive","keys":["totalTackles","soloTackles","sacks"],"athletes":[
					{"athlete":{"id":"espn-rousseau","displayName":"Greg Rousseau"},"stats":["5","3","0.5"]},
					{"athlete":{"id":"espn-bernard","displayName":"Terrel Bernard"},"stats":["9","6","1.5"]}
				]},
				{"name":"interceptions","keys":["interceptions"],"athletes":[
					{"athlete":{"id":"espn-bernard","displayName":"Terrel Bernard"},"stats":["1"]}
				]}
			]
		}]}
	}`
	mustArchive(t, store, "espn", db.ArchiveSummaryKey("g-exp"), kickoff.Add(4*time.Hour), []byte(boxJSON))

	// Archive-free 2024 W1 rows for nflverse fallback checks (5 supported + 9 NeedsGrading).
	now := time.Now().UTC()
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
			PassAtt:    38,
			PassYds:    260,
			RushYds:    35,
			UpdatedAt:  now,
		},
		{
			ESPNID:     "espn-old-rb",
			Season:     2024,
			SeasonType: 2,
			WeekNum:    1,
			Team:       "KC",
			Opponent:   "BAL",
			PlayerName: "Old RB",
			Position:   "RB",
			RushTDs:    1,
			Targets:    6,
			RecTDs:     1,
			UpdatedAt:  now,
		},
	})
	require.NoError(t, err)

	csvData := strings.Join([]string{
		"source,picker,format,season,week,player,team,position,market,side,line,odds,modifier",
		// All 14 new markets graded from archived ESPN box score.
		"club,Adam,straight,2025,1,Josh Allen,BUF,QB,PASS_COMP,OVER,20.5,-110,standard",          // 24 > 20.5 -> W (lineCLV +1.0)
		"club,Adam,straight,2025,1,Josh Allen,BUF,QB,PASS_ATT,OVER,34.5,-110,standard",           // 36 > 34.5 -> W
		"club,Adam,straight,2025,1,Josh Allen,BUF,QB,PASS_INT,OVER,0.5,-110,standard",            // 1 > 0.5 -> W
		"club,Adam,straight,2025,1,Josh Allen,BUF,QB,PASS_RUSH_YDS,OVER,310.5,-110,standard",     // 275+42=317 > 310.5 -> W
		"club,Adam,straight,2025,1,James Cook,BUF,RB,LONGEST_RUSH,OVER,19.5,-110,standard",       // 23 > 19.5 -> W
		"club,Adam,straight,2025,1,James Cook,BUF,RB,RUSH_TDS,OVER,1.5,-110,standard",            // 2 > 1.5 -> W
		"club,Adam,straight,2025,1,Khalil Shakir,BUF,WR,TARGETS,OVER,8.5,-110,standard",          // 9 > 8.5 -> W
		"club,Adam,straight,2025,1,Khalil Shakir,BUF,WR,LONGEST_REC,OVER,25.5,-110,standard",     // 28 > 25.5 -> W
		"club,Adam,straight,2025,1,Khalil Shakir,BUF,WR,REC_TDS,OVER,0.5,-110,standard",          // 1 > 0.5 -> W
		"club,Adam,straight,2025,1,Tyler Bass,BUF,K,FG_MADE,OVER,1.5,-110,standard",              // 2 > 1.5 -> W
		"club,Adam,straight,2025,1,Tyler Bass,BUF,K,XP_MADE,OVER,3.5,-110,standard",              // 4 > 3.5 -> W
		"club,Adam,straight,2025,1,Greg Rousseau,BUF,DE,SACKS,OVER,0.5,-110,standard",            // 0.5 == 0.5 -> Push (lineCLV 0.0)
		"club,Adam,straight,2025,1,Terrel Bernard,BUF,LB,SOLO_TACKLES,OVER,5.5,-110,standard",    // 6 > 5.5 -> W
		"club,Adam,straight,2025,1,Terrel Bernard,BUF,LB,TACKLES_ASSISTS,OVER,8.5,-110,standard", // 9 > 8.5 -> W
		// Defensive interception must NOT bleed into Terrel Bernard's passing interceptions.
		"club,Adam,straight,2025,1,Terrel Bernard,BUF,LB,PASS_INT,UNDER,0.5,-110,standard", // 0 < 0.5 -> W
		// 5 reusable nflverse fallback markets on archive-free 2024 W1.
		"club,Adam,straight,2024,1,Old QB,KC,QB,PASS_ATT,OVER,35.5,-110,standard",       // 38 > 35.5 -> W
		"club,Adam,straight,2024,1,Old QB,KC,QB,PASS_RUSH_YDS,OVER,290.5,-110,standard", // 295 > 290.5 -> W
		"club,Adam,straight,2024,1,Old RB,KC,RB,RUSH_TDS,OVER,0.5,-110,standard",        // 1 > 0.5 -> W
		"club,Adam,straight,2024,1,Old RB,KC,RB,TARGETS,OVER,5.5,-110,standard",         // 6 > 5.5 -> W
		"club,Adam,straight,2024,1,Old RB,KC,RB,REC_TDS,OVER,0.5,-110,standard",         // 1 > 0.5 -> W
		// Archive-only markets on archive-free 2024 W1 -> NeedsGrading.
		"club,Adam,straight,2024,1,Old QB,KC,QB,PASS_COMP,OVER,20.5,-110,standard",
		"club,Adam,straight,2024,1,Old RB,KC,RB,LONGEST_RUSH,OVER,15.5,-110,standard",
		"club,Adam,straight,2024,1,Old RB,KC,RB,SACKS,OVER,0.5,-110,standard",
	}, "\n")

	parsed, err := picks.ParseCSV(strings.NewReader(csvData))
	require.NoError(t, err)

	report, err := picks.Evaluate(ctx, store, parsed, picks.Options{})
	require.NoError(t, err)

	assert.Equal(t, len(parsed), report.Coverage.RowsParsed)
	assert.Equal(t, 15, report.Coverage.GradedArchive)
	assert.Equal(t, 5, report.Coverage.GradedNFLverse)
	assert.Equal(t, 3, report.Coverage.NeedsGrading)
	assert.Equal(t, 0, report.Coverage.UnmatchedPlayer)
	assert.Equal(t, 19, report.Overall.Won)
	assert.Equal(t, 1, report.Overall.Push)
	assert.Equal(t, 0, report.Overall.Lost)
	assert.Equal(t, 2, report.Coverage.CLVLineSamples)
}

func seedDualGradingFixture(t *testing.T, store *db.Store) {
	t.Helper()
	ctx := t.Context()

	week1, err := store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)

	kickoff := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	homeScore, awayScore := 31, 24
	_, err = store.UpsertGame(ctx, db.Game{
		ID:         "g1",
		WeekID:     week1.ID,
		HomeTeam:   "BUF",
		HomeESPNID: "2",
		AwayTeam:   "MIA",
		HomeName:   "Buffalo Bills",
		AwayName:   "Miami Dolphins",
		Kickoff:    kickoff,
		Status:     db.GameFinal,
		HomeScore:  &homeScore,
		AwayScore:  &awayScore,
	})
	require.NoError(t, err)

	// Pre-kickoff BUF roster with all 5 positions.
	bufRoster := `{"athletes":[{"items":[
		{"id":"espn-allen","fullName":"Josh Allen","position":{"abbreviation":"QB"},"injuries":[]},
		{"id":"espn-cook","fullName":"James Cook","position":{"abbreviation":"RB"},"injuries":[]},
		{"id":"espn-shakir","fullName":"Khalil Shakir","position":{"abbreviation":"WR"},"injuries":[]},
		{"id":"espn-kincaid","fullName":"Dalton Kincaid","position":{"abbreviation":"TE"},"injuries":[]},
		{"id":"espn-bass","fullName":"Tyler Bass","position":{"abbreviation":"K"},"injuries":[]}
	]}]}`
	mustArchive(t, store, "espn", db.ArchiveRosterKey("2"), kickoff.Add(-2*time.Hour), []byte(bufRoster))

	// Pre-kickoff game lines.
	preLines := `[{
		"id":"evt-buf-mia",
		"commence_time":"2025-09-07T17:00:00Z",
		"home_team":"Buffalo Bills",
		"away_team":"Miami Dolphins",
		"bookmakers":[{
			"key":"pinnacle",
			"markets":[{
				"key":"spreads",
				"outcomes":[
					{"name":"Buffalo Bills","price":-110,"point":-3.5},
					{"name":"Miami Dolphins","price":-110,"point":3.5}
				]
			}]
		}]
	}]`
	mustArchive(t, store, "odds", db.ArchiveOddsLinesKey, kickoff.Add(-30*time.Minute), []byte(preLines))

	// Pre-kickoff player props for all 5 positions.
	preProps := `{
		"id":"evt-buf-mia",
		"bookmakers":[{
			"key":"pinnacle",
			"markets":[
				{"key":"player_pass_yds","outcomes":[
					{"name":"Over","description":"Josh Allen","price":-110,"point":245.5},
					{"name":"Under","description":"Josh Allen","price":-110,"point":245.5}
				]},
				{"key":"player_rush_reception_yds","outcomes":[
					{"name":"Over","description":"James Cook","price":-115,"point":89.5},
					{"name":"Under","description":"James Cook","price":-105,"point":89.5}
				]},
				{"key":"player_rush_yds","outcomes":[
					{"name":"Over","description":"James Cook","price":-110,"point":64.5},
					{"name":"Under","description":"James Cook","price":-110,"point":64.5}
				]},
				{"key":"player_reception_yds","outcomes":[
					{"name":"Over","description":"Khalil Shakir","price":-115,"point":54.5},
					{"name":"Under","description":"Khalil Shakir","price":-105,"point":54.5}
				]},
				{"key":"player_receptions","outcomes":[
					{"name":"Over","description":"Dalton Kincaid","price":-110,"point":4.5},
					{"name":"Under","description":"Dalton Kincaid","price":-110,"point":4.5}
				]},
				{"key":"player_kicking_points","outcomes":[
					{"name":"Over","description":"Tyler Bass","price":-110,"point":7.5},
					{"name":"Under","description":"Tyler Bass","price":-110,"point":7.5}
				]}
			]
		}]
	}`
	mustArchive(t, store, "odds", db.ArchiveOddsPropsKey("g1"), kickoff.Add(-20*time.Minute), []byte(preProps))

	// Final ESPN box score for g1.
	boxJSON := `{
		"header":{"competitions":[{"status":{"type":{"completed":true}}}]},
		"boxscore":{"players":[{
			"team":{"abbreviation":"BUF"},
			"statistics":[
				{"name":"passing","keys":["passingYards","passingTouchdowns"],"athletes":[
					{"athlete":{"id":"espn-allen","displayName":"Josh Allen"},"stats":["275","2"]}
				]},
				{"name":"rushing","keys":["rushingAttempts","rushingYards","rushingTouchdowns"],"athletes":[
					{"athlete":{"id":"espn-cook","displayName":"James Cook"},"stats":["15","68","1"]}
				]},
				{"name":"receiving","keys":["receptions","receivingYards","receivingTouchdowns"],"athletes":[
					{"athlete":{"id":"espn-cook","displayName":"James Cook"},"stats":["3","24","0"]},
					{"athlete":{"id":"espn-shakir","displayName":"Khalil Shakir"},"stats":["6","72","1"]},
					{"athlete":{"id":"espn-kincaid","displayName":"Dalton Kincaid"},"stats":["4","38","0"]}
				]},
				{"name":"kicking","keys":["totalKickingPoints"],"athletes":[
					{"athlete":{"id":"espn-bass","displayName":"Tyler Bass"},"stats":["9"]}
				]}
			]
		}]}
	}`
	mustArchive(t, store, "espn", db.ArchiveSummaryKey("g1"), kickoff.Add(4*time.Hour), []byte(boxJSON))

	// Archive-free 2024 W1 rows in nflverse_player_weeks + alias.
	now := time.Now().UTC()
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
			UpdatedAt:  now,
		},
		{
			ESPNID:     "espn-nabers",
			Season:     2024,
			SeasonType: 2,
			WeekNum:    1,
			Team:       "NYG",
			Opponent:   "MIN",
			PlayerName: "Malik Nabers",
			Position:   "WR",
			RecYds:     66,
			RecTDs:     1,
			UpdatedAt:  now,
		},
	})
	require.NoError(t, err)

	_, err = store.UpsertNFLversePlayerAliases(ctx, []db.NFLversePlayerAlias{
		{
			ESPNID:    "espn-nabers",
			NormName:  db.NormalizePlayerName("M. Nabers"),
			UpdatedAt: now,
		},
	})
	require.NoError(t, err)
}

func mustArchive(t *testing.T, store *db.Store, source, key string, fetchedAt time.Time, body []byte) {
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

func findLegSummary(t *testing.T, rows []picks.LegSummary, source, picker, format string) picks.LegSummary {
	t.Helper()
	for _, r := range rows {
		if r.Source == source && r.Picker == picker && r.Format == format {
			return r
		}
	}
	t.Fatalf("leg summary not found: source=%q picker=%q format=%q", source, picker, format)
	return picks.LegSummary{}
}

func findSlipSummary(
	t *testing.T,
	rows []picks.SlipSummary,
	source, picker, format, slipType string,
) picks.SlipSummary {
	t.Helper()
	for _, r := range rows {
		if r.Source == source && r.Picker == picker && r.Format == format && r.SlipType == slipType {
			return r
		}
	}
	t.Fatalf("slip summary not found: source=%q picker=%q format=%q slipType=%q", source, picker, format, slipType)
	return picks.SlipSummary{}
}
