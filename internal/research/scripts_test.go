package research

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/market"
)

func TestClassifyGameScriptsWindUnderBeatsShootoutAndRespectsIndoor(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC)
	games := map[string]analyzer.Game{
		"g-wind": {
			ID:      "g-wind",
			Home:    "BUF",
			Away:    "MIA",
			Kickoff: now.Add(2 * time.Hour),
			Indoor:  false,
			Weather: &analyzer.Weather{WindMPH: 21, GustMPH: 29, TempF: 44},
		},
		"g-dome": {
			ID:      "g-dome",
			Home:    "DET",
			Away:    "MIN",
			Kickoff: now.Add(3 * time.Hour),
			Indoor:  true,
			// Dome must ignore outdoor wind data.
			Weather: &analyzer.Weather{WindMPH: 28, GustMPH: 38, PrecipIn: 0.60},
		},
	}
	rows := []board.Row{
		{GameID: "g-wind", Market: market.Total, Side: "OVER", Line: new(50.5), Odds: -110},
		{GameID: "g-wind", Market: market.Total, Side: "UNDER", Line: new(50.5), Odds: -110},
		{GameID: "g-dome", Market: market.Total, Side: "OVER", Line: new(50.5), Odds: -110},
		{GameID: "g-dome", Market: market.Total, Side: "UNDER", Line: new(50.5), Odds: -110},
	}

	cards := ClassifyGameScripts(GameScriptsInput{
		Games: games,
		Rows:  rows,
		Now:   now,
	})
	require.Len(t, cards, 2)

	assert.Equal(t, "g-wind", cards[0].Game.ID)
	assert.Equal(t, ScriptWindUnder, cards[0].Script)
	assert.Equal(t, "Wind Under", cards[0].Label)
	require.NotNil(t, cards[0].TopLeg)
	assert.Equal(t, market.Total, cards[0].TopLeg.Row.Market)
	assert.Equal(t, "UNDER", cards[0].TopLeg.Row.Side)

	assert.Equal(t, "g-dome", cards[1].Game.ID)
	assert.Equal(t, ScriptShootout, cards[1].Script)
	assert.Equal(t, "Shootout", cards[1].Label)
	require.NotNil(t, cards[1].TopLeg)
	assert.Equal(t, market.Total, cards[1].TopLeg.Row.Market)
	assert.Equal(t, "OVER", cards[1].TopLeg.Row.Side)
}

func TestClassifyGameScriptsShootoutByEPAMismatch(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC)
	games := map[string]analyzer.Game{
		"g-calm": {
			ID:      "g-calm",
			Home:    "KC",
			Away:    "LV",
			Kickoff: now.Add(2 * time.Hour),
			Weather: &analyzer.Weather{WindMPH: 7, GustMPH: 11},
			HomeEPA: &analyzer.TeamDefenseProfile{OffPassEPARank: 4, DefPassEPAAllowedRank: 15},
			AwayEPA: &analyzer.TeamDefenseProfile{OffPassEPARank: 18, DefPassEPAAllowedRank: 27},
		},
		"g-breezy": {
			ID:      "g-breezy",
			Home:    "CIN",
			Away:    "CLE",
			Kickoff: now.Add(3 * time.Hour),
			Weather: &analyzer.Weather{WindMPH: 16, GustMPH: 20},
			HomeEPA: &analyzer.TeamDefenseProfile{OffPassEPARank: 3, DefPassEPAAllowedRank: 14},
			AwayEPA: &analyzer.TeamDefenseProfile{OffPassEPARank: 20, DefPassEPAAllowedRank: 29},
		},
	}

	cards := ClassifyGameScripts(GameScriptsInput{Games: games, Now: now})
	require.Len(t, cards, 2)
	assert.Equal(t, ScriptShootout, cards[0].Script)
	assert.Contains(t, cards[0].Summary, "KC #4 pass off")
	assert.Equal(t, ScriptMatchupSpot, cards[1].Script)
	assert.Nil(t, cards[1].TopLeg)
	assert.Nil(t, cards[1].SGPPair)
}

