package replay_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
	"github.com/kalverra/parlay-club/internal/oddsync"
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

	// Poison the live roster_players table; the replay must read the archive.
	require.NoError(t, store.UpsertRosterPlayers(ctx, []db.RosterPlayer{
		{AthleteID: "espn-wr2", Team: "BUF", FullName: "Live Poison WR", Position: "WR", InjuryStatus: "Out"},
	}))

	// The pre-kickoff roster says Shakir is a WR; the post-kickoff roster says RB.
	preRoster := `{"athletes":[{"items":[{"id":"espn-wr1","fullName":"Khalil Shakir","position":{"abbreviation":"WR"},"injuries":[]},{"id":"espn-wr3","fullName":"Prekickoff WR","position":{"abbreviation":"WR"},"injuries":[]}]}]}`
	postRoster := `{"athletes":[{"items":[{"id":"espn-wr1","fullName":"Khalil Shakir","position":{"abbreviation":"RB"},"injuries":[]}]}]}`
	mustArchiveResponse(t, store, "espn", "espn:roster:2", kickoff.Add(-1*time.Hour), []byte(preRoster))
	mustArchiveResponse(t, store, "espn", "espn:roster:2", kickoff.Add(1*time.Hour), []byte(postRoster))
	mustArchiveResponse(t, store, "espn", "espn:roster:2", kickoff, []byte(postRoster))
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

	// Positions came from the pre-kickoff archive, NOT live roster_players or
	// the post-kickoff snapshot. Exact kickoff is also excluded.
	ps, ok := w.Stats["espn-wr1"]
	require.True(t, ok)
	assert.Equal(t, "WR", ps.Position)
	assert.Empty(t, ps.Games)
	assert.Nil(t, ps.Usage)
	assert.Contains(t, w.Stats, "espn-wr3")
	assert.NotContains(t, w.Stats, "espn-wr2")

	// The game keeps the reconstructed pre-kickoff kickoff.
	g, ok := w.Games["g4"]
	require.True(t, ok)
	assert.Equal(t, kickoff, g.Kickoff)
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

	// Slip in Week 2 for group 1 with no archive or nflverse data.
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
}

func TestLoadDatasetReferencedGamesOnly(t *testing.T) {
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

	// g1's pre-kickoff roster provides the positions the review needs.
	g1Roster := `{"athletes":[{"items":[{"id":"buf-wr1","fullName":"Summary WR","position":{"abbreviation":"WR"},` +
		`"injuries":[{"status":"Out"}]},{"id":"buf-qb2","fullName":"Roster Only QB",` +
		`"position":{"abbreviation":"QB"},"injuries":[{"status":"Doubtful"}]}]}]}`
	mustArchiveResponse(
		t, store, "espn", db.ArchiveRosterKey("2"), earlyKickoff.Add(-30*time.Minute), []byte(g1Roster),
	)

	// Unreferenced game g4 has archived roster and odds, which LoadDataset must skip.
	g4Roster := `{"athletes":[{"items":[{"id":"sf-rb1","fullName":"Unreferenced RB",` +
		`"position":{"abbreviation":"RB"},"injuries":[]}]}]}`
	mustArchiveResponse(
		t, store, "espn", db.ArchiveRosterKey("25"), earlyKickoff.Add(-30*time.Minute), []byte(g4Roster),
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
	// The settled slip references g1, so its roster positions load.
	assert.Equal(t, "WR", w.Stats["buf-wr1"].Position)
	assert.Equal(t, "QB", w.Stats["buf-qb2"].Position)

	// The ungraded slip's g4 stays out of the replay, so its roster never loads.
	assert.NotContains(t, w.Stats, "sf-rb1")
	assert.Empty(t, w.Games["g4"].Quotes)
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

	// The pre-kickoff roster resolves Khalil Shakir and James Cook; the
	// post-kickoff roster has a poisoned name and must be ignored.
	preRoster := `{"athletes":[{"items":[{"id":"espn-wr1","fullName":"Khalil Shakir","position":{"abbreviation":"WR"}},` +
		`{"id":"espn-rb1","fullName":"James Cook","position":{"abbreviation":"RB"}}]}]}`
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

	// Verify sharp quotes came from pre-kickoff archive (Pinnacle -3.5, not poisoned -10.5/-14.5).
	g1 := w.Games["g1"]
	spreadQuote, ok := g1.Sharp[analyzer.SharpKey{MarketType: "SPREAD", Team: "BUF", Side: "TEAM"}]
	require.True(t, ok)
	require.NotNil(t, spreadQuote.Line)
	assert.InDelta(t, -3.5, *spreadQuote.Line, 1e-6)
}

func TestLoadPreKickoffGameOddsPropagatesIsAltAndLineKey(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := t.Context()
	kickoff := time.Date(2026, 11, 8, 18, 0, 0, 0, time.UTC)

	week, err := store.UpsertWeek(ctx, 2026, nflverse.SeasonTypeRegular, 9)
	require.NoError(t, err)
	game, err := store.UpsertGame(ctx, db.Game{
		ID: "g1", WeekID: week.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		HomeName: "Buffalo Bills", AwayName: "Miami Dolphins",
		Kickoff: kickoff, Status: db.GameFinal, UpdatedAt: kickoff,
	})
	require.NoError(t, err)
	rosterPlayers := []db.RosterPlayer{
		{AthleteID: "3918298", Team: "BUF", FullName: "Josh Allen", Position: "QB", UpdatedAt: kickoff},
	}
	require.NoError(t, store.UpsertRosterPlayers(ctx, rosterPlayers))

	preProps := `[
		{"event_id":"evt-1","bookmaker":"draftkings","player":"Josh Allen","market_key":"player_pass_yds","line":245.5,"over_price":-110,"under_price":-110},
		{"event_id":"evt-1","bookmaker":"draftkings","player":"Josh Allen","market_key":"player_pass_yds","odds_type":"alt","line":199.5,"over_price":-280,"over_link":"https://sportsbook.draftkings.com/alt199"},
		{"event_id":"evt-1","bookmaker":"draftkings","player":"Josh Allen (BUF)","market_key":"player_pass_yds","odds_type":"alt","line":199.5,"over_price":-275},
		{"event_id":"evt-1","bookmaker":"draftkings","player":"Josh Allen","market_key":"player_touchdowns_scored","line":1.5,"over_price":650}
	]`
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsPropsKey("g1"), kickoff.Add(-20*time.Minute), []byte(preProps))

	rows := replay.LoadPreKickoffGameOdds(ctx, store, game, nil, rosterPlayers, nil)
	require.Len(t, rows, 4, "2 primary (OVER/UNDER 245.5) + 1 deduped alt (OVER 199.5) + 1 2+ TD")

	var altPass, td2 *db.Odds
	for i := range rows {
		r := &rows[i]
		if r.MarketType == "PASS_YDS" && r.IsAlt && r.Line != nil && *r.Line == 199.5 {
			altPass = r
		}
		if r.MarketType == "ANYTIME_TD" && r.IsAlt && r.Line != nil && *r.Line == 1.5 {
			td2 = r
		}
	}
	require.NotNil(t, altPass)
	assert.Equal(t, "Josh Allen", altPass.PlayerName)
	assert.Equal(t, "BUF", altPass.Team)
	assert.Equal(t, -280, altPass.Price)
	require.NotNil(t, altPass.Link)

	require.NotNil(t, td2)
	assert.Equal(t, "YES", td2.Side)
	assert.Equal(t, 650, td2.Price)
}

