package board_test

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/signals"
	"github.com/kalverra/parlay-club/internal/tz"
)

func findStarterBase(bases []board.StarterBase, style board.StarterStyle) (board.StarterBase, bool) {
	for _, base := range bases {
		if base.Style == style {
			return base, true
		}
	}
	return board.StarterBase{}, false
}

func addStarterTDQuote(games map[string]analyzer.Game, gameID, team, player string, medianImplied float64) {
	game := games[gameID]
	if game.Quotes == nil {
		game.Quotes = make(map[analyzer.SharpLineKey]analyzer.MarketQuote)
	}
	game.Quotes[analyzer.SharpLineKey{
		MarketType: "ANYTIME_TD",
		Team:       team,
		PlayerName: db.NormalizePlayerName(player),
		Side:       "YES",
	}] = analyzer.MarketQuote{MedianImplied: medianImplied, HoldPct: 0.04, BookCount: 4}
	games[gameID] = game
}

func starterRowKey(row board.Row) db.SelectionKey {
	return db.SelectionKey{
		GameID:     row.GameID,
		MarketType: row.Market,
		Team:       row.Team,
		PlayerName: row.PlayerName,
		PlayerID:   row.PlayerID,
		Side:       row.Side,
	}
}

func starterLegHitPct(leg board.LegHighlight) int {
	return min(max(int(math.Round(leg.Report.Hit.Prob*100)), 1), 99)
}

func starterTicketPct(legs []board.LegHighlight) (int, bool) {
	if len(legs) == 0 {
		return 0, false
	}
	product := 1.0
	for _, leg := range legs {
		p := leg.Report.Hit.Prob
		if !(p > 0 && p < 1) {
			return 0, false
		}
		product *= p
	}
	return min(max(int(math.Round(product*100)), 1), 99), true
}

func assertStarterLegsValid(
	t *testing.T,
	bases []board.StarterBase,
	slipLegs []analyzer.Leg,
	games map[string]analyzer.Game,
) {
	t.Helper()
	for _, base := range bases {
		assert.NotEmpty(t, base.Name, "base has a display name")
		assert.NotEmpty(t, base.Tagline, "base has a tagline")
		assert.True(t, base.Build.Scored, "base has a build score")
		assert.True(t, base.Cut.Has, "base has the book's cut")
		assert.NotEmpty(t, base.Cut.Short, "base cut has a short chip label")
		assert.NotZero(t, base.CombinedOdds, "base has combined odds")
		assert.Greater(t, base.CombinedChance.Prob, 0.0, "base has a combined chance")
		assert.Less(t, base.CombinedChance.Prob, 1.0, "base has a combined chance")
		ticket := make([]analyzer.Leg, 0, len(slipLegs)+len(base.Legs))
		for i, leg := range slipLegs {
			copyLeg := leg
			copyLeg.ID = int64(i + 1)
			ticket = append(ticket, copyLeg)
		}
		for i, leg := range base.Legs {
			assert.NotEqual(t, analyzer.PriceTagRipOff, leg.Report.Value.Tag)
			assert.NotEmpty(t, leg.Row.Text, "row fixture should carry text")
			al := board.RowToAnalyzerLeg(leg.Row)
			al.ID = int64(len(slipLegs) + i + 1)
			ticket = append(ticket, al)
		}
		for _, finding := range analyzer.Lint(ticket, games) {
			assert.NotEqual(t, analyzer.LintRed, finding.Severity,
				"base %s has a Red conflict: %s", base.Name, finding.Title)
		}
	}
}

func TestBuildStarterBasesCleanLines(t *testing.T) {
	t.Parallel()

	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "BUF", Away: "MIA"},
		"g2": {ID: "g2", Home: "KC", Away: "LV"},
		"g3": {ID: "g3", Home: "PHI", Away: "DAL"},
	}
	rows := []board.Row{
		{GameID: "g1", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-2.5), Odds: -110, Text: "BUF -2.5"},
		{GameID: "g2", Market: "SPREAD", Team: "KC", Side: "TEAM", Line: new(-3.0), Odds: -115, Text: "KC -3"},
		{GameID: "g3", Market: "ML", Team: "PHI", Side: "TEAM", Odds: -150, Text: "PHI ML"},
		{GameID: "g1", Market: "ML", Team: "MIA", Side: "TEAM", Odds: -600, Text: "MIA ML"},
	}

	bases := board.BuildStarterBases(rows, games, board.StarterBaseOptions{MaxBases: 5})
	base, ok := findStarterBase(bases, board.StyleCleanLines)
	require.True(t, ok, "Clean Lines should build from good game lines: %+v", bases)
	require.GreaterOrEqual(t, len(base.Legs), 2)
	require.LessOrEqual(t, len(base.Legs), 3)
	seenGames := make(map[string]bool)
	for _, leg := range base.Legs {
		assert.Contains(t, []string{"SPREAD", "TOTAL", "ML"}, leg.Row.Market)
		assert.False(t, seenGames[leg.Row.GameID], "Clean Lines stays cross-game")
		seenGames[leg.Row.GameID] = true
		assert.NotEqual(t, -600, leg.Row.Odds, "Rip Off prices never surface")
	}
	assertStarterLegsValid(t, bases, nil, games)
}

