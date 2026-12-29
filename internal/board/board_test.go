package board_test

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
)

// eastern is the zone the kickoff windows use.
var eastern = mustLoad("America/New_York")

func mustLoad(name string) *time.Location {
	location, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return location
}

// at builds an Eastern wall-clock time in 2026.
func at(t *testing.T, day, hour, minute int) time.Time {
	t.Helper()
	return time.Date(2026, time.November, day, hour, minute, 0, 0, eastern)
}

// game builds one stored game.
func game(id string, kickoff time.Time) db.Game {
	return db.Game{
		ID:       id,
		AwayTeam: "MIA",
		HomeTeam: "BUF",
		AwayName: "Miami Dolphins",
		HomeName: "Buffalo Bills",
		Kickoff:  kickoff,
		Status:   db.GameScheduled,
	}
}

// odds builds one stored price.
func odds(gameID, book, market, team, player, side string, line *float64, price int) db.Odds {
	return db.Odds{
		GameID:     gameID,
		Book:       book,
		MarketType: market,
		Team:       team,
		PlayerName: player,
		Side:       side,
		Line:       line,
		Price:      price,
		FetchedAt:  time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC),
	}
}

func TestBuildMapsCategoriesWindowsAndText(t *testing.T) {
	t.Parallel()

	thursday := at(t, 5, 20, 15)
	sunday := at(t, 8, 13, 0)
	monday := at(t, 9, 20, 15)
	games := []db.Game{
		game("thu", thursday),
		game("sun", sunday),
		game("mon", monday),
	}
	rows := []db.Odds{
		odds("thu", "draftkings", "ML", "BAL", "", "TEAM", nil, -130),
		odds("sun", "draftkings", "SPREAD", "BUF", "", "TEAM", new(-3.0), -110),
		odds("sun", "draftkings", "ML", "BUF", "", "TEAM", nil, -150),
		odds("sun", "draftkings", "TOTAL", "", "", "OVER", new(47.5), -110),
		odds("sun", "draftkings", "TEAM_TOTAL", "BUF", "", "OVER", new(24.5), -110),
		odds("sun", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110),
		odds("sun", "draftkings", "RUSH_YDS", "BUF", "James Cook", "OVER", new(64.5), -110),
		odds("sun", "draftkings", "RUSH_REC_YDS", "BUF", "James Cook", "OVER", new(84.5), -110),
		odds("sun", "draftkings", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(52.5), -110),
		odds("sun", "draftkings", "ANYTIME_TD", "BUF", "James Cook", "YES", nil, 150),
		odds("sun", "draftkings", "KICKER_PTS", "BUF", "Tyler Bass", "OVER", new(7.5), -110),
		odds("mon", "draftkings", "ML", "MIA", "", "TEAM", nil, 130),
	}

	built := board.Build(games, rows, nil, "", nil, thursday.Add(-24*time.Hour))
	require.Len(t, built, 12)

	byText := make(map[string]board.Row, len(built))
	for _, row := range built {
		byText[row.Text] = row
	}
	assert.Equal(t, board.CategoryLines, byText["BAL ML"].Category)
	assert.Equal(t, board.CategoryLines, byText["BUF -3"].Category)
	assert.Equal(t, board.CategoryLines, byText["BUF ML"].Category)
	assert.Equal(t, board.CategoryLines, byText["Over 47.5"].Category)
	assert.Equal(t, board.CategoryTeamTotals, byText["BUF Team Total Over 24.5"].Category)
	assert.Equal(t, board.CategoryPassing, byText["Josh Allen Over 245.5 Pass Yds"].Category)
	assert.Equal(t, board.CategoryRushing, byText["James Cook Over 64.5 Rush Yds"].Category)
	assert.Equal(t, board.CategoryRushing, byText["James Cook Over 84.5 Rush + Rec Yds"].Category,
		"a scrimmage-yards prop stays under Rushing rather than adding a chip")
	assert.Equal(t, board.CategoryReceiving, byText["Khalil Shakir Over 52.5 Rec Yds"].Category)
	assert.Equal(t, board.CategoryTDs, byText["James Cook Anytime TD"].Category)
	assert.Equal(t, board.CategoryKicking, byText["Tyler Bass Over 7.5 Kicking Pts"].Category)

	assert.Equal(t, board.WindowThursday, byText["BAL ML"].Window,
		"a Thursday-night kickoff that lands on Friday in UTC still reads Thursday")
	assert.Equal(t, thursday.UTC(), byText["BAL ML"].Kickoff.UTC())
	assert.Equal(t, board.WindowSundayEarly, byText["BUF ML"].Window)
	assert.Equal(t, board.WindowMonday, byText["MIA ML"].Window,
		"a Monday-night kickoff that lands on Tuesday in UTC still reads Monday")
	assert.Equal(t, monday.UTC(), byText["MIA ML"].Kickoff.UTC())
}

func TestWindowsSplitTheDay(t *testing.T) {
	t.Parallel()

	games := []db.Game{
		game("thursday", at(t, 5, 20, 15)),
		game("morning", at(t, 8, 9, 30)),
		game("early", at(t, 8, 13, 0)),
		game("late", at(t, 8, 16, 25)),
		game("night", at(t, 8, 20, 20)),
		game("monday", at(t, 9, 13, 0)),
	}
	var rows []db.Odds
	for _, game := range games {
		rows = append(rows, odds(game.ID, "draftkings", "ML", "BUF", "", "TEAM", nil, -110))
	}

	built := board.Build(games, rows, nil, "", nil, at(t, 4, 12, 0))
	want := map[string]board.Window{
		"thursday": board.WindowThursday,
		"morning":  board.WindowSundayMorning,
		"early":    board.WindowSundayEarly,
		"late":     board.WindowSundayLate,
		"night":    board.WindowSundayNight,
		"monday":   board.WindowMonday,
	}
	for _, row := range built {
		assert.Equal(t, want[row.GameID], row.Window, row.GameID)
	}
}

func TestWindowChipsAndLabels(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []board.Window{
		board.WindowThursday,
		board.WindowSundayMorning,
		board.WindowSundayEarly,
		board.WindowSundayLate,
		board.WindowSundayNight,
		board.WindowMonday,
	}, board.Windows)

	assert.Equal(t, "Thursday", board.WindowThursday.Label())
	assert.Equal(t, "Sun morning", board.WindowSundayMorning.Label())
	assert.Equal(t, "Sun early", board.WindowSundayEarly.Label())
	assert.Equal(t, "Sun late", board.WindowSundayLate.Label())
	assert.Equal(t, "Sun night", board.WindowSundayNight.Label())
	assert.Equal(t, "Monday", board.WindowMonday.Label())
	assert.Equal(t, "other", board.Window("other").Label())
}

func TestStartedGamesAreHiddenAndCounted(t *testing.T) {
	t.Parallel()

	started := game("started", at(t, 8, 13, 0))
	upcoming := game("upcoming", at(t, 8, 16, 0))
	games := []db.Game{started, upcoming}
	rows := []db.Odds{
		odds("started", "draftkings", "ML", "BUF", "", "TEAM", nil, -110),
		odds("upcoming", "draftkings", "ML", "BUF", "", "TEAM", nil, -110),
	}
	now := at(t, 8, 13, 30)
	built := board.Build(games, rows, nil, "", nil, now)
	require.Len(t, built, 1, "the started game's rows are not built")

	cards := board.Slates(games, built, nil, board.Query{Now: now})
	require.Len(t, cards, 1)
	assert.Equal(t, "upcoming", cards[0].ID)
	assert.Equal(t, 1, board.StartedCount(games, now))
}

func TestHomeBookPriceWinsOverMedian(t *testing.T) {
	t.Parallel()

	game := game("401", at(t, 8, 13, 0))
	games := []db.Game{game}
	rows := []db.Odds{
		odds("401", "draftkings", "ML", "BUF", "", "TEAM", nil, -110),
		odds("401", "fanduel", "ML", "BUF", "", "TEAM", nil, -105),
	}
	built := board.Build(games, rows, nil, "fanduel", nil, at(t, 7, 12, 0))
	require.Len(t, built, 1)
	assert.Equal(t, -105, built[0].Odds)
}

func TestPickedRowsCarryTheLegID(t *testing.T) {
	t.Parallel()

	game := game("401", at(t, 8, 13, 0))
	games := []db.Game{game}
	rows := []db.Odds{
		odds("401", "draftkings", "ML", "BUF", "", "TEAM", nil, -110),
	}
	mine := []db.Leg{{
		ID:         7,
		GameID:     new("401"),
		MarketType: "ML",
		Team:       new("BUF"),
		Side:       new("TEAM"),
		Odds:       -110,
	}}
	built := board.Build(games, rows, nil, "", mine, at(t, 7, 12, 0))
	require.Len(t, built, 1)
	assert.Equal(t, int64(7), built[0].Picked)
}

func TestBuildCopiesPositionOntoPropRows(t *testing.T) {
	t.Parallel()

	games := []db.Game{game("401", at(t, 8, 13, 0))}
	rows := []db.Odds{
		odds("401", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110),
		odds("401", "draftkings", "ML", "BUF", "", "TEAM", nil, -150),
	}
	roster := []db.RosterPlayer{
		{AthleteID: "1", Team: "BUF", FullName: "Josh Allen", Position: "QB"},
	}
	built := board.Build(games, rows, roster, "", nil, at(t, 7, 12, 0))
	require.Len(t, built, 2)

	byText := make(map[string]board.Row, len(built))
	for _, row := range built {
		byText[row.Text] = row
	}
	prop := byText["Josh Allen Over 245.5 Pass Yds"]
	assert.Equal(t, "1", prop.PlayerID)
	assert.Equal(t, "QB", prop.Position)
	assert.Empty(t, byText["BUF ML"].Position)
}

func TestSlatesOrderByKickoff(t *testing.T) {
	t.Parallel()

	games := []db.Game{
		game("monday", at(t, 9, 20, 15)),
		game("late", at(t, 8, 16, 25)),
		game("early", at(t, 8, 13, 0)),
	}
	rows := []db.Odds{
		odds("monday", "draftkings", "ML", "BUF", "", "TEAM", nil, -110),
		odds("late", "draftkings", "ML", "BUF", "", "TEAM", nil, -110),
		odds("early", "draftkings", "ML", "BUF", "", "TEAM", nil, -110),
	}
	now := at(t, 7, 12, 0)
	built := board.Build(games, rows, nil, "", nil, now)

	cards := board.Slates(games, built, nil, board.Query{Now: now})
	require.Len(t, cards, 3)
	assert.Equal(t, []string{"early", "late", "monday"},
		[]string{cards[0].ID, cards[1].ID, cards[2].ID}, "the earliest kickoff comes first")
	assert.Equal(t, "MIA @ BUF", cards[0].Matchup)
	assert.Equal(t, "MIA", cards[0].Away)
	assert.Equal(t, "BUF", cards[0].Home)
	assert.Equal(t, at(t, 8, 13, 0).UTC(), cards[0].Kickoff.UTC())
	assert.Nil(t, cards[0].Lines.Spread, "a game with only a moneyline has no spread")
	assert.Nil(t, cards[0].Lines.Total)
	assert.Equal(t, "-110", cards[0].Lines.Moneyline.HomeOdds)
	assert.Empty(t, cards[0].Lines.Moneyline.AwayOdds, "an unpriced side stays blank")
	assert.False(t, cards[0].HasProps)
}

func TestSlatesSummarizeTheGameLines(t *testing.T) {
	t.Parallel()

	g := game("401", at(t, 8, 13, 0))
	g.VenueName = new("Highmark Stadium")
	games := []db.Game{g}
	rows := []db.Odds{
		odds("401", "draftkings", "SPREAD", "MIA", "", "TEAM", new(3.0), -105),
		odds("401", "draftkings", "SPREAD", "BUF", "", "TEAM", new(-3.0), -115),
		odds("401", "draftkings", "TOTAL", "", "", "OVER", new(47.5), -110),
		odds("401", "draftkings", "TOTAL", "", "", "UNDER", new(47.5), -115),
		odds("401", "draftkings", "ML", "MIA", "", "TEAM", nil, 130),
		odds("401", "draftkings", "ML", "BUF", "", "TEAM", nil, -150),
	}
	now := at(t, 7, 12, 0)
	built := board.Build(games, rows, nil, "", nil, now)

	cards := board.Slates(games, built, nil, board.Query{Now: now})
	require.Len(t, cards, 1)
	card := cards[0]
	assert.Equal(t, "Highmark Stadium", card.Venue)

	require.NotNil(t, card.Lines.Spread)
	assert.Equal(t, "+3", card.Lines.Spread.AwayLine)
	assert.Equal(t, "-105", card.Lines.Spread.AwayOdds)
	assert.Equal(t, "-3", card.Lines.Spread.HomeLine)
	assert.Equal(t, "-115", card.Lines.Spread.HomeOdds)

	require.NotNil(t, card.Lines.Total)
	assert.Equal(t, "47.5", card.Lines.Total.Line)
	assert.Equal(t, "-110", card.Lines.Total.OverOdds)
	assert.Equal(t, "-115", card.Lines.Total.UnderOdds)

	require.NotNil(t, card.Lines.Moneyline)
	assert.Equal(t, "+130", card.Lines.Moneyline.AwayOdds)
	assert.Equal(t, "-150", card.Lines.Moneyline.HomeOdds)
	assert.Empty(t, card.Lines.Moneyline.AwayLine)
}

func TestSlatesCountPropRows(t *testing.T) {
	t.Parallel()

	games := []db.Game{
		game("401", at(t, 8, 13, 0)),
		game("402", at(t, 8, 16, 0)),
	}
	rows := []db.Odds{
		odds("401", "draftkings", "ML", "BUF", "", "TEAM", nil, -150),
		odds("401", "draftkings", "TEAM_TOTAL", "BUF", "", "OVER", new(24.5), -110),
		odds("401", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110),
		odds("401", "draftkings", "ANYTIME_TD", "BUF", "James Cook", "YES", nil, 150),
		odds("402", "draftkings", "ML", "MIA", "", "TEAM", nil, 130),
	}
	now := at(t, 7, 12, 0)
	built := board.Build(games, rows, nil, "", nil, now)

	cards := board.Slates(games, built, nil, board.Query{Now: now})
	require.Len(t, cards, 2)

	byID := make(map[string]board.GameCard, len(cards))
	for _, card := range cards {
		byID[card.ID] = card
	}
	assert.Equal(t, 3, byID["401"].Props, "team totals and player markets count as props")
	assert.True(t, byID["401"].HasProps)
	assert.Zero(t, byID["402"].Props)
	assert.False(t, byID["402"].HasProps)
}

