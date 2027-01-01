package web

import (
	"math"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
)

// LegVisual is the small identity picture a leg row carries: a player's
// portrait in a ring of their team's color with the jersey number, or the team
// logo(s) for a game line. Every field is optional, and Show is false when
// there is nothing to draw.
type LegVisual struct {
	Show bool
	// Compact drops the jersey badge and shrinks the picture for a finding
	// row's overlapping leg stack.
	Compact bool
	// Player picture.
	HeadshotURL string
	Initials    string
	Jersey      string
	// The player's team, or the team a game line belongs to.
	Team      string
	TeamLogo  string
	TeamColor string
	TeamInk   string
	// The whole matchup, for a selection with no team of its own.
	AwayTeam string
	HomeTeam string
	AwayLogo string
	HomeLogo string
}

// trayLegVisual resolves the identity picture for one of the viewer's legs
// from the board row it came from and the game it belongs to.
func trayLegVisual(leg db.Leg, row *board.Row, game db.Game, hasGame bool) LegVisual {
	gameCard := board.GameCard{}
	if hasGame {
		gameCard = gameVisualCard(game)
	}
	name := db.StringValue(leg.PlayerName)
	team := db.StringValue(leg.Team)
	headshot, jersey := "", ""
	if row != nil {
		headshot = row.HeadshotURL
		jersey = row.Jersey
		if name == "" {
			name = row.PlayerName
		}
		if team == "" {
			team = row.Team
		}
	}
	switch {
	case name != "" || headshot != "":
		return PlayerLegVisual(name, headshot, jersey, team, gameCard)
	case team != "":
		return TeamLegVisual(team, gameCard)
	default:
		return MatchupLegVisual(gameCard)
	}
}

// legVisualsFor resolves the identity picture for every leg a finding or
// callout can name, using the slip's preloaded media.
func legVisualsFor(legs []db.Leg, media legMediaIndex) map[int64]LegVisual {
	out := make(map[int64]LegVisual, len(legs))
	for _, leg := range legs {
		out[leg.ID] = lintLegVisual(leg, media)
	}
	return out
}

func lintLegVisual(leg db.Leg, media legMediaIndex) LegVisual {
	if leg.PlayerID == nil || *leg.PlayerID == "" {
		if name := db.StringValue(leg.PlayerName); name != "" {
			game, hasGame := db.Game{}, false
			if leg.GameID != nil && *leg.GameID != "" {
				game, hasGame = media.games[*leg.GameID]
			}
			return trayLegVisual(leg, nil, game, hasGame)
		}
	}
	var view LegView
	applyLegMedia(&view, leg, media)
	return view.Visual
}

// signalRowVisual resolves the identity picture for one Signals row.
func signalRowVisual(row board.Row, games map[string]db.Game) LegVisual {
	gameCard := board.GameCard{}
	if game, ok := games[row.GameID]; ok {
		gameCard = gameVisualCard(game)
	}
	return rowVisual(row, gameCard)
}

// rowVisual resolves the identity picture for one board row from its game.
func rowVisual(row board.Row, gameCard board.GameCard) LegVisual {
	switch {
	case row.PlayerName != "":
		return PlayerLegVisual(row.PlayerName, row.HeadshotURL, row.Jersey, row.Team, gameCard)
	case row.Team != "":
		return TeamLegVisual(row.Team, gameCard)
	default:
		return MatchupLegVisual(gameCard)
	}
}

// featuredLegVisual resolves the identity picture for a featured leg that
// carries no board row, such as a Finish-my-slip suggestion.
func featuredLegVisual(name, headshotURL, jersey, team string, gameCard board.GameCard) LegVisual {
	switch {
	case name != "" || headshotURL != "":
		return PlayerLegVisual(name, headshotURL, jersey, team, gameCard)
	case team != "":
		return TeamLegVisual(team, gameCard)
	default:
		return MatchupLegVisual(gameCard)
	}
}

// gameCardsByID keys the identity fields of a week's games for leg visuals.
func gameCardsByID(games []db.Game) map[string]board.GameCard {
	cards := make(map[string]board.GameCard, len(games))
	for _, game := range games {
		cards[game.ID] = gameVisualCard(game)
	}
	return cards
}

// cellText is a pick cell's label without its team, because the cell's logo
// carries the team: "+7.5" for a spread and "ML" for a moneyline. Every other
// selection keeps its full text.
func cellText(row board.Row) string {
	switch row.Market {
	case "SPREAD":
		if row.Line == nil {
			return row.Team
		}
		return formatSignedSpread(*row.Line)
	case "ML":
		return "ML"
	default:
		return row.Text
	}
}

