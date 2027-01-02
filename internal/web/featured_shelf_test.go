package web

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

type featuredTestLoader struct{}

func (featuredTestLoader) LoadStarterBases(req board.StarterRequest) []board.StarterBase {
	return board.BuildStarterBases(req.Rows, req.Games, req.Options)
}

func featuredTestGames(now time.Time) ([]db.Game, map[string]analyzer.Game) {
	kickoff := now.Add(2 * time.Hour)
	games := []db.Game{
		{ID: "g1", HomeTeam: "BUF", AwayTeam: "MIA", Kickoff: kickoff},
		{ID: "g2", HomeTeam: "KC", AwayTeam: "DEN", Kickoff: kickoff.Add(time.Hour)},
		{ID: "g3", HomeTeam: "PHI", AwayTeam: "DAL", Kickoff: kickoff.Add(2 * time.Hour)},
	}
	boardGames := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "BUF", Away: "MIA", Kickoff: kickoff},
		"g2": {ID: "g2", Home: "KC", Away: "DEN", Kickoff: kickoff.Add(time.Hour)},
		"g3": {ID: "g3", Home: "PHI", Away: "DAL", Kickoff: kickoff.Add(2 * time.Hour)},
	}
	return games, boardGames
}

func featuredTestSlip() db.Slip {
	return db.Slip{
		ID:            1,
		WeekID:        7,
		Status:        db.SlipOpen,
		Mode:          db.SlipModeCoOp,
		LegsPerMember: 4,
	}
}

func TestBuildFeaturedWeekShelfQuickPicks(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	games, boardGames := featuredTestGames(now)
	kickoff := now.Add(2 * time.Hour)
	rows := []board.Row{
		{
			GameID:  "g1",
			Market:  "SPREAD",
			Team:    "BUF",
			Side:    "TEAM",
			Line:    new(-2.5),
			Odds:    -110,
			Text:    "BUF -2.5",
			Kickoff: kickoff,
		},
		{
			GameID:  "g2",
			Market:  "SPREAD",
			Team:    "KC",
			Side:    "TEAM",
			Line:    new(-3.0),
			Odds:    -115,
			Text:    "KC -3",
			Kickoff: kickoff.Add(time.Hour),
		},
		{
			GameID:  "g3",
			Market:  "ML",
			Team:    "PHI",
			Side:    "TEAM",
			Odds:    -150,
			Text:    "PHI ML",
			Kickoff: kickoff.Add(2 * time.Hour),
		},
	}
	slip := featuredTestSlip()
	view := &slips.View{Slip: slip, Games: games, Next: slips.Next{Step: slips.StepPick}}
	shelf := buildFeaturedWeekShelf(featuredShelfInput{
		Slip:           slip,
		View:           view,
		Games:          games,
		Rows:           rows,
		BoardGames:     boardGames,
		Now:            now,
		RemainingSlots: 4,
		RiskMode:       board.RiskBalanced,
	}, featuredTestLoader{})

	require.NotNil(t, shelf)
	assert.Equal(t, featuredShelfQuickPicks, shelf.Kind)
	assert.Equal(t, "Quick Picks this week", shelf.Title)
	require.NotEmpty(t, shelf.QuickPicks)
	assert.Nil(t, shelf.Finish)
	assert.Empty(t, shelf.BestFits)
	assert.Equal(t, "#pick-body", shelf.HxTarget)
	for _, card := range shelf.QuickPicks {
		assert.NotEmpty(t, card.Name)
		assert.NotEmpty(t, card.Tagline)
		assert.True(t, card.Cut.Has, "Quick Pick card carries the book's cut")
		assert.NotEmpty(t, card.Cut.Short)
		assert.NotEmpty(t, card.CombinedPriceChance.Chance, "combined price carries a Hit chance")
		assert.NotEmpty(t, card.CombinedPriceChance.Price)
		require.NotEmpty(t, card.Legs)
		for _, leg := range card.Legs {
			assert.NotEmpty(t, leg.PriceChance.Chance, "each Quick Pick leg shows its Hit chance")
			assert.NotEmpty(t, leg.PriceChance.Price)
		}
		assert.True(t, card.CanAdd)
	}
	assert.Equal(t, []string{"Safe", "Balanced", "Longshot"}, []string{
		shelf.RiskChips[0].Label, shelf.RiskChips[1].Label, shelf.RiskChips[2].Label,
	})
	assert.True(t, shelf.RiskChips[1].Active)
}