func TestBuildStarterBasesFillsFromFairPriceNeverRipOff(t *testing.T) {
	t.Parallel()

	earlyKickoff := time.Date(2026, 11, 15, 13, 0, 0, 0, tz.Eastern)
	lateKickoff := time.Date(2026, 11, 15, 16, 25, 0, 0, tz.Eastern)
	snfKickoff := time.Date(2026, 11, 15, 20, 20, 0, 0, tz.Eastern)
	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "BUF", Away: "MIA", Kickoff: earlyKickoff},
		"g2": {ID: "g2", Home: "KC", Away: "LV", Kickoff: lateKickoff},
		"g3": {ID: "g3", Home: "PHI", Away: "DAL", Kickoff: snfKickoff},
		"g4": {ID: "g4", Home: "SF", Away: "SEA", Kickoff: snfKickoff},
	}
	rows := []board.Row{
		{GameID: "g1", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-3.0), Odds: -110, Text: "BUF -3"},
		{GameID: "g2", Market: "SPREAD", Team: "KC", Side: "TEAM", Line: new(-4.5), Odds: -110, Text: "KC -4.5"},
		{GameID: "g3", Market: "ML", Team: "PHI", Side: "TEAM", Odds: -150, Text: "PHI ML"},
		{
			GameID: "g1", Market: "PASS_YDS", Team: "BUF", PlayerID: "qb1", PlayerName: "Joe Burrow",
			Side: "OVER", Line: new(245.5), Odds: -110, Text: "Burrow 245.5+",
		},
		{
			GameID: "g1", Market: "REC_YDS", Team: "BUF", PlayerID: "wr1", PlayerName: "Ja'Marr Chase",
			Side: "OVER", Line: new(42.5), Odds: -110, Text: "Chase 42.5+",
		},
		{
			GameID: "g1", Market: "ANYTIME_TD", Team: "BUF", PlayerID: "td1", PlayerName: "TD One",
			Side: "YES", Odds: 220, Text: "TD One",
		},
		{
			GameID: "g2", Market: "ANYTIME_TD", Team: "KC", PlayerID: "td2", PlayerName: "TD Two",
			Side: "YES", Odds: 220, Text: "TD Two",
		},
		{
			GameID: "g3", Market: "ANYTIME_TD", Team: "PHI", PlayerID: "td3", PlayerName: "TD Three",
			Side: "YES", Odds: 220, Text: "TD Three",
		},
		{GameID: "g4", Market: "ML", Team: "SF", Side: "TEAM", Odds: -500, Text: "SF chalk"},
	}

	bases := board.BuildStarterBases(rows, games, board.StarterBaseOptions{MaxBases: 5})
	require.NotEmpty(t, bases, "Quick Picks fill from Fair Price when no Good Price row exists")
	for _, base := range bases {
		for _, leg := range base.Legs {
			assert.Equal(t, analyzer.PriceTagFair, leg.Report.Value.Tag)
			assert.NotEqual(t, analyzer.PriceTagRipOff, leg.Report.Value.Tag)
			assert.NotEqual(t, -500, leg.Row.Odds, "Rip Off chalk never enters a Quick Pick")
		}
	}
	assertStarterLegsValid(t, bases, nil, games)
}

func TestBuildStarterBasesGameScriptStack(t *testing.T) {
	t.Parallel()

	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "CIN", Away: "BAL"},
		"g2": {ID: "g2", Home: "KC", Away: "LV"},
		"g3": {ID: "g3", Home: "PHI", Away: "DAL"},
	}
	addQuoteWithImplied(games, "g1", "PASS_YDS", "CIN", "Joe Burrow", 245.5, 0.54)
	addQuoteWithImplied(games, "g1", "REC_YDS", "CIN", "Ja'Marr Chase", 42.5, 0.54)
	addQuoteWithImplied(games, "g2", "REC_YDS", "KC", "Xavier Worthy", 42.5, 0.54)
	addQuoteWithImplied(games, "g3", "REC_YDS", "PHI", "A.J. Brown", 42.5, 0.54)
	rows := []board.Row{
		{
			GameID: "g1", Market: "PASS_YDS", Team: "CIN", PlayerID: "qb1", PlayerName: "Joe Burrow",
			Side: "OVER", Line: new(245.5), Odds: -110, Text: "Burrow 245.5+",
			HasStatsEdge: true, PromisingStory: signals.StoryDueVolume,
		},
		{
			GameID: "g1", Market: "REC_YDS", Team: "CIN", PlayerID: "wr1", PlayerName: "Ja'Marr Chase",
			Side: "OVER", Line: new(42.5), Odds: -110, Text: "Chase 42.5+",
			HasStatsEdge: true, PromisingStory: signals.StoryBounceBack,
		},
		{
			GameID: "g2", Market: "REC_YDS", Team: "KC", PlayerID: "wr2", PlayerName: "Xavier Worthy",
			Side: "OVER", Line: new(42.5), Odds: -110, Text: "Worthy 42.5+",
		},
		{
			GameID: "g3", Market: "REC_YDS", Team: "PHI", PlayerID: "wr3", PlayerName: "A.J. Brown",
			Side: "OVER", Line: new(42.5), Odds: -110, Text: "Brown 42.5+",
		},
	}

	bases := board.BuildStarterBases(rows, games, board.StarterBaseOptions{MaxBases: 5})
	base, ok := findStarterBase(bases, board.StyleGameScriptStack)
	require.True(t, ok, "Game-Script Stack should find the promising pass-catch pair: %+v", bases)
	require.Len(t, base.Legs, 2)
	assert.Equal(t, "g1", base.Legs[0].Row.GameID)
	assert.Equal(t, "g1", base.Legs[1].Row.GameID)
	assert.True(t, base.Legs[0].Row.HasStatsEdge, "Game-Script Stack uses Promising Picks only")
	assert.True(t, base.Legs[1].Row.HasStatsEdge, "Game-Script Stack uses Promising Picks only")
	assert.Equal(t, "Same-game legs pay less than straight math after the book's SGP tax.", base.SGPNote)
	assertStarterLegsValid(t, bases, nil, games)

	// Without Promising Picks in the game, Game-Script Stack stays empty.
	plainRows := make([]board.Row, len(rows))
	copy(plainRows, rows)
	for i := range plainRows {
		plainRows[i].HasStatsEdge = false
		plainRows[i].PromisingStory = ""
	}
	plainBases := board.BuildStarterBases(plainRows, games, board.StarterBaseOptions{MaxBases: 5})
	_, hasStack := findStarterBase(plainBases, board.StyleGameScriptStack)
	assert.False(t, hasStack, "Game-Script Stack requires Promising Picks")
}

