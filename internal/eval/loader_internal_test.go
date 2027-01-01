package eval

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestBuildCanonicalLegsBackfillsTeamAndDeduplicates(t *testing.T) {
	t.Parallel()

	game := db.Game{
		ID:       "g-ne-buf",
		HomeTeam: "NE",
		AwayTeam: "BUF",
	}
	roster := []db.RosterPlayer{
		{
			AthleteID: "espn-maye",
			FullName:  "Drake Maye",
			NormName:  db.NormalizePlayerName("Drake Maye"),
			Team:      "NE",
			Position:  "QB",
		},
		{
			AthleteID: "espn-shakir",
			FullName:  "Khalil Shakir",
			NormName:  db.NormalizePlayerName("Khalil Shakir"),
			Team:      "buf",
			Position:  "WR",
		},
		{
			AthleteID: "espn-other",
			FullName:  "Foreign Player",
			NormName:  db.NormalizePlayerName("Foreign Player"),
			Team:      "KC",
			Position:  "WR",
		},
	}

	linePass := 225.5
	lineRec := 55.5
	lineOther := 45.5
	lineTotal := 44.5
	rows := []db.Odds{
		// Parlay API row (Team == "") and Odds API row (Team == "NE") for Drake Maye.
		{
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "",
			PlayerName: "Drake Maye",
			Side:       "OVER",
			Line:       &linePass,
			Price:      -115,
		},
		{
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "NE",
			PlayerName: "Drake Maye",
			Side:       "OVER",
			Line:       &linePass,
			Price:      -105,
		},
		// Opponent prop with empty Team whose roster team is lowercase "buf".
		{
			Book:       "fanduel",
			MarketType: "REC_YDS",
			Team:       "",
			PlayerName: "Khalil Shakir",
			Side:       "OVER",
			Line:       &lineRec,
			Price:      -110,
		},
		// Roster player from a different team must NOT be backfilled.
		{
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "",
			PlayerName: "Foreign Player",
			Side:       "OVER",
			Line:       &lineOther,
			Price:      -110,
		},
		// TOTAL must stay Team == "".
		{
			Book:       "draftkings",
			MarketType: "TOTAL",
			Team:       "NE",
			Side:       "OVER",
			Line:       &lineTotal,
			Price:      -110,
		},
	}

	var nextID int64 = 1
	legs := buildCanonicalLegs(game, rows, roster, &nextID)
	require.Len(t, legs, 4, "expected Parlay and Odds rows for Drake Maye to deduplicate into one leg")

	var mayeLeg, shakirLeg, foreignLeg, totalLeg canonicalLeg
	for _, l := range legs {
		switch {
		case l.leg.Market == "PASS_YDS":
			mayeLeg = l
		case l.leg.PlayerName == "Khalil Shakir":
			shakirLeg = l
		case l.leg.PlayerName == "Foreign Player":
			foreignLeg = l
		case l.leg.Market == "TOTAL":
			totalLeg = l
		}
	}

	assert.Equal(t, "NE", mayeLeg.leg.Team)
	assert.Equal(t, "espn-maye", mayeLeg.leg.PlayerID)
	assert.Equal(t, "QB", mayeLeg.leg.Position)
	assert.Equal(t, 2, mayeLeg.bookCount, "Drake Maye quoted by draftkings and fanduel")
	// Median implied probability of -115 and -105 is near -110.
	assert.InDelta(t, -110, mayeLeg.leg.Odds, 2)

	assert.Equal(t, "BUF", shakirLeg.leg.Team)
	assert.Equal(t, "espn-shakir", shakirLeg.leg.PlayerID)
	assert.Equal(t, 1, shakirLeg.bookCount, "Khalil Shakir quoted by fanduel only")

	assert.Empty(t, foreignLeg.leg.Team, "player on team outside game home/away must not be backfilled")
	assert.Empty(t, totalLeg.leg.Team, "TOTAL market must keep empty team")
}

