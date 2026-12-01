package replay_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/replay"
)

func newTestStore(t *testing.T) *db.Store {
	t.Helper()
	database, err := db.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	require.NoError(t, db.Migrate(t.Context(), database))
	store := db.NewStore(database)
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func seedGroupAndMember(t *testing.T, store *db.Store, name string) (db.Group, db.User) {
	t.Helper()
	ctx := t.Context()
	user, err := store.CreateUserWithIdentity(ctx, name, name+"@example.com", "sub-"+name, "")
	require.NoError(t, err)
	group, err := store.Create(ctx, user.ID, "Group "+name)
	require.NoError(t, err)
	return group, user
}

func mustArchiveResponse(
	t *testing.T,
	store *db.Store,
	source, key string,
	fetchedAt time.Time,
	body []byte,
) {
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

func TestLoadDatasetLeakageGuard(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	group, user := seedGroupAndMember(t, store, "ada")
	week4, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 4)
	require.NoError(t, err)

	kickoff := time.Date(2025, 10, 5, 17, 0, 0, 0, time.UTC)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:         "g4",
		WeekID:     week4.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "MIA",
		HomeName:   "Buffalo Bills",
		AwayName:   "Miami Dolphins",
		HomeESPNID: "2",
		AwayESPNID: "15",
		Kickoff:    kickoff,
		Status:     db.GameFinal,
		Indoor:     false,
		WindMPH:    new(12.0),
	})
	require.NoError(t, err)

	_, err = store.UpsertNfeloGames(ctx, []db.NfeloGame{
		{
			GameID:      "g4",
			HomeSpread:  -6.5,
			HomeWinProb: 0.72,
			HomeQB:      "Josh Allen",
			AwayQB:      "Tua Tagovailoa",
		},
	})
	require.NoError(t, err)

	// Seed nflverse team and player weeks for Week 1..3 (valid prior) AND Week 4..6 (future/current leakage).
	var teamRows []db.NFLverseTeamWeek
	var playerRows []db.NFLversePlayerWeek
	for w := 1; w <= 6; w++ {
		defPass := 0.25 // favorable/weak pass defense before Week 4
		snap := 0.80
		if w >= 4 {
			defPass = -0.90 // poisoned future EPA
			snap = 0.10     // poisoned future snap share
		}
		teamRows = append(teamRows,
			db.NFLverseTeamWeek{
				Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: w,
				Team: "MIA", DefPassEPAAllowed: defPass, PlaysPerGame: 64, PassRate: 0.58,
			},
			db.NFLverseTeamWeek{
				Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: w,
				Team: "BUF", DefPassEPAAllowed: -0.05, PlaysPerGame: 65, PassRate: 0.56,
			},
		)
		playerRows = append(playerRows, db.NFLversePlayerWeek{
			Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: w,
			ESPNID: "espn-wr1", Team: "BUF",
			OffensePct: snap, TargetShare: 0.22,
		})
	}
	_, err = store.UpsertNFLverseTeamWeeks(ctx, teamRows)
	require.NoError(t, err)
	_, err = store.UpsertNFLversePlayerWeeks(ctx, playerRows)
	require.NoError(t, err)

	// Poison live overwritten player_gamelogs and roster_players tables.
	poisonedLog, _ := json.Marshal(map[string][]float64{"REC_YDS": {999, 999, 999, 999, 999}})
	require.NoError(t, store.UpsertPlayerGameLog(ctx, db.PlayerGameLog{
		AthleteID:   "espn-wr1",
		GamesPlayed: 5,
		StatsJSON:   string(poisonedLog),
		UpdatedAt:   kickoff.Add(24 * time.Hour),
	}))
	require.NoError(t, store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{AthleteID: "espn-wr2", Team: "BUF", FullName: "Live Poison WR", Position: "WR", InjuryStatus: "Out"},
	}))

	// Archive pre-kickoff gamelog (65, 62, 60, 58, 55) and post-kickoff gamelog (1, 1, 1, 1, 1).
	preGamelog := `{"names":["receivingYards"],"labels":["YDS"],"categories":[{"name":"receiving","count":1}],"seasonTypes":[{"displayName":"Regular Season","categories":[{"displayName":"Regular Season","splitType":"0","events":[{"eventId":"1","stats":["65"]},{"eventId":"2","stats":["62"]},{"eventId":"3","stats":["60"]},{"eventId":"4","stats":["58"]},{"eventId":"5","stats":["55"]}]}]}]}`
	postGamelog := `{"names":["receivingYards"],"labels":["YDS"],"categories":[{"name":"receiving","count":1}],"seasonTypes":[{"displayName":"Regular Season","categories":[{"displayName":"Regular Season","splitType":"0","events":[{"eventId":"6","stats":["1"]}]}]}]}`
	mustArchiveResponse(t, store, "espn", "espn:gamelog:espn-wr1", kickoff.Add(-2*time.Hour), []byte(preGamelog))
	mustArchiveResponse(t, store, "espn", "espn:gamelog:espn-wr1", kickoff.Add(1*time.Hour), []byte(postGamelog))
	// Exact kickoff timestamp must also be excluded (strictly fetched_at < kickoff).
	mustArchiveResponse(t, store, "espn", "espn:gamelog:espn-wr1", kickoff, []byte(postGamelog))

	preRoster := `{"athletes":[{"items":[{"id":"espn-wr1","fullName":"Khalil Shakir","position":{"abbreviation":"WR"},"injuries":[]},{"id":"espn-wr3","fullName":"Prekickoff Out WR","position":{"abbreviation":"WR"},"injuries":[{"status":"Out"}]}]}]}`
	postRoster := `{"athletes":[{"items":[{"id":"espn-wr1","fullName":"Khalil Shakir","position":{"abbreviation":"RB"},"injuries":[]}]}]}`
	mustArchiveResponse(t, store, "espn", "espn:roster:2", kickoff.Add(-1*time.Hour), []byte(preRoster))
	mustArchiveResponse(t, store, "espn", "espn:roster:2", kickoff.Add(1*time.Hour), []byte(postRoster))

	preSummary := `{"injuries":[{"team":{"id":"2","displayName":"Buffalo Bills","abbreviation":"BUF"},"injuries":[{"status":"Out","athlete":{"id":"espn-wr3","fullName":"Prekickoff Out WR","position":{"abbreviation":"WR"}}}]}]}`
	mustArchiveResponse(t, store, "espn", "espn:summary:g4", kickoff.Add(-30*time.Minute), []byte(preSummary))
	mustArchiveResponse(t, store, "odds", "odds:lines", kickoff.Add(-30*time.Minute), []byte(`[]`))

	// Create and grade a slip in Week 4.
	slip, err := store.CreateSlip(
		ctx,
		group.ID,
		week4.ID,
		nil,
		"Week 4 Slip",
		db.SlateScopeFullWeek,
		2,
		[]int64{user.ID},
	)
	require.NoError(t, err)
	leg, err := store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     user.ID,
		GameID:     new("g4"),
		MarketType: "REC_YDS",
		Selection:  "Khalil Shakir Over 54.5 Rec Yds",
		Team:       new("BUF"),
		PlayerName: new("Khalil Shakir"),
		PlayerID:   new("espn-wr1"),
		Side:       new("OVER"),
		Line:       new(54.5),
		Odds:       -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, leg.ID, parlay.Won, "test"))
	require.NoError(t, store.SetSlipGrade(ctx, slip.ID, parlay.Won, db.SlipGraded))

	ds, err := replay.LoadDataset(ctx, store, replay.ReplayFilter{})
	require.NoError(t, err)
	require.Len(t, ds.Weeks, 1)

	w := ds.Weeks[0]
	assert.Equal(t, 2025, w.Season)
	assert.Equal(t, 4, w.WeekNum)

	// Gamelog came from pre-kickoff archive, NOT live player_gamelogs (999) or post-kickoff archive (1).
	ps, ok := w.Stats["espn-wr1"]
	require.True(t, ok)
	assert.Equal(t, []float64{65, 62, 60, 58, 55}, ps.Games["REC_YDS"])
	assert.Equal(t, "WR", ps.Position)

	// Prior nflverse usage used Weeks 1..3 (OffensePct = 0.80), ignoring Weeks 4..6 (0.10).
	require.NotNil(t, ps.Usage)
	assert.InDelta(t, 0.80, ps.Usage.SeasonSnapAvg, 1e-9)

	// Prior nflverse team EPA used Weeks 1..3 (MIA DefPassEPAAllowed = 0.25), ignoring Weeks 4..6 (-0.90).
	g, ok := w.Games["g4"]
	require.True(t, ok)
	require.NotNil(t, g.AwayEPA)
	assert.InDelta(t, 0.25, g.AwayEPA.DefPassEPAAllowed, 1e-9)
	require.NotNil(t, g.Nfelo)
	assert.InDelta(t, -6.5, g.Nfelo.HomeSpread, 1e-9)

	// Injuries came from pre-kickoff archive, NOT live roster_players ("Live Poison WR").
	require.NotEmpty(t, g.Injuries["BUF"])
	assert.Equal(t, "Prekickoff Out WR", g.Injuries["BUF"][0].FullName)

	assert.Equal(t, replay.DataCoverage{
		TotalLegs:    1,
		WithGameLogs: 1,
		WithInjuries: 1,
		WithNFLVerse: 1,
		WithNfelo:    1,
		WithOdds:     1,
	}, ds.Coverage)
}