func TestBuildStarterBasesLockedGameKeepsOtherSlipLegsInTicket(t *testing.T) {
	t.Parallel()

	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "CIN", Away: "BAL"},
		"g2": {ID: "g2", Home: "KC", Away: "LV"},
		"g3": {ID: "g3", Home: "PHI", Away: "DAL"},
	}
	addQuoteWithImplied(games, "g1", "PASS_YDS", "CIN", "Joe Burrow", 245.5, 0.54)
	addQuoteWithImplied(games, "g1", "REC_YDS", "CIN", "Ja'Marr Chase", 42.5, 0.54)
	addQuoteWithImplied(games, "g2", "REC_YDS", "KC", "Xavier Worthy", 42.5, 0.54)
	rows := []board.Row{
		{
			GameID: "g1", Market: "PASS_YDS", Team: "CIN", PlayerID: "qb1", PlayerName: "Joe Burrow",
			Side: "OVER", Line: new(245.5), Odds: -110, Text: "Burrow 245.5+",
			HasStatsEdge: true, PromisingStory: signals.StoryDueVolume,
		},
		{
			GameID: "g1", Market: "REC_YDS", Team: "CIN", PlayerID: "wr1", PlayerName: "Ja'Marr Chase",
			Side: "OVER", Line: new(42.5), Odds: -110, Text: "Chase 42.5+",
			HasStatsEdge: true, PromisingStory: signals.StoryBounceBack,
		},
		{
			GameID: "g2", Market: "REC_YDS", Team: "KC", PlayerID: "wr2", PlayerName: "Xavier Worthy",
			Side: "OVER", Line: new(42.5), Odds: -110, Text: "Worthy 42.5+",
		},
	}
	slipLegs := []analyzer.Leg{{
		GameID: "g3", Market: "SPREAD", Team: "PHI", Side: "SPREAD", Line: new(-2.5), Odds: -110,
	}}

	bases := board.BuildStarterBases(rows, games, board.StarterBaseOptions{
		MaxBases:     2,
		LockedGameID: "g1",
		SlipLegs:     slipLegs,
	})
	require.NotEmpty(t, bases, "locked game still builds while other-game slip legs stay in the ticket")
	for _, base := range bases {
		require.NotEmpty(t, base.Legs)
		ownProb := 1.0
		for _, leg := range base.Legs {
			assert.Equal(t, "g1", leg.Row.GameID, "locked shelf only suggests the locked game")
			ownProb *= leg.Report.Hit.Prob
		}
		assert.NotEmpty(t, base.CombinedChance.Percent, "ticket chance is carried out of the engine")
		assert.Greater(t, base.CombinedChance.Prob, 0.0, "ticket chance is carried out of the engine")
		assert.Less(t, base.CombinedChance.Prob, ownProb,
			"ticket chance includes the visible leg outside the locked game")
	}
	assertStarterLegsValid(t, bases, slipLegs, games)
}

func TestBuildStarterBasesLockedGamePrioritizesGameScriptStack(t *testing.T) {
	t.Parallel()

	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "CIN", Away: "BAL"},
	}
	addQuoteWithImplied(games, "g1", "PASS_YDS", "CIN", "Joe Burrow", 245.5, 0.54)
	addQuoteWithImplied(games, "g1", "REC_YDS", "CIN", "Ja'Marr Chase", 42.5, 0.54)
	rows := []board.Row{
		{GameID: "g1", Market: "SPREAD", Team: "CIN", Side: "TEAM", Line: new(-2.5), Odds: -110, Text: "CIN -2.5"},
		{GameID: "g1", Market: "TOTAL", Side: "OVER", Line: new(47.5), Odds: -110, Text: "Over 47.5"},
		{GameID: "g1", Market: "ML", Team: "CIN", Side: "TEAM", Odds: -150, Text: "CIN ML"},
		{
			GameID: "g1", Market: "PASS_YDS", Team: "CIN", PlayerID: "qb1", PlayerName: "Joe Burrow",
			Side: "OVER", Line: new(245.5), Odds: -110, Text: "Burrow 245.5+",
			HasStatsEdge: true, PromisingStory: signals.StoryDueVolume,
		},
		{
			GameID: "g1", Market: "REC_YDS", Team: "CIN", PlayerID: "wr1", PlayerName: "Ja'Marr Chase",
			Side: "OVER", Line: new(42.5), Odds: -110, Text: "Chase 42.5+",
			HasStatsEdge: true, PromisingStory: signals.StoryBounceBack,
		},
	}

	bases := board.BuildStarterBases(rows, games, board.StarterBaseOptions{
		MaxBases:     2,
		LockedGameID: "g1",
	})
	require.NotEmpty(t, bases)
	assert.Equal(t, board.StyleGameScriptStack, bases[0].Style,
		"locked single-game shelves keep Game-Script Stack ahead of the two-card cap: %+v", bases)
	_, ok := findStarterBase(bases, board.StyleGameScriptStack)
	require.True(t, ok, "Green stack surfaces on a locked game shelf")
}