func TestClassifyGameScriptsClockDrainAndMissingEPAFallback(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC)
	games := map[string]analyzer.Game{
		"g-drain": {
			ID:      "g-drain",
			Home:    "PHI",
			Away:    "NYG",
			Kickoff: now.Add(2 * time.Hour),
			HomeEPA: &analyzer.TeamDefenseProfile{OffRushEPA: 0.11, OffRushEPARank: 3},
			AwayEPA: &analyzer.TeamDefenseProfile{DefRushEPAAllowed: 0.06, DefRushEPAAllowedRank: 26},
		},
		"g-no-epa": {
			ID:      "g-no-epa",
			Home:    "SF",
			Away:    "ARI",
			Kickoff: now.Add(3 * time.Hour),
		},
	}
	rows := []board.Row{
		{GameID: "g-drain", Market: market.Spread, Team: "PHI", Side: "TEAM", Line: new(-7.5), Odds: -110},
		{GameID: "g-drain", Market: market.Spread, Team: "NYG", Side: "TEAM", Line: new(7.5), Odds: -110},
		{
			GameID: "g-drain", Market: market.RushYds, Team: "PHI",
			PlayerID: "rb1", PlayerName: "Saquon Barkley", Position: "RB",
			Side: "OVER", Line: new(88.5), Odds: -115,
		},
		{GameID: "g-no-epa", Market: market.Spread, Team: "SF", Side: "TEAM", Line: new(-8.5), Odds: -110},
	}

	cards := ClassifyGameScripts(GameScriptsInput{
		Games: games,
		Rows:  rows,
		Now:   now,
	})
	require.Len(t, cards, 2)

	assert.Equal(t, ScriptClockDrain, cards[0].Script)
	assert.Equal(t, "PHI", cards[0].FavoriteTeam)
	assert.InDelta(t, -7.5, cards[0].FavoriteSpread, 0.001)
	require.NotNil(t, cards[0].TopLeg)
	assert.Equal(t, "PHI", cards[0].TopLeg.Row.Team)

	// Missing EPA should fall back cleanly to Matchup Spot instead of guessing.
	assert.Equal(t, ScriptMatchupSpot, cards[1].Script)
	require.NotNil(t, cards[1].TopLeg)
}

func TestClassifyGameScriptsVacatedUsageFiltersLowUsage(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC)
	games := map[string]analyzer.Game{
		"g-star-out": {
			ID:      "g-star-out",
			Home:    "DAL",
			Away:    "WAS",
			Kickoff: now.Add(2 * time.Hour),
			Injuries: map[string][]analyzer.Injury{
				"DAL": {
					{AthleteID: "wr1", FullName: "CeeDee Lamb", Position: "WR", Status: "Out"},
				},
			},
		},
		"g-depth-out": {
			ID:      "g-depth-out",
			Home:    "GB",
			Away:    "CHI",
			Kickoff: now.Add(3 * time.Hour),
			Injuries: map[string][]analyzer.Injury{
				"GB": {
					{AthleteID: "wr9", FullName: "Depth Receiver", Position: "WR", Status: "Out"},
				},
			},
		},
		"g-no-stats": {
			ID:      "g-no-stats",
			Home:    "SEA",
			Away:    "LAR",
			Kickoff: now.Add(4 * time.Hour),
			Injuries: map[string][]analyzer.Injury{
				"LAR": {
					{AthleteID: "rb-x", FullName: "Kyren Williams", Position: "RB", Status: "IR"},
				},
			},
		},
	}
	stats := map[string]analyzer.PlayerStats{
		"wr1": {
			Position: "WR",
			Usage: &analyzer.PlayerUsage{
				Last3TargetShare: 0.28,
				Last3SnapAvg:     0.92,
			},
		},
		"wr9": {
			Position: "WR",
			Usage: &analyzer.PlayerUsage{
				Last3TargetShare: 0.03,
				Last3SnapAvg:     0.12,
			},
		},
	}
	rows := []board.Row{
		{
			GameID: "g-star-out", Market: market.RecYds, Team: "DAL",
			PlayerID: "wr2", PlayerName: "Jalen Tolbert", Position: "WR",
			Side: "OVER", Line: new(44.5), Odds: -110,
		},
		{
			GameID: "g-star-out", Market: market.Total, Side: "UNDER", Line: new(44.5), Odds: -110,
		},
	}

	cards := ClassifyGameScripts(GameScriptsInput{
		Games: games,
		Rows:  rows,
		Stats: stats,
		Now:   now,
	})
	require.Len(t, cards, 3)

	assert.Equal(t, ScriptVacatedUsage, cards[0].Script)
	require.Len(t, cards[0].OutPlayers, 1)
	assert.Equal(t, "CeeDee Lamb", cards[0].OutPlayers[0].Name)
	require.NotNil(t, cards[0].TopLeg)
	assert.Equal(t, "Jalen Tolbert", cards[0].TopLeg.Row.PlayerName)

	assert.Equal(t, ScriptMatchupSpot, cards[1].Script)
	assert.Empty(t, cards[1].OutPlayers)

	assert.Equal(t, ScriptVacatedUsage, cards[2].Script)
	require.Len(t, cards[2].OutPlayers, 1)
	assert.Equal(t, "Kyren Williams", cards[2].OutPlayers[0].Name)
}