func TestLoadDatasetFailSoftAndFilters(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	group1, user1 := seedGroupAndMember(t, store, "ada")
	group2, user2 := seedGroupAndMember(t, store, "ben")

	w2, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 2)
	require.NoError(t, err)
	w5, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 5)
	require.NoError(t, err)

	_, err = store.UpsertGame(ctx, db.Game{
		ID: "g2", WeekID: w2.ID, HomeTeam: "KC", AwayTeam: "LV",
		HomeName: "Chiefs", AwayName: "Raiders",
		Kickoff: time.Date(2025, 9, 14, 17, 0, 0, 0, time.UTC), Status: db.GameFinal,
	})
	require.NoError(t, err)
	_, err = store.UpsertGame(ctx, db.Game{
		ID: "g5", WeekID: w5.ID, HomeTeam: "KC", AwayTeam: "BUF",
		HomeName: "Chiefs", AwayName: "Bills",
		Kickoff: time.Date(2025, 10, 12, 20, 0, 0, 0, time.UTC), Status: db.GameFinal,
	})
	require.NoError(t, err)

	// Slip in Week 2 for group 1 with no archive/nflverse/nfelo data.
	s2, err := store.CreateSlip(ctx, group1.ID, w2.ID, nil, "W2", db.SlateScopeFullWeek, 1, []int64{user1.ID})
	require.NoError(t, err)
	l2, err := store.CreateLeg(ctx, db.Leg{
		SlipID: s2.ID, UserID: user1.ID, GameID: new("g2"),
		MarketType: "SPREAD", Selection: "KC -3.5", Team: new("KC"), Side: new("TEAM"), Line: new(-3.5), Odds: -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, l2.ID, parlay.Lost, "test"))
	require.NoError(t, store.SetSlipGrade(ctx, s2.ID, parlay.Lost, db.SlipGraded))

	// Slip in Week 5 for group 2.
	s5, err := store.CreateSlip(ctx, group2.ID, w5.ID, nil, "W5", db.SlateScopeFullWeek, 1, []int64{user2.ID})
	require.NoError(t, err)
	l5, err := store.CreateLeg(ctx, db.Leg{
		SlipID: s5.ID, UserID: user2.ID, GameID: new("g5"),
		MarketType: "SPREAD", Selection: "BUF +2.5", Team: new("BUF"), Side: new("TEAM"), Line: new(2.5), Odds: -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, l5.ID, parlay.Won, "test"))
	require.NoError(t, store.SetSlipGrade(ctx, s5.ID, parlay.Won, db.SlipGraded))

	// Unfiltered: fails soft on missing signals and loads both weeks.
	dsAll, err := replay.LoadDataset(ctx, store, replay.ReplayFilter{})
	require.NoError(t, err)
	require.Len(t, dsAll.Weeks, 2)
	assert.Equal(t, 2, dsAll.Coverage.TotalLegs)
	assert.Zero(t, dsAll.Coverage.WithGameLogs)
	assert.Zero(t, dsAll.Coverage.WithInjuries)
	assert.Zero(t, dsAll.Coverage.WithNFLVerse)
	assert.Zero(t, dsAll.Coverage.WithNfelo)

	// Week range filter.
	dsW5, err := replay.LoadDataset(ctx, store, replay.ReplayFilter{Season: 2025, FromWeek: 4, ToWeek: 6})
	require.NoError(t, err)
	require.Len(t, dsW5.Weeks, 1)
	assert.Equal(t, 5, dsW5.Weeks[0].WeekNum)

	// Group filter.
	dsG1, err := replay.LoadDataset(ctx, store, replay.ReplayFilter{GroupID: group1.ID})
	require.NoError(t, err)
	require.Len(t, dsG1.Weeks, 1)
	assert.Equal(t, 2, dsG1.Weeks[0].WeekNum)

	// Verify context cancellation / clean error handling isn't needed for normal path,
	// and verify background context works.
	_ = context.Background()
}

func TestLoadDatasetJSON(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	want := replay.ReplayDataset{
		Coverage: replay.DataCoverage{
			TotalLegs:    2,
			WithGameLogs: 1,
			WithNfelo:    2,
		},
		Weeks: []replay.ReplayedWeek{
			{
				Season:   2025,
				WeekNum:  3,
				WeekType: "REG",
				Games: map[string]analyzer.Game{
					"g1": {ID: "g1", Home: "BUF", Away: "MIA", Indoor: true},
				},
				Stats: map[string]analyzer.PlayerStats{
					"p1": {Position: "WR", Games: map[string][]float64{"REC_YDS": {70, 65, 60, 55, 50}}},
				},
				Slips: []replay.ReplayedSlip{
					{
						SlipID:       10,
						Result:       parlay.Won,
						CombinedOdds: 2.0,
						Legs: []replay.ReplayedLeg{
							{
								Leg: analyzer.Leg{
									ID: 1, GameID: "g1", Market: "REC_YDS",
									Team: "BUF", PlayerID: "p1", Side: "OVER", Line: new(55.5), Odds: 100,
								},
								Result:      parlay.Won,
								DecimalOdds: 2.0,
							},
						},
					},
				},
			},
		},
	}

	raw, err := json.Marshal(want)
	require.NoError(t, err)
	validPath := filepath.Join(dir, "dataset.json")
	require.NoError(t, os.WriteFile(validPath, raw, 0o600))

	got, err := replay.LoadDatasetJSON(validPath)
	require.NoError(t, err)
	assert.Equal(t, want, got)

	// Missing coverage.total_legs falls back to counting legs in weeks.
	noCovPath := filepath.Join(dir, "no_cov.json")
	noCov := want
	noCov.Coverage = replay.DataCoverage{}
	rawNoCov, err := json.Marshal(noCov)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(noCovPath, rawNoCov, 0o600))

	gotNoCov, err := replay.LoadDatasetJSON(noCovPath)
	require.NoError(t, err)
	assert.Equal(t, 1, gotNoCov.Coverage.TotalLegs)

	// Error cases: missing file and invalid JSON.
	_, err = replay.LoadDatasetJSON(filepath.Join(dir, "missing.json"))
	require.Error(t, err)

	badPath := filepath.Join(dir, "bad.json")
	require.NoError(t, os.WriteFile(badPath, []byte("{not-json"), 0o600))
	_, err = replay.LoadDatasetJSON(badPath)
	require.Error(t, err)
}