func TestBuildStarterBasesHonestLongshot(t *testing.T) {
	t.Parallel()

	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "BUF", Away: "MIA"},
		"g2": {ID: "g2", Home: "KC", Away: "LV"},
		"g3": {ID: "g3", Home: "PHI", Away: "DAL"},
		"g4": {ID: "g4", Home: "SF", Away: "SEA"},
		"g5": {ID: "g5", Home: "DET", Away: "GB"},
	}
	for _, gid := range []string{"g1", "g2", "g3"} {
		addStarterTDQuote(games, gid, games[gid].Home, gid+" TD", 0.30)
	}
	addQuoteWithImplied(games, "g4", "REC_YDS", "SF", "Good WR 1", 48.5, 0.54)
	addQuoteWithImplied(games, "g5", "REC_YDS", "DET", "Good WR 2", 48.5, 0.54)
	rows := []board.Row{
		{
			GameID: "g1", Market: "ANYTIME_TD", Team: "BUF", PlayerID: "td1", PlayerName: "g1 TD",
			Side: "YES", Odds: 220, Text: "g1 TD",
		},
		{
			GameID: "g2", Market: "ANYTIME_TD", Team: "KC", PlayerID: "td2", PlayerName: "g2 TD",
			Side: "YES", Odds: 220, Text: "g2 TD",
		},
		{
			GameID: "g3", Market: "ANYTIME_TD", Team: "PHI", PlayerID: "td3", PlayerName: "g3 TD",
			Side: "YES", Odds: 220, Text: "g3 TD",
		},
		{
			GameID: "g4", Market: "REC_YDS", Team: "SF", PlayerID: "wr1", PlayerName: "Good WR 1",
			Side: "OVER", Line: new(48.5), Odds: -110, Text: "Good WR 1",
		},
		{
			GameID: "g5", Market: "REC_YDS", Team: "DET", PlayerID: "wr2", PlayerName: "Good WR 2",
			Side: "OVER", Line: new(48.5), Odds: -110, Text: "Good WR 2",
		},
	}

	bases := board.BuildStarterBases(rows, games, board.StarterBaseOptions{MaxBases: 5})
	base, ok := findStarterBase(bases, board.StyleHonestLongshot)
	require.True(t, ok, "Honest Longshot should build from the 20-45%% band: %+v", bases)
	require.NotEmpty(t, base.Legs)
	for _, leg := range base.Legs {
		pct := starterLegHitPct(leg)
		assert.GreaterOrEqual(t, pct, 20)
		assert.LessOrEqual(t, pct, 45)
		assert.Equal(t, "ANYTIME_TD", leg.Row.Market)
	}
	assertStarterLegsValid(t, bases, nil, games)
}

func TestBuildStarterBasesDeduplicatesAndCaps(t *testing.T) {
	t.Parallel()

	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "CIN", Away: "BAL"},
		"g2": {ID: "g2", Home: "KC", Away: "LV"},
		"g3": {ID: "g3", Home: "PHI", Away: "DAL"},
	}
	addQuoteWithImplied(games, "g1", "PASS_YDS", "CIN", "Joe Burrow", 245.5, 0.54)
	addQuoteWithImplied(games, "g1", "REC_YDS", "CIN", "Ja'Marr Chase", 42.5, 0.54)
	addQuoteWithImplied(games, "g2", "REC_YDS", "KC", "Xavier Worthy", 42.5, 0.54)
	addQuoteWithImplied(games, "g3", "REC_YDS", "PHI", "A.J. Brown", 42.5, 0.54)
	addStarterTDQuote(games, "g1", "CIN", "Chase TD", 0.30)
	addStarterTDQuote(games, "g2", "KC", "Worthy TD", 0.30)
	rows := []board.Row{
		{GameID: "g1", Market: "SPREAD", Team: "CIN", Side: "TEAM", Line: new(-2.5), Odds: -110, Text: "CIN -2.5"},
		{GameID: "g2", Market: "SPREAD", Team: "KC", Side: "TEAM", Line: new(-3.0), Odds: -110, Text: "KC -3"},
		{GameID: "g3", Market: "ML", Team: "PHI", Side: "TEAM", Odds: -150, Text: "PHI ML"},
		{
			GameID: "g1", Market: "PASS_YDS", Team: "CIN", PlayerID: "qb1", PlayerName: "Joe Burrow",
			Side: "OVER", Line: new(245.5), Odds: -110, Text: "Burrow 245.5+",
		},
		{
			GameID: "g1", Market: "REC_YDS", Team: "CIN", PlayerID: "wr1", PlayerName: "Ja'Marr Chase",
			Side: "OVER", Line: new(42.5), Odds: -110, Text: "Chase 42.5+",
		},
		{
			GameID: "g2", Market: "REC_YDS", Team: "KC", PlayerID: "wr2", PlayerName: "Xavier Worthy",
			Side: "OVER", Line: new(42.5), Odds: -110, Text: "Worthy 42.5+",
		},
		{
			GameID: "g3", Market: "REC_YDS", Team: "PHI", PlayerID: "wr3", PlayerName: "A.J. Brown",
			Side: "OVER", Line: new(42.5), Odds: -110, Text: "Brown 42.5+",
		},
		{
			GameID: "g1", Market: "ANYTIME_TD", Team: "CIN", PlayerID: "wr1", PlayerName: "Chase TD",
			Side: "YES", Odds: 220, Text: "Chase TD",
		},
		{
			GameID: "g2", Market: "ANYTIME_TD", Team: "KC", PlayerID: "wr2", PlayerName: "Worthy TD",
			Side: "YES", Odds: 220, Text: "Worthy TD",
		},
	}

	bases := board.BuildStarterBases(rows, games, board.StarterBaseOptions{MaxBases: 4})
	require.NotEmpty(t, bases)
	assert.LessOrEqual(t, len(bases), 4)
	for i, earlier := range bases {
		for _, later := range bases[i+1:] {
			shared := 0
			for _, laterLeg := range later.Legs {
				kl := starterRowKey(laterLeg.Row)
				for _, earlierLeg := range earlier.Legs {
					if db.SameSelection(kl, starterRowKey(earlierLeg.Row)) {
						shared++
						break
					}
				}
				if shared*2 > len(later.Legs) {
					t.Fatalf("%s shares too many legs with earlier %s", later.Name, earlier.Name)
				}
			}
		}
	}
	capped := board.BuildStarterBases(rows, games, board.StarterBaseOptions{MaxBases: 2})
	assert.Len(t, capped, 2)

	// The same board returns the same shelf in the same order.
	again := board.BuildStarterBases(rows, games, board.StarterBaseOptions{MaxBases: 4})
	assert.Equal(t, bases, again)
}