func TestSlatesFilterByWindowAndQuery(t *testing.T) {
	t.Parallel()

	thu := game("thu", at(t, 5, 20, 15))
	thu.AwayTeam = "BAL"
	thu.HomeTeam = "JAX"
	thu.AwayName = "Baltimore Ravens"
	thu.HomeName = "Jacksonville Jaguars"
	early := game("early", at(t, 8, 13, 0))
	early.VenueName = new("Highmark Stadium")
	late := game("late", at(t, 8, 16, 25))
	late.HomeTeam = "KC"
	late.HomeName = "Kansas City Chiefs"
	games := []db.Game{thu, early, late}
	rows := []db.Odds{
		odds("thu", "draftkings", "ML", "BAL", "", "TEAM", nil, -150),
		odds("early", "draftkings", "ML", "BUF", "", "TEAM", nil, -150),
		odds("late", "draftkings", "ML", "KC", "", "TEAM", nil, -150),
	}
	roster := []db.RosterPlayer{
		{AthleteID: "1", Team: "BUF", FullName: "Josh Allen", Position: "QB"},
	}
	now := at(t, 4, 12, 0)
	built := board.Build(games, rows, roster, "", nil, now)

	windowThu := board.Slates(games, built, roster, board.Query{
		Window: board.WindowThursday,
		Now:    now,
	})
	require.Len(t, windowThu, 1)
	assert.Equal(t, "thu", windowThu[0].ID)

	window := board.Slates(games, built, roster, board.Query{
		Window: board.WindowSundayLate,
		Now:    now,
	})
	require.Len(t, window, 1)
	assert.Equal(t, "late", window[0].ID)

	byTeam := board.Slates(games, built, roster, board.Query{Q: "Buffalo", Now: now})
	require.Len(t, byTeam, 1)
	assert.Equal(t, "early", byTeam[0].ID)

	byMatchup := board.Slates(games, built, roster, board.Query{Q: "MIA @ BUF", Now: now})
	require.Len(t, byMatchup, 1)
	assert.Equal(t, "early", byMatchup[0].ID)

	byNames := board.Slates(games, built, roster, board.Query{Q: "Dolphins at Buffalo", Now: now})
	require.Len(t, byNames, 1)
	assert.Equal(t, "early", byNames[0].ID)

	byVenue := board.Slates(games, built, roster, board.Query{Q: "highmark", Now: now})
	require.Len(t, byVenue, 1)
	assert.Equal(t, "early", byVenue[0].ID)

	byPlayer := board.Slates(games, built, roster, board.Query{Q: "JOSH ALLEN", Now: now})
	require.Len(t, byPlayer, 1)
	assert.Equal(t, "early", byPlayer[0].ID)

	noMatch := board.Slates(games, built, roster, board.Query{Q: "Seattle", Now: now})
	assert.Empty(t, noMatch)
}

func TestSlatesDropKickedOffGames(t *testing.T) {
	t.Parallel()

	games := []db.Game{
		game("started", at(t, 8, 13, 0)),
		game("upcoming", at(t, 8, 16, 0)),
	}
	rows := []db.Odds{
		odds("started", "draftkings", "ML", "BUF", "", "TEAM", nil, -110),
		odds("upcoming", "draftkings", "ML", "BUF", "", "TEAM", nil, -110),
	}
	now := at(t, 8, 13, 30)
	built := board.Build(games, rows, nil, "", nil, now)

	cards := board.Slates(games, built, nil, board.Query{Now: now})
	require.Len(t, cards, 1)
	assert.Equal(t, "upcoming", cards[0].ID)
}

func TestDetailOrdersTabsAndFoldsTeamTotals(t *testing.T) {
	t.Parallel()

	g := game("401", at(t, 8, 13, 0))
	games := []db.Game{g}
	rows := []db.Odds{
		odds("401", "draftkings", "ML", "BUF", "", "TEAM", nil, -150),
		odds("401", "draftkings", "TEAM_TOTAL", "BUF", "", "OVER", new(24.5), -110),
		odds("401", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110),
		odds("401", "draftkings", "KICKER_PTS", "BUF", "Tyler Bass", "OVER", new(7.5), -110),
	}
	now := at(t, 7, 12, 0)
	built := board.Build(games, rows, nil, "", nil, now)

	detail := board.Detail(g, built, board.Query{Now: now})
	assert.Equal(t, board.CategoryLines, detail.Category, "an empty category opens Lines")
	assert.Equal(t, board.SortPopular, detail.Sort, "popular is the default detail sort")
	assert.Equal(t, "401", detail.Game.ID)
	assert.Equal(t, "MIA @ BUF", detail.Game.Matchup)

	categories := make([]board.Category, 0, len(detail.Tabs))
	counts := make([]int, 0, len(detail.Tabs))
	for _, tab := range detail.Tabs {
		categories = append(categories, tab.Category)
		counts = append(counts, tab.Count)
	}
	assert.Equal(t, []board.Category{
		board.CategoryLines, board.CategoryPassing, board.CategoryKicking,
	}, categories, "tabs follow the chip order and empty ones stay hidden")
	assert.Equal(t, []int{2, 1, 1}, counts, "the moneyline and the team total share Lines")
	assert.True(t, detail.Tabs[0].Active)
	assert.Equal(t, "Lines", detail.Tabs[0].Label)
}

func TestDetailLinesShowGameLinesThenTeamTotals(t *testing.T) {
	t.Parallel()

	g := game("401", at(t, 8, 13, 0))
	games := []db.Game{g}
	rows := []db.Odds{
		odds("401", "draftkings", "TEAM_TOTAL", "BUF", "", "UNDER", new(24.5), -110),
		odds("401", "draftkings", "TEAM_TOTAL", "BUF", "", "OVER", new(24.5), -110),
		odds("401", "draftkings", "SPREAD", "MIA", "", "TEAM", new(7.5), -105),
		odds("401", "draftkings", "SPREAD", "BUF", "", "TEAM", new(-7.5), -115),
		odds("401", "draftkings", "TOTAL", "", "", "UNDER", new(47.5), -110),
		odds("401", "draftkings", "TOTAL", "", "", "OVER", new(47.5), -105),
		odds("401", "draftkings", "ML", "MIA", "", "TEAM", nil, 260),
		odds("401", "draftkings", "ML", "BUF", "", "TEAM", nil, -320),
	}
	now := at(t, 7, 12, 0)
	built := board.Build(games, rows, nil, "", nil, now)

	detail := board.Detail(g, built, board.Query{Now: now})
	require.Len(t, detail.Lines, 4, "a team total stays on the Lines tab")

	assert.Equal(t, "SPREAD", detail.Lines[0].Market)
	assert.Equal(t, "Spread", detail.Lines[0].Label)
	require.Len(t, detail.Lines[0].Options, 2)
	assert.Equal(t, "MIA", detail.Lines[0].Options[0].Team, "the away side comes first")
	assert.Equal(t, "BUF", detail.Lines[0].Options[1].Team)
	assert.Empty(t, detail.Lines[0].Team, "a game-wide line carries no team")

	assert.Equal(t, "TOTAL", detail.Lines[1].Market)
	require.Len(t, detail.Lines[1].Options, 2)
	assert.Equal(t, "OVER", detail.Lines[1].Options[0].Side, "Over comes before Under")
	assert.Equal(t, "UNDER", detail.Lines[1].Options[1].Side)
	assert.Empty(t, detail.Lines[1].Team)

	assert.Equal(t, "ML", detail.Lines[2].Market)
	require.Len(t, detail.Lines[2].Options, 2)
	assert.Equal(t, "MIA", detail.Lines[2].Options[0].Team)

	assert.Equal(t, "TEAM_TOTAL", detail.Lines[3].Market)
	assert.Equal(t, "Team total", detail.Lines[3].Label)
	assert.Equal(t, "BUF", detail.Lines[3].Team)
	require.Len(t, detail.Lines[3].Options, 2)
	assert.Equal(t, "OVER", detail.Lines[3].Options[0].Side)
	assert.Equal(t, "UNDER", detail.Lines[3].Options[1].Side)
}

func TestDetailClustersPlayerLinesAcrossMarkets(t *testing.T) {
	t.Parallel()

	g := game("401", at(t, 8, 13, 0))
	games := []db.Game{g}
	rows := []db.Odds{
		odds("401", "draftkings", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(52.5), -110),
		odds("401", "draftkings", "REC_YDS", "BUF", "Khalil Shakir", "UNDER", new(52.5), -110),
		odds("401", "draftkings", "RECEPTIONS", "BUF", "Khalil Shakir", "OVER", new(4.5), -120),
		odds("401", "draftkings", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(41.5), -110),
	}
	roster := []db.RosterPlayer{
		{AthleteID: "10", Team: "BUF", FullName: "Khalil Shakir", Position: "WR"},
		{AthleteID: "11", Team: "BUF", FullName: "Keon Coleman", Position: "WR"},
	}
	now := at(t, 7, 12, 0)
	built := board.Build(games, rows, roster, "", nil, now)

	detail := board.Detail(g, built, board.Query{Category: board.CategoryReceiving, Now: now})
	require.Len(t, detail.Players, 2, "each receive picks one player card")
	assert.Empty(t, detail.Lines)

	shakir := detail.Players[0]
	assert.Equal(t, "Khalil Shakir", shakir.Name)
	assert.Equal(t, "10", shakir.PlayerID)
	assert.Equal(t, "WR", shakir.Position)
	assert.Equal(t, "BUF", shakir.Team)
	assert.Equal(t, "Keon Coleman", detail.Players[1].Name)

	require.Len(t, shakir.Lines, 2, "yards and receptions share one card")
	assert.Equal(t, "Rec Yds", shakir.Lines[0].Label)
	require.Len(t, shakir.Lines[0].Options, 2)
	assert.Equal(t, "OVER", shakir.Lines[0].Options[0].Side)
	assert.Equal(t, "UNDER", shakir.Lines[0].Options[1].Side)
	assert.Equal(t, "Receptions", shakir.Lines[1].Label)
	require.Len(t, shakir.Lines[1].Options, 1, "an unpriced side leaves one button")
}

func TestDetailFoldsTeamTotalsIntoTheOpenTab(t *testing.T) {
	t.Parallel()

	g := game("401", at(t, 8, 13, 0))
	games := []db.Game{g}
	rows := []db.Odds{
		odds("401", "draftkings", "TEAM_TOTAL", "BUF", "", "OVER", new(24.5), -110),
	}
	now := at(t, 7, 12, 0)
	built := board.Build(games, rows, nil, "", nil, now)

	detail := board.Detail(g, built, board.Query{
		Category: board.CategoryTeamTotals,
		Now:      now,
	})
	assert.Equal(t, board.CategoryLines, detail.Category, "team totals open the Lines tab")
	require.Len(t, detail.Tabs, 1)
	assert.Equal(t, board.CategoryLines, detail.Tabs[0].Category)
	assert.True(t, detail.Tabs[0].Active)
	assert.Len(t, detail.Lines, 1)
	assert.Equal(t, "TEAM_TOTAL", detail.Lines[0].Market)
}

func TestDetailFallsBackToTheFirstTabWithRows(t *testing.T) {
	t.Parallel()

	g := game("401", at(t, 8, 13, 0))
	games := []db.Game{g}
	rows := []db.Odds{
		odds("401", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110),
		odds("401", "draftkings", "ANYTIME_TD", "BUF", "James Cook", "YES", nil, 150),
	}
	now := at(t, 7, 12, 0)
	built := board.Build(games, rows, nil, "", nil, now)

	detail := board.Detail(g, built, board.Query{Category: "bogus", Now: now})
	assert.Equal(t, board.CategoryPassing, detail.Category,
		"an unknown category falls back past empty Lines to the first tab with rows")
	require.Len(t, detail.Tabs, 2)
	assert.Equal(t, board.CategoryPassing, detail.Tabs[0].Category)
	assert.True(t, detail.Tabs[0].Active)
	assert.Equal(t, board.CategoryTDs, detail.Tabs[1].Category)
	require.Len(t, detail.Players, 1)
	assert.Equal(t, "Josh Allen", detail.Players[0].Name)

	tds := board.Detail(g, built, board.Query{Category: board.CategoryTDs, Now: now})
	require.Len(t, tds.Players, 1)
	require.Len(t, tds.Players[0].Lines, 1)
	assert.Equal(t, "Anytime TD", tds.Players[0].Lines[0].Label)
}

func TestDetailSorts(t *testing.T) {
	t.Parallel()

	g := game("401", at(t, 8, 13, 0))
	games := []db.Game{g}
	rows := []db.Odds{
		odds("401", "draftkings", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(72.5), 120),
		odds("401", "draftkings", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(41.5), -150),
	}
	now := at(t, 7, 12, 0)
	built := board.Build(games, rows, nil, "", nil, now)

	popular := board.Detail(g, built, board.Query{Sort: board.Sort("kickoff"), Now: now})
	assert.Equal(t, board.SortPopular, popular.Sort, "kickoff drops out for one game")
	require.Len(t, popular.Players, 2)
	assert.Equal(t, "Khalil Shakir", popular.Players[0].Name)

	player := board.Detail(g, built, board.Query{Sort: board.SortPlayer, Now: now})
	assert.Equal(t, board.SortPlayer, player.Sort)
	require.Len(t, player.Players, 2)
	assert.Equal(t, "Keon Coleman", player.Players[0].Name)

	oddsSort := board.Detail(g, built, board.Query{Sort: board.SortOdds, Now: now})
	require.Len(t, oddsSort.Players, 2)
	assert.Equal(t, "Keon Coleman", oddsSort.Players[0].Name, "the shortest price comes first")

	lineSort := board.Detail(g, built, board.Query{Sort: board.SortLine, Now: now})
	assert.Equal(t, board.SortLine, lineSort.Sort)
	require.Len(t, lineSort.Players, 2)
	assert.Equal(t, "Khalil Shakir", lineSort.Players[0].Name, "the highest line comes first")
}

func TestDetailFiltersRowsBySearch(t *testing.T) {
	t.Parallel()

	g := game("401", at(t, 8, 13, 0))
	games := []db.Game{g}
	rows := []db.Odds{
		odds("401", "draftkings", "SPREAD", "BUF", "", "TEAM", new(-3.0), -110),
		odds("401", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110),
		odds("401", "draftkings", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(52.5), -110),
	}
	now := at(t, 7, 12, 0)
	built := board.Build(games, rows, nil, "", nil, now)

	detail := board.Detail(g, built, board.Query{Q: "shakir", Now: now})
	require.Len(t, detail.Tabs, 1, "a tab with no matching row stays hidden")
	assert.Equal(t, board.CategoryReceiving, detail.Tabs[0].Category)
	require.Len(t, detail.Players, 1)
	assert.Equal(t, "Khalil Shakir", detail.Players[0].Name)
	require.NotNil(t, detail.Game.Lines.Spread, "the header keeps the whole game")

	byTeam := board.Detail(g, built, board.Query{Q: "bills", Now: now})
	require.Len(t, byTeam.Tabs, 3, "a team name matches every row of the game")
	assert.Len(t, byTeam.Lines, 1)
}