func TestLoadDatasetMultiGameSlateAndCoverageParity(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	database, err := db.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	require.NoError(t, db.Migrate(ctx, database))
	store := db.NewStore(database)
	t.Cleanup(func() { _ = store.Close() })

	group, user := seedGroupAndMember(t, store, "ada")
	week3, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 3)
	require.NoError(t, err)

	earlyKickoff := time.Date(2025, 9, 21, 17, 0, 0, 0, time.UTC)
	lateKickoff := time.Date(2025, 9, 21, 20, 25, 0, 0, time.UTC)

	// g1: referenced by settled leg with Odds: -110 (no archived odds needed for WithOdds).
	// g2: referenced by settled leg with Odds: 0 (relies on metadata-only archived props check).
	// g3: referenced by settled leg with Odds: 0 (no pre-kickoff odds, only post-kickoff odds:lines).
	// g4: unreferenced game on the same week's slate (its archived injuries/odds must not be read).
	games := []db.Game{
		{
			ID: "g1", WeekID: week3.ID, HomeTeam: "BUF", AwayTeam: "MIA",
			HomeName: "Buffalo Bills", AwayName: "Miami Dolphins",
			HomeESPNID: "2", AwayESPNID: "15", Kickoff: earlyKickoff, Status: db.GameFinal,
		},
		{
			ID: "g2", WeekID: week3.ID, HomeTeam: "KC", AwayTeam: "LV",
			HomeName: "Kansas City Chiefs", AwayName: "Las Vegas Raiders",
			HomeESPNID: "12", AwayESPNID: "13", Kickoff: earlyKickoff, Status: db.GameFinal,
		},
		{
			ID: "g3", WeekID: week3.ID, HomeTeam: "PHI", AwayTeam: "DAL",
			HomeName: "Philadelphia Eagles", AwayName: "Dallas Cowboys",
			HomeESPNID: "21", AwayESPNID: "6", Kickoff: lateKickoff, Status: db.GameFinal,
		},
		{
			ID: "g4", WeekID: week3.ID, HomeTeam: "SF", AwayTeam: "SEA",
			HomeName: "San Francisco 49ers", AwayName: "Seattle Seahawks",
			HomeESPNID: "25", AwayESPNID: "26", Kickoff: earlyKickoff, Status: db.GameFinal,
		},
	}
	for _, g := range games {
		_, err = store.UpsertGame(ctx, g)
		require.NoError(t, err)
	}

	// Seed overlapping summary + roster injuries for g1 to verify parity with analyzer.MergeGameInjuries.
	g1Summary := `{"injuries":[{"team":{"id":"2","displayName":"Buffalo Bills","abbreviation":"BUF"},` +
		`"injuries":[{"status":"Questionable","athlete":{"id":"buf-wr1","fullName":"Summary WR",` +
		`"position":{"abbreviation":"WR"}}}]}]}`
	g1Roster := `{"athletes":[{"items":[{"id":"buf-wr1","fullName":"Summary WR","position":{"abbreviation":"WR"},` +
		`"injuries":[{"status":"Out"}]},{"id":"buf-qb2","fullName":"Roster Only QB",` +
		`"position":{"abbreviation":"QB"},"injuries":[{"status":"Doubtful"}]}]}]}`
	mustArchiveResponse(
		t, store, "espn", db.ArchiveSummaryKey("g1"), earlyKickoff.Add(-30*time.Minute), []byte(g1Summary),
	)
	mustArchiveResponse(
		t, store, "espn", db.ArchiveRosterKey("2"), earlyKickoff.Add(-30*time.Minute), []byte(g1Roster),
	)

	// Unreferenced game g4 has archived injuries and odds, which LoadDataset must skip.
	g4Summary := `{"injuries":[{"team":{"id":"25","displayName":"San Francisco 49ers","abbreviation":"SF"},` +
		`"injuries":[{"status":"Out","athlete":{"id":"sf-rb1","fullName":"Unreferenced RB",` +
		`"position":{"abbreviation":"RB"}}}]}]}`
	mustArchiveResponse(
		t, store, "espn", db.ArchiveSummaryKey("g4"), earlyKickoff.Add(-30*time.Minute), []byte(g4Summary),
	)
	mustArchiveResponse(
		t, store, "odds", db.ArchiveOddsPropsKey("g4"), earlyKickoff.Add(-30*time.Minute), []byte(`not-json`),
	)

	// g2 has Odds: 0 on its leg; metadata-only check must match pre-kickoff odds:props:g2 without parsing JSON.
	mustArchiveResponse(
		t, store, "odds", db.ArchiveOddsPropsKey("g2"),
		earlyKickoff.Add(-15*time.Minute), []byte(`metadata-only-body`),
	)

	// Post-kickoff odds:lines at lateKickoff + 5m must NOT satisfy g3 (nor g1/g2).
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsLinesKey, lateKickoff.Add(5*time.Minute), []byte(`[]`))

	// Create a settled slip referencing g1, g2, g3 (leaving g4 unreferenced), plus an ungraded slip referencing g4.
	settledSlip, err := store.CreateSlip(
		ctx, group.ID, week3.ID, nil, "Settled Multi-Game", db.SlateScopeFullWeek, 3, []int64{user.ID},
	)
	require.NoError(t, err)

	legs := []db.Leg{
		{
			SlipID:     settledSlip.ID,
			UserID:     user.ID,
			GameID:     new("g1"),
			MarketType: "SPREAD",
			Selection:  "BUF -3.5",
			Team:       new("BUF"),
			Side:       new("TEAM"),
			Line:       new(-3.5),
			Odds:       -110,
		},
		{
			SlipID: settledSlip.ID, UserID: user.ID, GameID: new("g2"),
			MarketType: "SPREAD", Selection: "KC -2.5", Team: new("KC"), Side: new("TEAM"), Line: new(-2.5), Odds: 0,
		},
		{
			SlipID: settledSlip.ID, UserID: user.ID, GameID: new("g3"),
			MarketType: "SPREAD", Selection: "PHI -1.5", Team: new("PHI"), Side: new("TEAM"), Line: new(-1.5), Odds: 0,
		},
	}
	for i, l := range legs {
		created, createErr := store.CreateLeg(ctx, l)
		require.NoError(t, createErr)
		if i > 0 {
			// CreateLeg defaults Odds==0 to DefaultLegOdds (-110); clear it in SQL to test archived-odds fallback.
			_, updateErr := database.ExecContext(ctx, "UPDATE legs SET odds = 0 WHERE id = ?", created.ID)
			require.NoError(t, updateErr)
		}
		require.NoError(t, store.SetLegResult(ctx, created.ID, parlay.Won, "test"))
	}
	require.NoError(t, store.SetSlipGrade(ctx, settledSlip.ID, parlay.Won, db.SlipGraded))

	// Ungraded slip on g4 must not pull g4 into referencedGames.
	openSlip, err := store.CreateSlip(
		ctx, group.ID, week3.ID, nil, "Open Slip", db.SlateScopeFullWeek, 1, []int64{user.ID},
	)
	require.NoError(t, err)
	_, err = store.CreateLeg(ctx, db.Leg{
		SlipID: openSlip.ID, UserID: user.ID, GameID: new("g4"),
		MarketType: "SPREAD", Selection: "SF -4.5", Team: new("SF"), Side: new("TEAM"), Line: new(-4.5), Odds: -110,
	})
	require.NoError(t, err)

	ds, err := replay.LoadDataset(ctx, store, replay.ReplayFilter{})
	require.NoError(t, err)
	require.Len(t, ds.Weeks, 1)

	w := ds.Weeks[0]
	// Unreferenced game g4 did not load archived injuries.
	assert.Empty(t, w.Games["g4"].Injuries)

	// Injury merging on g1 matches analyzer.MergeGameInjuries identically.
	liveGame := db.Game{
		ID:       "g1",
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		InjuriesJSON: new(
			`[{"team":{"id":"2","displayName":"Buffalo Bills","abbreviation":"BUF"},"injuries":[{"status":"Questionable","athlete":{"id":"buf-wr1","fullName":"Summary WR","position":{"abbreviation":"WR"}}}]}]`,
		),
	}
	liveRosters := []db.RosterPlayer{
		{AthleteID: "buf-wr1", Team: "BUF", FullName: "Summary WR", Position: "WR", InjuryStatus: "Out"},
		{AthleteID: "buf-qb2", Team: "BUF", FullName: "Roster Only QB", Position: "QB", InjuryStatus: "Doubtful"},
	}
	expectedLive := analyzer.MergeGameInjuries(liveGame, liveRosters)
	require.Len(t, w.Games["g1"].Injuries["BUF"], len(expectedLive["BUF"]))
	for i, wantInj := range expectedLive["BUF"] {
		gotInj := w.Games["g1"].Injuries["BUF"][i]
		assert.Equal(t, wantInj.AthleteID, gotInj.AthleteID)
		assert.Equal(t, wantInj.FullName, gotInj.FullName)
		assert.Equal(t, wantInj.Position, gotInj.Position)
		assert.Equal(t, wantInj.Status, gotInj.Status)
	}

	// Coverage parity: TotalLegs=3, WithInjuries=1 (g1 only), WithOdds=2 (g1 via Odds:-110, g2 via metadata-only props).
	assert.Equal(t, replay.DataCoverage{
		TotalLegs:    3,
		WithInjuries: 1,
		WithOdds:     2,
	}, ds.Coverage)
}

func TestLoadDatasetEarlyBustedSlip(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	group, user := seedGroupAndMember(t, store, "ada")
	week1, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)

	kickoff := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	_, err = store.UpsertGame(ctx, db.Game{
		ID: "g1", WeekID: week1.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		HomeName: "Buffalo Bills", AwayName: "Miami Dolphins",
		Kickoff: kickoff, Status: db.GameFinal,
	})
	require.NoError(t, err)

	slip, err := store.CreateSlip(
		ctx, group.ID, week1.ID, nil, "Early Bust", db.SlateScopeFullWeek, 4, []int64{user.ID},
	)
	require.NoError(t, err)

	legSpecs := []struct {
		selection string
		odds      int
		result    parlay.Result
	}{
		{selection: "BUF -3.5", odds: -110, result: parlay.Lost},
		{selection: "MIA +3.5", odds: 150, result: parlay.Pending},
		{selection: "OVER 45.5", odds: 200, result: parlay.Pending},
		{selection: "UNDER 45.5", odds: -120, result: parlay.NeedsGrading},
	}
	for _, spec := range legSpecs {
		leg, createErr := store.CreateLeg(ctx, db.Leg{
			SlipID:     slip.ID,
			UserID:     user.ID,
			GameID:     new("g1"),
			MarketType: "SPREAD",
			Selection:  spec.selection,
			Team:       new("BUF"),
			Side:       new("TEAM"),
			Line:       new(-3.5),
			Odds:       spec.odds,
		})
		require.NoError(t, createErr)
		if spec.result != parlay.Pending {
			require.NoError(t, store.SetLegResult(ctx, leg.ID, spec.result, "test"))
		}
	}
	require.NoError(t, store.SetSlipGrade(ctx, slip.ID, parlay.Lost, db.SlipGraded))

	ds, err := replay.LoadDataset(ctx, store, replay.ReplayFilter{})
	require.NoError(t, err)
	require.Len(t, ds.Weeks, 1)
	require.Len(t, ds.Weeks[0].Slips, 1)

	replayed := ds.Weeks[0].Slips[0]
	assert.Equal(t, parlay.Lost, replayed.Result)
	require.Len(t, replayed.Legs, 4)
	assert.Equal(t, parlay.Lost, replayed.Legs[0].Result)
	assert.Equal(t, parlay.Pending, replayed.Legs[1].Result)
	assert.Equal(t, parlay.Pending, replayed.Legs[2].Result)
	assert.Equal(t, parlay.NeedsGrading, replayed.Legs[3].Result)

	// CombinedOdds must only include counting settled legs (the single -110 Lost leg).
	assert.InDelta(t, parlay.AmericanToDecimal(-110), replayed.CombinedOdds, 1e-9)
	assert.Equal(t, 4, ds.Coverage.TotalLegs)
	assert.Equal(t, 4, ds.Coverage.WithOdds)
}