func TestBuildStarterBasesCoOpAndSlipConstraints(t *testing.T) {
	t.Parallel()

	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "BUF", Away: "MIA"},
		"g2": {ID: "g2", Home: "KC", Away: "LV"},
		"g3": {ID: "g3", Home: "PHI", Away: "DAL"},
		"g4": {ID: "g4", Home: "SF", Away: "SEA"},
	}
	addQuoteWithImplied(games, "g1", "REC_YDS", "BUF", "Khalil Shakir", 42.5, 0.54)
	addQuoteWithImplied(games, "g2", "REC_YDS", "KC", "Xavier Worthy", 42.5, 0.54)
	addQuoteWithImplied(games, "g3", "REC_YDS", "PHI", "A.J. Brown", 42.5, 0.54)
	addQuoteWithImplied(games, "g4", "REC_YDS", "SF", "Deebo Samuel", 42.5, 0.54)
	addQuoteWithImplied(games, "g1", "PASS_YDS", "BUF", "Josh Allen", 255.5, 0.54)
	rows := []board.Row{
		{GameID: "g1", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-10.5), Odds: -110, Text: "BUF -10.5"},
		{GameID: "g2", Market: "SPREAD", Team: "KC", Side: "TEAM", Line: new(-2.5), Odds: -110, Text: "KC -2.5"},
		{GameID: "g3", Market: "ML", Team: "PHI", Side: "TEAM", Odds: -150, Text: "PHI ML"},
		{
			GameID: "g1", Market: "REC_YDS", Team: "BUF", PlayerID: "wr1", PlayerName: "Khalil Shakir",
			Side: "OVER", Line: new(42.5), Odds: -110, Text: "Shakir 42.5+",
		},
		{
			GameID: "g2", Market: "REC_YDS", Team: "KC", PlayerID: "wr2", PlayerName: "Xavier Worthy",
			Side: "OVER", Line: new(42.5), Odds: -110, Text: "Worthy 42.5+",
		},
		{
			GameID: "g3", Market: "REC_YDS", Team: "PHI", PlayerID: "wr3", PlayerName: "A.J. Brown",
			Side: "OVER", Line: new(42.5), Odds: -110, Text: "Brown 42.5+",
		},
		{
			GameID: "g4", Market: "REC_YDS", Team: "SF", PlayerID: "wr4", PlayerName: "Deebo Samuel",
			Side: "OVER", Line: new(42.5), Odds: -110, Text: "Deebo 42.5+",
		},
		{
			GameID: "g1", Market: "PASS_YDS", Team: "BUF", PlayerID: "qb1", PlayerName: "Josh Allen",
			Side: "OVER", Line: new(255.5), Odds: -110, Text: "Allen 255.5+",
		},
	}

	slipLegs := []analyzer.Leg{{
		ID: 1, Owner: "Teammate", GameID: "g1", Market: "PASS_YDS", Team: "BUF",
		PlayerID: "qb1", PlayerName: "Josh Allen", Side: "OVER", Line: new(255.5), Odds: -110,
	}}
	bases := board.BuildStarterBases(rows, games, board.StarterBaseOptions{
		MaxBases:      4,
		MaxLegs:       2,
		SlipLegs:      slipLegs,
		ExcludePicked: true,
	})
	require.NotEmpty(t, bases)
	for _, base := range bases {
		assert.Len(t, base.Legs, 2, "Co-Op remaining slots cap base length")
		for _, leg := range base.Legs {
			assert.NotEqual(t, "PASS_YDS", leg.Row.Market, "teammate leg is never repeated")
			if leg.Row.GameID == "g1" && leg.Row.Market == "SPREAD" {
				t.Fatalf("blowout spread conflicts with teammate passing leg: %+v", leg.Row)
			}
		}
	}
	assertStarterLegsValid(t, bases, slipLegs, games)

	oneSlot := board.BuildStarterBases(rows, games, board.StarterBaseOptions{
		MaxBases:      4,
		MaxLegs:       1,
		SlipLegs:      slipLegs,
		ExcludePicked: true,
	})
	assert.Empty(t, oneSlot, "Co-Op with one open slot falls back to single-leg fits")
}

func TestBuildStarterBasesVersusBounds(t *testing.T) {
	t.Parallel()

	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "BUF", Away: "MIA"},
		"g2": {ID: "g2", Home: "KC", Away: "LV"},
		"g3": {ID: "g3", Home: "PHI", Away: "DAL"},
	}
	for _, gid := range []string{"g1", "g2", "g3"} {
		addQuoteWithImplied(games, gid, "REC_YDS", games[gid].Home, gid+" safe", 48.5, 0.66)
		addQuoteWithImplied(games, gid, "RECEPTIONS", games[gid].Home, gid+" bal", 5.5, 0.54)
		addStarterTDQuote(games, gid, games[gid].Home, gid+" long", 0.54)
	}
	rows := make([]board.Row, 0, 9)
	for _, gid := range []string{"g1", "g2", "g3"} {
		game := games[gid]
		rows = append(rows,
			board.Row{
				GameID: gid, Market: "REC_YDS", Team: game.Home, PlayerID: gid + "_safe",
				PlayerName: gid + " safe", Side: "OVER", Line: new(48.5), Odds: -180, Text: gid + " safe",
				HasStatsEdge: true, PromisingStory: signals.StoryBounceBack,
			},
			board.Row{
				GameID: gid, Market: "RECEPTIONS", Team: game.Home, PlayerID: gid + "_bal",
				PlayerName: gid + " bal", Side: "OVER", Line: new(5.5), Odds: -110, Text: gid + " bal",
				HasStatsEdge: true, PromisingStory: signals.StoryDueVolume,
			},
			board.Row{
				GameID: gid, Market: "ANYTIME_TD", Team: game.Home, PlayerID: gid + "_long",
				PlayerName: gid + " long", Side: "YES", Odds: 220, Text: gid + " long",
				HasStatsEdge: true, PromisingStory: signals.StoryRedZone,
			},
		)
	}

	perLeg := board.BuildStarterBases(rows, games, board.StarterBaseOptions{
		MaxBases:  4,
		MinHitPct: 50,
		MaxHitPct: 60,
	})
	require.NotEmpty(t, perLeg, "balanced 52%% legs satisfy the per-leg bounds")
	for _, base := range perLeg {
		for _, leg := range base.Legs {
			pct := starterLegHitPct(leg)
			assert.GreaterOrEqual(t, pct, 50)
			assert.LessOrEqual(t, pct, 60)
		}
	}

	ticket := board.BuildStarterBases(rows, games, board.StarterBaseOptions{
		MaxBases:        4,
		ExactLegs:       2,
		TicketMinHitPct: 25,
		TicketMaxHitPct: 30,
	})
	require.NotEmpty(t, ticket, "2-leg balanced tickets land near 27%%")
	for _, base := range ticket {
		require.Len(t, base.Legs, 2)
		pct, ok := starterTicketPct(base.Legs)
		require.True(t, ok)
		assert.GreaterOrEqual(t, pct, 25)
		assert.LessOrEqual(t, pct, 30)
	}

	nothing := board.BuildStarterBases(rows, games, board.StarterBaseOptions{
		MaxBases:        4,
		ExactLegs:       2,
		TicketMinHitPct: 90,
		TicketMaxHitPct: 99,
	})
	assert.Empty(t, nothing)
}