func TestBuildCanonicalLegsResolvesTeamFromGameRows(t *testing.T) {
	t.Parallel()

	game := db.Game{
		ID:       "g-ne-buf",
		HomeTeam: "NE",
		AwayTeam: "BUF",
	}
	line := 225.5
	rows := []db.Odds{
		{
			Book:       "draftkings",
			MarketType: "PASS_YDS",
			Team:       "",
			PlayerName: "Drake Maye",
			Side:       "OVER",
			Line:       &line,
			Price:      -115,
		},
		{
			Book:       "fanduel",
			MarketType: "PASS_YDS",
			Team:       "NE",
			PlayerName: "Drake Maye",
			Side:       "OVER",
			Line:       &line,
			Price:      -105,
		},
	}

	var nextID int64 = 1
	legs := buildCanonicalLegs(game, rows, nil, &nextID)
	require.Len(t, legs, 1, "expected rows with and without a team to merge into one leg")

	assert.Equal(t, "NE", legs[0].leg.Team)
	assert.Empty(t, legs[0].leg.PlayerID)
	assert.Equal(t, 2, legs[0].bookCount)
	// Median implied probability of -115 and -105 is near -110.
	assert.InDelta(t, -110, legs[0].leg.Odds, 1)
}

func TestBuildCanonicalLegsKeepsSharedNamesApart(t *testing.T) {
	t.Parallel()

	game := db.Game{
		ID:       "g-ne-buf",
		HomeTeam: "NE",
		AwayTeam: "BUF",
	}
	roster := []db.RosterPlayer{
		{
			AthleteID: "espn-ne-smith",
			FullName:  "Alex Smith",
			NormName:  db.NormalizePlayerName("Alex Smith"),
			Team:      "NE",
			Position:  "WR",
		},
		{
			AthleteID: "espn-buf-smith",
			FullName:  "Alex Smith",
			NormName:  db.NormalizePlayerName("Alex Smith"),
			Team:      "BUF",
			Position:  "CB",
		},
	}
	line := 40.5
	rows := []db.Odds{
		{
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "NE",
			PlayerName: "Alex Smith",
			Side:       "OVER",
			Line:       &line,
			Price:      -110,
		},
		{
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "BUF",
			PlayerName: "Alex Smith",
			Side:       "OVER",
			Line:       &line,
			Price:      -110,
		},
		{
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "",
			PlayerName: "Alex Smith",
			Side:       "OVER",
			Line:       &line,
			Price:      -110,
		},
	}

	var nextID int64 = 1
	legs := buildCanonicalLegs(game, rows, roster, &nextID)
	require.Len(t, legs, 3, "shared-name teams stay apart and the blank row stays blank")

	byTeam := make(map[string]analyzer.Leg, len(legs))
	for _, cl := range legs {
		byTeam[cl.leg.Team] = cl.leg
	}
	require.Contains(t, byTeam, "NE")
	require.Contains(t, byTeam, "BUF")
	require.Contains(t, byTeam, "")

	assert.Equal(t, "espn-ne-smith", byTeam["NE"].PlayerID)
	assert.Equal(t, "WR", byTeam["NE"].Position)
	assert.Equal(t, "espn-buf-smith", byTeam["BUF"].PlayerID)
	assert.Equal(t, "CB", byTeam["BUF"].Position)
	assert.Empty(t, byTeam[""].PlayerID, "blank row of a shared name must keep no athlete ID")
	assert.Empty(t, byTeam[""].Position, "blank row of a shared name must keep no position")
}

