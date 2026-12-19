package board

import (
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
)

var playerCategories = []Category{
	CategoryPassing,
	CategoryRushing,
	CategoryReceiving,
	CategoryTDs,
	CategoryKicking,
	CategoryDefense,
}

// PlayerLinesInput configures a canonical player's lines page assembly
// against cached week data.
type PlayerLinesInput struct {
	PlayerID string
	Games    []db.Game
	Rows     []Row
	Roster   []db.RosterPlayer
	Signals  BoardSignals
	Now      time.Time
}

// PlayerLineSection groups one player's paired lines under a single offensive
// market category.
type PlayerLineSection struct {
	Category Category
	Label    string
	Lines    []LineGroup
}

// PlayerLinesView is the pure board projection for one player's lines page.
type PlayerLinesView struct {
	PlayerID     string
	Name         string
	Position     string
	Team         string
	TeamLogo     string
	HeadshotURL  string
	Initials     string
	Game         db.Game
	HasGame      bool
	Matchup      string
	AwayLogo     string
	HomeLogo     string
	Kickoff      time.Time
	LineCount    int
	Sections     []PlayerLineSection
	NotFound     bool
	GameStarted  bool
	GameUnloaded bool
	NoProps      bool
}

// BuildPlayerLines groups a canonical player's upcoming dual-book prop rows
// into paired LineGroup sections by offensive market category.
func BuildPlayerLines(input PlayerLinesInput) PlayerLinesView {
	playerID := strings.TrimSpace(input.PlayerID)
	if playerID == "" {
		return PlayerLinesView{NotFound: true}
	}

	player, ok := findRosterPlayer(input.Roster, playerID)
	if !ok {
		return PlayerLinesView{
			PlayerID: playerID,
			NotFound: true,
		}
	}

	view := PlayerLinesView{
		PlayerID:    player.AthleteID,
		Name:        player.FullName,
		Position:    strings.ToUpper(strings.TrimSpace(player.Position)),
		Team:        player.Team,
		HeadshotURL: player.HeadshotURL,
		Initials:    playerInitials(player.FullName),
	}

	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}

	game, ok := findPlayerGame(input.Games, player.Team, now)
	if !ok {
		view.NotFound = true
		return view
	}

	view.Game = game
	view.HasGame = true
	view.TeamLogo = teamLogoForGame(game, player.Team)
	view.Matchup = game.AwayTeam + " @ " + game.HomeTeam
	view.AwayLogo = db.StringValue(game.AwayLogo)
	view.HomeLogo = db.StringValue(game.HomeLogo)
	view.Kickoff = game.Kickoff

	if game.Kickoff.Before(now) || game.Status == db.GameFinal {
		view.GameStarted = true
		return view
	}

	gameRows := rowsForGame(input.Rows, game.ID)
	if propCount(gameRows) == 0 {
		view.GameUnloaded = true
		return view
	}

	playerRows := make([]Row, 0, len(gameRows))
	for _, row := range gameRows {
		if !isPlayerCategory(row.Category) {
			continue
		}
		if !rowMatchesPlayer(row, player) {
			continue
		}
		playerRows = append(playerRows, row)
	}

	if len(playerRows) == 0 {
		view.NoProps = true
		return view
	}

	playerRows = ApplySignals(game, playerRows, input.Signals)
	byCat := make(map[Category][]Row, len(playerCategories))
	for _, row := range playerRows {
		byCat[row.Category] = append(byCat[row.Category], row)
	}

	breadth := playerMarketBreadth(gameRows)
	for _, cat := range playerCategories {
		catRows := byCat[cat]
		if len(catRows) == 0 {
			continue
		}
		groups := lineGroups(game, catRows, SortPopular, input.Signals, breadth)
		view.LineCount += len(groups)
		view.Sections = append(view.Sections, PlayerLineSection{
			Category: cat,
			Label:    cat.Label(),
			Lines:    groups,
		})
	}

	return view
}

func findRosterPlayer(roster []db.RosterPlayer, playerID string) (db.RosterPlayer, bool) {
	for _, player := range roster {
		if player.AthleteID == playerID {
			return player, true
		}
	}
	return db.RosterPlayer{}, false
}

func findPlayerGame(games []db.Game, team string, now time.Time) (db.Game, bool) {
	var fallback db.Game
	var hasFallback bool
	for _, game := range games {
		if !strings.EqualFold(game.AwayTeam, team) && !strings.EqualFold(game.HomeTeam, team) {
			continue
		}
		if !game.Kickoff.Before(now) && game.Status != db.GameFinal {
			return game, true
		}
		if !hasFallback {
			fallback = game
			hasFallback = true
		}
	}
	return fallback, hasFallback
}

func isPlayerCategory(cat Category) bool {
	switch cat {
	case CategoryPassing, CategoryRushing, CategoryReceiving, CategoryTDs, CategoryKicking, CategoryDefense:
		return true
	default:
		return false
	}
}

func rowMatchesPlayer(row Row, player db.RosterPlayer) bool {
	if row.PlayerID != "" {
		return row.PlayerID == player.AthleteID
	}
	if row.PlayerName == "" {
		return false
	}
	if normalize(row.PlayerName) != normalize(player.FullName) {
		return false
	}
	return row.Team == "" || strings.EqualFold(row.Team, player.Team)
}