func TestBuildStarterBasesBoostGoals(t *testing.T) {
	t.Parallel()

	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "CIN", Away: "BAL"},
		"g2": {ID: "g2", Home: "KC", Away: "LV"},
		"g3": {ID: "g3", Home: "PHI", Away: "DAL"},
	}
	addQuoteWithImplied(games, "g1", "PASS_YDS", "CIN", "Joe Burrow", 245.5, 0.54)
	addQuoteWithImplied(games, "g1", "REC_YDS", "CIN", "Ja'Marr Chase", 42.5, 0.54)
	addQuoteWithImplied(games, "g2", "REC_YDS", "KC", "Xavier Worthy", 42.5, 0.54)
	addQuoteWithImplied(games, "g3", "REC_YDS", "PHI", "A.J. Brown", 42.5, 0.54)
	rows := []board.Row{
		{
			GameID: "g1", Market: "PASS_YDS", Team: "CIN", PlayerID: "qb1", PlayerName: "Joe Burrow",
			Side: "OVER", Line: new(245.5), Odds: -110, Text: "Burrow 245.5+",
			HasStatsEdge: true, PromisingStory: signals.StoryDueVolume,
		},
		{
			GameID: "g1", Market: "REC_YDS", Team: "CIN", PlayerID: "wr1", PlayerName: "Ja'Marr Chase",
			Side: "OVER", Line: new(42.5), Odds: -110, Text: "Chase 42.5+",
			HasStatsEdge: true, PromisingStory: signals.StoryBounceBack,
		},
		{
			GameID: "g2", Market: "REC_YDS", Team: "KC", PlayerID: "wr2", PlayerName: "Xavier Worthy",
			Side: "OVER", Line: new(42.5), Odds: -110, Text: "Worthy 42.5+",
			HasStatsEdge: true, PromisingStory: signals.StoryBounceBack,
		},
		{
			GameID: "g3", Market: "REC_YDS", Team: "PHI", PlayerID: "wr3", PlayerName: "A.J. Brown",
			Side: "OVER", Line: new(42.5), Odds: -110, Text: "Brown 42.5+",
			HasStatsEdge: true, PromisingStory: signals.StoryDueVolume,
		},
	}

	minThree := board.BoostGoal{Book: "draftkings", BoostPct: 25, Type: board.BoostAny, MinLegs: 3}
	bases := board.BuildStarterBases(rows, games, board.StarterBaseOptions{
		MaxBases: 4,
		Boost:    &minThree,
	})
	require.NotEmpty(t, bases)
	for _, base := range bases {
		assert.GreaterOrEqual(t, len(base.Legs), 3)
		boostLegs := make([]board.BoostLeg, 0, len(base.Legs))
		for _, leg := range base.Legs {
			boostLegs = append(boostLegs, board.RowToBoostLeg(leg.Row))
		}
		status := board.EvaluateBoostGoal(minThree, boostLegs)
		assert.True(t, status.Eligible, "%s should satisfy the boost goal", base.Name)
	}

	sgp := board.BoostGoal{Book: "draftkings", BoostPct: 25, Type: board.BoostSGP, RequiredGameID: "g1"}
	sgpBases := board.BuildStarterBases(rows, games, board.StarterBaseOptions{
		MaxBases: 4,
		Boost:    &sgp,
	})
	require.NotEmpty(t, sgpBases, "SGP boost builds a same-game base in g1")
	for _, base := range sgpBases {
		assert.NotEmpty(t, base.SGPNote)
		boostLegs := make([]board.BoostLeg, 0, len(base.Legs))
		for _, leg := range base.Legs {
			assert.Equal(t, "g1", leg.Row.GameID)
			boostLegs = append(boostLegs, board.RowToBoostLeg(leg.Row))
		}
		status := board.EvaluateBoostGoal(sgp, boostLegs)
		assert.True(t, status.Eligible)
	}

	sgpPlus := board.BoostGoal{
		Book: "draftkings", BoostPct: 50, Type: board.BoostSGPPlus, MinLegs: 3,
	}
	plusBases := board.BuildStarterBases(rows, games, board.StarterBaseOptions{
		MaxBases: 4,
		Boost:    &sgpPlus,
	})
	require.NotEmpty(t, plusBases, "SGP+ build spans two games with a same-game pair")
	for _, base := range plusBases {
		boostLegs := make([]board.BoostLeg, 0, len(base.Legs))
		for _, leg := range base.Legs {
			boostLegs = append(boostLegs, board.RowToBoostLeg(leg.Row))
		}
		status := board.EvaluateBoostGoal(sgpPlus, boostLegs)
		assert.True(t, status.Eligible, "%s should satisfy SGP+", base.Name)
	}

	impossible := board.BoostGoal{
		Book: "draftkings", BoostPct: 25, Type: board.BoostAny, MinCombinedOdd: 5000,
	}
	assert.Empty(t, board.BuildStarterBases(rows, games, board.StarterBaseOptions{
		MaxBases: 4,
		Boost:    &impossible,
	}))
}