func TestBuildCanonicalLegsLeavesNeverKnownTeamBlank(t *testing.T) {
	t.Parallel()

	game := db.Game{
		ID:       "g-ne-buf",
		HomeTeam: "NE",
		AwayTeam: "BUF",
	}
	line := 24.5
	rows := []db.Odds{
		{
			Book:       "draftkings",
			MarketType: "REC_YDS",
			Team:       "",
			PlayerName: "Mystery Player",
			Side:       "OVER",
			Line:       &line,
			Price:      -110,
		},
	}

	var nextID int64 = 1
	legs := buildCanonicalLegs(game, rows, nil, &nextID)
	require.Len(t, legs, 1)

	assert.Empty(t, legs[0].leg.Team)
	assert.Empty(t, legs[0].leg.PlayerID)
	assert.Equal(t, 1, legs[0].bookCount)
}

func TestLookupQuoteHoldEmptyTeamFallback(t *testing.T) {
	t.Parallel()

	line := 225.5
	lineScaled := int64(math.Round(line * 1e6))

	game := analyzer.Game{
		ID:   "g-ne-buf",
		Home: "NE",
		Away: "BUF",
		Quotes: map[analyzer.SharpLineKey]analyzer.MarketQuote{
			// Raw quote keyed with Team: "" (as built from un-backfilled rows).
			{
				MarketType: "PASS_YDS",
				Team:       "",
				PlayerName: db.NormalizePlayerName("Drake Maye"),
				Side:       "OVER",
				HasLine:    true,
				LineScaled: lineScaled,
			}: {HoldPct: 0.064},
			// Direct quote keyed with Team: "BUF" takes precedence over empty-team fallback.
			{
				MarketType: "REC_YDS",
				Team:       "BUF",
				PlayerName: db.NormalizePlayerName("Khalil Shakir"),
				Side:       "OVER",
				HasLine:    true,
				LineScaled: lineScaled,
			}: {HoldPct: 0.048},
			{
				MarketType: "REC_YDS",
				Team:       "",
				PlayerName: db.NormalizePlayerName("Khalil Shakir"),
				Side:       "OVER",
				HasLine:    true,
				LineScaled: lineScaled,
			}: {HoldPct: 0.099},
		},
	}

	backfilledLeg := analyzer.Leg{
		Market:     "PASS_YDS",
		Team:       "NE",
		PlayerName: "Drake Maye",
		Side:       "OVER",
		Line:       &line,
	}
	assert.InDelta(t, 0.064, lookupQuoteHold(game, backfilledLeg), 1e-9)

	directLeg := analyzer.Leg{
		Market:     "REC_YDS",
		Team:       "BUF",
		PlayerName: "Khalil Shakir",
		Side:       "OVER",
		Line:       &line,
	}
	assert.InDelta(t, 0.048, lookupQuoteHold(game, directLeg), 1e-9)

	missingLeg := analyzer.Leg{
		Market:     "RUSH_YDS",
		Team:       "NE",
		PlayerName: "Rhamondre Stevenson",
		Side:       "OVER",
		Line:       &line,
	}
	assert.Zero(t, lookupQuoteHold(game, missingLeg))
}