func TestLoadDatasetReconstructsSharpAndIsolatesPreKickoff(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	group, user := seedGroupAndMember(t, store, "sharp")
	week2, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 2)
	require.NoError(t, err)

	kickoff := time.Date(2025, 9, 14, 17, 0, 0, 0, time.UTC)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:         "g1",
		WeekID:     week2.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "MIA",
		HomeName:   "Buffalo Bills",
		AwayName:   "Miami Dolphins",
		HomeESPNID: "2",
		AwayESPNID: "15",
		Kickoff:    kickoff,
		Status:     db.GameFinal,
	})
	require.NoError(t, err)

	// Second game on the same slate matched via OddsEventID, sharing the same odds:lines BodySHA256.
	_, err = store.UpsertGame(ctx, db.Game{
		ID:          "g2",
		WeekID:      week2.ID,
		OddsEventID: new("evt-kc-bal"),
		HomeTeam:    "KC",
		AwayTeam:    "BAL",
		HomeName:    "Kansas City Chiefs",
		AwayName:    "Baltimore Ravens",
		Kickoff:     kickoff,
		Status:      db.GameFinal,
	})
	require.NoError(t, err)

	// Week 1 nflverse row provides pre-kickoff fallback identity for James Cook;
	// Week 2 nflverse row (same week) must NOT leak into player resolution.
	_, err = store.UpsertNFLversePlayerWeeks(ctx, []db.NFLversePlayerWeek{
		{
			Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 1,
			ESPNID: "espn-rb1", Team: "BUF", PlayerName: "James Cook", Position: "RB",
		},
		{
			Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 2,
			ESPNID: "espn-wr-leak", Team: "BUF", PlayerName: "SameWeek Leak", Position: "WR",
		},
	})
	require.NoError(t, err)

	// Pre-kickoff roster has Khalil Shakir; post-kickoff roster has a poisoned name.
	preRoster := `{"athletes":[{"items":[{"id":"espn-wr1","fullName":"Khalil Shakir","position":{"abbreviation":"WR"}}]}]}`
	postRoster := `{"athletes":[{"items":[{"id":"espn-wr1","fullName":"Post Kickoff Name","position":{"abbreviation":"WR"}}]}]}`
	mustArchiveResponse(t, store, "espn", "espn:roster:2", kickoff.Add(-1*time.Hour), []byte(preRoster))
	mustArchiveResponse(t, store, "espn", "espn:roster:2", kickoff.Add(5*time.Minute), []byte(postRoster))

	// Poison live odds and roster_players tables to verify replay ignores them.
	require.NoError(t, store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{AthleteID: "espn-live", Team: "BUF", FullName: "Live Poison", Position: "WR"},
	}))
	_, err = store.UpsertOdds(ctx, []db.Odds{{
		GameID: "g1", Book: "pinnacle", MarketType: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-14.5), Price: -110,
	}})
	require.NoError(t, err)

	// Shared pre-kickoff odds:lines snapshot for both g1 (matched by team/kickoff) and g2 (matched by OddsEventID).
	// Pinnacle has BUF -3.5 (-110) / MIA +3.5 (-110) and KC ML -150 / BAL ML +130.
	preLines := `[
		{
			"id": "evt-buf-mia",
			"commence_time": "2025-09-14T17:00:00Z",
			"home_team": "Buffalo Bills",
			"away_team": "Miami Dolphins",
			"bookmakers": [{
				"key": "pinnacle",
				"markets": [{
					"key": "spreads",
					"outcomes": [
						{"name": "Buffalo Bills", "price": -110, "point": -3.5},
						{"name": "Miami Dolphins", "price": -110, "point": 3.5}
					]
				}]
			}]
		},
		{
			"id": "evt-kc-bal",
			"commence_time": "2025-09-14T17:00:00Z",
			"home_team": "Kansas City Chiefs",
			"away_team": "Baltimore Ravens",
			"bookmakers": [{
				"key": "pinnacle",
				"markets": [{
					"key": "h2h",
					"outcomes": [
						{"name": "Kansas City Chiefs", "price": -150},
						{"name": "Baltimore Ravens", "price": 130}
					]
				}]
			}]
		}
	]`
	// Post-kickoff and exact-kickoff odds:lines snapshots must be ignored.
	poisonLines := `[
		{
			"id": "evt-buf-mia",
			"commence_time": "2025-09-14T17:00:00Z",
			"home_team": "Buffalo Bills",
			"away_team": "Miami Dolphins",
			"bookmakers": [{
				"key": "pinnacle",
				"markets": [{
					"key": "spreads",
					"outcomes": [
						{"name": "Buffalo Bills", "price": -110, "point": -10.5},
						{"name": "Miami Dolphins", "price": -110, "point": 10.5}
					]
				}]
			}]
		}
	]`
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsLinesKey, kickoff.Add(-30*time.Minute), []byte(preLines))
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsLinesKey, kickoff, []byte(poisonLines))
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsLinesKey, kickoff.Add(10*time.Minute), []byte(poisonLines))

	// Pre-kickoff odds:props:g1 with Pinnacle REC_YDS (Khalil Shakir from pre-kickoff roster)
	// and RUSH_YDS (James Cook from Week 1 nflverse fallback).
	preProps := `{
		"id": "evt-buf-mia",
		"bookmakers": [{
			"key": "pinnacle",
			"markets": [
				{
					"key": "player_reception_yds",
					"outcomes": [
						{"name": "Over", "description": "Khalil Shakir", "price": -115, "point": 55.5},
						{"name": "Under", "description": "Khalil Shakir", "price": -105, "point": 55.5}
					]
				},
				{
					"key": "player_rush_yds",
					"outcomes": [
						{"name": "Over", "description": "James Cook", "price": -110, "point": 68.5},
						{"name": "Under", "description": "James Cook", "price": -110, "point": 68.5}
					]
				}
			]
		}]
	}`
	postProps := `{
		"id": "evt-buf-mia",
		"bookmakers": [{
			"key": "pinnacle",
			"markets": [{
				"key": "player_reception_yds",
				"outcomes": [
					{"name": "Over", "description": "Khalil Shakir", "price": -110, "point": 99.5},
					{"name": "Under", "description": "Khalil Shakir", "price": -110, "point": 99.5}
				]
			}]
		}]
	}`
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsPropsKey("g1"), kickoff.Add(-20*time.Minute), []byte(preProps))
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsPropsKey("g1"), kickoff.Add(15*time.Minute), []byte(postProps))

	slip, err := store.CreateSlip(
		ctx, group.ID, week2.ID, nil, "Sharp Test Slip", db.SlateScopeFullWeek, 4, []int64{user.ID},
	)
	require.NoError(t, err)

	// Leg 1: BUF -2.5 vs Pinnacle -3.5 -> sharp_line_edge (+1.0 >= 0.5).
	leg1, err := store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: user.ID, GameID: new("g1"),
		MarketType: "SPREAD", Selection: "BUF -2.5",
		Team: new("BUF"), Side: new("TEAM"), Line: new(-2.5), Odds: -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, leg1.ID, parlay.Won, "test"))

	// Leg 2: Khalil Shakir Over 51.5 Rec Yds vs Pinnacle 55.5 -> sharp_line_edge (+4.0 >= 2.0).
	leg2, err := store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: user.ID, GameID: new("g1"),
		MarketType: "REC_YDS", Selection: "Khalil Shakir Over 51.5 Rec Yds",
		Team: new("BUF"), PlayerName: new("Khalil Shakir"), PlayerID: new("espn-wr1"),
		Side: new("OVER"), Line: new(51.5), Odds: -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, leg2.ID, parlay.Won, "test"))

	// Leg 3: James Cook Over 68.5 Rush Yds @ +115 vs Pinnacle 68.5 (-110/-110) -> sharp_price_edge.
	leg3, err := store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: user.ID, GameID: new("g1"),
		MarketType: "RUSH_YDS", Selection: "James Cook Over 68.5 Rush Yds",
		Team: new("BUF"), PlayerName: new("James Cook"), PlayerID: new("espn-rb1"),
		Side: new("OVER"), Line: new(68.5), Odds: 115,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, leg3.ID, parlay.Won, "test"))

	// Leg 4: KC ML @ -120 vs Pinnacle -150/+130 (on g2, matched via OddsEventID) -> sharp_price_edge.
	leg4, err := store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: user.ID, GameID: new("g2"),
		MarketType: "ML", Selection: "KC ML",
		Team: new("KC"), Side: new("TEAM"), Odds: -120,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, leg4.ID, parlay.Won, "test"))

	// Leg 5: BUF Team Total Over 24.5 (no sharp benchmark archived for TEAM_TOTAL).
	leg5, err := store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: user.ID, GameID: new("g1"),
		MarketType: "TEAM_TOTAL", Selection: "BUF Over 24.5",
		Team: new("BUF"), Side: new("OVER"), Line: new(24.5), Odds: -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, leg5.ID, parlay.Lost, "test"))

	require.NoError(t, store.SetSlipGrade(ctx, slip.ID, parlay.Lost, db.SlipGraded))

	ds, err := replay.LoadDataset(ctx, store, replay.ReplayFilter{})
	require.NoError(t, err)
	require.Len(t, ds.Weeks, 1)

	w := ds.Weeks[0]
	assert.Equal(t, 5, ds.Coverage.TotalLegs)
	assert.Equal(t, 4, ds.Coverage.WithSharp)

	// Verify sharp quotes came from pre-kickoff archive (Pinnacle -3.5, not poisoned -10.5/-14.5).
	g1 := w.Games["g1"]
	spreadQuote, ok := g1.Sharp[analyzer.SharpKey{MarketType: "SPREAD", Team: "BUF", Side: "TEAM"}]
	require.True(t, ok)
	require.NotNil(t, spreadQuote.Line)
	assert.InDelta(t, -3.5, *spreadQuote.Line, 1e-6)

	// Verify sharp rules fire during EngineV1.ScoreLeg on replayed inputs.
	grade1 := analyzer.EngineV1.ScoreLeg(w.Slips[0].Legs[0].Leg, w.Games, w.Stats)
	assert.NotEmpty(t, grade1.Factors)
	assert.Equal(t, "sharp_line_edge", grade1.Factors[0].Rule)

	grade2 := analyzer.EngineV1.ScoreLeg(w.Slips[0].Legs[1].Leg, w.Games, w.Stats)
	require.NotEmpty(t, grade2.Factors)
	assert.Equal(t, "sharp_line_edge", grade2.Factors[0].Rule)

	grade3 := analyzer.EngineV1.ScoreLeg(w.Slips[0].Legs[2].Leg, w.Games, w.Stats)
	require.NotEmpty(t, grade3.Factors)
	assert.Equal(t, "sharp_price_edge", grade3.Factors[0].Rule)

	grade4 := analyzer.EngineV1.ScoreLeg(w.Slips[0].Legs[3].Leg, w.Games, w.Stats)
	require.NotEmpty(t, grade4.Factors)
	assert.Equal(t, "sharp_price_edge", grade4.Factors[0].Rule)
}