func TestBuildStarterBasesFailSoft(t *testing.T) {
	t.Parallel()

	assert.Empty(t, board.BuildStarterBases(nil, nil, board.StarterBaseOptions{}))
	assert.Empty(t, board.BuildStarterBases(
		[]board.Row{{GameID: "g1", Market: "ML", Team: "BUF", Side: "TEAM", Odds: -110}},
		nil,
		board.StarterBaseOptions{},
	))
	games := map[string]analyzer.Game{"g1": {ID: "g1", Home: "BUF", Away: "MIA"}}
	assert.Empty(t, board.BuildStarterBases(
		[]board.Row{{GameID: "g1", Market: "ML", Team: "BUF", Side: "TEAM", Odds: -110}},
		games,
		board.StarterBaseOptions{MaxBases: 4},
	), "one leg cannot fill a two-leg starter base")
}

func TestBuildStarterBasesPromisingPicksCrossGame(t *testing.T) {
	t.Parallel()

	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "BUF", Away: "MIA"},
		"g2": {ID: "g2", Home: "KC", Away: "LV"},
		"g3": {ID: "g3", Home: "PHI", Away: "DAL"},
	}
	rows := []board.Row{
		{
			GameID: "g1", Market: "REC_YDS", Team: "BUF", PlayerName: "WR One", Side: "OVER",
			Line: new(55.5), Odds: -110, Text: "WR One Over 55.5 Rec Yds",
			HasStatsEdge: true, PromisingStory: signals.StoryBounceBack,
		},
		{
			GameID: "g2", Market: "PASS_YDS", Team: "KC", PlayerName: "QB Two", Side: "OVER",
			Line: new(265.5), Odds: -112, Text: "QB Two Over 265.5 Pass Yds",
			HasStatsEdge: true, PromisingStory: signals.StoryDueVolume,
		},
		{
			GameID: "g3", Market: "REC_YDS", Team: "PHI", PlayerName: "WR Three", Side: "UNDER",
			Line: new(68.5), Odds: -110, Text: "WR Three Under 68.5 Rec Yds",
			HasStatsEdge: true, PromisingStory: signals.StoryCoolOff,
		},
		// Rip Off promising row must still be excluded.
		{
			GameID: "g3", Market: "ML", Team: "PHI", Side: "TEAM", Odds: -600, Text: "PHI ML",
			HasStatsEdge: true, PromisingStory: signals.StoryBounceBack,
		},
		// Non-promising game lines for fallback comparison.
		{GameID: "g1", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-2.5), Odds: -110, Text: "BUF -2.5"},
		{GameID: "g2", Market: "SPREAD", Team: "KC", Side: "TEAM", Line: new(-3.0), Odds: -115, Text: "KC -3"},
	}

	bases := board.BuildStarterBases(rows, games, board.StarterBaseOptions{MaxBases: 4})
	require.NotEmpty(t, bases)
	assert.Equal(t, board.StylePromisingPicks, bases[0].Style, "Promising Picks leads Quick Picks when available")
	assert.Equal(t, "Promising Picks", bases[0].Name)
	require.GreaterOrEqual(t, len(bases[0].Legs), 2)
	seenGames := make(map[string]bool)
	for _, leg := range bases[0].Legs {
		assert.True(t, leg.Row.HasStatsEdge, "every leg in Promising Picks base must be a Promising Pick")
		assert.NotEqual(t, -600, leg.Row.Odds, "Rip Off prices never surface")
		assert.False(t, seenGames[leg.Row.GameID], "Promising Picks base spans distinct games")
		seenGames[leg.Row.GameID] = true
	}
	assertStarterLegsValid(t, bases, nil, games)

	// Without Promising Picks, StylePromisingPicks is omitted cleanly.
	plainRows := []board.Row{
		{GameID: "g1", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: new(-2.5), Odds: -110, Text: "BUF -2.5"},
		{GameID: "g2", Market: "SPREAD", Team: "KC", Side: "TEAM", Line: new(-3.0), Odds: -115, Text: "KC -3"},
	}
	plainBases := board.BuildStarterBases(plainRows, games, board.StarterBaseOptions{MaxBases: 4})
	_, hasPromising := findStarterBase(plainBases, board.StylePromisingPicks)
	assert.False(t, hasPromising)
}