func TestClassifyGameScriptsSkipsConflictsAndFindsGreenStack(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC)
	games := map[string]analyzer.Game{
		"g1": {
			ID:      "g1",
			Home:    "KC",
			Away:    "BUF",
			Kickoff: now.Add(2 * time.Hour),
			Indoor:  true,
		},
		"g-started": {
			ID:      "g-started",
			Home:    "NYJ",
			Away:    "NE",
			Kickoff: now.Add(-30 * time.Minute),
			Started: true,
		},
	}
	rows := []board.Row{
		// Same player/market as active slip -> must be skipped.
		{
			GameID: "g1", Market: market.Total, Side: "OVER", Line: new(49.5), Odds: -108,
		},
		// Correlated Green pair on KC: QB pass yds over + WR rec yds over.
		{
			GameID: "g1", Market: market.PassYds, Team: "KC",
			PlayerID: "qb1", PlayerName: "Patrick Mahomes", Position: "QB",
			Side: "OVER", Line: new(275.5), Odds: -115,
		},
		{
			GameID: "g1", Market: market.RecYds, Team: "KC",
			PlayerID: "wr1", PlayerName: "Xavier Worthy", Position: "WR",
			Side: "OVER", Line: new(62.5), Odds: -110,
		},
	}
	slipLegs := []analyzer.Leg{
		{ID: 10, GameID: "g1", Market: market.Total, Side: "OVER", Line: new(49.5), Odds: -110},
	}

	first := ClassifyGameScripts(GameScriptsInput{
		Games:    games,
		Rows:     rows,
		SlipLegs: slipLegs,
		Now:      now,
	})
	second := ClassifyGameScripts(GameScriptsInput{
		Games:    games,
		Rows:     rows,
		SlipLegs: slipLegs,
		Now:      now,
	})
	require.Len(t, first, 1)
	assert.Equal(t, first, second, "ClassifyGameScripts must be deterministic")

	card := first[0]
	assert.Equal(t, ScriptShootout, card.Script)
	require.NotNil(t, card.TopLeg)
	assert.NotEqual(t, market.Total, card.TopLeg.Row.Market, "already-picked Total OVER must be skipped")

	require.NotNil(t, card.SGPPair)
	assert.NotEmpty(t, card.SGPPair.Title)
	assert.Contains(t, card.SGPPair.Disclaimer, "SGP tax")
	assert.NotZero(t, card.SGPPair.CombinedOdds)
	markets := []string{card.SGPPair.Legs[0].Row.Market, card.SGPPair.Legs[1].Row.Market}
	assert.ElementsMatch(t, []string{market.PassYds, market.RecYds}, markets)
}

func TestClassifyGameScriptsEmptyInput(t *testing.T) {
	t.Parallel()

	assert.Nil(t, ClassifyGameScripts(GameScriptsInput{}))
}

func TestClassifyGameScriptsLargeSlateLatency(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC)
	games := make(map[string]analyzer.Game, 16)
	rows := make([]board.Row, 0, 16*40)

	for g := range 16 {
		gameID := fmt.Sprintf("g-%02d", g)
		home := fmt.Sprintf("H%02d", g)
		away := fmt.Sprintf("A%02d", g)
		kickoff := now.Add(time.Duration(g+1) * time.Hour)
		games[gameID] = analyzer.Game{
			ID:      gameID,
			Home:    home,
			Away:    away,
			Kickoff: kickoff,
		}
		rows = append(rows,
			board.Row{
				GameID:  gameID,
				Kickoff: kickoff,
				Market:  market.Total,
				Side:    "OVER",
				Line:    new(47.5),
				Odds:    -110,
				Text:    "Over 47.5",
			},
			board.Row{
				GameID:  gameID,
				Kickoff: kickoff,
				Market:  market.Spread,
				Team:    home,
				Side:    "TEAM",
				Line:    new(-3.5),
				Odds:    -110,
				Text:    home + " -3.5",
			},
		)
		for p := range 38 {
			rows = append(rows, board.Row{
				GameID:     gameID,
				Kickoff:    kickoff,
				Market:     market.RecYds,
				Team:       home,
				PlayerID:   fmt.Sprintf("p-%02d-%02d", g, p),
				PlayerName: fmt.Sprintf("WR %02d-%02d", g, p),
				Side:       "OVER",
				Line:       new(float64(45+p) + 0.5),
				Odds:       -110,
				Text:       fmt.Sprintf("WR %02d-%02d Over %d.5 Rec Yds", g, p, 45+p),
			})
		}
	}

	slipLegs := []analyzer.Leg{
		{
			ID:     1,
			GameID: "g-00",
			Market: market.Spread,
			Team:   "H00",
			Side:   "TEAM",
			Line:   new(-3.5),
			Odds:   -110,
		},
	}

	start := time.Now()
	cards := ClassifyGameScripts(GameScriptsInput{
		Games:    games,
		Rows:     rows,
		SlipLegs: slipLegs,
		Now:      now,
	})
	elapsed := time.Since(start)

	require.Len(t, cards, 16)
	for _, card := range cards {
		assert.NotNil(t, card.TopLeg, "game %s should have a top leg", card.Game.ID)
	}
	assert.Less(t, elapsed, time.Second, "ClassifyGameScripts on 16 games x 40 rows should stay well under 1s")
}