func TestDetailOfAGameWithNoRows(t *testing.T) {
	t.Parallel()

	g := game("401", at(t, 8, 13, 0))
	other := game("402", at(t, 8, 16, 0))
	rows := []db.Odds{
		odds("402", "draftkings", "ML", "BUF", "", "TEAM", nil, -110),
	}
	built := board.Build([]db.Game{g, other}, rows, nil, "", nil, at(t, 7, 12, 0))

	detail := board.Detail(g, built, board.Query{})
	assert.Equal(t, "401", detail.Game.ID)
	assert.Zero(t, detail.Game.Props)
	assert.False(t, detail.Game.HasProps)
	require.Len(t, detail.Tabs, 1)
	assert.Equal(t, board.CategoryLines, detail.Tabs[0].Category)
	assert.Zero(t, detail.Tabs[0].Count)
	assert.Empty(t, detail.Lines, "another game's rows stay out of the detail")
	assert.Empty(t, detail.Players)
}

func TestPairKeepsBothSidesOfOneLine(t *testing.T) {
	t.Parallel()

	g := game("401", at(t, 8, 13, 0))
	games := []db.Game{g}
	rows := []db.Odds{
		odds("401", "draftkings", "TOTAL", "", "", "OVER", new(47.5), -105),
		odds("401", "draftkings", "TOTAL", "", "", "UNDER", new(47.5), -110),
		odds("401", "draftkings", "REC_YDS", "BUF", "Khalil Shakir", "UNDER", new(52.5), -115),
		odds("401", "draftkings", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(52.5), -105),
	}
	built := board.Build(games, rows, nil, "", nil, at(t, 7, 12, 0))

	groups := board.Pair(g, built)
	require.Len(t, groups, 2, "the total and the prop keep their own rows")

	total := pairGroup(t, groups, "TOTAL", "", "")
	require.Len(t, total.Options, 2)
	assert.Equal(t, []string{"OVER", "UNDER"}, optionSides(total), "Over comes before Under")
	assert.Equal(t, total.Options[0].Line, total.Options[1].Line, "both sides key on the same number")

	prop := pairGroup(t, groups, "REC_YDS", "BUF", "Khalil Shakir")
	require.Len(t, prop.Options, 2)
	assert.Equal(t, []string{"OVER", "UNDER"}, optionSides(prop))
}

func TestPairPutsTheAwaySideFirst(t *testing.T) {
	t.Parallel()

	g := game("401", at(t, 8, 13, 0))
	games := []db.Game{g}
	rows := []db.Odds{
		odds("401", "draftkings", "SPREAD", "BUF", "", "TEAM", new(-3.0), -115),
		odds("401", "draftkings", "SPREAD", "MIA", "", "TEAM", new(3.0), -105),
		odds("401", "draftkings", "ML", "BUF", "", "TEAM", nil, -150),
		odds("401", "draftkings", "ML", "MIA", "", "TEAM", nil, 130),
	}
	built := board.Build(games, rows, nil, "", nil, at(t, 7, 12, 0))

	groups := board.Pair(g, built)
	require.Len(t, groups, 2)

	spread := pairGroup(t, groups, "SPREAD", "", "")
	assert.Equal(t, []string{"MIA", "BUF"}, optionTeams(spread), "the away side comes first")
	require.Len(t, spread.Options, 2)
	assert.InDelta(t, -3.0, *spread.Options[1].Line, 1e-9)

	moneyline := pairGroup(t, groups, "ML", "", "")
	assert.Equal(t, []string{"MIA", "BUF"}, optionTeams(moneyline))
	assert.Equal(t, []string{"TEAM", "TEAM"}, optionSides(moneyline))
}

func TestPairKeepsTheSingleAnytimeTDSide(t *testing.T) {
	t.Parallel()

	g := game("401", at(t, 8, 13, 0))
	games := []db.Game{g}
	rows := []db.Odds{
		odds("401", "draftkings", "ANYTIME_TD", "BUF", "James Cook", "YES", nil, 150),
	}
	built := board.Build(games, rows, nil, "", nil, at(t, 7, 12, 0))

	groups := board.Pair(g, built)
	require.Len(t, groups, 1)
	group := groups[0]
	assert.Equal(t, "ANYTIME_TD", group.Market)
	assert.Equal(t, "Anytime TD", group.Label)
	require.Len(t, group.Options, 1, "an anytime touchdown has one side")
	assert.Equal(t, "YES", group.Options[0].Side)
}

func TestPairKeepsAMissingSide(t *testing.T) {
	t.Parallel()

	g := game("401", at(t, 8, 13, 0))
	games := []db.Game{g}
	rows := []db.Odds{
		odds("401", "draftkings", "TOTAL", "", "", "OVER", new(47.5), -105),
		odds("401", "draftkings", "SPREAD", "MIA", "", "TEAM", new(3.0), -105),
		odds("401", "draftkings", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(52.5), -110),
	}
	built := board.Build(games, rows, nil, "", nil, at(t, 7, 12, 0))

	groups := board.Pair(g, built)
	require.Len(t, groups, 3)

	for _, group := range groups {
		assert.Len(t, group.Options, 1, "%s keeps its one stored side", group.Market)
	}
}

func TestPairOptionOrderIsDeterministic(t *testing.T) {
	t.Parallel()

	g := game("401", at(t, 8, 13, 0))
	games := []db.Game{g}
	rows := []db.Odds{
		odds("401", "draftkings", "SPREAD", "BUF", "", "TEAM", new(-3.0), -115),
		odds("401", "draftkings", "SPREAD", "MIA", "", "TEAM", new(3.0), -105),
		odds("401", "draftkings", "ML", "BUF", "", "TEAM", nil, -150),
		odds("401", "draftkings", "ML", "MIA", "", "TEAM", nil, 130),
		odds("401", "draftkings", "TOTAL", "", "", "OVER", new(47.5), -105),
		odds("401", "draftkings", "TOTAL", "", "", "UNDER", new(47.5), -110),
		odds("401", "draftkings", "ANYTIME_TD", "BUF", "James Cook", "YES", nil, 150),
	}
	built := board.Build(games, rows, nil, "", nil, at(t, 7, 12, 0))
	reversed := make([]board.Row, len(built))
	for i := range built {
		reversed[len(built)-1-i] = built[i]
	}

	first := board.Pair(g, built)
	second := board.Pair(g, reversed)
	require.Len(t, first, len(second))
	for _, group := range first {
		same := pairGroup(t, second, group.Market, group.Team, group.Player)
		assert.Equal(t, optionSides(group), optionSides(same),
			"%s keeps its option order whatever the input order", group.Market)
	}
}

// pairGroup finds one line group by its market, team, and player.
func pairGroup(t *testing.T, groups []board.LineGroup, market, team, player string) board.LineGroup {
	t.Helper()
	for _, group := range groups {
		if group.Market == market && group.Team == team && group.Player == player {
			return group
		}
	}
	t.Fatalf("no %s group for team %q player %q", market, team, player)
	return board.LineGroup{}
}

// optionSides lists a group's option sides in order.
func optionSides(group board.LineGroup) []string {
	sides := make([]string, 0, len(group.Options))
	for _, option := range group.Options {
		sides = append(sides, option.Side)
	}
	return sides
}

// optionTeams lists a group's option teams in order.
func optionTeams(group board.LineGroup) []string {
	teams := make([]string, 0, len(group.Options))
	for _, option := range group.Options {
		teams = append(teams, option.Team)
	}
	return teams
}

func TestLogosAndHeadshots(t *testing.T) {
	t.Parallel()

	g := game("401", at(t, 8, 13, 0))
	g.AwayLogo = new("https://a.espncdn.com/mia.png")
	g.HomeLogo = new("https://a.espncdn.com/buf.png")

	roster := []db.RosterPlayer{
		{
			AthleteID:   "3918298",
			Team:        "BUF",
			FullName:    "Josh Allen",
			NormName:    "josh allen",
			Position:    "QB",
			HeadshotURL: "https://a.espncdn.com/allen.png",
		},
		{
			AthleteID: "4241463",
			Team:      "BUF",
			FullName:  "James Cook",
			NormName:  "james cook",
			Position:  "RB",
		},
	}
	rows := []db.Odds{
		odds("401", "fanduel", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(250.5), -110),
		odds("401", "fanduel", "RUSH_YDS", "BUF", "James Cook", "OVER", new(65.5), -110),
		odds("401", "fanduel", "REC_YDS", "MIA", "Unmatched Player", "OVER", new(45.5), -110),
	}

	built := board.Build([]db.Game{g}, rows, roster, "fanduel", nil, at(t, 7, 12, 0))

	cards := board.Slates([]db.Game{g}, built, roster, board.Query{Now: at(t, 8, 10, 0)})
	require.Len(t, cards, 1)
	assert.Equal(t, "https://a.espncdn.com/mia.png", cards[0].AwayLogo)
	assert.Equal(t, "https://a.espncdn.com/buf.png", cards[0].HomeLogo)

	detail := board.Detail(g, built, board.Query{Category: board.CategoryPassing})
	require.Len(t, detail.Players, 1)
	assert.Equal(t, "https://a.espncdn.com/allen.png", detail.Players[0].HeadshotURL)
	assert.Equal(t, "https://a.espncdn.com/allen.png", detail.Players[0].Lines[0].Options[0].HeadshotURL)

	rushing := board.Detail(g, built, board.Query{Category: board.CategoryRushing})
	require.Len(t, rushing.Players, 1)
	assert.Empty(t, rushing.Players[0].HeadshotURL)

	receiving := board.Detail(g, built, board.Query{Category: board.CategoryReceiving})
	require.Len(t, receiving.Players, 1)
	assert.Empty(t, receiving.Players[0].HeadshotURL)
}

func TestBuildMatchPlayerTeamPriorityAndFallback(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	games := []db.Game{game("401", kickoff)}
	roster := []db.RosterPlayer{
		{AthleteID: "other-1", Team: "MIA", FullName: "Josh Allen", Position: "DE"},
		{AthleteID: "buf-1", Team: "BUF", FullName: "Josh Allen", Position: "QB"},
		{AthleteID: "other-2", Team: "KC", FullName: "Patrick Mahomes II", NormName: "patrick mahomes", Position: "QB"},
	}
	rows := []db.Odds{
		odds("401", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110),
		odds("401", "draftkings", "PASS_YDS", "MIA", "Patrick Mahomes", "OVER", new(275.5), -110),
	}

	built := board.Build(games, rows, roster, "", nil, kickoff.Add(-time.Hour))
	require.Len(t, built, 2)

	byPlayer := make(map[string]board.Row, len(built))
	for _, row := range built {
		byPlayer[row.PlayerName] = row
	}
	assert.Equal(t, "buf-1", byPlayer["Josh Allen"].PlayerID, "same-team match wins over earlier roster entry")
	assert.Equal(t, "other-2", byPlayer["Patrick Mahomes"].PlayerID, "falls back to another team via normalized name")
}

func TestBuildAndDetailNormalizeAccentsAndTeamTags(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	roster := []db.RosterPlayer{
		{AthleteID: "mia-1", Team: "MIA", FullName: "José Alvarado", Position: "RB"},
	}
	rows := []db.Odds{
		odds("401", "draftkings", "RUSH_YDS", "MIA", "Jose Alvarado (MIA)", "OVER", new(45.5), -110),
		odds("401", "draftkings", "RUSH_YDS", "MIA", "Ollie Gordon II (MIA)", "OVER", new(35.5), -110),
		odds("401", "fanduel", "RUSH_YDS", "MIA", "Ollie Gordon", "OVER", new(35.5), -105),
	}

	built := board.Build([]db.Game{g}, rows, roster, "draftkings", nil, kickoff.Add(-time.Hour))
	require.Len(t, built, 2)

	// Accent + team tag matches roster entry.
	assert.Equal(t, "mia-1", built[0].PlayerID)

	// Unmatched rows with and without (TEAM) tag and suffix fold into one player card
	// and one line group per market.
	detail := board.Detail(g, built, board.Query{Category: board.CategoryRushing, Now: kickoff.Add(-time.Hour)})
	require.Len(t, detail.Players, 2)
	for _, player := range detail.Players {
		assert.Len(t, player.Lines, 1)
	}

	// Accent-insensitive search finds José Alvarado via unaccented query.
	filtered := board.Detail(
		g,
		built,
		board.Query{Category: board.CategoryRushing, Q: "jose", Now: kickoff.Add(-time.Hour)},
	)
	require.Len(t, filtered.Players, 1)
	assert.Equal(t, "mia-1", filtered.Players[0].PlayerID)
}

func TestBuildAndPairCollapsePlayerPropsAcrossBooksAndSpellings(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	roster := []db.RosterPlayer{
		{AthleteID: "mia-ollie", Team: "MIA", FullName: "Ollie Gordon II", Position: "RB"},
	}
	rows := []db.Odds{
		odds("401", "fanduel", "RUSH_YDS", "MIA", "Ollie Gordon", "OVER", new(72.5), -110),
		odds("401", "fanduel", "RUSH_YDS", "MIA", "Ollie Gordon", "UNDER", new(72.5), -110),
		odds("401", "hardrockbet", "RUSH_YDS", "MIA", "Ollie Gordon II (MIA)", "OVER", new(73.5), -115),
		odds("401", "hardrockbet", "RUSH_YDS", "MIA", "Ollie Gordon II (MIA)", "UNDER", new(73.5), -105),
		odds("401", "draftkings", "RUSH_YDS", "MIA", "Ollie Gordon II", "OVER", new(75.5), -110),
		odds("401", "draftkings", "RUSH_YDS", "MIA", "Ollie Gordon II", "UNDER", new(75.5), -110),
	}

	built := board.Build([]db.Game{g}, rows, roster, "", nil, kickoff.Add(-time.Hour))
	require.Len(t, built, 2, "all books collapse into one OVER and one UNDER row")

	detail := board.Detail(g, built, board.Query{Category: board.CategoryRushing, Now: kickoff.Add(-time.Hour)})
	require.Len(t, detail.Players, 1)
	require.Len(t, detail.Players[0].Lines, 1, "one LineGroup per player and prop market")

	lineGroup := detail.Players[0].Lines[0]
	assert.Equal(t, "RUSH_YDS", lineGroup.Market)
	require.Len(t, lineGroup.Options, 2)
	assert.Equal(t, []string{"OVER", "UNDER"}, optionSides(lineGroup))
	assert.InDelta(t, 73.5, *lineGroup.Options[0].Line, 1e-9, "median across 72.5, 73.5, 75.5")
	assert.InDelta(t, 73.5, *lineGroup.Options[1].Line, 1e-9)
}

