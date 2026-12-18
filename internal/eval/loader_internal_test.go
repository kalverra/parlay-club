package eval

import (
	"fmt"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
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

	var mayeLeg, shakirLeg, foreignLeg, totalLeg analyzer.Leg
	for _, l := range legs {
		switch {
		case l.Market == "PASS_YDS":
			mayeLeg = l
		case l.PlayerName == "Khalil Shakir":
			shakirLeg = l
		case l.PlayerName == "Foreign Player":
			foreignLeg = l
		case l.Market == "TOTAL":
			totalLeg = l
		}
	}

	assert.Equal(t, "NE", mayeLeg.Team)
	assert.Equal(t, "espn-maye", mayeLeg.PlayerID)
	assert.Equal(t, "QB", mayeLeg.Position)
	// Median implied probability of -115 and -105 is near -110.
	assert.InDelta(t, -110, mayeLeg.Odds, 2)

	assert.Equal(t, "BUF", shakirLeg.Team)
	assert.Equal(t, "espn-shakir", shakirLeg.PlayerID)

	assert.Empty(t, foreignLeg.Team, "player on team outside game home/away must not be backfilled")
	assert.Empty(t, totalLeg.Team, "TOTAL market must keep empty team")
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

	const numGames = 24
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
		for _, leg := range canon {
			res := parlay.Lost
			if i < 18 {
				res = parlay.Won
			}
			evalLegs = append(evalLegs, EvaluatedLeg{
				GameID: gid,
				Leg:    leg,
				Result: res,
				Report: analyzer.LegReport{Hit: analyzer.HitChance{Prob: 0.50}},
			})
		}
		games = append(games, EvaluatedGame{
			Game: analyzer.Game{ID: gid, Home: "NE", Away: "BUF"},
			Legs: evalLegs,
		})
	}

	summary := buildPairDiscovery(MarketSlate{Games: games}, 10)
	byArch := make(map[string]PairCorrelationRow, len(summary.GreenCandidates))
	for _, row := range summary.GreenCandidates {
		byArch[row.Archetype] = row
	}

	sameTeam, ok := byArch["(pass_yds_over, same_team_rec_yds_over)"]
	require.True(t, ok, "expected backfilled same-team prop pair in green candidates")
	assert.Equal(t, "same_team", sameTeam.Relationship)

	opp, ok := byArch["(pass_yds_over, opp_rec_yds_over)"]
	require.True(t, ok, "expected backfilled opponent prop pair in green candidates")
	assert.Equal(t, "opp", opp.Relationship)
}