func TestLoadDatasetNFLverseL5Fallback(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	group, user := seedGroupAndMember(t, store, "eve")
	week6, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 6)
	require.NoError(t, err)

	kickoff := time.Date(2025, 10, 12, 17, 0, 0, 0, time.UTC)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:         "g6",
		WeekID:     week6.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "NYJ",
		HomeName:   "Buffalo Bills",
		AwayName:   "New York Jets",
		HomeESPNID: "2",
		AwayESPNID: "20",
		Kickoff:    kickoff,
		Status:     db.GameFinal,
	})
	require.NoError(t, err)

	// Seed Weeks 1..5 (valid prior) and Weeks 6..7 (same-week & future leakage)
	// for espn-wr-l5 (no pre-kickoff espn:gamelog, no pre-kickoff espn:roster)
	// and espn-rb-espn (has pre-kickoff espn:gamelog which must take precedence).
	var playerRows []db.NFLversePlayerWeek
	for w := 1; w <= 7; w++ {
		recYds := 40 + w*10 // Weeks 1..5 -> 50, 60, 70, 80, 90 (most-recent-first: 90, 80, 70, 60, 50; median 70)
		pos := "WR"
		rushYds := 15
		if w >= 6 {
			recYds = 999 // poisoned same-week / future leakage
			pos = "QB"   // poisoned position leakage
			rushYds = 999
		}
		playerRows = append(playerRows,
			db.NFLversePlayerWeek{
				Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: w,
				ESPNID: "espn-wr-l5", Team: "BUF", PlayerName: "L5 Fallback WR", Position: pos,
				PassYds: 10 + w, PassTDs: w % 2, RushYds: w, Carries: 1,
				RecYds: recYds, Receptions: 4 + w, RushTDs: 0, RecTDs: w % 2, KickerPts: 0,
			},
			db.NFLversePlayerWeek{
				Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: w,
				ESPNID: "espn-rb-espn", Team: "BUF", PlayerName: "ESPN Gamelog RB", Position: "RB",
				RushYds: rushYds, Carries: 5,
			},
		)
	}
	_, err = store.UpsertNFLversePlayerWeeks(ctx, playerRows)
	require.NoError(t, err)

	// Post-kickoff gamelog for espn-wr-l5 must be ignored; nflverse fallback must be used instead.
	postGamelog := `{"names":["receivingYards"],"labels":["YDS"],"categories":[{"name":"receiving","count":1}],"seasonTypes":[{"displayName":"Regular Season","categories":[{"displayName":"Regular Season","splitType":"0","events":[{"eventId":"6","stats":["5"]}]}]}]}`
	mustArchiveResponse(t, store, "espn", "espn:gamelog:espn-wr-l5", kickoff.Add(1*time.Minute), []byte(postGamelog))

	// Pre-kickoff gamelog for espn-rb-espn must take precedence over nflverse fallback.
	preRBGamelog := `{"names":["rushingYards"],"labels":["YDS"],"categories":[{"name":"rushing","count":1}],"seasonTypes":[{"displayName":"Regular Season","categories":[{"displayName":"Regular Season","splitType":"0","events":[{"eventId":"1","stats":["92"]},{"eventId":"2","stats":["88"]},{"eventId":"3","stats":["95"]},{"eventId":"4","stats":["90"]},{"eventId":"5","stats":["85"]}]}]}]}`
	mustArchiveResponse(t, store, "espn", "espn:gamelog:espn-rb-espn", kickoff.Add(-1*time.Hour), []byte(preRBGamelog))

	slip, err := store.CreateSlip(
		ctx, group.ID, week6.ID, nil, "L5 Fallback Slip", db.SlateScopeFullWeek, 4, []int64{user.ID},
	)
	require.NoError(t, err)

	// Leg 1: Over 45.5 Rec Yds -> clears in all 5 prior weeks (50..90) -> hit_rate fires.
	leg1, err := store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: user.ID, GameID: new("g6"),
		MarketType: "REC_YDS", Selection: "L5 Fallback WR Over 45.5 Rec Yds",
		Team: new("BUF"), PlayerName: new("L5 Fallback WR"), PlayerID: new("espn-wr-l5"),
		Side: new("OVER"), Line: new(45.5), Odds: -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, leg1.ID, parlay.Won, "test"))

	// Leg 2: Over 75.5 Rec Yds -> above L5 median 70 -> median_trap fires.
	leg2, err := store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: user.ID, GameID: new("g6"),
		MarketType: "REC_YDS", Selection: "L5 Fallback WR Over 75.5 Rec Yds",
		Team: new("BUF"), PlayerName: new("L5 Fallback WR"), PlayerID: new("espn-wr-l5"),
		Side: new("OVER"), Line: new(75.5), Odds: -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, leg2.ID, parlay.Lost, "test"))

	// Leg 3: RB with pre-kickoff ESPN gamelog -> uses ESPN gamelog, not nflverse fallback.
	leg3, err := store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: user.ID, GameID: new("g6"),
		MarketType: "RUSH_YDS", Selection: "ESPN Gamelog RB Over 80.5 Rush Yds",
		Team: new("BUF"), PlayerName: new("ESPN Gamelog RB"), PlayerID: new("espn-rb-espn"),
		Side: new("OVER"), Line: new(80.5), Odds: -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, leg3.ID, parlay.Won, "test"))

	require.NoError(t, store.SetSlipGrade(ctx, slip.ID, parlay.Lost, db.SlipGraded))

	ds, err := replay.LoadDataset(ctx, store, replay.ReplayFilter{})
	require.NoError(t, err)
	require.Len(t, ds.Weeks, 1)

	assert.Equal(t, 3, ds.Coverage.TotalLegs)
	assert.Equal(t, 1, ds.Coverage.WithGameLogs)
	assert.Equal(t, 2, ds.Coverage.WithL5Fallback)

	w := ds.Weeks[0]
	psFallback, ok := w.Stats["espn-wr-l5"]
	require.True(t, ok)
	assert.Equal(t, "WR", psFallback.Position)
	assert.Equal(t, []float64{90, 80, 70, 60, 50}, psFallback.Games["REC_YDS"])
	assert.Equal(t, []float64{9, 8, 7, 6, 5}, psFallback.Games["RECEPTIONS"])
	assert.Equal(t, []float64{15, 14, 13, 12, 11}, psFallback.Games["PASS_YDS"])
	assert.Equal(t, []float64{1, 0, 1, 0, 1}, psFallback.Games["PASS_TDS"])
	assert.Equal(t, []float64{5, 4, 3, 2, 1}, psFallback.Games["RUSH_YDS"])
	assert.Equal(t, []float64{95, 84, 73, 62, 51}, psFallback.Games["RUSH_REC_YDS"])
	assert.Equal(t, []float64{1, 1, 1, 1, 1}, psFallback.Games["RUSH_ATT"])
	assert.Equal(t, []float64{1, 0, 1, 0, 1}, psFallback.Games["ANYTIME_TD"])
	assert.Equal(t, []float64{0, 0, 0, 0, 0}, psFallback.Games["KICKER_PTS"])

	psESPN, ok := w.Stats["espn-rb-espn"]
	require.True(t, ok)
	assert.Equal(t, []float64{92, 88, 95, 90, 85}, psESPN.Games["RUSH_YDS"])
	assert.Equal(t, []float64{92, 88, 95, 90, 85}, psESPN.Games["RUSH_REC_YDS"])

	grade1 := analyzer.EngineV1.ScoreLeg(w.Slips[0].Legs[0].Leg, w.Games, w.Stats)
	var rules1 []string
	for _, f := range grade1.Factors {
		rules1 = append(rules1, f.Rule)
	}
	assert.Contains(t, rules1, "hit_rate")
	assert.NotContains(t, rules1, "median_trap")

	grade2 := analyzer.EngineV1.ScoreLeg(w.Slips[0].Legs[1].Leg, w.Games, w.Stats)
	var rules2 []string
	for _, f := range grade2.Factors {
		rules2 = append(rules2, f.Rule)
	}
	assert.Contains(t, rules2, "median_trap")
	assert.NotContains(t, rules2, "hit_rate")

	grade3 := analyzer.EngineV1.ScoreLeg(w.Slips[0].Legs[2].Leg, w.Games, w.Stats)
	var rules3 []string
	for _, f := range grade3.Factors {
		rules3 = append(rules3, f.Rule)
	}
	assert.Contains(t, rules3, "hit_rate")
}