func TestBuildFeaturedWeekShelfFinishAndBestFits(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	games, boardGames := featuredTestGames(now)
	kickoff := now.Add(2 * time.Hour)
	rows := []board.Row{
		{
			GameID:  "g1",
			Market:  "SPREAD",
			Team:    "BUF",
			Side:    "TEAM",
			Line:    new(-2.5),
			Odds:    -110,
			Text:    "BUF -2.5",
			Kickoff: kickoff,
		},
		{GameID: "g1", Market: "ML", Team: "BUF", Side: "TEAM", Odds: -150, Text: "BUF ML", Kickoff: kickoff},
		{
			GameID:  "g3",
			Market:  "SPREAD",
			Team:    "PHI",
			Side:    "TEAM",
			Line:    new(-3.0),
			Odds:    -110,
			Text:    "PHI -3",
			Kickoff: kickoff.Add(2 * time.Hour),
		},
		{
			GameID:  "g3",
			Market:  "ML",
			Team:    "PHI",
			Side:    "TEAM",
			Odds:    -150,
			Text:    "PHI ML",
			Kickoff: kickoff.Add(2 * time.Hour),
		},
	}
	slip := featuredTestSlip()
	existing := db.Leg{
		ID:         9,
		SlipID:     slip.ID,
		UserID:     1,
		GameID:     new("g2"),
		MarketType: "SPREAD",
		Team:       new("KC"),
		Side:       new("TEAM"),
		Line:       new(-6.5),
		Odds:       -110,
		Selection:  "KC -6.5",
	}
	view := &slips.View{
		Slip: slip, Games: games, Mine: []db.Leg{existing}, Visible: []db.Leg{existing},
		Next: slips.Next{Step: slips.StepPick},
	}
	shelf := buildFeaturedWeekShelf(featuredShelfInput{
		Slip:           slip,
		View:           view,
		Games:          games,
		Rows:           rows,
		BoardGames:     boardGames,
		Now:            now,
		RemainingSlots: 3,
		RiskMode:       board.RiskSafe,
	}, featuredTestLoader{})

	require.NotNil(t, shelf)
	assert.Equal(t, featuredShelfWeekFits, shelf.Kind)
	assert.Equal(t, "Best fits for this slip", shelf.Title)
	require.NotNil(t, shelf.Finish, "slip with legs and 2+ open slots leads with Finish my slip")
	assert.NotEmpty(t, shelf.Finish.Legs)
	assert.True(t, shelf.Finish.Cut.Has)
	assert.NotEmpty(t, shelf.Finish.Cut.Short)
	assert.NotEmpty(t, shelf.Finish.CombinedPriceChance.Chance)
	assert.True(t, shelf.Finish.CanAdd)
	assert.True(t, shelf.RiskChips[0].Active, "Safe is the active risk chip")
	assert.Contains(t, shelf.RiskChips[0].Href, "/slips/1/pick/shelf?risk=safe")
	require.NotEmpty(t, shelf.BestFits)
	for _, card := range shelf.BestFits {
		assert.NotEqual(t, "g2", card.GameID, "Week Best fits prefer cross-game legs")
		assert.NotEmpty(t, card.Selection)
		assert.NotEmpty(t, card.PriceChance.Chance, "every Best fit price shows its Hit chance")
		assert.Contains(t, card.PreviewHref, "/build/bet/preview")
		assert.NotEmpty(t, card.FitReason)
		assert.NotContains(t, card.FitReason, "Grade")
		assert.True(t, card.CanAdd)
	}
}

func TestPickShelfReturnURLPreservesBuildMode(t *testing.T) {
	t.Parallel()

	input := featuredShelfInput{
		Slip: db.Slip{ID: 7},
		State: pickState{
			Query: board.Query{Q: "burrow"},
			Build: true,
		},
	}
	got := pickShelfReturnURL(input, "g1")
	assert.Equal(t, "/build?game=g1&slip_id=7", got)
	assert.NotContains(t, got, "q=burrow", "retired search text is not carried in shelf links")
	assert.NotContains(t, got, "build=1")

	input.State.Build = false
	assert.Equal(t, "/slips/7/pick?game=g1", pickShelfReturnURL(input, "g1"))
}