func TestBuildStarterBasesPromisingStoryCategoriesAcrossGames(t *testing.T) {
	t.Parallel()

	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "BUF", Away: "MIA"},
		"g2": {ID: "g2", Home: "KC", Away: "LV"},
		"g3": {ID: "g3", Home: "PHI", Away: "DAL"},
		"g4": {ID: "g4", Home: "DET", Away: "GB"},
		"g5": {ID: "g5", Home: "SF", Away: "SEA"},
		"g6": {ID: "g6", Home: "BAL", Away: "CIN"},
	}
	rows := []board.Row{
		// Three Bounce-back picks across 3 games.
		{
			GameID: "g1", Market: "REC_YDS", Team: "BUF", PlayerName: "WR B1", Side: "OVER",
			Line: new(55.5), Odds: -110, Text: "WR B1 Over 55.5 Rec Yds",
			HasStatsEdge: true, PromisingStory: signals.StoryBounceBack,
		},
		{
			GameID: "g2", Market: "REC_YDS", Team: "KC", PlayerName: "WR B2", Side: "OVER",
			Line: new(60.5), Odds: -110, Text: "WR B2 Over 60.5 Rec Yds",
			HasStatsEdge: true, PromisingStory: signals.StoryBounceBack,
		},
		{
			GameID: "g3", Market: "REC_YDS", Team: "PHI", PlayerName: "WR B3", Side: "OVER",
			Line: new(65.5), Odds: -110, Text: "WR B3 Over 65.5 Rec Yds",
			HasStatsEdge: true, PromisingStory: signals.StoryBounceBack,
		},
		// Three Cool-off picks across 3 different games (disjoint from Bounce-back).
		{
			GameID: "g4", Market: "REC_YDS", Team: "DET", PlayerName: "WR C1", Side: "UNDER",
			Line: new(70.5), Odds: -110, Text: "WR C1 Under 70.5 Rec Yds",
			HasStatsEdge: true, PromisingStory: signals.StoryCoolOff,
		},
		{
			GameID: "g5", Market: "REC_YDS", Team: "SF", PlayerName: "WR C2", Side: "UNDER",
			Line: new(72.5), Odds: -110, Text: "WR C2 Under 72.5 Rec Yds",
			HasStatsEdge: true, PromisingStory: signals.StoryCoolOff,
		},
		{
			GameID: "g6", Market: "REC_YDS", Team: "BAL", PlayerName: "WR C3", Side: "UNDER",
			Line: new(58.5), Odds: -110, Text: "WR C3 Under 58.5 Rec Yds",
			HasStatsEdge: true, PromisingStory: signals.StoryCoolOff,
		},
	}

	bases := board.BuildStarterBases(rows, games, board.StarterBaseOptions{MaxBases: 4})
	names := make([]string, len(bases))
	for i, base := range bases {
		names[i] = base.Name
	}
	assert.Contains(t, names, "Bounce-back", "cross-game Bounce-back story surfaces as a Quick Pick")
	assert.Contains(t, names, "Cool-off", "cross-game Cool-off story surfaces as a Quick Pick")
	for _, base := range bases {
		if base.Name != "Bounce-back" && base.Name != "Cool-off" {
			continue
		}
		seenGames := make(map[string]bool)
		for _, leg := range base.Legs {
			assert.False(t, seenGames[leg.Row.GameID], "%s card stays cross-game", base.Name)
			seenGames[leg.Row.GameID] = true
			if base.Name == "Bounce-back" {
				assert.Equal(t, signals.StoryBounceBack, leg.Row.PromisingStory)
			} else {
				assert.Equal(t, signals.StoryCoolOff, leg.Row.PromisingStory)
			}
		}
	}
	assertStarterLegsValid(t, bases, nil, games)
}

// starterFullSlateFixture builds a 14-game slate with game lines and roughly
// 950 quoted prop rows for full-slate starter benchmarks.
func starterFullSlateFixture() ([]board.Row, map[string]analyzer.Game) {
	const numGames = 14
	const playersPerGame = 8
	early := time.Date(2026, 11, 15, 13, 0, 0, 0, tz.Eastern)
	late := time.Date(2026, 11, 15, 16, 25, 0, 0, tz.Eastern)
	snf := time.Date(2026, 11, 15, 20, 20, 0, 0, tz.Eastern)
	mnf := time.Date(2026, 11, 16, 20, 15, 0, 0, tz.Eastern)
	kickoffs := []time.Time{early, late, snf, mnf}

	games := make(map[string]analyzer.Game, numGames)
	rows := make([]board.Row, 0, 1000)
	for gIdx := range numGames {
		gid := fmt.Sprintf("g%02d", gIdx)
		home := fmt.Sprintf("H%02d", gIdx)
		away := fmt.Sprintf("A%02d", gIdx)
		games[gid] = analyzer.Game{
			ID:      gid,
			Home:    home,
			Away:    away,
			Kickoff: kickoffs[gIdx%len(kickoffs)],
		}
		rows = append(rows,
			board.Row{
				GameID: gid, Market: "SPREAD", Team: home, Side: "TEAM", Line: new(-2.5),
				Odds: -110, Text: home + " -2.5",
			},
			board.Row{
				GameID: gid, Market: "SPREAD", Team: away, Side: "TEAM", Line: new(2.5),
				Odds: -110, Text: away + " +2.5",
			},
			board.Row{
				GameID: gid, Market: "TOTAL", Side: "OVER", Line: new(45.5),
				Odds: -110, Text: "Over 45.5",
			},
			board.Row{
				GameID: gid, Market: "TOTAL", Side: "UNDER", Line: new(45.5),
				Odds: -110, Text: "Under 45.5",
			},
			board.Row{
				GameID: gid, Market: "ML", Team: home, Side: "TEAM", Odds: -150, Text: home + " ML",
			},
			board.Row{
				GameID: gid, Market: "ML", Team: away, Side: "TEAM", Odds: 130, Text: away + " ML",
			},
		)
		for pIdx := range playersPerGame {
			pid := fmt.Sprintf("%s_p%02d", gid, pIdx)
			team := home
			if pIdx%2 == 1 {
				team = away
			}
			pos := "WR"
			markets := []string{"REC_YDS", "RECEPTIONS"}
			if pIdx%4 == 0 {
				pos = "QB"
				markets = []string{"PASS_YDS", "PASS_TDS"}
			}
			playerName := "Player " + pid
			for _, market := range markets {
				addQuoteWithImplied(games, gid, market, team, playerName, 55.5, 0.54)
				rows = append(rows, board.Row{
					GameID: gid, Market: market, Team: team, PlayerID: pid, PlayerName: playerName,
					Position: pos, Side: "OVER", Line: new(55.5), Odds: -110,
					Text: playerName + " " + market,
				})
				rows = append(rows, board.Row{
					GameID: gid, Market: market, Team: team, PlayerID: pid, PlayerName: playerName,
					Position: pos, Side: "UNDER", Line: new(55.5), Odds: -110,
					Text: playerName + " " + market + " under",
				})
			}
		}
	}
	return rows, games
}

func BenchmarkBuildStarterBasesFullSlate(b *testing.B) {
	rows, games := starterFullSlateFixture()
	opts := board.StarterBaseOptions{ExcludePicked: true}

	// Warm lazy package loads so they do not land inside the timed runs.
	if len(board.BuildStarterBases(rows, games, opts)) == 0 {
		b.Fatal("expected starter bases")
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if len(board.BuildStarterBases(rows, games, opts)) == 0 {
			b.Fatal("expected starter bases")
		}
	}
}