func TestBuildCanonicalLegsPairClassificationSameTeamAndOpp(t *testing.T) {
	t.Parallel()

	roster := []db.RosterPlayer{
		{
			AthleteID: "espn-maye",
			FullName:  "Drake Maye",
			NormName:  db.NormalizePlayerName("Drake Maye"),
			Team:      "NE",
			Position:  "QB",
		},
		{
			AthleteID: "espn-diggs",
			FullName:  "Stefon Diggs",
			NormName:  db.NormalizePlayerName("Stefon Diggs"),
			Team:      "NE",
			Position:  "WR",
		},
		{
			AthleteID: "espn-shakir",
			FullName:  "Khalil Shakir",
			NormName:  db.NormalizePlayerName("Khalil Shakir"),
			Team:      "BUF",
			Position:  "WR",
		},
	}

	linePass := 225.5
	lineRec := 55.5

	const numGames = 32
	games := make([]EvaluatedGame, 0, numGames)
	var nextID int64 = 1

	for i := range numGames {
		gid := fmt.Sprintf("g-%02d", i)
		dbGame := db.Game{ID: gid, HomeTeam: "NE", AwayTeam: "BUF"}
		rows := []db.Odds{
			{
				Book: "dk", MarketType: "PASS_YDS", Team: "", PlayerName: "Drake Maye",
				Side: "OVER", Line: &linePass, Price: -110,
			},
			{
				Book: "fd", MarketType: "PASS_YDS", Team: "NE", PlayerName: "Drake Maye",
				Side: "OVER", Line: &linePass, Price: -110,
			},
			{
				Book: "dk", MarketType: "REC_YDS", Team: "", PlayerName: "Stefon Diggs",
				Side: "OVER", Line: &lineRec, Price: -110,
			},
			{
				Book: "dk", MarketType: "REC_YDS", Team: "", PlayerName: "Khalil Shakir",
				Side: "OVER", Line: &lineRec, Price: -110,
			},
		}
		canon := buildCanonicalLegs(dbGame, rows, roster, &nextID)
		require.Len(t, canon, 3)

		evalLegs := make([]EvaluatedLeg, 0, len(canon))
		for _, cl := range canon {
			res := parlay.Lost
			if i < 24 {
				res = parlay.Won
			}
			evalLegs = append(evalLegs, EvaluatedLeg{
				GameID:    gid,
				Leg:       cl.leg,
				BookCount: cl.bookCount,
				Result:    res,
				Report:    analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
			})
		}
		games = append(games, EvaluatedGame{
			Game: analyzer.Game{ID: gid, Home: "NE", Away: "BUF"},
			Legs: evalLegs,
		})
	}

	summary, err := buildPairDiscoveryCtx(context.Background(), MarketSlate{Games: games}, Options{MinPairSamples: 10})
	require.NoError(t, err)
	green := summary.GreenCandidates()
	byArch := make(map[string]PairEstimate, len(green))
	for _, row := range green {
		byArch[row.Archetype] = row
	}

	sameTeam, ok := byArch["(pass_yds_over, same_team_rec_yds_over)"]
	require.True(t, ok, "expected backfilled same-team prop pair in green candidates")
	assert.Equal(t, "same_team", sameTeam.Relationship)

	opp, ok := byArch["(pass_yds_over, opp_rec_yds_over)"]
	require.True(t, ok, "expected backfilled opponent prop pair in green candidates")
	assert.Equal(t, "opp", opp.Relationship)
}

func openCacheTestStore(t *testing.T) (*db.Store, func()) {
	t.Helper()
	database, err := db.Open(":memory:")
	require.NoError(t, err)
	require.NoError(t, db.Migrate(t.Context(), database))
	store := db.NewStore(database)
	return store, func() {
		_ = store.Close()
		_ = database.Close()
	}
}