func TestBuildFeaturedGameShelfBestFitsAndStack(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	kickoff := now.Add(2 * time.Hour)
	games := []db.Game{{ID: "g1", HomeTeam: "CIN", AwayTeam: "BAL", Kickoff: kickoff}}
	quotes := map[analyzer.SharpLineKey]analyzer.MarketQuote{}
	addQuote := func(marketName, team, player string, line float64) {
		quotes[analyzer.SharpLineKey{
			MarketType: marketName,
			Team:       team,
			PlayerName: db.NormalizePlayerName(player),
			Side:       "OVER",
			HasLine:    true,
			LineScaled: int64(math.Round(line * 1e6)),
		}] = analyzer.MarketQuote{MedianImplied: 0.54, HoldPct: 0.04, BookCount: 4}
	}
	addQuote("PASS_YDS", "CIN", "Joe Burrow", 245.5)
	addQuote("REC_YDS", "CIN", "Ja'Marr Chase", 42.5)
	boardGames := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "CIN", Away: "BAL", Kickoff: kickoff, Quotes: quotes},
	}
	rows := []board.Row{
		{
			GameID: "g1", Market: "PASS_YDS", Team: "CIN", PlayerID: "qb1", PlayerName: "Joe Burrow",
			Side: "OVER", Line: new(245.5), Odds: -110, Text: "Joe Burrow Over 245.5 Pass Yds", Kickoff: kickoff,
			HasStatsEdge: true,
		},
		{
			GameID: "g1", Market: "REC_YDS", Team: "CIN", PlayerID: "wr1", PlayerName: "Ja'Marr Chase",
			Side: "OVER", Line: new(42.5), Odds: -110, Text: "Ja'Marr Chase Over 42.5 Rec Yds", Kickoff: kickoff,
			HasStatsEdge: true,
		},
		{
			GameID: "g1", Market: "SPREAD", Team: "CIN", Side: "TEAM", Line: new(-2.5), Odds: -110,
			Text: "CIN -2.5", Kickoff: kickoff,
		},
	}
	slip := featuredTestSlip()
	view := &slips.View{Slip: slip, Games: games, Next: slips.Next{Step: slips.StepPick}}
	input := featuredShelfInput{
		Slip:           slip,
		View:           view,
		Games:          games,
		Rows:           rows,
		BoardGames:     boardGames,
		Now:            now,
		RemainingSlots: 4,
		RiskMode:       board.RiskBalanced,
		GameID:         "g1",
	}
	shelf := buildFeaturedGameShelf(input, featuredTestLoader{})
	require.NotNil(t, shelf)
	assert.Equal(t, featuredShelfGameFits, shelf.Kind)
	assert.Equal(t, "Best fits in this game", shelf.Title)
	assert.Equal(t, len(shelf.BestFits)+1, shelf.ItemCount)
	require.NotEmpty(t, shelf.BestFits)
	for _, card := range shelf.BestFits {
		assert.Equal(t, "g1", card.GameID)
		assert.NotEmpty(t, card.PriceChance.Chance)
		assert.Contains(t, card.PreviewHref, "/build/bet/preview")
	}
	require.NotNil(t, shelf.Stack, "Green-lint pass-catch pair surfaces a same-game stack")
	assert.Equal(t, featuredShelfSGPTaxNote, shelf.Stack.SGPNote)
	assert.NotEmpty(t, shelf.Stack.CombinedPriceChance.Chance)
	assert.True(t, shelf.Stack.Cut.Has)
	assert.NotEmpty(t, shelf.Stack.Cut.Short)
	require.GreaterOrEqual(t, len(shelf.Stack.Legs), 2)
	for _, leg := range shelf.Stack.Legs {
		assert.Equal(t, "g1", leg.GameID)
		assert.NotEmpty(t, leg.PriceChance.Chance)
	}
	assert.True(t, shelf.Stack.CanAdd)

	// A game with no Green stack gets no stack card.
	plain := input
	plain.Rows = []board.Row{
		{
			GameID: "g1", Market: "SPREAD", Team: "CIN", Side: "TEAM", Line: new(-2.5), Odds: -110,
			Text: "CIN -2.5", Kickoff: kickoff,
		},
	}
	plainShelf := buildFeaturedGameShelf(plain, featuredTestLoader{})
	require.NotNil(t, plainShelf)
	assert.Nil(t, plainShelf.Stack)
}