func TestLoadDatasetMarketModeEndToEnd(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	group, user := seedGroupAndMember(t, store, "market-e2e")
	week6, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 6)
	require.NoError(t, err)

	kickoff := time.Date(2025, 10, 12, 17, 0, 0, 0, time.UTC)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:          "g6",
		WeekID:      week6.ID,
		HomeTeam:    "BUF",
		AwayTeam:    "MIA",
		HomeName:    "Buffalo Bills",
		AwayName:    "Miami Dolphins",
		HomeESPNID:  "2",
		AwayESPNID:  "15",
		OddsEventID: new("evt-g6"),
		Kickoff:     kickoff,
		Status:      db.GameFinal,
		HomeScore:   new(27),
		AwayScore:   new(20),
	})
	require.NoError(t, err)

	// Scheduled game in the same week must be excluded from ModeMarket.
	_, err = store.UpsertGame(ctx, db.Game{
		ID:          "g6_sched",
		WeekID:      week6.ID,
		HomeTeam:    "KC",
		AwayTeam:    "LV",
		HomeName:    "Kansas City Chiefs",
		AwayName:    "Las Vegas Raiders",
		OddsEventID: new("evt-sched"),
		Kickoff:     kickoff.Add(3 * time.Hour),
		Status:      db.GameScheduled,
	})
	require.NoError(t, err)

	// Prior-week nflverse data (Weeks 1..5) for L5 fallback and EPA.
	var teamRows []db.NFLverseTeamWeek
	var playerRows []db.NFLversePlayerWeek
	for w := 1; w <= 5; w++ {
		teamRows = append(
			teamRows,
			db.NFLverseTeamWeek{
				Season:            2025,
				SeasonType:        nflverse.SeasonTypeRegular,
				WeekNum:           w,
				Team:              "BUF",
				DefPassEPAAllowed: -0.05,
				PlaysPerGame:      65,
				PassRate:          0.56,
			},
			db.NFLverseTeamWeek{
				Season:            2025,
				SeasonType:        nflverse.SeasonTypeRegular,
				WeekNum:           w,
				Team:              "MIA",
				DefPassEPAAllowed: 0.14,
				PlaysPerGame:      64,
				PassRate:          0.58,
			},
		)
		playerRows = append(playerRows, db.NFLversePlayerWeek{
			Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: w,
			ESPNID: "espn-wr-l5", PlayerName: "L5 Market WR", Team: "BUF", Position: "WR",
			Receptions: 6, RecYds: 70 + w*2,
		})
	}
	_, err = store.UpsertNFLverseTeamWeeks(ctx, teamRows)
	require.NoError(t, err)
	_, err = store.UpsertNFLversePlayerWeeks(ctx, playerRows)
	require.NoError(t, err)

	// Pre-kickoff roster archive for BUF (ESPN team 2).
	rosterBody := `{"athletes":[{"position":"WR","items":[{"id":"espn-wr-l5","fullName":"L5 Market WR","position":{"abbreviation":"WR"}}]}]}`
	mustArchiveResponse(t, store, "espn", db.ArchiveRosterKey("2"), kickoff.Add(-2*time.Hour), []byte(rosterBody))

	// Pre-kickoff odds:lines with 2 books (Pinnacle + DraftKings) for g6 and g6_sched.
	linesBody := `[
		{
			"id": "evt-g6",
			"home_team": "Buffalo Bills",
			"away_team": "Miami Dolphins",
			"commence_time": "2025-10-12T17:00:00Z",
			"bookmakers": [
				{
					"key": "pinnacle",
					"markets": [
						{"key": "spreads", "outcomes": [{"name": "Buffalo Bills", "point": -3.5, "price": -108}, {"name": "Miami Dolphins", "point": 3.5, "price": -102}]},
						{"key": "totals", "outcomes": [{"name": "Over", "point": 46.5, "price": -105}, {"name": "Under", "point": 46.5, "price": -105}]}
					]
				},
				{
					"key": "draftkings",
					"markets": [
						{"key": "spreads", "outcomes": [{"name": "Buffalo Bills", "point": -3.5, "price": -110}, {"name": "Miami Dolphins", "point": 3.5, "price": -110}]},
						{"key": "totals", "outcomes": [{"name": "Over", "point": 46.5, "price": -110}, {"name": "Under", "point": 46.5, "price": -110}]}
					]
				}
			]
		},
		{
			"id": "evt-sched",
			"home_team": "Kansas City Chiefs",
			"away_team": "Las Vegas Raiders",
			"commence_time": "2025-10-12T20:00:00Z",
			"bookmakers": [
				{
					"key": "draftkings",
					"markets": [{"key": "spreads", "outcomes": [{"name": "Kansas City Chiefs", "point": -7.5, "price": -110}]}]
				}
			]
		}
	]`
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsLinesKey, kickoff.Add(-30*time.Minute), []byte(linesBody))

	// Pre-kickoff odds:props:g6 for player prop.
	propsBody := `{
		"id": "evt-g6",
		"bookmakers": [
			{
				"key": "fanduel",
				"markets": [
					{
						"key": "player_reception_yds",
						"outcomes": [
							{"name": "Over", "description": "L5 Market WR", "point": 55.5, "price": -115},
							{"name": "Under", "description": "L5 Market WR", "point": 55.5, "price": -105}
						]
					}
				]
			}
		]
	}`
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsPropsKey("g6"), kickoff.Add(-30*time.Minute), []byte(propsBody))

	// Completed post-game ESPN summary box score for grading player props.
	boxSummaryBody := `{
		"header": {"competitions": [{"status": {"type": {"completed": true}}}]},
		"boxscore": {
			"players": [
				{
					"team": {"abbreviation": "BUF"},
					"statistics": [
						{
							"name": "receiving",
							"keys": ["receptions", "receivingYards", "receivingTouchdowns"],
							"athletes": [
								{
									"athlete": {"id": "espn-wr-l5", "displayName": "L5 Market WR"},
									"stats": ["7", "82", "1"]
								}
							]
						}
					]
				}
			]
		}
	}`
	mustArchiveResponse(t, store, "espn", db.ArchiveSummaryKey("g6"), kickoff.Add(4*time.Hour), []byte(boxSummaryBody))

	// Seed a settled user slip to verify ModeMarket ignores slips.
	slip, err := store.CreateSlip(ctx, group.ID, week6.ID, nil, "User Slip", db.SlateScopeFullWeek, 4, []int64{user.ID})
	require.NoError(t, err)
	leg, err := store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: user.ID, GameID: new("g6"),
		MarketType: "SPREAD", Selection: "BUF -3.5", Team: new("BUF"), Side: new("HOME"), Line: new(-3.5), Odds: -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, leg.ID, parlay.Won, "test"))
	require.NoError(t, store.SetSlipGrade(ctx, slip.ID, parlay.Won, db.SlipGraded))

	// Invalid mode must fail.
	_, err = replay.LoadDataset(ctx, store, replay.ReplayFilter{Mode: replay.ReplayMode("bogus")})
	require.Error(t, err)

	ds, err := replay.LoadDataset(ctx, store, replay.ReplayFilter{Mode: replay.ModeMarket})
	require.NoError(t, err)
	require.Len(t, ds.Weeks, 1)

	w := ds.Weeks[0]
	assert.Empty(t, w.Slips)
	// Deduplicated: 2 spread sides + 2 total sides + 2 rec_yds sides = 6 market legs.
	require.Len(t, w.MarketLegs, 6)
	for _, ml := range w.MarketLegs {
		assert.Equal(t, "g6", ml.Leg.GameID, "scheduled game must not emit market legs")
	}

	assert.Equal(t, 6, ds.Coverage.TotalLegs)
	assert.Equal(t, 6, ds.Coverage.WithOdds)
	assert.Equal(t, 4, ds.Coverage.WithSharp)
	assert.Equal(t, 2, ds.Coverage.WithL5Fallback)

	rubrics := analyzer.BuiltInRubrics()
	suite := replay.EvaluateAll(ds, rubrics)
	require.Len(t, suite.Reports, len(rubrics))
	for _, r := range suite.Reports {
		for _, sb := range r.SlipBands {
			assert.Zero(t, sb.Total)
		}
		assert.Empty(t, r.SlipFactors)
	}

	// Verify JSON round-trip of MarketLegs dataset computes TotalLegs automatically.
	raw, err := json.Marshal(replay.ReplayDataset{Weeks: ds.Weeks})
	require.NoError(t, err)
	jsonPath := filepath.Join(t.TempDir(), "market.json")
	require.NoError(t, os.WriteFile(jsonPath, raw, 0o600))
	loaded, err := replay.LoadDatasetJSON(jsonPath)
	require.NoError(t, err)
	assert.Equal(t, 6, loaded.Coverage.TotalLegs)
}