func TestPairOneSidedHomeBookStillPairsWithOtherBook(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	rows := []db.Odds{
		odds("401", "prizepicks", "RUSH_YDS", "MIA", "Ollie Gordon", "OVER", new(73.5), -110),
		odds("401", "draftkings", "RUSH_YDS", "MIA", "Ollie Gordon II", "OVER", new(75.5), -110),
		odds("401", "draftkings", "RUSH_YDS", "MIA", "Ollie Gordon II", "UNDER", new(75.5), -110),
	}

	built := board.Build([]db.Game{g}, rows, nil, "prizepicks", nil, kickoff.Add(-time.Hour))
	require.Len(t, built, 2)

	groups := board.Pair(g, built)
	require.Len(t, groups, 1, "OVER 73.5 and UNDER 75.5 pair into one LineGroup")
	require.Len(t, groups[0].Options, 2)
	assert.Equal(t, []string{"OVER", "UNDER"}, optionSides(groups[0]))
	assert.InDelta(t, 73.5, *groups[0].Options[0].Line, 1e-9)
	assert.InDelta(t, 75.5, *groups[0].Options[1].Line, 1e-9)
}

func TestPairByPlayerIDAcrossDifferingNamesAndTeams(t *testing.T) {
	t.Parallel()

	g := game("401", at(t, 8, 13, 0))
	paired := board.Pair(g, []board.Row{
		{
			GameID:     "401",
			Market:     "RUSH_YDS",
			Team:       "MIA",
			PlayerName: "Ollie Gordon",
			PlayerID:   "mia-ollie",
			Side:       "OVER",
			Line:       new(73.5),
		},
		{
			GameID:     "401",
			Market:     "RUSH_YDS",
			Team:       "",
			PlayerName: "Ollie Gordon II",
			PlayerID:   "mia-ollie",
			Side:       "UNDER",
			Line:       new(75.5),
		},
	})
	require.Len(t, paired, 1)
	require.Len(t, paired[0].Options, 2)
	assert.Equal(t, []string{"OVER", "UNDER"}, optionSides(paired[0]))
}

func TestLineKeyCanonicalPlayerPropsAndGameLines(t *testing.T) {
	t.Parallel()

	assert.Equal(
		t,
		board.LineKey("RUSH_YDS", "MIA", "Ollie Gordon", new(72.5)),
		board.LineKey("RUSH_YDS", "MIA", "Ollie Gordon II (MIA)", new(75.5)),
		"player props ignore line value and normalize player name",
	)
	assert.NotEqual(
		t,
		board.LineKey("RUSH_YDS", "MIA", "Ollie Gordon", new(72.5)),
		board.LineKey("REC_YDS", "MIA", "Ollie Gordon", new(72.5)),
	)
	assert.Equal(
		t,
		board.LineKey("TOTAL", "", "", new(47.5)),
		board.LineKey("TOTAL", "", "", new(48.5)),
		"game totals pair across differing book lines",
	)
	assert.Equal(
		t,
		board.LineKey("TEAM_TOTAL", "BUF", "", new(24.5)),
		board.LineKey("TEAM_TOTAL", "BUF", "", new(25.5)),
		"team totals for the same team pair across differing book lines",
	)
	assert.NotEqual(
		t,
		board.LineKey("TEAM_TOTAL", "BUF", "", new(24.5)),
		board.LineKey("TEAM_TOTAL", "MIA", "", new(24.5)),
		"team totals for different teams stay separate",
	)
	assert.Equal(
		t,
		board.LineKey("SPREAD", "BUF", "", new(-3.5)),
		board.LineKey("SPREAD", "MIA", "", new(3.5)),
	)
}

func prodScaleBoardFixture(b *testing.B) ([]db.Game, []db.Odds, []db.RosterPlayer, time.Time) {
	b.Helper()

	now := time.Date(2026, time.November, 7, 12, 0, 0, 0, eastern)
	kickoff := time.Date(2026, time.November, 8, 13, 0, 0, 0, eastern)

	const (
		numGames       = 14
		playersPerTeam = 75 // 28 teams * 75 = 2,100 roster rows
	)

	teams := make([]string, numGames*2)
	for i := range teams {
		teams[i] = fmt.Sprintf("T%02d", i)
	}

	games := make([]db.Game, numGames)
	for i := range games {
		away := teams[i*2]
		home := teams[i*2+1]
		games[i] = db.Game{
			ID:       fmt.Sprintf("40167%04d", i),
			AwayTeam: away,
			HomeTeam: home,
			AwayName: "Away " + away,
			HomeName: "Home " + home,
			Kickoff:  kickoff.Add(time.Duration(i%3) * 3 * time.Hour),
			Status:   db.GameScheduled,
		}
	}

	positions := []string{"QB", "RB", "WR", "TE", "K"}
	roster := make([]db.RosterPlayer, 0, len(teams)*playersPerTeam)
	for tIdx, team := range teams {
		for p := range playersPerTeam {
			id := strconv.Itoa(tIdx*100 + p + 1)
			fullName := fmt.Sprintf("Player %s %02d Jr.", team, p)
			if p%10 == 0 {
				fullName = fmt.Sprintf("José %s %02d", team, p)
			}
			roster = append(roster, db.RosterPlayer{
				AthleteID:   id,
				Team:        team,
				FullName:    fullName,
				NormName:    db.NormalizePlayerName(fullName),
				Position:    positions[p%len(positions)],
				HeadshotURL: "https://a.espncdn.com/" + id + ".png",
			})
		}
	}

	books := []string{"draftkings", "fanduel"}
	markets := []string{"PASS_YDS", "RUSH_YDS", "REC_YDS", "RECEPTIONS", "ANYTIME_TD", "PASS_TDS"}
	oddsRows := make([]db.Odds, 0, 15500)
	for _, g := range games {
		for _, book := range books {
			oddsRows = append(oddsRows,
				odds(g.ID, book, "ML", g.AwayTeam, "", "TEAM", nil, 120),
				odds(g.ID, book, "ML", g.HomeTeam, "", "TEAM", nil, -140),
				odds(g.ID, book, "SPREAD", g.AwayTeam, "", "TEAM", new(2.5), -110),
				odds(g.ID, book, "SPREAD", g.HomeTeam, "", "TEAM", new(-2.5), -110),
				odds(g.ID, book, "TOTAL", "", "", "OVER", new(45.5), -110),
				odds(g.ID, book, "TOTAL", "", "", "UNDER", new(45.5), -110),
			)
		}
		for p := range 46 {
			team := g.AwayTeam
			if p%2 == 1 {
				team = g.HomeTeam
			}
			player := fmt.Sprintf("Player %s %02d Jr.", team, p)
			for _, m := range markets {
				for _, book := range books {
					if m == "ANYTIME_TD" {
						oddsRows = append(oddsRows, odds(g.ID, book, m, team, player, "YES", nil, 150))
						continue
					}
					line := new(45.5)
					oddsRows = append(oddsRows,
						odds(g.ID, book, m, team, player, "OVER", line, -110),
						odds(g.ID, book, m, team, player, "UNDER", line, -110),
					)
				}
			}
		}
	}

	return games, oddsRows, roster, now
}

func BenchmarkBuild(b *testing.B) {
	games, oddsRows, roster, now := prodScaleBoardFixture(b)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		rows := board.Build(games, oddsRows, roster, "fanduel", nil, now)
		if len(rows) == 0 {
			b.Fatal("expected rows")
		}
	}
}

func BenchmarkSlates(b *testing.B) {
	games, oddsRows, roster, now := prodScaleBoardFixture(b)
	built := board.Build(games, oddsRows, roster, "fanduel", nil, now)
	q := board.Query{Q: "Player T03 11", Now: now}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		cards := board.Slates(games, built, roster, q)
		if len(cards) == 0 {
			b.Fatal("expected cards")
		}
	}
}

func BenchmarkDetail(b *testing.B) {
	games, oddsRows, roster, now := prodScaleBoardFixture(b)
	built := board.Build(games, oddsRows, roster, "fanduel", nil, now)
	q := board.Query{Category: board.CategoryReceiving, Now: now}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		detail := board.Detail(games[0], built, q)
		if len(detail.Players) == 0 {
			b.Fatal("expected players")
		}
	}
}

func TestRowMatchesLegAndBuildStayBoundAcrossLineMoves(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	roster := []db.RosterPlayer{
		{
			AthleteID: "mia-ollie",
			Team:      "MIA",
			FullName:  "Ollie Gordon II",
			NormName:  db.NormalizePlayerName("Ollie Gordon II"),
			Position:  "RB",
		},
	}
	rows := []db.Odds{
		odds("401", "fanduel", "RUSH_YDS", "MIA", "Ollie Gordon II", "OVER", new(73.5), -110),
		odds("401", "fanduel", "RUSH_YDS", "MIA", "Ollie Gordon II", "UNDER", new(73.5), -110),
		odds("401", "fanduel", "SPREAD", "BUF", "", "TEAM", new(-4.0), -110),
		odds("401", "fanduel", "TOTAL", "", "", "OVER", new(48.5), -110),
	}
	mine := []db.Leg{
		{
			ID:         11,
			GameID:     new("401"),
			MarketType: "RUSH_YDS",
			Team:       new("MIA"),
			PlayerName: new("Ollie Gordon"),
			Side:       new("OVER"),
			Line:       new(72.5),
		},
		{
			ID:         12,
			GameID:     new("401"),
			MarketType: "SPREAD",
			Team:       new("BUF"),
			Side:       new("TEAM"),
			Line:       new(-3.5),
		},
		{
			ID:         13,
			GameID:     new("401"),
			MarketType: "TOTAL",
			Side:       new("OVER"),
			Line:       new(47.5),
		},
	}

	built := board.Build([]db.Game{g}, rows, roster, "fanduel", mine, kickoff.Add(-time.Hour))
	pickedByKey := make(map[string]int64, len(built))
	for _, r := range built {
		pickedByKey[r.Market+"|"+r.Side] = r.Picked
	}
	assert.Equal(t, int64(11), pickedByKey["RUSH_YDS|OVER"])
	assert.Equal(t, int64(0), pickedByKey["RUSH_YDS|UNDER"])
	assert.Equal(t, int64(12), pickedByKey["SPREAD|TEAM"])
	assert.Equal(t, int64(13), pickedByKey["TOTAL|OVER"])
}

func TestBuildPopulatesPickedDriftFields(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	rows := []db.Odds{
		odds("401", "fanduel", "SPREAD", "BUF", "", "TEAM", new(-4.5), -110),
		odds("401", "fanduel", "ML", "MIA", "", "TEAM", nil, 165),
		odds("401", "fanduel", "TOTAL", "", "", "OVER", new(47.5), -110),
	}
	mine := []db.Leg{
		{
			ID:         1,
			GameID:     new("401"),
			MarketType: "SPREAD",
			Team:       new("BUF"),
			Side:       new("TEAM"),
			Line:       new(-3.5),
			Odds:       -110,
		},
		{
			ID:         2,
			GameID:     new("401"),
			MarketType: "ML",
			Team:       new("MIA"),
			Side:       new("TEAM"),
			Odds:       145,
		},
		{
			ID:         3,
			GameID:     new("401"),
			MarketType: "TOTAL",
			Side:       new("OVER"),
			Line:       new(47.5),
			Odds:       -110,
		},
	}

	built := board.Build([]db.Game{g}, rows, nil, "fanduel", mine, kickoff.Add(-time.Hour))
	byMarket := make(map[string]board.Row, len(built))
	for _, r := range built {
		byMarket[r.Market] = r
	}

	spread := byMarket["SPREAD"]
	require.Equal(t, int64(1), spread.Picked)
	require.NotNil(t, spread.PickedLine)
	assert.InDelta(t, -3.5, *spread.PickedLine, 0.001)
	assert.Equal(t, -110, spread.PickedOdds)
	assert.True(t, spread.Drifted)
	assert.Equal(t, "Slip -3.5 · now -4.5", spread.BoardDriftNote)
	assert.Equal(t, "Now -4.5 (-110, 52% implied)", spread.TrayDriftNote)

	ml := byMarket["ML"]
	require.Equal(t, int64(2), ml.Picked)
	assert.Nil(t, ml.PickedLine)
	assert.Equal(t, 145, ml.PickedOdds)
	assert.True(t, ml.Drifted)
	assert.Equal(t, "Slip +145 (41% implied) · now +165 (38% implied)", ml.BoardDriftNote)
	assert.Equal(t, "Now +165 (38% implied)", ml.TrayDriftNote)

	total := byMarket["TOTAL"]
	require.Equal(t, int64(3), total.Picked)
	require.NotNil(t, total.PickedLine)
	assert.InDelta(t, 47.5, *total.PickedLine, 0.001)
	assert.Equal(t, -110, total.PickedOdds)
	assert.False(t, total.Drifted)
	assert.Empty(t, total.BoardDriftNote)
	assert.Empty(t, total.TrayDriftNote)
}