func TestFeaturedQuickPickViewsUseDisplayedLegsOnly(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	games, _ := featuredTestGames(now)
	base := board.StarterBase{
		Style:        board.StyleCleanLines,
		Name:         "Clean Lines",
		Tagline:      "Game lines and moneylines with low hold.",
		CombinedOdds: 5130, // stale slip-wide combined odds including friends' legs
		SGPNote:      featuredShelfSGPTaxNote,
		Legs: []board.LegHighlight{
			{
				Row:    board.Row{GameID: "g1", Market: "SPREAD", Team: "MIA", Odds: 100, Text: "MIA +3.5"},
				Report: analyzer.LegReport{Hit: analyzer.HitChance{Percent: "49%", Band: 2, NoVig: true}},
			},
			{
				Row:    board.Row{GameID: "g2", Market: "SPREAD", Team: "DEN", Odds: -105, Text: "DEN -2.5"},
				Report: analyzer.LegReport{Hit: analyzer.HitChance{Percent: "50%", Band: 2, NoVig: true}},
			},
		},
	}

	views := featuredQuickPickViews([]board.StarterBase{base}, games, 4)
	require.Len(t, views, 1)
	card := views[0]
	assert.Empty(t, card.SGPNote, "legs from different games must not show SGP warning")
	assert.Equal(t, "+290", card.CombinedPriceChance.Price)
	assert.Equal(t, "ui-badge ui-badge--pill chance-3", card.CombinedPriceChance.ChanceClass)
	assert.Equal(t, "$10 profits $29.05", card.ProfitPreview)
	assert.Equal(t, "ui-badge ui-badge--pill chance-2", card.Legs[0].PriceChance.ChanceClass)
}

func TestBuildFeaturedWeekShelfBoostEmptyNote(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	games, boardGames := featuredTestGames(now)
	slip := featuredTestSlip()
	view := &slips.View{Slip: slip, Games: games, Next: slips.Next{Step: slips.StepPick}}

	boost := board.BoostGoal{
		Book:           "draftkings",
		BoostPct:       25,
		Type:           board.BoostSGPPlus,
		MinLegs:        3,
		MinCombinedOdd: 300,
	}
	shelf := buildFeaturedWeekShelf(featuredShelfInput{
		Slip:           slip,
		View:           view,
		Games:          games,
		Rows:           nil,
		BoardGames:     boardGames,
		Now:            now,
		RemainingSlots: 4,
		RiskMode:       board.RiskBalanced,
		Boost:          boost,
	}, featuredTestLoader{})

	require.NotNil(t, shelf)
	assert.Equal(t, featuredShelfQuickPicks, shelf.Kind)
	assert.Equal(t, "Quick Picks this week", shelf.Title)
	assert.Empty(t, shelf.QuickPicks)
	assert.Contains(t, shelf.EmptyNote, "No Quick Picks match")
	assert.Contains(t, shelf.EmptyNote, "DK +25% SGP+")

	// Without an active boost goal, zero Quick Picks still hides the shelf.
	empty := buildFeaturedWeekShelf(featuredShelfInput{
		Slip:           slip,
		View:           view,
		Games:          games,
		Rows:           nil,
		BoardGames:     boardGames,
		Now:            now,
		RemainingSlots: 4,
		RiskMode:       board.RiskBalanced,
	}, featuredTestLoader{})
	assert.Nil(t, empty)
}

func TestPickDockSlimBoostLabel(t *testing.T) {
	t.Parallel()

	assert.Empty(t, (PickDockView{}).SlimBoostLabel())
	assert.Equal(t, "Boost \u2713", (PickDockView{
		BoostStatus: board.BoostStatus{Active: true, Eligible: true},
	}).SlimBoostLabel())
	assert.Equal(t, "2/3 legs", (PickDockView{
		BoostStatus: board.BoostStatus{
			Active:   true,
			Eligible: false,
			Rules: []board.BoostRule{
				{Key: "book", Label: "DK", Passed: true},
				{Key: "legs", Label: "2/3 legs", Passed: false},
				{Key: "odds", Label: "+300 min", Passed: false},
			},
		},
	}).SlimBoostLabel())
}
