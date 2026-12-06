package board

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/kalverra/parlay-club/internal/db"
)

const (
	defaultMaxPlayers = 8
	defaultMaxGames   = 3
)

// SuggestInput configures one player-and-game autofill query against cached
// week data.
type SuggestInput struct {
	Query      string
	Games      []db.Game
	Rows       []Row
	Roster     []db.RosterPlayer
	Aliases    map[string][]string
	Now        time.Time
	MaxPlayers int
	MaxGames   int
}

// SuggestResult holds ranked player and game suggestions for an autofill menu.
type SuggestResult struct {
	Players []PlayerSuggestion
	Games   []GameSuggestion
}

// PlayerSuggestion is one ranked roster player candidate for the autofill menu.
type PlayerSuggestion struct {
	PlayerID     string
	Name         string
	Position     string
	Team         string
	TeamLogo     string
	HeadshotURL  string
	Initials     string
	GameID       string
	Matchup      string
	Kickoff      time.Time
	LineCount    int
	GameHasProps bool
}

// GameSuggestion is one upcoming game candidate for the autofill menu.
type GameSuggestion struct {
	GameID    string
	Matchup   string
	AwayLogo  string
	HomeLogo  string
	Kickoff   time.Time
	PropCount int
}

type matchQuality int

const (
	matchNone matchQuality = iota
	matchFullPrefix
	matchWordPrefix
	matchAliasPrefix
	matchSubstring
)

type playerCandidate struct {
	suggestion  PlayerSuggestion
	tier        int
	quality     matchQuality
	posPriority int
}

// Suggest returns ranked offensive-first player suggestions and matching
// upcoming games for an autofill query against cached week data.
func Suggest(input SuggestInput) SuggestResult {
	needle := normalize(input.Query)
	if needle == "" {
		return SuggestResult{}
	}

	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	maxPlayers := input.MaxPlayers
	if maxPlayers <= 0 {
		maxPlayers = defaultMaxPlayers
	}
	maxGames := input.MaxGames
	if maxGames <= 0 {
		maxGames = defaultMaxGames
	}

	upcomingGames := make([]db.Game, 0, len(input.Games))
	gamesByID := make(map[string]db.Game, len(input.Games))
	gameByTeam := make(map[string]db.Game, len(input.Games)*2)
	for _, game := range input.Games {
		if game.Kickoff.Before(now) || game.Status == db.GameFinal {
			continue
		}
		upcomingGames = append(upcomingGames, game)
		gamesByID[game.ID] = game
		if game.AwayTeam != "" {
			gameByTeam[strings.ToUpper(game.AwayTeam)] = game
		}
		if game.HomeTeam != "" {
			gameByTeam[strings.ToUpper(game.HomeTeam)] = game
		}
	}

	gamePropCount := make(map[string]int, len(upcomingGames))
	playerLinesByID := make(map[string]map[string]struct{})
	playerLinesByNameTeam := make(map[string]map[string]struct{})
	for _, row := range input.Rows {
		if _, ok := gamesByID[row.GameID]; !ok {
			continue
		}
		if row.Category == CategoryLines {
			continue
		}
		gamePropCount[row.GameID]++
		lk := lineKey(row)
		if row.PlayerID != "" {
			addLineKey(playerLinesByID, row.PlayerID, lk)
		} else if row.PlayerName != "" {
			nameTeam := normalize(row.PlayerName) + "|" + strings.ToUpper(row.Team)
			addLineKey(playerLinesByNameTeam, nameTeam, lk)
		}
	}

	candidates := make([]playerCandidate, 0, len(input.Roster))
	for _, player := range input.Roster {
		game, ok := gameByTeam[strings.ToUpper(player.Team)]
		if !ok {
			continue
		}
		quality := matchPlayerQuery(player, input.Aliases[player.AthleteID], needle)
		if quality == matchNone {
			continue
		}

		lineCount := countPlayerLines(player, playerLinesByID, playerLinesByNameTeam)
		gameHasProps := gamePropCount[game.ID] > 0
		candidates = append(candidates, playerCandidate{
			suggestion: PlayerSuggestion{
				PlayerID:     player.AthleteID,
				Name:         player.FullName,
				Position:     strings.ToUpper(strings.TrimSpace(player.Position)),
				Team:         player.Team,
				TeamLogo:     teamLogoForGame(game, player.Team),
				HeadshotURL:  player.HeadshotURL,
				Initials:     playerInitials(player.FullName),
				GameID:       game.ID,
				Matchup:      game.AwayTeam + " @ " + game.HomeTeam,
				Kickoff:      game.Kickoff,
				LineCount:    lineCount,
				GameHasProps: gameHasProps,
			},
			tier:        playerSuggestTier(player.Position, lineCount, gameHasProps),
			quality:     quality,
			posPriority: offensivePositionPriority(player.Position),
		})
	}

	slices.SortStableFunc(candidates, comparePlayerCandidates)
	if len(candidates) > maxPlayers {
		candidates = candidates[:maxPlayers]
	}

	players := make([]PlayerSuggestion, len(candidates))
	for i, c := range candidates {
		players[i] = c.suggestion
	}

	games := make([]GameSuggestion, 0, len(upcomingGames))
	for _, game := range upcomingGames {
		if !gameMatchesSuggestQuery(game, needle) {
			continue
		}
		games = append(games, GameSuggestion{
			GameID:    game.ID,
			Matchup:   game.AwayTeam + " @ " + game.HomeTeam,
			AwayLogo:  db.StringValue(game.AwayLogo),
			HomeLogo:  db.StringValue(game.HomeLogo),
			Kickoff:   game.Kickoff,
			PropCount: gamePropCount[game.ID],
		})
	}

	slices.SortStableFunc(games, compareGameSuggestions)
	if len(games) > maxGames {
		games = games[:maxGames]
	}

	return SuggestResult{
		Players: players,
		Games:   games,
	}
}

