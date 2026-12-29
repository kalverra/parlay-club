package oddsync

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
)

type archiveQuote struct {
	GameID     string
	Book       string
	MarketType string
	Team       string
	PlayerName string
	Side       string
	Line       float64
	FetchedAt  time.Time
}

type archiveQuoteKey struct {
	gameID     string
	marketType string
	team       string
	playerName string
	book       string
	side       string
}

type archiveGroupKey struct {
	gameID     string
	marketType string
	team       string
	playerName string
}

type archiveGroup struct {
	dk         *float64
	fd         *float64
	books      map[string]float64
	capturedAt time.Time
}

// buildArchivedHistoricalLines folds primary quotes parsed from archived odds
// responses into one closing row per (game, market, team, player).
func buildArchivedHistoricalLines(quotes []archiveQuote) []db.HistoricalLine {
	if len(quotes) == 0 {
		return nil
	}

	latest := make(map[archiveQuoteKey]archiveQuote, len(quotes))
	for _, quote := range quotes {
		quote.Book = db.NormalizeBook(quote.Book)
		key := archiveQuoteKey{
			gameID:     quote.GameID,
			marketType: quote.MarketType,
			team:       quote.Team,
			playerName: quote.PlayerName,
			book:       quote.Book,
			side:       quote.Side,
		}
		existing, ok := latest[key]
		if !ok || quote.FetchedAt.After(existing.FetchedAt) {
			latest[key] = quote
		}
	}

	keys := make([]archiveQuoteKey, 0, len(latest))
	for key := range latest {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.gameID != b.gameID {
			return a.gameID < b.gameID
		}
		if a.marketType != b.marketType {
			return a.marketType < b.marketType
		}
		if a.team != b.team {
			return a.team < b.team
		}
		if a.playerName != b.playerName {
			return a.playerName < b.playerName
		}
		if a.book != b.book {
			return a.book < b.book
		}
		return a.side < b.side
	})

	groups := make(map[archiveGroupKey]*archiveGroup)
	var order []archiveGroupKey
	for _, key := range keys {
		quote := latest[key]
		groupKey := archiveGroupKey{
			gameID:     key.gameID,
			marketType: key.marketType,
			team:       key.team,
			playerName: key.playerName,
		}
		group, ok := groups[groupKey]
		if !ok {
			group = &archiveGroup{books: make(map[string]float64)}
			groups[groupKey] = group
			order = append(order, groupKey)
		}
		if quote.FetchedAt.After(group.capturedAt) {
			group.capturedAt = quote.FetchedAt
		}
		if _, seen := group.books[quote.Book]; !seen {
			group.books[quote.Book] = quote.Line
		}
		switch quote.Book {
		case "draftkings":
			if group.dk == nil {
				v := quote.Line
				group.dk = &v
			}
		case "fanduel":
			if group.fd == nil {
				v := quote.Line
				group.fd = &v
			}
		}
	}

	lines := make([]db.HistoricalLine, 0, len(order))
	for _, key := range order {
		group := groups[key]
		lines = append(lines, db.HistoricalLine{
			GameID:     key.gameID,
			MarketType: key.marketType,
			Team:       key.team,
			PlayerName: key.playerName,
			Line:       archivedConsensusLine(group),
			DKLine:     group.dk,
			FDLine:     group.fd,
			CapturedAt: group.capturedAt,
		})
	}
	return lines
}

func archivedConsensusLine(group *archiveGroup) float64 {
	if group.dk != nil && group.fd != nil {
		return (*group.dk + *group.fd) / 2
	}
	values := make([]float64, 0, len(group.books))
	for _, value := range group.books {
		values = append(values, value)
	}
	if len(values) == 0 {
		return 0
	}
	sort.Float64s(values)
	mid := len(values) / 2
	if len(values)%2 == 1 {
		return values[mid]
	}
	return (values[mid-1] + values[mid]) / 2
}

// BackfillHistoricalLinesFromArchive reads archived odds responses for settled
// weeks and snapshots their primary closing lines into historical_lines when
// that game has none yet. It is best-effort: unreadable or unparseable archive
// rows are skipped, and a second call writes nothing new.
func BackfillHistoricalLinesFromArchive(ctx context.Context, store *db.Store) (int, error) {
	latest, err := store.LatestWeek(ctx)
	if errors.Is(err, db.ErrWeekNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("backfill historical lines: %w", err)
	}

	games, err := store.SettledGamesBeforeWeek(ctx, latest.ID)
	if err != nil {
		return 0, err
	}
	if len(games) == 0 {
		return 0, nil
	}

	existing, err := store.HistoricalLineGameIDs(ctx)
	if err != nil {
		return 0, err
	}
	pending := make([]db.Game, 0, len(games))
	byID := make(map[string]db.Game, len(games))
	byEventID := make(map[string]db.Game, len(games))
	for _, game := range games {
		if _, ok := existing[game.ID]; ok {
			continue
		}
		pending = append(pending, game)
		byID[game.ID] = game
		if game.OddsEventID != nil && *game.OddsEventID != "" {
			byEventID[*game.OddsEventID] = game
		}
	}
	if len(pending) == 0 {
		return 0, nil
	}

	responses, err := store.ListAPIResponses(ctx, db.APIResponseFilter{KeyPrefix: "odds:"})
	if err != nil {
		return 0, fmt.Errorf("backfill historical lines: %w", err)
	}

	var quotes []archiveQuote
	for _, response := range responses {
		body, err := store.APIResponseBody(ctx, response.BodySHA256)
		if err != nil {
			continue
		}
		quotes = append(quotes, quotesFromArchivedOdds(response, body, pending, byID, byEventID)...)
	}

	lines := buildArchivedHistoricalLines(quotes)
	if len(lines) == 0 {
		return 0, nil
	}
	return store.UpsertHistoricalLines(ctx, lines)
}

