package web

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
)

func TestInkOnColorPicksAReadableInk(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "#ffffff", inkOnColor("#00338d"), "a dark team color takes white ink")
	assert.Equal(t, "#111827", inkOnColor("#ffb612"), "a light team color takes dark ink")
	assert.Empty(t, inkOnColor(""), "no color means no ink override")
	assert.Empty(t, inkOnColor("#12345"), "a malformed color means no ink override")
	assert.Empty(t, inkOnColor("red"), "a named color is not accepted")
}

func TestPlayerLegVisualCarriesPortraitJerseyAndTeamColor(t *testing.T) {
	t.Parallel()

	game := board.GameCard{
		Away:      "NO",
		Home:      "ARI",
		AwayLogo:  "https://a.espncdn.com/no.png",
		HomeLogo:  "https://a.espncdn.com/ari.png",
		AwayColor: "#101820",
		HomeColor: "#97233f",
	}
	visual := PlayerLegVisual("Spencer Rattler", "https://a.espncdn.com/rattler.png", "2", "NO", game)
	assert.True(t, visual.Show)
	assert.Equal(t, "https://a.espncdn.com/rattler.png", visual.HeadshotURL)
	assert.Equal(t, "2", visual.Jersey)
	assert.Equal(t, "NO", visual.Team)
	assert.Equal(t, "https://a.espncdn.com/no.png", visual.TeamLogo)
	assert.Equal(t, "#101820", visual.TeamColor)
	assert.Equal(t, "#ffffff", visual.TeamInk)
}

func TestPlayerLegVisualFallsBackToInitialsWithoutAPortrait(t *testing.T) {
	t.Parallel()

	visual := PlayerLegVisual("Spencer Rattler", "", "", "NO", board.GameCard{})
	assert.True(t, visual.Show)
	assert.Equal(t, "SR", visual.Initials)
	assert.Empty(t, visual.TeamColor)
}

func TestLegVisualShowsNothingWithoutAnIdentity(t *testing.T) {
	t.Parallel()

	assert.False(t, PlayerLegVisual("", "", "", "", board.GameCard{}).Show)
	assert.False(t, TeamLegVisual("", board.GameCard{}).Show)
	assert.False(t, MatchupLegVisual(board.GameCard{}).Show)
}

func TestTeamAndMatchupLegVisuals(t *testing.T) {
	t.Parallel()

	game := board.GameCard{
		Away:      "NO",
		Home:      "ARI",
		AwayLogo:  "https://a.espncdn.com/no.png",
		HomeLogo:  "https://a.espncdn.com/ari.png",
		HomeColor: "#97233f",
	}
	team := TeamLegVisual("ARI", game)
	assert.Equal(t, "https://a.espncdn.com/ari.png", team.TeamLogo)
	assert.Equal(t, "#97233f", team.TeamColor)

	matchup := MatchupLegVisual(game)
	assert.Equal(t, "https://a.espncdn.com/no.png", matchup.AwayLogo)
	assert.Equal(t, "https://a.espncdn.com/ari.png", matchup.HomeLogo)
	assert.Empty(t, matchup.TeamColor)
}

func TestGameVisualCardReadsStoredIdentity(t *testing.T) {
	t.Parallel()

	card := gameVisualCard(db.Game{
		ID:         "g1",
		AwayTeam:   "NO",
		HomeTeam:   "ARI",
		AwayLogo:   new("https://a.espncdn.com/no.png"),
		HomeLogo:   new("https://a.espncdn.com/ari.png"),
		AwayColor:  new("#101820"),
		HomeColor:  new("#97233f"),
		AwayESPNID: "18",
	})
	assert.Equal(t, "NO", card.Away)
	assert.Equal(t, "https://a.espncdn.com/ari.png", card.HomeLogo)
	assert.Equal(t, "#101820", card.AwayColor)
}

func TestCellTextDropsTheTeamTheLogoCarries(t *testing.T) {
	t.Parallel()

	line := 7.5
	negative := -3.5
	cases := []struct {
		name string
		row  board.Row
		want string
	}{
		{"spread", board.Row{Market: "SPREAD", Team: "ARI", Line: &line, Text: "ARI +7.5"}, "+7.5"},
		{"favorite spread", board.Row{Market: "SPREAD", Team: "NO", Line: &negative, Text: "NO -3.5"}, "-3.5"},
		{"moneyline", board.Row{Market: "ML", Team: "ARI", Text: "ARI ML"}, "ML"},
		{
			"prop keeps its text",
			board.Row{Market: "PASS_YDS", PlayerName: "Josh Allen", Text: "Josh Allen Over 245.5"},
			"Josh Allen Over 245.5",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, cellText(tc.row))
		})
	}
}

func TestTrayLegVisualUsesTheBoardRowAndGame(t *testing.T) {
	t.Parallel()

	game := db.Game{
		ID:        "g1",
		AwayTeam:  "NO",
		HomeTeam:  "ARI",
		AwayLogo:  new("https://a.espncdn.com/no.png"),
		AwayColor: new("#101820"),
	}
	leg := db.Leg{
		GameID:     new("g1"),
		PlayerName: new("Spencer Rattler"),
		Team:       new("NO"),
	}
	row := board.Row{HeadshotURL: "https://a.espncdn.com/rattler.png", Jersey: "2"}

	visual := trayLegVisual(leg, &row, game, true)
	assert.Equal(t, "https://a.espncdn.com/rattler.png", visual.HeadshotURL)
	assert.Equal(t, "2", visual.Jersey)
	assert.Equal(t, "#101820", visual.TeamColor)

	teamLeg := db.Leg{GameID: new("g1"), Team: new("NO")}
	team := trayLegVisual(teamLeg, nil, game, true)
	assert.Equal(t, "https://a.espncdn.com/no.png", team.TeamLogo)

	totalLeg := db.Leg{GameID: new("g1")}
	total := trayLegVisual(totalLeg, nil, game, true)
	assert.Equal(t, "https://a.espncdn.com/no.png", total.AwayLogo)
}

func TestSignalRowVisual(t *testing.T) {
	t.Parallel()

	games := map[string]db.Game{"g1": {
		ID:       "g1",
		AwayTeam: "NO",
		HomeTeam: "ARI",
		HomeLogo: new("https://a.espncdn.com/ari.png"),
	}}
	player := signalRowVisual(board.Row{
		GameID:      "g1",
		PlayerName:  "Spencer Rattler",
		Team:        "ARI",
		HeadshotURL: "https://a.espncdn.com/rattler.png",
		Jersey:      "2",
	}, games)
	assert.Equal(t, "https://a.espncdn.com/rattler.png", player.HeadshotURL)
	assert.Equal(t, "https://a.espncdn.com/ari.png", player.TeamLogo)

	total := signalRowVisual(board.Row{GameID: "g1", Market: "TOTAL"}, games)
	assert.Equal(t, "https://a.espncdn.com/ari.png", total.HomeLogo)
}