func seedEvalFixture(t *testing.T, store *db.Store) {
	t.Helper()
	ctx := t.Context()

	week1, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)
	week2, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 2)
	require.NoError(t, err)

	kickoff := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)

	// g1: Final with lines, props, sharp benchmarks, market quotes, Push, Void, and boxscore.
	_, err = store.UpsertGame(ctx, db.Game{
		ID:          "g1",
		WeekID:      week1.ID,
		OddsEventID: new("evt-buf-mia"),
		HomeTeam:    "BUF",
		AwayTeam:    "MIA",
		HomeName:    "Buffalo Bills",
		AwayName:    "Miami Dolphins",
		HomeESPNID:  "2",
		AwayESPNID:  "15",
		Kickoff:     kickoff,
		Status:      db.GameFinal,
		HomeScore:   new(27),
		AwayScore:   new(20),
	})
	require.NoError(t, err)

	// g2: Final with zero pre-kickoff odds (only post-kickoff poison).
	_, err = store.UpsertGame(ctx, db.Game{
		ID:          "g2",
		WeekID:      week1.ID,
		OddsEventID: new("evt-kc-bal"),
		HomeTeam:    "KC",
		AwayTeam:    "BAL",
		HomeName:    "Kansas City Chiefs",
		AwayName:    "Baltimore Ravens",
		HomeESPNID:  "12",
		AwayESPNID:  "33",
		Kickoff:     kickoff,
		Status:      db.GameFinal,
		HomeScore:   new(24),
		AwayScore:   new(21),
	})
	require.NoError(t, err)

	// g3: Scheduled (non-final).
	_, err = store.UpsertGame(ctx, db.Game{
		ID:       "g3",
		WeekID:   week1.ID,
		HomeTeam: "PHI",
		AwayTeam: "DAL",
		HomeName: "Philadelphia Eagles",
		AwayName: "Dallas Cowboys",
		Kickoff:  kickoff.Add(3 * time.Hour),
		Status:   db.GameScheduled,
	})
	require.NoError(t, err)

	// g4: Week 2 final game with spread + ML so multi-week parlay grading runs.
	kickoff2 := kickoff.Add(7 * 24 * time.Hour)
	_, err = store.UpsertGame(ctx, db.Game{
		ID:          "g4",
		WeekID:      week2.ID,
		OddsEventID: new("evt-sf-sea"),
		HomeTeam:    "SF",
		AwayTeam:    "SEA",
		HomeName:    "San Francisco 49ers",
		AwayName:    "Seattle Seahawks",
		HomeESPNID:  "25",
		AwayESPNID:  "26",
		Kickoff:     kickoff2,
		Status:      db.GameFinal,
		HomeScore:   new(31),
		AwayScore:   new(17),
	})
	require.NoError(t, err)

	bufRoster := `{"athletes":[{"items":[
		{"id":"espn-allen","fullName":"Josh Allen","position":{"abbreviation":"QB"},"injuries":[]},
		{"id":"espn-shakir","fullName":"Khalil Shakir","position":{"abbreviation":"WR"},"injuries":[]},
		{"id":"espn-dnp","fullName":"Inactive Player","position":{"abbreviation":"WR"},"injuries":[]}
	]}]}`
	archiveGameResp(t, store, "espn", db.ArchiveRosterKey("2"), kickoff.Add(-2*time.Hour), bufRoster)

	preLinesW1 := `[
		{
			"id": "evt-buf-mia",
			"commence_time": "2025-09-07T17:00:00Z",
			"home_team": "Buffalo Bills",
			"away_team": "Miami Dolphins",
			"bookmakers": [
				{
					"key": "pinnacle",
					"markets": [
						{"key": "spreads", "outcomes": [
							{"name": "Buffalo Bills", "price": -105, "point": -3.5},
							{"name": "Miami Dolphins", "price": -115, "point": 3.5}
						]},
						{"key": "h2h", "outcomes": [
							{"name": "Buffalo Bills", "price": -180},
							{"name": "Miami Dolphins", "price": 155}
						]},
						{"key": "totals", "outcomes": [
							{"name": "Over", "price": -110, "point": 47.0},
							{"name": "Under", "price": -110, "point": 47.0}
						]}
					]
				},
				{
					"key": "draftkings",
					"markets": [
						{"key": "spreads", "outcomes": [
							{"name": "Buffalo Bills", "price": -110, "point": -3.5},
							{"name": "Miami Dolphins", "price": -110, "point": 3.5}
						]}
					]
				},
				{
					"key": "fanduel",
					"markets": [
						{"key": "spreads", "outcomes": [
							{"name": "Buffalo Bills", "price": -115, "point": -3.5},
							{"name": "Miami Dolphins", "price": -105, "point": 3.5}
						]}
					]
				}
			]
		}
	]`
	archiveGameResp(t, store, "odds", db.ArchiveOddsLinesKey, kickoff.Add(-30*time.Minute), preLinesW1)

	preLinesW2 := `[
		{
			"id": "evt-sf-sea",
			"commence_time": "2025-09-14T17:00:00Z",
			"home_team": "San Francisco 49ers",
			"away_team": "Seattle Seahawks",
			"bookmakers": [
				{
					"key": "pinnacle",
					"markets": [
						{"key": "spreads", "outcomes": [
							{"name": "San Francisco 49ers", "price": -110, "point": -6.5},
							{"name": "Seattle Seahawks", "price": -110, "point": 6.5}
						]},
						{"key": "h2h", "outcomes": [
							{"name": "San Francisco 49ers", "price": -260},
							{"name": "Seattle Seahawks", "price": 215}
						]}
					]
				}
			]
		}
	]`
	archiveGameResp(t, store, "odds", db.ArchiveOddsLinesKey, kickoff2.Add(-30*time.Minute), preLinesW2)

	postLines := `[
		{
			"id": "evt-kc-bal",
			"commence_time": "2025-09-07T17:00:00Z",
			"home_team": "Kansas City Chiefs",
			"away_team": "Baltimore Ravens",
			"bookmakers": [{"key": "pinnacle", "markets": [{"key": "h2h", "outcomes": [
				{"name": "Kansas City Chiefs", "price": -150},
				{"name": "Baltimore Ravens", "price": 130}
			]}]}]
		}
	]`
	archiveGameResp(t, store, "odds", db.ArchiveOddsLinesKey, kickoff, postLines)

	preProps := `{
		"id": "evt-buf-mia",
		"bookmakers": [{
			"key": "pinnacle",
			"markets": [{
				"key": "player_reception_yds",
				"outcomes": [
					{"name": "Over", "description": "Khalil Shakir", "price": -115, "point": 54.5},
					{"name": "Under", "description": "Khalil Shakir", "price": -105, "point": 54.5},
					{"name": "Over", "description": "Inactive Player", "price": -110, "point": 24.5}
				]
			}]
		}]
	}`
	archiveGameResp(t, store, "odds", db.ArchiveOddsPropsKey("g1"), kickoff.Add(-20*time.Minute), preProps)

	boxJSON := `{
		"header": {"competitions": [{"status": {"type": {"completed": true}}}]},
		"boxscore": {"players": [{
			"team": {"abbreviation": "BUF"},
			"statistics": [{
				"name": "receiving",
				"keys": ["receptions", "receivingYards", "receivingTouchdowns"],
				"athletes": [{
					"athlete": {"id": "espn-shakir", "displayName": "Khalil Shakir"},
					"stats": ["6", "72", "1"]
				}]
			}]
		}]}
	}`
	archiveGameResp(t, store, "espn", db.ArchiveSummaryKey("g1"), kickoff.Add(4*time.Hour), boxJSON)
}

func archiveGameResp(t *testing.T, store *db.Store, source, key string, fetchedAt time.Time, body string) {
	t.Helper()
	require.NoError(t, store.SaveAPIResponse(t.Context(), archive.Record{
		Source:    source,
		Key:       key,
		Method:    "GET",
		URL:       "https://example.test/" + key,
		Status:    200,
		FetchedAt: fetchedAt,
		Body:      []byte(body),
	}))
}

func TestEvaluateSlateWithContextCancellation(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, cleanup := openCacheTestStore(t)
	defer cleanup()

	seedEvalFixture(t, store)

	slate, err := LoadMarketSlate(ctx, store, Filter{})
	require.NoError(t, err)
	require.NotEmpty(t, slate.Games)

	got, err := EvaluateSlateWithContext(ctx, slate, Options{MinPairSamples: DefaultMinPairSamples})
	require.NoError(t, err)
	assert.Equal(t, EvaluateSlate(slate), got)

	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()

	_, err = EvaluateSlateWithContext(canceledCtx, slate, Options{MinPairSamples: DefaultMinPairSamples})
	require.ErrorIs(t, err, context.Canceled)
}