func quotesFromArchivedOdds(
	response db.APIResponse,
	body []byte,
	pending []db.Game,
	byID map[string]db.Game,
	byEventID map[string]db.Game,
) []archiveQuote {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil
	}
	keyedGameID := archivedPropsGameID(response.Key)
	if keyedGameID != "" {
		if _, ok := byID[keyedGameID]; !ok {
			keyedGameID = ""
		}
	}

	if trimmed[0] == '{' {
		props, err := odds.ParsePropsJSON(trimmed)
		if err != nil {
			return nil
		}
		return quotesFromArchivedProps(response, props, keyedGameID, byID, byEventID)
	}
	if trimmed[0] != '[' {
		return nil
	}

	guesses, _, err := odds.ParseLinesSnapshotJSON(trimmed)
	if err == nil && len(guesses) > 0 {
		if quotes := quotesFromArchivedLines(response, trimmed, pending, byID); len(quotes) > 0 {
			return quotes
		}
	}
	props, err := odds.ParsePropsJSON(trimmed)
	if err != nil {
		return nil
	}
	return quotesFromArchivedProps(response, props, keyedGameID, byID, byEventID)
}

func archivedPropsGameID(key string) string {
	rest, ok := strings.CutPrefix(key, "odds:props:")
	if !ok {
		return ""
	}
	if idx := strings.IndexByte(rest, ':'); idx >= 0 {
		rest = rest[:idx]
	}
	return strings.TrimSpace(rest)
}

func quotesFromArchivedLines(
	response db.APIResponse,
	raw []byte,
	pending []db.Game,
	byID map[string]db.Game,
) []archiveQuote {
	events, lines, err := odds.ParseLinesSnapshotJSON(raw)
	if err != nil || len(events) == 0 || len(lines) == 0 {
		return nil
	}
	matchGames := make([]odds.MatchGame, 0, len(pending))
	for _, game := range pending {
		matchGames = append(matchGames, odds.MatchGame{
			ID:       game.ID,
			HomeName: game.HomeName,
			AwayName: game.AwayName,
			Kickoff:  game.Kickoff,
		})
	}
	matches, _ := odds.MatchEvents(events, matchGames)
	eventGames := make(map[string]db.Game, len(matches))
	for gameID, eventID := range matches {
		game, ok := byID[gameID]
		if ok {
			eventGames[eventID] = game
		}
	}

	var quotes []archiveQuote
	for _, line := range lines {
		game, ok := eventGames[line.EventID]
		if !ok || response.FetchedAt.After(game.Kickoff) || line.Line == nil {
			continue
		}
		team, ok := archivedLineTeam(game, line)
		if !ok {
			continue
		}
		quotes = append(quotes, archiveQuote{
			GameID:     game.ID,
			Book:       line.Book,
			MarketType: line.MarketType,
			Team:       team,
			Side:       line.Side,
			Line:       *line.Line,
			FetchedAt:  response.FetchedAt,
		})
	}
	return quotes
}

func archivedLineTeam(game db.Game, line odds.Line) (string, bool) {
	switch line.MarketType {
	case odds.MarketML, odds.MarketSpread:
		switch {
		case line.Team != "" && (line.Team == game.HomeName || line.Team == game.HomeTeam):
			return game.HomeTeam, true
		case line.Team != "" && (line.Team == game.AwayName || line.Team == game.AwayTeam):
			return game.AwayTeam, true
		default:
			return "", false
		}
	case odds.MarketTotal:
		if line.Team != "" {
			return "", false
		}
		return "", true
	default:
		return "", false
	}
}

func quotesFromArchivedProps(
	response db.APIResponse,
	props []odds.Prop,
	keyedGameID string,
	byID map[string]db.Game,
	byEventID map[string]db.Game,
) []archiveQuote {
	var quotes []archiveQuote
	for _, prop := range props {
		if prop.Line == nil || prop.IsAlt {
			continue
		}
		gameID := keyedGameID
		if gameID == "" {
			if game, ok := byEventID[prop.EventID]; ok {
				gameID = game.ID
			} else if _, ok := byID[prop.EventID]; ok {
				gameID = prop.EventID
			}
		}
		game, ok := byID[gameID]
		if !ok || response.FetchedAt.After(game.Kickoff) {
			continue
		}
		team := prop.Team
		playerName := prop.PlayerName
		if prop.MarketType == odds.MarketTeamTotal {
			abbr, ok := MatchTeamTotalSubject(prop.Team, game)
			if !ok {
				continue
			}
			team = abbr
			playerName = ""
		}
		quotes = append(quotes, archiveQuote{
			GameID:     game.ID,
			Book:       prop.Book,
			MarketType: prop.MarketType,
			Team:       team,
			PlayerName: playerName,
			Side:       prop.Side,
			Line:       *prop.Line,
			FetchedAt:  response.FetchedAt,
		})
	}
	return quotes
}