func TestLoadPreKickoffGameOddsMapsDraftKingsTeamTotalsLikeLiveSync(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := t.Context()
	kickoff := time.Date(2026, 11, 8, 21, 25, 0, 0, time.UTC)
	fetchedAt := kickoff.Add(-20 * time.Minute)

	week, err := store.UpsertWeek(ctx, 2026, nflverse.SeasonTypeRegular, 9)
	require.NoError(t, err)
	game, err := store.UpsertGame(ctx, db.Game{
		ID: "g-phi-dal", WeekID: week.ID, HomeTeam: "PHI", AwayTeam: "DAL",
		HomeName: "Philadelphia Eagles", AwayName: "Dallas Cowboys",
		Kickoff: kickoff, Status: db.GameFinal, UpdatedAt: kickoff,
	})
	require.NoError(t, err)

	rawProps := `{
		"id": "evt-phi-dal",
		"bookmakers": [{
			"key": "draftkings",
			"markets": [{
				"key": "team_totals",
				"outcomes": [
					{"name": "Over", "description": "PHI Eagles", "price": -115, "point": 24.5},
					{"name": "Under", "description": "PHI Eagles", "price": -105, "point": 24.5},
					{"name": "Over", "description": "DAL Cowboys", "price": -110, "point": 20.5},
					{"name": "Over", "description": "NYG Giants", "price": -110, "point": 17.5}
				]
			}]
		}]
	}`
	mustArchiveResponse(t, store, "odds", db.ArchiveOddsPropsKey(game.ID), fetchedAt, []byte(rawProps))

	replayed := replay.LoadPreKickoffGameOdds(ctx, store, game, nil, nil, nil)

	parsed, err := odds.ParsePropsJSON([]byte(rawProps))
	require.NoError(t, err)
	live := oddsync.MapProps(game, parsed, db.NewBatchPlayerResolver(nil, nil), fetchedAt, nil)

	require.Len(t, replayed, 3, "PHI Eagles over/under + DAL Cowboys over; unmatched NYG Giants dropped")
	assert.Equal(t, live, replayed)
	assert.Equal(t, "PHI", replayed[0].Team)
	assert.Equal(t, odds.MarketTeamTotal, replayed[0].MarketType)
	assert.Equal(t, "DAL", replayed[2].Team)
}