// attachLineGroupVisuals fills the identity pictures one line group's rows
// need from the game they belong to: the logo beside a team total or total
// label, and the team logo inside each cell that prices a team.
func attachLineGroupVisuals(view *PickLineGroupView, group board.LineGroup, game board.GameCard) {
	switch group.Market {
	case "TOTAL":
		view.Visual = MatchupLegVisual(game)
	case "TEAM_TOTAL":
		view.Visual = TeamLegVisual(group.Team, game)
	}
	for i := range view.Options {
		attachOptionVisual(&view.Options[i], game)
	}
	if view.PickedAlt != nil {
		attachOptionVisual(view.PickedAlt, game)
	}
	for i := range view.Alts {
		for j := range view.Alts[i].Options {
			attachOptionVisual(&view.Alts[i].Options[j], game)
		}
	}
}

// attachOptionVisual gives one pick cell the logo of the team it prices.
func attachOptionVisual(option *PickRowView, game board.GameCard) {
	if option.Team == "" {
		return
	}
	option.TeamLogo = teamLogoForGame(option.Team, game)
}

// gameVisualCard carries the team identity a leg row needs from a stored game.
func gameVisualCard(game db.Game) board.GameCard {
	return board.GameCard{
		ID:        game.ID,
		Away:      game.AwayTeam,
		Home:      game.HomeTeam,
		AwayLogo:  db.StringValue(game.AwayLogo),
		HomeLogo:  db.StringValue(game.HomeLogo),
		AwayColor: db.StringValue(game.AwayColor),
		HomeColor: db.StringValue(game.HomeColor),
	}
}

// PlayerLegVisual builds the picture for a player prop row: the portrait in a
// ring of the player's team color, with the jersey number on it. A player
// with no portrait falls back to initials, and one with no picture and no team
// logo shows nothing.
func PlayerLegVisual(name, headshotURL, jersey, team string, game board.GameCard) LegVisual {
	visual := LegVisual{
		HeadshotURL: headshotURL,
		Initials:    Initials(name),
		Jersey:      jersey,
		Team:        team,
		TeamLogo:    teamLogoForGame(team, game),
		TeamColor:   teamColorForGame(team, game),
	}
	visual.TeamInk = inkOnColor(visual.TeamColor)
	visual.Show = visual.HeadshotURL != "" || visual.Initials != "" || visual.TeamLogo != ""
	return visual
}

// TeamLegVisual builds the picture for one team's game line, such as a spread,
// a moneyline, or a team total.
func TeamLegVisual(team string, game board.GameCard) LegVisual {
	visual := LegVisual{
		Team:      team,
		TeamLogo:  teamLogoForGame(team, game),
		TeamColor: teamColorForGame(team, game),
	}
	visual.TeamInk = inkOnColor(visual.TeamColor)
	visual.Show = visual.TeamLogo != "" || team != ""
	return visual
}

// MatchupLegVisual builds the picture for a game-wide selection with no team of
// its own, such as a total.
func MatchupLegVisual(game board.GameCard) LegVisual {
	visual := LegVisual{
		AwayTeam: game.Away,
		HomeTeam: game.Home,
		AwayLogo: game.AwayLogo,
		HomeLogo: game.HomeLogo,
	}
	visual.Show = visual.AwayLogo != "" || visual.HomeLogo != ""
	return visual
}

// teamColorForGame resolves a team's primary color from the game's away/home
// team. It returns "" when the team is not in the game or stored no color.
func teamColorForGame(team string, game board.GameCard) string {
	switch {
	case team == "":
		return ""
	case strings.EqualFold(team, game.Away):
		return game.AwayColor
	case strings.EqualFold(team, game.Home):
		return game.HomeColor
	default:
		return ""
	}
}

// inkOnColor picks a readable ink for text sitting on a team color: near-black
// on a light color and white on a dark one. It returns "" without a color.
func inkOnColor(color string) string {
	r, g, b, ok := parseHexColor(color)
	if !ok {
		return ""
	}
	luminance := 0.2126*linearChannel(r) + 0.7152*linearChannel(g) + 0.0722*linearChannel(b)
	if luminance > 0.179 {
		return "#111827"
	}
	return "#ffffff"
}

// parseHexColor reads a #rrggbb color into 0..255 channels.
func parseHexColor(color string) (int, int, int, bool) {
	raw := strings.TrimPrefix(strings.TrimSpace(color), "#")
	if len(raw) != 6 {
		return 0, 0, 0, false
	}
	channels := make([]int, 3)
	for i := range channels {
		value, err := strconv.ParseUint(raw[i*2:i*2+2], 16, 8)
		if err != nil {
			return 0, 0, 0, false
		}
		channels[i] = int(value)
	}
	return channels[0], channels[1], channels[2], true
}

// linearChannel converts one 0..255 sRGB channel to linear light.
func linearChannel(channel int) float64 {
	c := float64(channel) / 255
	if c <= 0.03928 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}