func TestLoadDatasetRoleArchetypesEWMASparseAndLeakageGuard(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	group, user := seedGroupAndMember(t, store, "v2replay")
	week1, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)
	week2, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 2)
	require.NoError(t, err)
	week4, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 4)
	require.NoError(t, err)

	kickoff1 := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	kickoff2 := time.Date(2025, 9, 14, 17, 0, 0, 0, time.UTC)
	kickoff4 := time.Date(2025, 9, 28, 17, 0, 0, 0, time.UTC)

	for _, g := range []db.Game{
		{
			ID: "g-w1", WeekID: week1.ID, HomeTeam: "BUF", AwayTeam: "MIA",
			HomeName: "Buffalo Bills", AwayName: "Miami Dolphins", Kickoff: kickoff1, Status: db.GameFinal,
		},
		{
			ID: "g-w2", WeekID: week2.ID, HomeTeam: "BUF", AwayTeam: "MIA",
			HomeName: "Buffalo Bills", AwayName: "Miami Dolphins", Kickoff: kickoff2, Status: db.GameFinal,
		},
		{
			ID: "g-w4", WeekID: week4.ID, HomeTeam: "BUF", AwayTeam: "MIA",
			HomeName: "Buffalo Bills", AwayName: "Miami Dolphins", Kickoff: kickoff4, Status: db.GameFinal,
		},
	} {
		_, err = store.UpsertGame(ctx, g)
		require.NoError(t, err)
	}

	// Seed Weeks 1..3 legitimate stats AND Weeks 4..5 poisoned stats (role flip + inflated allowed yards).
	playerRows := []db.NFLversePlayerWeek{
		// Week 1: BUF WR1 (wr1) > BUF WR2 (wr2), BUF RB1 (rb1), KC WR1 vs MIA
		{
			ESPNID: "buf-wr1", Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 1,
			Team: "BUF", Opponent: "NYJ", PlayerName: "Top WR", Position: "WR",
			OffensePct: 0.90, TargetShare: 0.30, Targets: 10, Receptions: 7, RecYds: 95, TotalEPA: 3.5, ExpRecYds: 85,
		},
		{
			ESPNID: "buf-wr2", Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 1,
			Team: "BUF", Opponent: "NYJ", PlayerName: "Second WR", Position: "WR",
			OffensePct: 0.78, TargetShare: 0.16, Targets: 5, Receptions: 3, RecYds: 40, TotalEPA: 0.6, ExpRecYds: 38,
		},
		{
			ESPNID: "buf-rb1", Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 1,
			Team: "BUF", Opponent: "NYJ", PlayerName: "Lead RB", Position: "RB",
			OffensePct: 0.70, CarryShare: 0.68, Carries: 18, RushYds: 88, TotalEPA: 1.9, ExpRushYds: 72,
		},
		{
			ESPNID: "kc-wr1", Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 1,
			Team: "KC", Opponent: "MIA", PlayerName: "KC WR1", Position: "WR",
			OffensePct: 0.90, TargetShare: 0.28, Targets: 9, Receptions: 6, RecYds: 80, TotalEPA: 2.0, ExpRecYds: 74,
		},
		// Week 2 & 3 continue same hierarchy
		{
			ESPNID: "buf-wr1", Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 2,
			Team: "BUF", Opponent: "NE", Position: "WR",
			OffensePct: 0.90, TargetShare: 0.30, Targets: 10, Receptions: 7, RecYds: 100, TotalEPA: 3.0, ExpRecYds: 85,
		},
		{
			ESPNID: "buf-wr2", Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 2,
			Team: "BUF", Opponent: "NE", Position: "WR",
			OffensePct: 0.78, TargetShare: 0.16, Targets: 5, Receptions: 4, RecYds: 45, TotalEPA: 0.8, ExpRecYds: 38,
		},
		{
			ESPNID: "buf-wr1", Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 3,
			Team: "BUF", Opponent: "JAX", Position: "WR",
			OffensePct: 0.90, TargetShare: 0.30, Targets: 10, Receptions: 8, RecYds: 110, TotalEPA: 4.0, ExpRecYds: 85,
		},
		{
			ESPNID: "buf-wr2", Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 3,
			Team: "BUF", Opponent: "JAX", Position: "WR",
			OffensePct: 0.78, TargetShare: 0.16, Targets: 5, Receptions: 3, RecYds: 35, TotalEPA: 0.4, ExpRecYds: 38,
		},
		// Week 4 (same week) & Week 5 (future): poison WR2 > WR1 and poison MIA defense allowed!
		{
			ESPNID: "buf-wr1", Season: 2025, SeasonType: nflverse.SeasonTypeRegular, WeekNum: 4,
			Team: "BUF", Opponent: "MIA", PlayerName: "Top WR", Position: "WR",
			OffensePct: 0.10, TargetShare: 0.01, Targets: 1, Receptions: 0, RecYds: 0, TotalEPA: -5.0, ExpRecYds: 5,
		},
		{
			ESPNID:      "buf-wr2",
			Season:      2025,
			SeasonType:  nflverse.SeasonTypeRegular,
			WeekNum:     4,
			Team:        "BUF",
			Opponent:    "MIA",
			PlayerName:  "Second WR",
			Position:    "WR",
			OffensePct:  0.99,
			TargetShare: 0.95,
			Targets:     25,
			Receptions:  20,
			RecYds:      320,
			TotalEPA:    20.0,
			ExpRecYds:   280,
		},
		{
			ESPNID:      "kc-wr1",
			Season:      2025,
			SeasonType:  nflverse.SeasonTypeRegular,
			WeekNum:     5,
			Team:        "KC",
			Opponent:    "MIA",
			PlayerName:  "KC WR1",
			Position:    "WR",
			OffensePct:  0.95,
			TargetShare: 0.50,
			Targets:     18,
			Receptions:  15,
			RecYds:      260,
			TotalEPA:    14.0,
			ExpRecYds:   210,
		},
	}
	_, err = store.UpsertNFLversePlayerWeeks(ctx, playerRows)
	require.NoError(t, err)

	seedSlipLeg := func(weekID int64, gameID, playerID, market string) {
		slip, err := store.CreateSlip(
			ctx,
			group.ID,
			weekID,
			nil,
			"Slip "+gameID,
			db.SlateScopeFullWeek,
			2,
			[]int64{user.ID},
		)
		require.NoError(t, err)
		leg, err := store.CreateLeg(ctx, db.Leg{
			SlipID: slip.ID, UserID: user.ID, GameID: new(gameID),
			MarketType: market, Selection: playerID, Team: new("BUF"),
			PlayerID: new(playerID), PlayerName: new(playerID), Side: new("OVER"), Line: new(50.5), Odds: -110,
		})
		require.NoError(t, err)
		require.NoError(t, store.SetLegResult(ctx, leg.ID, parlay.Won, "test"))
		require.NoError(t, store.SetSlipGrade(ctx, slip.ID, parlay.Won, db.SlipGraded))
	}
	seedSlipLeg(week1.ID, "g-w1", "buf-wr1", "REC_YDS")
	seedSlipLeg(week2.ID, "g-w2", "buf-wr2", "REC_YDS")
	seedSlipLeg(week4.ID, "g-w4", "buf-wr1", "REC_YDS")

	ds, err := replay.LoadDataset(ctx, store, replay.ReplayFilter{Season: 2025})
	require.NoError(t, err)
	require.Len(t, ds.Weeks, 3)

	// Week 1: 0 prior weeks -> no EWMA, no RoleDefense, no leakage from Week 1..5.
	w1 := ds.Weeks[0]
	assert.Equal(t, 1, w1.WeekNum)
	assert.Nil(t, w1.Games["g-w1"].HomeRoleDefense)
	assert.Nil(t, w1.Games["g-w1"].AwayRoleDefense)
	assert.Empty(t, w1.Stats["buf-wr1"].EWMA)

	// Week 2: sparse 1 prior week -> EWMA and Role populated despite <3 weeks, Usage stays nil.
	w2 := ds.Weeks[1]
	assert.Equal(t, 2, w2.WeekNum)
	psW2 := w2.Stats["buf-wr2"]
	assert.Nil(t, psW2.Usage)
	require.NotNil(t, psW2.EWMA)
	assert.Equal(t, 1, psW2.EWMA.GamesPlayed)
	assert.Equal(t, analyzer.RoleWR2, psW2.Role)
	assert.InDelta(t, 0.16, psW2.EWMA.TargetShare, 1e-9)
	miaDefW2 := w2.Games["g-w2"].OpponentRoleDefense("BUF", analyzer.RoleWR1)
	require.NotNil(t, miaDefW2)
	assert.Equal(t, 1, miaDefW2.Games)
	assert.InDelta(t, 80.0, miaDefW2.RecYdsAllowed, 1e-9)

	// Week 4: strictly Weeks 1..3 -> buf-wr1 remains WR1 with 0.30 target share (Week 4/5 poison ignored).
	w4 := ds.Weeks[2]
	assert.Equal(t, 4, w4.WeekNum)
	psW4 := w4.Stats["buf-wr1"]
	assert.Equal(t, analyzer.RoleWR1, psW4.Role)
	require.NotNil(t, psW4.EWMA)
	assert.Equal(t, 3, psW4.EWMA.GamesPlayed)
	assert.InDelta(t, 0.30, psW4.EWMA.TargetShare, 1e-9)
	assert.InDelta(t, 85.0, psW4.EWMA.ExpRecYds, 1e-9)
	miaDefW4 := w4.Games["g-w4"].OpponentRoleDefense("BUF", analyzer.RoleWR1)
	require.NotNil(t, miaDefW4)
	assert.Equal(t, 1, miaDefW4.Games)
	assert.InDelta(t, 80.0, miaDefW4.RecYdsAllowed, 1e-9)
}