func TestBuildSlateResolvesOpenGameUnloadedAndStates(t *testing.T) {
	t.Parallel()

	thu := at(t, 5, 20, 15)
	sunEarly := at(t, 8, 13, 0)
	sunLate := at(t, 8, 16, 25)
	now := thu.Add(time.Hour) // Thursday game has started; Sunday games remain.

	gThu := game("thu", thu)
	gEarly := game("early", sunEarly)
	gLate := db.Game{
		ID:       "late",
		AwayTeam: "KC",
		HomeTeam: "DEN",
		AwayName: "Kansas City Chiefs",
		HomeName: "Denver Broncos",
		Kickoff:  sunLate,
		Status:   db.GameScheduled,
	}
	games := []db.Game{gThu, gEarly, gLate}

	roster := []db.RosterPlayer{
		{
			AthleteID: "kc-mahomes",
			Team:      "KC",
			FullName:  "Patrick Mahomes",
			NormName:  db.NormalizePlayerName("Patrick Mahomes"),
			Position:  "QB",
		},
	}

	rows := board.Build(games, []db.Odds{
		odds("early", "fanduel", "SPREAD", "BUF", "", "TEAM", new(-3.5), -110),
		odds("late", "fanduel", "SPREAD", "KC", "", "TEAM", new(-6.5), -110),
		odds("late", "fanduel", "PASS_YDS", "KC", "Patrick Mahomes", "OVER", new(275.5), -110),
	}, roster, "fanduel", nil, now)

	t.Run("resolves open game, unloaded flag, and window counts", func(t *testing.T) {
		t.Parallel()
		slate := board.BuildSlate(games, rows, roster, board.Query{
			GameID: "early",
			Q:      "Mahomes",
			Now:    now,
		})
		assert.Equal(t, 1, slate.Started)
		assert.Equal(t, "early", slate.ResolvedGameID)
		require.NotNil(t, slate.OpenGame)
		assert.Equal(t, "early", slate.OpenGame.ID)
		assert.True(t, slate.OpenGame.Unloaded, "game with lines and no props is unloaded")
		assert.Equal(t, 1, slate.WindowCounts[board.WindowSundayEarly])
		assert.Equal(t, 2, slate.WindowCounts[board.WindowSundayLate])
		assert.False(t, slate.NoGames)
		assert.False(t, slate.AllStarted)
		assert.False(t, slate.NoLines)
		assert.False(t, slate.Empty)
		require.Len(t, slate.Cards, 1)
		assert.Equal(t, "late", slate.Cards[0].ID)
		assert.False(t, slate.Cards[0].Unloaded, "game with props is not unloaded")
	})

	t.Run("clears resolved game when kicked off or outside window", func(t *testing.T) {
		t.Parallel()
		startedSlate := board.BuildSlate(games, rows, nil, board.Query{GameID: "thu", Now: now})
		assert.Nil(t, startedSlate.OpenGame)
		assert.Empty(t, startedSlate.ResolvedGameID)

		wrongWindow := board.BuildSlate(games, rows, nil, board.Query{
			GameID: "early",
			Window: board.WindowSundayLate,
			Now:    now,
		})
		assert.Nil(t, wrongWindow.OpenGame)
		assert.Empty(t, wrongWindow.ResolvedGameID)
	})

	t.Run("empty state flags", func(t *testing.T) {
		t.Parallel()
		noGames := board.BuildSlate(nil, nil, nil, board.Query{Now: now})
		assert.True(t, noGames.NoGames)
		assert.False(t, noGames.AllStarted)
		assert.False(t, noGames.NoLines)
		assert.False(t, noGames.Empty)

		allStarted := board.BuildSlate([]db.Game{gThu}, nil, nil, board.Query{Now: now})
		assert.True(t, allStarted.AllStarted)
		assert.False(t, allStarted.NoLines)
		assert.False(t, allStarted.Empty)

		noLines := board.BuildSlate([]db.Game{gEarly}, nil, nil, board.Query{Now: now})
		assert.True(t, noLines.NoLines)
		assert.False(t, noLines.Empty)

		filteredEmpty := board.BuildSlate(games, rows, nil, board.Query{Q: "nonexistent-team", Now: now})
		assert.True(t, filteredEmpty.Empty)
	})
}

func TestLineGroupForLegAndHoldsLeg(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	raw := []db.Odds{
		odds("401", "fanduel", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(255.5), -110),
		odds("401", "fanduel", "PASS_YDS", "BUF", "Josh Allen", "UNDER", new(255.5), -110),
		odds("401", "fanduel", "SPREAD", "BUF", "", "TEAM", new(-3.5), -110),
		odds("401", "fanduel", "SPREAD", "MIA", "", "TEAM", new(3.5), -110),
	}
	roster := []db.RosterPlayer{
		{
			AthleteID: "qb1",
			FullName:  "Josh Allen",
			NormName:  db.NormalizePlayerName("Josh Allen"),
			Team:      "BUF",
			Position:  "QB",
		},
	}
	pickedLeg := db.Leg{
		ID:         42,
		GameID:     new("401"),
		MarketType: "PASS_YDS",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		PlayerID:   new("qb1"),
		Side:       new("OVER"),
		Line:       new(255.5),
		Odds:       -110,
	}
	rows := board.Build([]db.Game{g}, raw, roster, "fanduel", []db.Leg{pickedLeg}, kickoff.Add(-time.Hour))
	signals := board.BoardSignals{
		TeamEPA: map[string]*analyzer.TeamDefenseProfile{
			"MIA": {DefPassEPAAllowedRank: 30},
		},
		PlayerUsage: map[string]*analyzer.PlayerUsage{
			"qb1": {
				SeasonTargetShare: 0.25,
				Weeks:             []analyzer.PlayerWeekUsage{{WeekNum: 1, TargetShare: 0.25}},
			},
		},
	}

	group, ok := board.LineGroupForLeg(g, rows, pickedLeg, signals)
	require.True(t, ok)
	assert.Equal(t, "PASS_YDS", group.Market)
	require.Len(t, group.Options, 2)
	assert.Equal(t, int64(42), group.Options[0].Picked)
	assert.True(t, group.HoldsLeg(pickedLeg))

	// A just-deleted leg (not in mine, so Picked == 0 on rows) still matches by selection fields.
	deletedSpread := db.Leg{
		ID:         99,
		GameID:     new("401"),
		MarketType: "SPREAD",
		Team:       new("MIA"),
		Side:       new("TEAM"),
		Line:       new(3.5),
		Odds:       -110,
	}
	spreadGroup, ok := board.LineGroupForLeg(g, rows, deletedSpread, signals)
	require.True(t, ok)
	assert.Equal(t, "SPREAD", spreadGroup.Market)
	assert.True(t, spreadGroup.HoldsLeg(deletedSpread))
	assert.False(t, spreadGroup.HoldsLeg(pickedLeg))

	missingLeg := db.Leg{
		ID:         100,
		GameID:     new("401"),
		MarketType: "TOTAL",
		Side:       new("OVER"),
		Line:       new(47.5),
	}
	_, ok = board.LineGroupForLeg(g, rows, missingLeg, signals)
	assert.False(t, ok)
}

func TestBuildDualBookRequiresBothDKAndFD(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	games := []db.Game{g}
	rows := []db.Odds{
		// Both DK and FD: included.
		odds("401", "draftkings", "ML", "BUF", "", "TEAM", nil, -145),
		odds("401", "fanduel", "ML", "BUF", "", "TEAM", nil, -150),
		// Only DK: excluded.
		odds("401", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110),
		// Only FD: excluded.
		odds("401", "fanduel", "RUSH_YDS", "BUF", "James Cook", "OVER", new(64.5), -115),
		// Only third-party books (BetMGM, Bovada, PrizePicks): excluded.
		odds("401", "betmgm", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(52.5), -110),
		odds("401", "bovada", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(53.5), -110),
		odds("401", "prizepicks", "ANYTIME_TD", "BUF", "James Cook", "YES", nil, 150),
	}

	built := board.BuildDualBook(games, rows, nil, "", nil, kickoff.Add(-time.Hour))
	require.Len(t, built, 1)
	assert.Equal(t, "ML", built[0].Market)
	assert.Equal(t, "BUF", built[0].Team)
}

func TestBuildDualBookSplitLinesNeverAverageAndRespectHomeBook(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	games := []db.Game{g}
	rows := []db.Odds{
		// Differing lines: 2.5 on DK, 3.0 on FD (must never average to 2.75).
		odds("401", "draftkings", "RECEPTIONS", "BUF", "Khalil Shakir", "OVER", new(2.5), -115),
		odds("401", "fanduel", "RECEPTIONS", "BUF", "Khalil Shakir", "OVER", new(3.0), -110),
		// Matching lines: 47.5 on both.
		odds("401", "draftkings", "TOTAL", "", "", "OVER", new(47.5), -112),
		odds("401", "fanduel", "TOTAL", "", "", "OVER", new(47.5), -108),
	}

	// Unset homeBook defaults deterministically to FanDuel.
	defaultRows := board.BuildDualBook(games, rows, nil, "", nil, kickoff.Add(-time.Hour))
	require.Len(t, defaultRows, 2)
	byMarket := make(map[string]board.Row, len(defaultRows))
	for _, r := range defaultRows {
		byMarket[r.Market] = r
	}

	rec := byMarket["RECEPTIONS"]
	require.NotNil(t, rec.DK)
	require.NotNil(t, rec.FD)
	assert.Equal(t, "draftkings", rec.DK.Book)
	assert.InDelta(t, 2.5, *rec.DK.Line, 1e-9)
	assert.Equal(t, -115, rec.DK.Odds)
	assert.Equal(t, "fanduel", rec.FD.Book)
	assert.InDelta(t, 3.0, *rec.FD.Line, 1e-9)
	assert.Equal(t, -110, rec.FD.Odds)
	assert.True(t, rec.LinesDiffer)
	require.NotNil(t, rec.Line)
	assert.InDelta(t, 3.0, *rec.Line, 1e-9, "never averages 2.5 and 3.0 into 2.75")
	assert.Equal(t, -110, rec.Odds)

	tot := byMarket["TOTAL"]
	assert.False(t, tot.LinesDiffer)
	require.NotNil(t, tot.DK)
	require.NotNil(t, tot.FD)
	assert.InDelta(t, 47.5, *tot.Line, 1e-9)
	assert.Equal(t, -108, tot.Odds)

	// homeBook = "draftkings" selects DraftKings line and price.
	dkRows := board.BuildDualBook(games, rows, nil, "draftkings", nil, kickoff.Add(-time.Hour))
	require.Len(t, dkRows, 2)
	for _, r := range dkRows {
		if r.Market == "RECEPTIONS" {
			assert.True(t, r.LinesDiffer)
			assert.InDelta(t, 2.5, *r.Line, 1e-9)
			assert.Equal(t, -115, r.Odds)
		}
	}
}

func TestPairKeepsSplitTotalAndTeamTotalPaired(t *testing.T) {
	t.Parallel()

	g := game("401", at(t, 8, 13, 0))
	paired := board.Pair(g, []board.Row{
		{
			GameID:      "401",
			Market:      "TOTAL",
			Side:        "UNDER",
			Line:        new(48.0),
			LinesDiffer: true,
			DK:          &board.BookQuote{Book: "draftkings", Line: new(47.5), Odds: -110},
			FD:          &board.BookQuote{Book: "fanduel", Line: new(48.0), Odds: -115},
		},
		{
			GameID:      "401",
			Market:      "TOTAL",
			Side:        "OVER",
			Line:        new(47.5),
			LinesDiffer: true,
			DK:          &board.BookQuote{Book: "draftkings", Line: new(47.5), Odds: -110},
			FD:          &board.BookQuote{Book: "fanduel", Line: new(48.0), Odds: -105},
		},
		{
			GameID:      "401",
			Market:      "TEAM_TOTAL",
			Team:        "BUF",
			Side:        "UNDER",
			Line:        new(25.0),
			LinesDiffer: true,
			DK:          &board.BookQuote{Book: "draftkings", Line: new(24.5), Odds: -110},
			FD:          &board.BookQuote{Book: "fanduel", Line: new(25.0), Odds: -110},
		},
		{
			GameID:      "401",
			Market:      "TEAM_TOTAL",
			Team:        "BUF",
			Side:        "OVER",
			Line:        new(24.5),
			LinesDiffer: true,
			DK:          &board.BookQuote{Book: "draftkings", Line: new(24.5), Odds: -110},
			FD:          &board.BookQuote{Book: "fanduel", Line: new(25.0), Odds: -110},
		},
	})

	require.Len(t, paired, 2)
	total := pairGroup(t, paired, "TOTAL", "", "")
	assert.Equal(t, []string{"OVER", "UNDER"}, optionSides(total))

	teamTotal := pairGroup(t, paired, "TEAM_TOTAL", "BUF", "")
	assert.Equal(t, []string{"OVER", "UNDER"}, optionSides(teamTotal))
}

func TestGroupByAndSortGradeLabels(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []board.GroupBy{
		board.GroupByCategory,
		board.GroupByPlayer,
		board.GroupByGrade,
	}, board.DetailGroupBys)
	assert.Equal(t, "Market", board.GroupByCategory.Label())
	assert.Equal(t, "Player", board.GroupByPlayer.Label())
	assert.Equal(t, "Price", board.GroupByGrade.Label())
	assert.Equal(t, "custom", board.GroupBy("custom").Label())

	assert.Equal(t, []board.Sort{
		board.SortPopular,
		board.SortGrade,
		board.SortHit,
		board.SortPlayer,
	}, board.DetailSorts)
	assert.Equal(t, "Popular", board.SortPopular.Label())
	assert.Equal(t, "Best price", board.SortGrade.Label())
	assert.Equal(t, "Hit %", board.SortHit.Label())
	assert.Equal(t, "A–Z", board.SortPlayer.Label())
}

func TestDetailPlayerCardUsesFixedBetTypeOrder(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	now := kickoff.Add(-time.Hour)

	built := board.Build(
		[]db.Game{g},
		[]db.Odds{
			odds("401", "draftkings", "RUSH_REC_YDS", "HOU", "Woody Marks", "OVER", new(66.5), -115),
			odds("401", "draftkings", "RUSH_YDS", "HOU", "Woody Marks", "OVER", new(46.5), -113),
			odds("401", "draftkings", "RUSH_ATT", "HOU", "Woody Marks", "OVER", new(11.5), -108),
		},
		nil, "", nil, now,
	)

	for _, mode := range []board.Sort{board.SortPopular, board.SortGrade, board.SortHit, board.SortPlayer} {
		detail := board.Detail(g, built, board.Query{
			Category: board.CategoryRushing,
			Sort:     mode,
			Now:      now,
		})
		require.Len(t, detail.Players, 1)
		markets := make([]string, 0, len(detail.Players[0].Lines))
		for _, line := range detail.Players[0].Lines {
			markets = append(markets, line.Market)
		}
		assert.Equal(t, []string{"RUSH_YDS", "RUSH_ATT", "RUSH_REC_YDS"}, markets, "sort=%s", mode)
	}
}

func TestDetailTeamFilterAndHitSort(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff) // MIA @ BUF
	now := kickoff.Add(-time.Hour)

	built := board.ScoreRows(board.Build(
		[]db.Game{g},
		[]db.Odds{
			odds("401", "draftkings", "REC_YDS", "MIA", "Tyreek Hill", "OVER", new(75.5), 150),
			odds("401", "draftkings", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(55.5), -200),
			odds("401", "draftkings", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(40.5), 120),
		},
		nil, "", nil, now,
	), map[string]analyzer.Game{
		g.ID: {ID: g.ID, Home: "BUF", Away: "MIA", Kickoff: kickoff},
	})

	filtered := board.Detail(g, built, board.Query{Team: "BUF", Category: board.CategoryReceiving, Now: now})
	assert.Equal(t, "BUF", filtered.Team)
	require.Len(t, filtered.Players, 2)
	for _, p := range filtered.Players {
		assert.Equal(t, "BUF", p.Team)
	}

	byHit := board.Detail(g, built, board.Query{Category: board.CategoryReceiving, Sort: board.SortHit, Now: now})
	require.Len(t, byHit.Players, 3)
	assert.Equal(t, "Khalil Shakir", byHit.Players[0].Name, "-200 has highest implied hit %")
	assert.Equal(t, "Keon Coleman", byHit.Players[1].Name, "+120 beats +150")
	assert.Equal(t, "Tyreek Hill", byHit.Players[2].Name)
}