func addLineKey(index map[string]map[string]struct{}, ownerKey, lk string) {
	keys := index[ownerKey]
	if keys == nil {
		keys = make(map[string]struct{})
		index[ownerKey] = keys
	}
	keys[lk] = struct{}{}
}

func countPlayerLines(
	player db.RosterPlayer,
	byID map[string]map[string]struct{},
	byNameTeam map[string]map[string]struct{},
) int {
	if keys := byID[player.AthleteID]; len(keys) > 0 {
		return len(keys)
	}
	nameTeam := normalize(player.FullName) + "|" + strings.ToUpper(player.Team)
	return len(byNameTeam[nameTeam])
}

func matchPlayerQuery(player db.RosterPlayer, aliases []string, needle string) matchQuality {
	normName := normalize(player.FullName)
	if normName != "" {
		if strings.HasPrefix(normName, needle) {
			return matchFullPrefix
		}
		if hasWordPrefix(normName, needle) {
			return matchWordPrefix
		}
	}

	best := matchNone
	for _, alias := range aliases {
		normAlias := normalize(alias)
		if normAlias == "" {
			continue
		}
		if strings.HasPrefix(normAlias, needle) || hasWordPrefix(normAlias, needle) {
			return matchAliasPrefix
		}
		if strings.Contains(normAlias, needle) {
			best = matchSubstring
		}
	}

	if normName != "" && strings.Contains(normName, needle) {
		return matchSubstring
	}
	return best
}

func hasWordPrefix(norm, needle string) bool {
	for word := range strings.FieldsSeq(norm) {
		if strings.HasPrefix(word, needle) {
			return true
		}
	}
	return false
}

func playerSuggestTier(position string, lineCount int, gameHasProps bool) int {
	if !isOffensiveSkillPosition(position) {
		return 4
	}
	if lineCount > 0 {
		return 1
	}
	if !gameHasProps {
		return 2
	}
	return 3
}

func isOffensiveSkillPosition(position string) bool {
	switch strings.ToUpper(strings.TrimSpace(position)) {
	case "QB", "RB", "WR", "TE", "K":
		return true
	default:
		return false
	}
}

func offensivePositionPriority(position string) int {
	switch strings.ToUpper(strings.TrimSpace(position)) {
	case "QB":
		return 0
	case "RB":
		return 1
	case "WR":
		return 2
	case "TE":
		return 3
	case "K":
		return 4
	default:
		return 5
	}
}

func comparePlayerCandidates(a, b playerCandidate) int {
	if a.tier != b.tier {
		return a.tier - b.tier
	}
	if a.quality != b.quality {
		return int(a.quality) - int(b.quality)
	}
	if a.suggestion.LineCount != b.suggestion.LineCount {
		return b.suggestion.LineCount - a.suggestion.LineCount
	}
	if a.posPriority != b.posPriority {
		return a.posPriority - b.posPriority
	}
	if a.suggestion.Name != b.suggestion.Name {
		return strings.Compare(a.suggestion.Name, b.suggestion.Name)
	}
	return strings.Compare(a.suggestion.PlayerID, b.suggestion.PlayerID)
}

func compareGameSuggestions(a, b GameSuggestion) int {
	if !a.Kickoff.Equal(b.Kickoff) {
		if a.Kickoff.Before(b.Kickoff) {
			return -1
		}
		return 1
	}
	if a.Matchup != b.Matchup {
		return strings.Compare(a.Matchup, b.Matchup)
	}
	return strings.Compare(a.GameID, b.GameID)
}

func gameMatchesSuggestQuery(game db.Game, needle string) bool {
	for _, part := range []string{
		game.AwayTeam,
		game.HomeTeam,
		game.AwayName,
		game.HomeName,
		game.AwayTeam + " @ " + game.HomeTeam,
		game.AwayName + " at " + game.HomeName,
		db.StringValue(game.VenueName),
		db.StringValue(game.VenueID),
	} {
		if part != "" && strings.Contains(normalize(part), needle) {
			return true
		}
	}
	return false
}

func teamLogoForGame(game db.Game, team string) string {
	if strings.EqualFold(team, game.AwayTeam) {
		return db.StringValue(game.AwayLogo)
	}
	if strings.EqualFold(team, game.HomeTeam) {
		return db.StringValue(game.HomeLogo)
	}
	return ""
}

func playerInitials(name string) string {
	initials := make([]rune, 0, 2)
	for word := range strings.FieldsSeq(name) {
		runes := []rune(word)
		if len(runes) == 0 {
			continue
		}
		initials = append(initials, unicode.ToUpper(runes[0]))
		if len(initials) == 2 {
			break
		}
	}
	return string(initials)
}