func TestLoadDatasetMarketScriptPreKickoffAndNoLeakage(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := newTestStore(t)

	group, user := seedGroupAndMember(t, store, "script")
	week, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 6)
	require.NoError(t, err)

	kickoff := time.Date(2025, 10, 19, 17, 0, 0, 0, time.UTC)
	homeScore, awayScore := 31, 24
	_, err = store.UpsertGame(ctx, db.Game{
		ID: "g-ms-1", WeekID: week.ID, OddsEventID: new("evt-ms-1"),
		HomeTeam: "BUF", AwayTeam: "MIA", HomeName: "Buffalo Bills", AwayName: "Miami Dolphins",
		Kickoff: kickoff, Status: db.GameFinal, HomeScore: &homeScore, AwayScore: &awayScore,
	})
	require.NoError(t, err)

	preBody := `[{
		"id": "evt-ms-1",
		"commence_time": "2025-10-19T17:00:00Z",
		"home_team": "Buffalo Bills",
		"away_team": "Miami Dolphins",
		"bookmakers": [{
			"key": "pinnacle",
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
						{"name": "Over", "price": -110, "point": 49.5},
						{"name": "Under", "price": -110, "point": 49.5}
					]
				}
			]
		}]
	}]`
	postBody := `[{
		"id": "evt-ms-1",
		"commence_time": "2025-10-19T17:00:00Z",
		"home_team": "Buffalo Bills",
		"away_team": "Miami Dolphins",
		"bookmakers": [{
			"key": "pinnacle",
			"markets": [
				{
					"key": "spreads",
					"outcomes": [
						{"name": "Buffalo Bills", "price": -110, "point": -14.5},
						{"name": "Miami Dolphins", "price": -110, "point": 14.5}
					]
				},
				{
					"key": "totals",
					"outcomes": [
						{"name": "Over", "price": -110, "point": 62.5},
						{"name": "Under", "price": -110, "point": 62.5}
					]
				}
			]
		}]
	}]`
	require.NoError(t, store.SaveAPIResponse(ctx, archive.Record{
		Source: "odds", Key: db.ArchiveOddsLinesKey, Method: "GET",
		URL: "https://example.test/pre", Status: 200,
		FetchedAt: kickoff.Add(-45 * time.Minute), Body: []byte(preBody),
	}))
	require.NoError(t, store.SaveAPIResponse(ctx, archive.Record{
		Source: "odds", Key: db.ArchiveOddsLinesKey, Method: "GET",
		URL: "https://example.test/post", Status: 200,
		FetchedAt: kickoff.Add(45 * time.Minute), Body: []byte(postBody),
	}))

	slip, err := store.CreateSlip(ctx, group.ID, week.ID, nil, "MS", db.SlateScopeFullWeek, 1, []int64{user.ID})
	require.NoError(t, err)
	leg, err := store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: user.ID, GameID: new("g-ms-1"),
		MarketType: "SPREAD", Selection: "BUF -6.5", Team: new("BUF"), Side: new("TEAM"), Line: new(-6.5), Odds: -110,
	})
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, leg.ID, parlay.Won, "test"))
	require.NoError(t, store.SetSlipGrade(ctx, slip.ID, parlay.Won, db.SlipGraded))

	for _, mode := range []replay.ReplayMode{replay.ModeSlips, replay.ModeMarket} {
		ds, err := replay.LoadDataset(ctx, store, replay.ReplayFilter{Season: 2025, Mode: mode})
		require.NoError(t, err)
		require.Len(t, ds.Weeks, 1)

		ms := ds.Weeks[0].Games["g-ms-1"].MarketScript
		assert.True(t, ms.HasSpread)
		assert.True(t, ms.HasTotal)
		assert.InDelta(t, -6.5, ms.HomeSpread, 1e-9)
		assert.InDelta(t, 49.5, ms.GameTotal, 1e-9)
		assert.InDelta(t, 28.0, ms.HomeImpliedTotal, 1e-9)
		assert.InDelta(t, 21.5, ms.AwayImpliedTotal, 1e-9)
	}
}

func TestLoadDatasetSlipsLineMoveByBand(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	database, err := db.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	require.NoError(t, db.Migrate(ctx, database))
	store := db.NewStore(database)
	t.Cleanup(func() { _ = store.Close() })

	group, user := seedGroupAndMember(t, store, "linemove")
	week, err := store.UpsertWeek(ctx, 2025, 2, 6)
	require.NoError(t, err)

	kickoff := time.Date(2025, 10, 12, 17, 0, 0, 0, time.UTC)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:       "g-lm",
		WeekID:   week.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		HomeName: "Buffalo Bills",
		AwayName: "Miami Dolphins",
		Kickoff:  kickoff,
		Status:   db.GameFinal,
		Indoor:   true,
	})
	require.NoError(t, err)

	// Creation snapshot: 2 hours before kickoff (DK -115, FD -110 on BUF ML).
	t1 := kickoff.Add(-2 * time.Hour)
	require.NoError(t, store.SaveAPIResponse(ctx, archive.Record{
		Source:    "odds",
		Key:       db.ArchiveOddsLinesKey,
		Method:    "GET",
		URL:       "https://example.test/odds",
		Status:    200,
		FetchedAt: t1,
		Body: []byte(`[{
			"id": "g-lm",
			"commence_time": "2025-10-12T17:00:00Z",
			"home_team": "Buffalo Bills",
			"away_team": "Miami Dolphins",
			"bookmakers": [
				{"key": "draftkings", "markets": [{"key": "h2h", "outcomes": [
					{"name": "Buffalo Bills", "price": -115},
					{"name": "Miami Dolphins", "price": -105}
				]}]},
				{"key": "fanduel", "markets": [{"key": "h2h", "outcomes": [
					{"name": "Buffalo Bills", "price": -110},
					{"name": "Miami Dolphins", "price": -110}
				]}]},
				{"key": "pinnacle", "markets": [{"key": "h2h", "outcomes": [
					{"name": "Buffalo Bills", "price": -110},
					{"name": "Miami Dolphins", "price": -110}
				]}]}
			]
		}]`),
	}))

	// Pre-kickoff snapshot: 15 minutes before kickoff (DK moved to -130, FD -110).
	t2 := kickoff.Add(-15 * time.Minute)
	require.NoError(t, store.SaveAPIResponse(ctx, archive.Record{
		Source:    "odds",
		Key:       db.ArchiveOddsLinesKey,
		Method:    "GET",
		URL:       "https://example.test/odds",
		Status:    200,
		FetchedAt: t2,
		Body: []byte(`[{
			"id": "g-lm",
			"commence_time": "2025-10-12T17:00:00Z",
			"home_team": "Buffalo Bills",
			"away_team": "Miami Dolphins",
			"bookmakers": [
				{"key": "draftkings", "markets": [{"key": "h2h", "outcomes": [
					{"name": "Buffalo Bills", "price": -130},
					{"name": "Miami Dolphins", "price": 110}
				]}]},
				{"key": "fanduel", "markets": [{"key": "h2h", "outcomes": [
					{"name": "Buffalo Bills", "price": -110},
					{"name": "Miami Dolphins", "price": -110}
				]}]},
				{"key": "pinnacle", "markets": [{"key": "h2h", "outcomes": [
					{"name": "Buffalo Bills", "price": -110},
					{"name": "Miami Dolphins", "price": -110}
				]}]}
			]
		}]`),
	}))

	slip, err := store.CreateSlip(
		ctx, group.ID, week.ID, nil, "Line Move Slip", db.SlateScopeFullWeek, 2, []int64{user.ID},
	)
	require.NoError(t, err)

	leg, err := store.CreateLeg(ctx, db.Leg{
		SlipID:     slip.ID,
		UserID:     user.ID,
		GameID:     new("g-lm"),
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Selection:  "BUF ML",
		Odds:       -115,
	})
	require.NoError(t, err)
	// Set created_at between t1 and t2 so creation snapshot is t1.
	_, err = database.ExecContext(ctx, `UPDATE legs SET created_at = ? WHERE id = ?`,
		t1.Add(30*time.Minute).UTC().Format(time.RFC3339), leg.ID)
	require.NoError(t, err)
	require.NoError(t, store.SetLegResult(ctx, leg.ID, parlay.Won, user.Name))
	require.NoError(t, store.SetSlipGrade(ctx, slip.ID, parlay.Won, db.SlipGraded))

	dataset, err := replay.LoadDataset(
		ctx,
		store,
		replay.ReplayFilter{Mode: replay.ModeSlips, GroupID: group.ID, Season: 2025},
	)
	require.NoError(t, err)
	require.Len(t, dataset.Weeks, 1)
	require.Len(t, dataset.Weeks[0].Slips, 1)
	require.Len(t, dataset.Weeks[0].Slips[0].Legs, 1)

	replayedLeg := dataset.Weeks[0].Slips[0].Legs[0]
	require.NotNil(t, replayedLeg.LineMove)
	wantMove := parlay.ImpliedProb(-130) - parlay.ImpliedProb(-115)
	assert.InDelta(t, wantMove, *replayedLeg.LineMove, 1e-9)

	rep := replay.Evaluate(dataset, analyzer.ActiveRubric)
	var totalMoved int
	for _, b := range rep.LegBands {
		totalMoved += b.LineMoveCount
		if b.LineMoveCount > 0 {
			assert.InDelta(t, wantMove, b.AvgLineMove, 1e-9)
		}
	}
	assert.Equal(t, 1, totalMoved)
}