func TestDetailPopularSortRanksByUsageBreadthProminenceAndTieBreakers(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	now := kickoff.Add(-time.Hour)

	rows := []db.Odds{
		// Backup WR: 1 market, low line, no usage
		odds("401", "draftkings", "REC_YDS", "BUF", "Curtis Samuel", "OVER", new(18.5), -110),
		// Star WR: 3 markets (receiving + anytime TD), high usage
		odds("401", "draftkings", "REC_YDS", "BUF", "Khalil Shakir", "OVER", new(62.5), -110),
		odds("401", "draftkings", "RECEPTIONS", "BUF", "Khalil Shakir", "OVER", new(5.5), -115),
		odds("401", "draftkings", "ANYTIME_TD", "BUF", "Khalil Shakir", "YES", nil, 140),
		// Mid WR: 1 market, medium line, lower usage than Shakir
		odds("401", "draftkings", "REC_YDS", "BUF", "Keon Coleman", "OVER", new(45.5), -110),
		// Two QBs with identical usage/breadth, differing primary line
		odds("401", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(265.5), -110),
		odds("401", "draftkings", "PASS_YDS", "MIA", "Tua Tagovailoa", "OVER", new(195.5), -110),
		// Anytime TDs with no usage, differing implied probability
		odds("401", "draftkings", "ANYTIME_TD", "MIA", "De'Von Achane", "YES", nil, -150),
		odds("401", "draftkings", "ANYTIME_TD", "MIA", "Alec Ingold", "YES", nil, 800),
	}
	roster := []db.RosterPlayer{
		{AthleteID: "p-shakir", Team: "BUF", FullName: "Khalil Shakir", Position: "WR"},
		{AthleteID: "p-coleman", Team: "BUF", FullName: "Keon Coleman", Position: "WR"},
		{AthleteID: "p-samuel", Team: "BUF", FullName: "Curtis Samuel", Position: "WR"},
		{AthleteID: "p-allen", Team: "BUF", FullName: "Josh Allen", Position: "QB"},
		{AthleteID: "p-tua", Team: "MIA", FullName: "Tua Tagovailoa", Position: "QB"},
		{AthleteID: "p-achane", Team: "MIA", FullName: "De'Von Achane", Position: "RB"},
		{AthleteID: "p-ingold", Team: "MIA", FullName: "Alec Ingold", Position: "FB"},
	}
	built := board.Build([]db.Game{g}, rows, roster, "", nil, now)
	signals := board.BoardSignals{
		PlayerUsage: map[string]*analyzer.PlayerUsage{
			"p-shakir": {
				Last3SnapAvg:     0.88,
				Last3TargetShare: 0.27,
				Last3WOPR:        0.65,
			},
			"p-coleman": {
				Last3SnapAvg:     0.60,
				Last3TargetShare: 0.14,
				Last3WOPR:        0.35,
			},
		},
	}

	// Narrowed to Receiving, Shakir still keeps his 3-market breadth from the game.
	recDetail := board.Detail(g, built, board.Query{
		Category: board.CategoryReceiving,
		Now:      now,
		Signals:  signals,
	})
	assert.Equal(t, board.SortPopular, recDetail.Sort)
	require.Len(t, recDetail.Players, 3)
	assert.Equal(t, "Khalil Shakir", recDetail.Players[0].Name)
	assert.Equal(t, "Keon Coleman", recDetail.Players[1].Name)
	assert.Equal(t, "Curtis Samuel", recDetail.Players[2].Name)

	// Passing: higher primary line (265.5 > 195.5) breaks the tie.
	passDetail := board.Detail(g, built, board.Query{
		Category: board.CategoryPassing,
		Now:      now,
		Signals:  signals,
	})
	require.Len(t, passDetail.Players, 2)
	assert.Equal(t, "Josh Allen", passDetail.Players[0].Name)
	assert.Equal(t, "Tua Tagovailoa", passDetail.Players[1].Name)

	// Anytime TD: shorter implied probability (-150 > +800) ranks higher.
	tdDetail := board.Detail(g, built, board.Query{
		Category: board.CategoryTDs,
		Now:      now,
		Signals:  signals,
	})
	require.Len(t, tdDetail.Players, 3)
	assert.Equal(t, "Khalil Shakir", tdDetail.Players[0].Name)
	assert.Equal(t, "De'Von Achane", tdDetail.Players[1].Name)
	assert.Equal(t, "Alec Ingold", tdDetail.Players[2].Name)

	// Equal popularity falls back to Grade.Score descending, then alphabetical name.
	tiedRows := []db.Odds{
		odds("401", "draftkings", "REC_YDS", "BUF", "Zay Flowers", "OVER", new(50.5), -110),
		odds("401", "draftkings", "REC_YDS", "BUF", "Alpha Beta", "OVER", new(50.5), -110),
		odds("401", "draftkings", "REC_YDS", "BUF", "Mid Grade", "OVER", new(50.5), -110),
	}
	tiedBuilt := board.Build([]db.Game{g}, tiedRows, nil, "", nil, now)
	for i := range tiedBuilt {
		switch tiedBuilt[i].PlayerName {
		case "Zay Flowers":
			tiedBuilt[i].Report = analyzer.LegReport{Value: analyzer.ValueGrade{Tag: analyzer.PriceTagGood, Score: 92}}
		case "Alpha Beta":
			tiedBuilt[i].Report = analyzer.LegReport{
				Value: analyzer.ValueGrade{Tag: analyzer.PriceTagRipOff, Score: 80},
			}
		case "Mid Grade":
			tiedBuilt[i].Report = analyzer.LegReport{
				Value: analyzer.ValueGrade{Tag: analyzer.PriceTagRipOff, Score: 80},
			}
		}
	}
	tiedDetail := board.Detail(g, tiedBuilt, board.Query{
		Category: board.CategoryReceiving,
		Now:      now,
	})
	require.Len(t, tiedDetail.Players, 3)
	assert.Equal(t, "Zay Flowers", tiedDetail.Players[0].Name, "higher grade breaks popularity ties")
	assert.Equal(t, "Alpha Beta", tiedDetail.Players[1].Name, "alphabetical name breaks remaining ties")
	assert.Equal(t, "Mid Grade", tiedDetail.Players[2].Name)
}

func TestScoreRowsPopulatesReportsAndSkipsOtherOrMissingGames(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	built := board.Build([]db.Game{g}, []db.Odds{
		odds("401", "draftkings", "SPREAD", "BUF", "", "TEAM", new(-3.0), -110),
		odds("401", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110),
	}, nil, "", nil, kickoff.Add(-time.Hour))
	built = append(built,
		board.Row{GameID: "401", Market: "OTHER", Text: "Custom leg"},
		board.Row{GameID: "missing", Market: "ML", Team: "BUF", Side: "TEAM", Odds: -110, Text: "BUF ML"},
	)

	games := map[string]analyzer.Game{
		"401": {
			ID:   "401",
			Home: "BUF",
			Away: "MIA",
			Sharp: map[analyzer.SharpKey]analyzer.SharpQuote{
				{MarketType: "SPREAD", Team: "BUF", Side: "TEAM"}: {
					Line: new(-3.0), FairProb: 0.50, PowerFairProb: 0.50, Source: "Pinnacle", Tier: 1,
				},
				{MarketType: "PASS_YDS", Team: "BUF", PlayerName: "josh allen", Side: "OVER"}: {
					Line: new(245.5), FairProb: 0.50, PowerFairProb: 0.50, Source: "DK + FD no-vig", Tier: 4,
				},
			},
		},
	}

	scored := board.ScoreRows(built, games)
	require.Len(t, scored, len(built))
	for i := range built {
		assert.Empty(t, built[i].Report.Value.Tag, "input rows should not be mutated")
	}

	for _, row := range scored {
		switch row.GameID {
		case "401":
			if row.Market == "OTHER" {
				assert.Empty(t, row.Report.Value.Tag)
				assert.Empty(t, row.Report.Hit.Percent)
			} else {
				assert.NotEmpty(t, row.Report.Value.Tag)
				assert.Positive(t, row.Report.Value.Score)
				assert.NotEmpty(t, row.Report.Hit.Percent, "a priced leg shows a hit chance")
				assert.GreaterOrEqual(t, row.Report.Hit.Band, 1)
			}
		case "missing":
			assert.Empty(t, row.Report.Value.Tag)
			assert.Empty(t, row.Report.Hit.Percent)
		}
	}
}

func TestDetailGroupByCategoryAcrossAllNonEmptyAndNarrowing(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	rows := []db.Odds{
		odds("401", "draftkings", "SPREAD", "BUF", "", "TEAM", new(-3.0), -110),
		odds("401", "draftkings", "TEAM_TOTAL", "BUF", "", "OVER", new(24.5), -110),
		odds("401", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110),
		odds("401", "draftkings", "ANYTIME_TD", "BUF", "James Cook", "YES", nil, 150),
	}
	built := board.Build([]db.Game{g}, rows, nil, "", nil, kickoff.Add(-time.Hour))

	detail := board.Detail(g, built, board.Query{Now: kickoff.Add(-time.Hour)})
	assert.Equal(t, board.GroupByCategory, detail.GroupBy)
	require.Len(t, detail.Sections, 3)

	assert.Equal(t, "lines", detail.Sections[0].Key)
	assert.Equal(t, "Game lines", detail.Sections[0].Label)
	assert.Equal(t, 2, detail.Sections[0].Count)
	assert.Len(t, detail.Sections[0].Lines, 2)
	assert.Empty(t, detail.Sections[0].Players)

	assert.Equal(t, "pass_yds", detail.Sections[1].Key)
	assert.Equal(t, "Passing Yards O/U", detail.Sections[1].Label)
	assert.Equal(t, 1, detail.Sections[1].Count)
	assert.Len(t, detail.Sections[1].Lines, 1)
	assert.Empty(t, detail.Sections[1].Players)

	assert.Equal(t, "anytime_td", detail.Sections[2].Key)
	assert.Equal(t, "Anytime TD", detail.Sections[2].Label)
	assert.Equal(t, 1, detail.Sections[2].Count)
	assert.Len(t, detail.Sections[2].Lines, 1)

	narrow := board.Detail(g, built, board.Query{
		GroupBy:  board.GroupBy("unknown"),
		Category: board.CategoryTeamTotals,
		Now:      kickoff.Add(-time.Hour),
	})
	assert.Equal(t, board.GroupByCategory, narrow.GroupBy)
	require.Len(t, narrow.Sections, 1)
	assert.Equal(t, "lines", narrow.Sections[0].Key)
	assert.Len(t, narrow.Sections[0].Lines, 2)
}

func TestDetailGroupByPlayerMergesPropsAcrossCategoriesWithGameLines(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	roster := []db.RosterPlayer{
		{AthleteID: "1", Team: "BUF", FullName: "Josh Allen", Position: "QB"},
		{AthleteID: "2", Team: "BUF", FullName: "James Cook", Position: "RB"},
	}
	rows := []db.Odds{
		odds("401", "draftkings", "SPREAD", "BUF", "", "TEAM", new(-3.0), -110),
		odds("401", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110),
		odds("401", "draftkings", "PASS_TDS", "BUF", "Josh Allen", "OVER", new(1.5), -125),
		odds("401", "draftkings", "RUSH_YDS", "BUF", "Josh Allen", "OVER", new(32.5), -110),
		odds("401", "draftkings", "ANYTIME_TD", "BUF", "Josh Allen", "YES", nil, 130),
		odds("401", "draftkings", "RUSH_YDS", "BUF", "James Cook", "OVER", new(64.5), -110),
	}
	built := board.Build([]db.Game{g}, rows, roster, "", nil, kickoff.Add(-time.Hour))
	for i := range built {
		switch built[i].PlayerName {
		case "Josh Allen":
			built[i].Report = analyzer.LegReport{Value: analyzer.ValueGrade{Tag: analyzer.PriceTagGood, Score: 91}}
		case "James Cook":
			built[i].Report = analyzer.LegReport{Value: analyzer.ValueGrade{Tag: analyzer.PriceTagRipOff, Score: 70}}
		default:
			built[i].Report = analyzer.LegReport{Value: analyzer.ValueGrade{Tag: analyzer.PriceTagRipOff, Score: 82}}
		}
	}

	detail := board.Detail(g, built, board.Query{
		GroupBy: board.GroupByPlayer,
		Sort:    board.SortGrade,
		Now:     kickoff.Add(-time.Hour),
	})
	assert.Equal(t, board.GroupByPlayer, detail.GroupBy)
	assert.Equal(t, board.SortGrade, detail.Sort)
	require.Len(t, detail.Sections, 2)

	playersSec := detail.Sections[0]
	assert.Equal(t, "players", playersSec.Key)
	assert.Equal(t, "Players", playersSec.Label)
	assert.Equal(t, 5, playersSec.Count)
	require.Len(t, playersSec.Players, 2)
	assert.Equal(t, "Josh Allen", playersSec.Players[0].Name, "higher grade sorts first")
	assert.Len(t, playersSec.Players[0].Lines, 4, "passing, rushing, and anytime TD merge onto one card")
	assert.Equal(t, "James Cook", playersSec.Players[1].Name)

	linesSec := detail.Sections[1]
	assert.Equal(t, "lines", linesSec.Key)
	assert.Equal(t, "Game lines", linesSec.Label)
	assert.Equal(t, 1, linesSec.Count)
	require.Len(t, linesSec.Lines, 1)
	assert.Equal(t, "SPREAD", linesSec.Lines[0].Market)
}

func TestDetailGroupByGradeBucketsIndividualSidesAndSorts(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	rows := []db.Odds{
		odds("401", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110),
		odds("401", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "UNDER", new(245.5), -110),
		odds("401", "draftkings", "RUSH_YDS", "BUF", "James Cook", "OVER", new(64.5), -115),
		odds("401", "draftkings", "ML", "BUF", "", "TEAM", nil, -150),
		odds("401", "draftkings", "TOTAL", "", "", "OVER", new(47.5), -105),
	}
	built := board.Build([]db.Game{g}, rows, nil, "", nil, kickoff.Add(-time.Hour))
	for i := range built {
		switch {
		case built[i].PlayerName == "Josh Allen" && built[i].Side == "OVER":
			built[i].Report = analyzer.LegReport{Value: analyzer.ValueGrade{Tag: analyzer.PriceTagGood, Score: 92}}
		case built[i].PlayerName == "Josh Allen" && built[i].Side == "UNDER":
			built[i].Report = analyzer.LegReport{Value: analyzer.ValueGrade{Tag: analyzer.PriceTagRipOff, Score: 58}}
		case built[i].PlayerName == "James Cook":
			built[i].Report = analyzer.LegReport{Value: analyzer.ValueGrade{Tag: analyzer.PriceTagGood, Score: 95}}
		case built[i].Market == "ML":
			built[i].Report = analyzer.LegReport{Value: analyzer.ValueGrade{Tag: analyzer.PriceTagRipOff, Score: 40}}
		}
	}

	detail := board.Detail(g, built, board.Query{
		GroupBy: board.GroupByGrade,
		Now:     kickoff.Add(-time.Hour),
	})
	assert.Equal(t, board.GroupByGrade, detail.GroupBy)
	require.Len(t, detail.Sections, 3, "empty Fair Price bucket is omitted")

	assert.Equal(t, "price_good", detail.Sections[0].Key)
	assert.Equal(t, "Good Price", detail.Sections[0].Label)
	assert.Equal(t, "Good Price", detail.Sections[0].Badge)
	require.Len(t, detail.Sections[0].Options, 2)
	assert.Equal(t, "James Cook Over 64.5 Rush Yds", detail.Sections[0].Options[0].Text)
	assert.Equal(t, "Josh Allen Over 245.5 Pass Yds", detail.Sections[0].Options[1].Text)

	assert.Equal(t, "price_rip_off", detail.Sections[1].Key)
	assert.Equal(t, "Rip Off", detail.Sections[1].Label)
	assert.Equal(t, "Rip Off", detail.Sections[1].Badge)
	require.Len(t, detail.Sections[1].Options, 2)
	assert.Equal(t, "Josh Allen Under 245.5 Pass Yds", detail.Sections[1].Options[0].Text)
	assert.Equal(t, "BUF ML", detail.Sections[1].Options[1].Text)

	assert.Equal(t, "ungraded", detail.Sections[2].Key)
	assert.Equal(t, "Ungraded", detail.Sections[2].Label)
	assert.Empty(t, detail.Sections[2].Badge)
	require.Len(t, detail.Sections[2].Options, 1)
	assert.Equal(t, "Over 47.5", detail.Sections[2].Options[0].Text)
}

func TestDetailTabsRetainEmptyNarrowedCategory(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	rows := []db.Odds{
		odds("401", "draftkings", "SPREAD", "BUF", "", "TEAM", new(-3.0), -110),
	}
	built := board.Build([]db.Game{g}, rows, nil, "", nil, kickoff.Add(-time.Hour))

	detail := board.Detail(g, built, board.Query{
		Category: board.CategoryPassing,
		Now:      kickoff.Add(-time.Hour),
	})
	assert.Empty(t, detail.Sections)

	var tabCategories []board.Category
	for _, tab := range detail.Tabs {
		tabCategories = append(tabCategories, tab.Category)
	}
	assert.Equal(t, []board.Category{board.CategoryLines, board.CategoryPassing}, tabCategories)
	assert.Equal(t, 1, detail.Tabs[0].Count)
	assert.Equal(t, 0, detail.Tabs[1].Count)
}

func altOdds(
	book, market, player, side string,
	line *float64,
	price int,
) db.Odds {
	row := odds("401", book, market, "BUF", player, side, line, price)
	row.IsAlt = true
	return row
}

func TestBuildDualBookRemainsPrimaryOnlyWithAltsPresent(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	rows := []db.Odds{
		// Alt rows listed first to ensure primary selection never picks an alt row.
		altOdds("draftkings", "PASS_YDS", "Josh Allen", "OVER", new(199.5), -260),
		altOdds("fanduel", "PASS_YDS", "Josh Allen", "OVER", new(199.5), -250),
		odds("401", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110),
		odds("401", "fanduel", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -112),
		odds("401", "draftkings", "ANYTIME_TD", "BUF", "Josh Allen", "YES", nil, 120),
		odds("401", "fanduel", "ANYTIME_TD", "BUF", "Josh Allen", "YES", nil, 125),
		altOdds("draftkings", "ANYTIME_TD", "Josh Allen", "YES", new(1.5), 550),
		altOdds("fanduel", "ANYTIME_TD", "Josh Allen", "YES", new(1.5), 600),
		altOdds("draftkings", "ANYTIME_TD", "James Cook", "YES", new(1.5), 400),
		altOdds("fanduel", "ANYTIME_TD", "James Cook", "YES", new(1.5), 410),
	}

	built := board.BuildDualBook([]db.Game{g}, rows, nil, "", nil, kickoff.Add(-time.Hour))
	require.Len(t, built, 2)
	for _, r := range built {
		assert.False(t, r.IsAlt)
	}
	assert.Equal(t, "Josh Allen Over 245.5 Pass Yds", built[0].Text)
	require.NotNil(t, built[0].Line)
	assert.InDelta(t, 245.5, *built[0].Line, 1e-9)
	assert.Equal(t, "Josh Allen Anytime TD", built[1].Text)

	// Slate prop counts on BuildDualBook remain primary-only.
	slate := board.BuildSlate([]db.Game{g}, built, nil, board.Query{Now: kickoff.Add(-time.Hour)})
	require.Len(t, slate.Cards, 1)
	assert.Equal(t, 2, slate.Cards[0].Props)

	// Grade view on BuildDualBook remains primary-only.
	detail := board.Detail(g, built, board.Query{GroupBy: board.GroupByGrade, Now: kickoff.Add(-time.Hour)})
	var totalOpts int
	for _, sec := range detail.Sections {
		totalOpts += len(sec.Options)
	}
	assert.Equal(t, 2, totalOpts)

	// Highlights, Optimizer, and Explorer on BuildDualBook remain primary-only.
	hl := board.SelectHighlights(built, nil, nil, board.HighlightOptions{})
	for _, leg := range hl.Legs {
		assert.False(t, leg.Row.IsAlt)
	}
	opt := board.OptimizeParlays(built, nil, board.OptimizeOptions{TargetLegs: 2, MaxParlays: 5})
	for _, combo := range opt {
		for _, leg := range combo.Legs {
			assert.False(t, leg.Row.IsAlt)
		}
	}
	exp := board.Explore(built, nil, nil, board.ExploreQuery{})
	for _, item := range exp.Rows {
		assert.False(t, item.Row.IsAlt)
	}
}

func TestBuildDualBookWithAltsExactIntersectionAndDedup(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	rows := []db.Odds{
		// Split primary: DK 245.5, FD 244.5; FD also quotes 245.5 as an alt.
		odds("401", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(245.5), -110),
		odds("401", "fanduel", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(244.5), -115),
		altOdds("fanduel", "PASS_YDS", "Josh Allen", "OVER", new(245.5), -108),
		// Exact-line DK ∩ FD alts (two-sided 199.5, one-sided 274.5).
		altOdds("draftkings", "PASS_YDS", "Josh Allen", "OVER", new(199.5), -260),
		altOdds("fanduel", "PASS_YDS", "Josh Allen", "OVER", new(199.5), -250),
		altOdds("draftkings", "PASS_YDS", "Josh Allen", "UNDER", new(199.5), 200),
		altOdds("fanduel", "PASS_YDS", "Josh Allen", "UNDER", new(199.5), 195),
		altOdds("draftkings", "PASS_YDS", "Josh Allen", "OVER", new(274.5), 140),
		altOdds("fanduel", "PASS_YDS", "Josh Allen", "OVER", new(274.5), 145),
		// Single-book FD-only alt must be dropped.
		altOdds("fanduel", "PASS_YDS", "Josh Allen", "OVER", new(299.5), 240),
		// Non-split primary for RUSH_YDS at 44.5 + duplicate alt at 44.5 must be deduped.
		odds("401", "draftkings", "RUSH_YDS", "BUF", "Josh Allen", "OVER", new(44.5), -110),
		odds("401", "fanduel", "RUSH_YDS", "BUF", "Josh Allen", "OVER", new(44.5), -112),
		altOdds("fanduel", "RUSH_YDS", "Josh Allen", "OVER", new(44.5), -112),
		// Multi-TDs: Anytime TD primary + 2+ TDs + 3+ TDs.
		odds("401", "draftkings", "ANYTIME_TD", "BUF", "Josh Allen", "YES", nil, 120),
		odds("401", "fanduel", "ANYTIME_TD", "BUF", "Josh Allen", "YES", nil, 125),
		altOdds("draftkings", "ANYTIME_TD", "Josh Allen", "YES", new(2.5), 1800),
		altOdds("fanduel", "ANYTIME_TD", "Josh Allen", "YES", new(2.5), 1900),
		altOdds("draftkings", "ANYTIME_TD", "Josh Allen", "YES", new(1.5), 550),
		altOdds("fanduel", "ANYTIME_TD", "Josh Allen", "YES", new(1.5), 600),
		// TEAM_TOTAL alt must be ignored.
		altOdds("draftkings", "TEAM_TOTAL", "", "OVER", new(27.5), 150),
		altOdds("fanduel", "TEAM_TOTAL", "", "OVER", new(27.5), 155),
	}

	built := board.BuildDualBookWithAlts([]db.Game{g}, rows, nil, "", nil, kickoff.Add(-time.Hour))

	var primPass, altPass, altRush, altTD []board.Row
	for _, r := range built {
		switch {
		case r.Market == "PASS_YDS" && !r.IsAlt:
			primPass = append(primPass, r)
		case r.Market == "PASS_YDS" && r.IsAlt:
			altPass = append(altPass, r)
		case r.Market == "RUSH_YDS" && r.IsAlt:
			altRush = append(altRush, r)
		case r.Market == "ANYTIME_TD" && r.IsAlt:
			altTD = append(altTD, r)
		case r.Market == "TEAM_TOTAL":
			assert.False(t, r.IsAlt)
		}
	}

	require.Len(t, primPass, 1)
	assert.True(t, primPass[0].LinesDiffer)

	// 199.5 (Over + Under), 245.5 (Over from split primary + FD alt), 274.5 (Over). 299.5 dropped.
	require.Len(t, altPass, 4)
	for _, r := range altPass {
		assert.False(t, r.LinesDiffer)
		require.NotNil(t, r.DK)
		require.NotNil(t, r.FD)
	}

	// 44.5 non-split primary must not be duplicated as alt.
	assert.Empty(t, altRush)

	require.Len(t, altTD, 2)

	// Verify Pair attaches sorted Alts under each primary LineGroup.
	groups := board.Pair(g, built)
	var passGroup, tdGroup board.LineGroup
	for _, grp := range groups {
		switch grp.Market {
		case "PASS_YDS":
			passGroup = grp
		case "ANYTIME_TD":
			tdGroup = grp
		}
	}
	require.Len(t, passGroup.Options, 1)
	require.Len(t, passGroup.Alts, 3)
	assert.InDelta(t, 199.5, *passGroup.Alts[0].Line, 1e-9)
	require.Len(t, passGroup.Alts[0].Options, 2)
	assert.Equal(t, "OVER", passGroup.Alts[0].Options[0].Side)
	assert.Equal(t, "UNDER", passGroup.Alts[0].Options[1].Side)
	assert.InDelta(t, 245.5, *passGroup.Alts[1].Line, 1e-9)
	assert.InDelta(t, 274.5, *passGroup.Alts[2].Line, 1e-9)

	require.Len(t, tdGroup.Options, 1)
	assert.Equal(t, "Josh Allen Anytime TD", tdGroup.Options[0].Text)
	require.Len(t, tdGroup.Alts, 2)
	assert.InDelta(t, 1.5, *tdGroup.Alts[0].Line, 1e-9)
	assert.Equal(t, "Josh Allen 2+ TDs", tdGroup.Alts[0].Options[0].Text)
	assert.InDelta(t, 2.5, *tdGroup.Alts[1].Line, 1e-9)
	assert.Equal(t, "Josh Allen 3+ TDs", tdGroup.Alts[1].Options[0].Text)
}

func TestPairAltOnlyPlayerCreatesParentGroupAndScoresSignals(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	rows := []db.Odds{
		altOdds("draftkings", "ANYTIME_TD", "James Cook", "YES", new(1.5), 400),
		altOdds("fanduel", "ANYTIME_TD", "James Cook", "YES", new(1.5), 410),
	}

	built := board.BuildDualBookWithAlts([]db.Game{g}, rows, nil, "", nil, kickoff.Add(-time.Hour))
	require.Len(t, built, 1)
	assert.True(t, built[0].IsAlt)

	// ScoreRows grades alt rows using exact line and price.
	gamesMap := map[string]analyzer.Game{
		"401": {ID: "401", Home: "KC", Away: "BUF"},
	}
	scored := board.ScoreRows(built, gamesMap)
	require.Len(t, scored, 1)
	assert.NotEmpty(t, scored[0].Report.Value.Tag)

	// ApplySignals attaches combo warnings to alt rows.
	signaled := board.ApplySignals(g, scored, board.BoardSignals{
		SlipLegs: []analyzer.Leg{
			{
				ID:         99,
				GameID:     "401",
				Market:     "ANYTIME_TD",
				Team:       "BUF",
				PlayerName: "James Cook",
				Side:       "YES",
			},
		},
	})
	require.Len(t, signaled, 1)
	assert.NotEmpty(t, signaled[0].ComboWarning)

	// Pair creates a synthetic parent LineGroup when only alts exist.
	groups := board.Pair(g, signaled)
	require.Len(t, groups, 1)
	assert.Empty(t, groups[0].Options)
	require.Len(t, groups[0].Alts, 1)
	assert.Equal(t, "James Cook 2+ TDs", groups[0].Alts[0].Options[0].Text)
	assert.NotEmpty(t, groups[0].Alts[0].Options[0].ComboWarning)
}

func TestOverlayMineAndMatchesLegPrimaryVsAlt(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	altOdds := func(book, market, player, side string, line *float64, price int) db.Odds {
		o := odds("401", book, market, "BUF", player, side, line, price)
		o.IsAlt = true
		return o
	}

	raw := []db.Odds{
		// Primary PASS_YDS at 255.5
		odds("401", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(255.5), -110),
		odds("401", "fanduel", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(255.5), -112),
		odds("401", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "UNDER", new(255.5), -110),
		odds("401", "fanduel", "PASS_YDS", "BUF", "Josh Allen", "UNDER", new(255.5), -108),
		// Alt PASS_YDS at 199.5 and 249.5
		altOdds("draftkings", "PASS_YDS", "Josh Allen", "OVER", new(199.5), -350),
		altOdds("fanduel", "PASS_YDS", "Josh Allen", "OVER", new(199.5), -360),
		altOdds("draftkings", "PASS_YDS", "Josh Allen", "OVER", new(249.5), -130),
		altOdds("fanduel", "PASS_YDS", "Josh Allen", "OVER", new(249.5), -135),
		// Primary ANYTIME_TD and 2+ TDs
		odds("401", "draftkings", "ANYTIME_TD", "BUF", "Josh Allen", "YES", nil, 110),
		odds("401", "fanduel", "ANYTIME_TD", "BUF", "Josh Allen", "YES", nil, 115),
		altOdds("draftkings", "ANYTIME_TD", "Josh Allen", "YES", new(1.5), 600),
		altOdds("fanduel", "ANYTIME_TD", "Josh Allen", "YES", new(1.5), 620),
	}

	mine := []db.Leg{
		// Primary leg that drifted from 249.5 -> must bind to primary 255.5, NOT alt 249.5.
		{
			ID:         10,
			GameID:     new("401"),
			MarketType: "PASS_YDS",
			Team:       new("BUF"),
			PlayerName: new("Josh Allen"),
			Side:       new("OVER"),
			Line:       new(249.5),
			Odds:       -110,
			IsAlt:      false,
		},
		// Alt leg at 199.5 -> must bind strictly to alt 199.5.
		{
			ID:         20,
			GameID:     new("401"),
			MarketType: "PASS_YDS",
			Team:       new("BUF"),
			PlayerName: new("Josh Allen"),
			Side:       new("OVER"),
			Line:       new(199.5),
			Odds:       -360,
			IsAlt:      true,
		},
		// Alt leg at missing line 174.5 -> must not bind to anything.
		{
			ID:         30,
			GameID:     new("401"),
			MarketType: "PASS_YDS",
			Team:       new("BUF"),
			PlayerName: new("Josh Allen"),
			Side:       new("OVER"),
			Line:       new(174.5),
			Odds:       -600,
			IsAlt:      true,
		},
		// Alt 2+ TDs leg -> must bind to 2+ TDs, NOT primary Anytime TD.
		{
			ID:         40,
			GameID:     new("401"),
			MarketType: "ANYTIME_TD",
			Team:       new("BUF"),
			PlayerName: new("Josh Allen"),
			Side:       new("YES"),
			Line:       new(1.5),
			Odds:       620,
			IsAlt:      true,
		},
	}

	built := board.BuildDualBookWithAlts([]db.Game{g}, raw, nil, "fanduel", mine, kickoff.Add(-time.Hour))
	groups := board.Pair(g, built)
	require.Len(t, groups, 2)

	var passGroup, tdGroup board.LineGroup
	for _, grp := range groups {
		switch grp.Market {
		case "PASS_YDS":
			passGroup = grp
		case "ANYTIME_TD":
			tdGroup = grp
		}
	}

	// PASS_YDS: primary Over 255.5 picked by leg 10 with drift; alt 199.5 picked by leg 20; alt 249.5 unpicked.
	require.Len(t, passGroup.Options, 2)
	assert.Equal(t, int64(10), passGroup.Options[0].Picked)
	assert.True(t, passGroup.Options[0].Drifted)
	require.Len(t, passGroup.Alts, 2)
	assert.Equal(t, int64(20), passGroup.Alts[0].Options[0].Picked)
	assert.Equal(t, int64(0), passGroup.Alts[1].Options[0].Picked)
	require.NotNil(t, passGroup.PickedAlt)
	assert.Equal(t, int64(20), passGroup.PickedAlt.Picked)
	assert.InDelta(t, 199.5, *passGroup.PickedAlt.Line, 1e-9)

	// ANYTIME_TD: primary Anytime TD unpicked; alt 2+ TDs picked by leg 40.
	require.Len(t, tdGroup.Options, 1)
	assert.Equal(t, int64(0), tdGroup.Options[0].Picked)
	require.Len(t, tdGroup.Alts, 1)
	assert.Equal(t, int64(40), tdGroup.Alts[0].Options[0].Picked)
	require.NotNil(t, tdGroup.PickedAlt)
	assert.Equal(t, int64(40), tdGroup.PickedAlt.Picked)

	// Primary-only BuildDualBook never binds alt legs onto primary rows.
	primaryOnly := board.BuildDualBook([]db.Game{g}, raw, nil, "fanduel", mine, kickoff.Add(-time.Hour))
	for _, r := range primaryOnly {
		if r.Market == "ANYTIME_TD" {
			assert.Equal(t, int64(0), r.Picked)
		}
	}
}

func TestLineGroupForLegAndHoldsLegWithAlts(t *testing.T) {
	t.Parallel()

	kickoff := at(t, 8, 13, 0)
	g := game("401", kickoff)
	altOdds := func(book, market, player, side string, line *float64, price int) db.Odds {
		o := odds("401", book, market, "BUF", player, side, line, price)
		o.IsAlt = true
		return o
	}

	raw := []db.Odds{
		odds("401", "draftkings", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(255.5), -110),
		odds("401", "fanduel", "PASS_YDS", "BUF", "Josh Allen", "OVER", new(255.5), -110),
		altOdds("draftkings", "PASS_YDS", "Josh Allen", "OVER", new(199.5), -350),
		altOdds("fanduel", "PASS_YDS", "Josh Allen", "OVER", new(199.5), -360),
		altOdds("draftkings", "PASS_YDS", "Josh Allen", "OVER", new(249.5), -130),
		altOdds("fanduel", "PASS_YDS", "Josh Allen", "OVER", new(249.5), -135),
	}

	pickedAlt := db.Leg{
		ID:         77,
		GameID:     new("401"),
		MarketType: "PASS_YDS",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(199.5),
		Odds:       -360,
		IsAlt:      true,
	}
	rows := board.BuildDualBookWithAlts([]db.Game{g}, raw, nil, "fanduel", []db.Leg{pickedAlt}, kickoff.Add(-time.Hour))

	group, ok := board.LineGroupForLeg(g, rows, pickedAlt, board.BoardSignals{})
	require.True(t, ok)
	assert.Equal(t, "PASS_YDS", group.Market)
	require.Len(t, group.Options, 1)
	require.Len(t, group.Alts, 2)
	require.NotNil(t, group.PickedAlt)
	assert.Equal(t, int64(77), group.PickedAlt.Picked)
	assert.True(t, group.HoldsLeg(pickedAlt))

	// Just-deleted alt leg (not in mine) still locates the parent group via exact line match.
	deletedAlt := db.Leg{
		ID:         88,
		GameID:     new("401"),
		MarketType: "PASS_YDS",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(249.5),
		Odds:       -135,
		IsAlt:      true,
	}
	group, ok = board.LineGroupForLeg(g, rows, deletedAlt, board.BoardSignals{})
	require.True(t, ok)
	assert.True(t, group.HoldsLeg(deletedAlt))

	// Missing alt line does not match primary or other alt rungs.
	missingAlt := db.Leg{
		ID:         99,
		GameID:     new("401"),
		MarketType: "PASS_YDS",
		Team:       new("BUF"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(174.5),
		IsAlt:      true,
	}
	_, ok = board.LineGroupForLeg(g, rows, missingAlt, board.BoardSignals{})
	assert.False(t, ok)
	assert.False(t, group.HoldsLeg(missingAlt))
}

func BenchmarkBuildDualBookWithAltsProdScale(b *testing.B) {
	kickoff := time.Date(2026, 10, 18, 13, 0, 0, 0, time.UTC)
	now := kickoff.Add(-2 * time.Hour)

	const numGames = 14
	const playersPerGame = 12
	const altRungs = 6

	games := make([]db.Game, 0, numGames)
	rawOdds := make([]db.Odds, 0, numGames*playersPerGame*4*(1+altRungs)*2)
	roster := make([]db.RosterPlayer, 0, numGames*playersPerGame)

	for g := range numGames {
		gid := fmt.Sprintf("g-%d", g)
		away := fmt.Sprintf("A%02d", g)
		home := fmt.Sprintf("H%02d", g)
		games = append(games, db.Game{
			ID:       gid,
			AwayTeam: away,
			HomeTeam: home,
			Kickoff:  kickoff,
			Status:   db.GameScheduled,
		})
		for p := range playersPerGame {
			team := away
			if p%2 == 1 {
				team = home
			}
			player := fmt.Sprintf("Player %d-%d", g, p)
			roster = append(roster, db.RosterPlayer{
				AthleteID: fmt.Sprintf("id-%d-%d", g, p),
				Team:      team,
				FullName:  player,
				NormName:  db.NormalizePlayerName(player),
				Position:  "WR",
			})
			for _, book := range []string{"draftkings", "fanduel"} {
				// Primary REC_YDS and ANYTIME_TD
				rawOdds = append(rawOdds,
					odds(gid, book, "REC_YDS", team, player, "OVER", new(65.5), -110),
					odds(gid, book, "REC_YDS", team, player, "UNDER", new(65.5), -110),
					odds(gid, book, "ANYTIME_TD", team, player, "YES", nil, 150),
				)
				for r := range altRungs {
					line := 25.5 + float64(r*15)
					o := odds(gid, book, "REC_YDS", team, player, "OVER", new(line), -120-r*30)
					o.IsAlt = true
					rawOdds = append(rawOdds, o)
				}
				for _, tdLine := range []float64{1.5, 2.5} {
					o := odds(gid, book, "ANYTIME_TD", team, player, "YES", new(tdLine), 500)
					o.IsAlt = true
					rawOdds = append(rawOdds, o)
				}
			}
		}
	}

	b.ResetTimer()
	for range b.N {
		rows := board.BuildDualBookWithAlts(games, rawOdds, roster, "fanduel", nil, now)
		if len(rows) == 0 {
			b.Fatal("expected rows")
		}
		_ = board.Pair(games[0], rows)
	}
}

func TestExpandedMarketsCategoriesHeadingsAndDefense(t *testing.T) {
	t.Parallel()

	g := game("401", at(t, 8, 13, 0))
	games := []db.Game{g}
	now := at(t, 7, 12, 0)
	roster := []db.RosterPlayer{
		{AthleteID: "def-1", Team: "BUF", FullName: "Greg Rousseau", NormName: "greg rousseau", Position: "DE"},
	}

	cases := []struct {
		market  string
		player  string
		line    float64
		wantCat board.Category
		wantHdg string
	}{
		{"PASS_COMP", "Josh Allen", 21.5, board.CategoryPassing, "Pass Completions O/U"},
		{"PASS_ATT", "Josh Allen", 33.5, board.CategoryPassing, "Passing Attempts O/U"},
		{"PASS_INT", "Josh Allen", 0.5, board.CategoryPassing, "Interceptions O/U"},
		{"PASS_RUSH_YDS", "Josh Allen", 279.5, board.CategoryPassing, "Pass + Rush Yards O/U"},
		{"LONGEST_RUSH", "James Cook", 15.5, board.CategoryRushing, "Longest Rush O/U"},
		{"RUSH_TDS", "James Cook", 0.5, board.CategoryRushing, "Rushing TDs O/U"},
		{"TARGETS", "Khalil Shakir", 6.5, board.CategoryReceiving, "Targets O/U"},
		{"LONGEST_REC", "Khalil Shakir", 21.5, board.CategoryReceiving, "Longest Reception O/U"},
		{"REC_TDS", "Khalil Shakir", 0.5, board.CategoryReceiving, "Receiving TDs O/U"},
		{"FG_MADE", "Tyler Bass", 1.5, board.CategoryKicking, "Field Goals Made O/U"},
		{"XP_MADE", "Tyler Bass", 2.5, board.CategoryKicking, "Extra Points Made O/U"},
		{"SACKS", "Greg Rousseau", 0.5, board.CategoryDefense, "Sacks O/U"},
		{"SOLO_TACKLES", "Greg Rousseau", 3.5, board.CategoryDefense, "Solo Tackles O/U"},
		{"TACKLES_ASSISTS", "Greg Rousseau", 5.5, board.CategoryDefense, "Tackles + Assists O/U"},
	}

	var rawOdds []db.Odds
	for _, tc := range cases {
		rawOdds = append(rawOdds,
			odds("401", "draftkings", tc.market, "BUF", tc.player, "OVER", new(tc.line), -110),
			odds("401", "fanduel", tc.market, "BUF", tc.player, "OVER", new(tc.line), -110),
		)
	}

	rows := board.BuildDualBook(games, rawOdds, roster, "fanduel", nil, now)
	require.Len(t, rows, len(cases))

	catByMarket := make(map[string]board.Category, len(rows))
	for _, r := range rows {
		catByMarket[r.Market] = r.Category
	}
	for _, tc := range cases {
		assert.Equal(t, tc.wantCat, catByMarket[tc.market], "market %s category", tc.market)
	}

	assert.Equal(t, "Defense", board.CategoryDefense.Label())
	assert.Contains(t, board.Categories, board.CategoryDefense)

	detail := board.Detail(g, rows, board.Query{Now: now, Category: board.CategoryDefense})
	require.Len(t, detail.Sections, 3)
	assert.Equal(t, []string{"SACKS", "SOLO_TACKLES", "TACKLES_ASSISTS"},
		[]string{detail.Sections[0].Market, detail.Sections[1].Market, detail.Sections[2].Market})
	assert.Equal(t, []string{"Sacks O/U", "Solo Tackles O/U", "Tackles + Assists O/U"},
		[]string{detail.Sections[0].Label, detail.Sections[1].Label, detail.Sections[2].Label})

	allDetail := board.Detail(g, rows, board.Query{Now: now})
	headings := make(map[string]string, len(allDetail.Sections))
	for _, sec := range allDetail.Sections {
		headings[sec.Market] = sec.Label
	}
	for _, tc := range cases {
		assert.Equal(t, tc.wantHdg, headings[tc.market], "market %s heading", tc.market)
	}

	playerView := board.BuildPlayerLines(board.PlayerLinesInput{
		PlayerID: "def-1",
		Games:    games,
		Rows:     rows,
		Roster:   roster,
		Now:      now,
	})
	require.False(t, playerView.NoProps)
	require.Len(t, playerView.Sections, 1)
	assert.Equal(t, board.CategoryDefense, playerView.Sections[0].Category)
	assert.Equal(t, "Defense", playerView.Sections[0].Label)
	assert.Len(t, playerView.Sections[0].Lines, 3)
}
