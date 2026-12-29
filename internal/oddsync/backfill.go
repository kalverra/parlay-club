package oddsync

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
)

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

	var quotes []db.HistoricalQuote
	for _, response := range responses {
		body, err := store.APIResponseBody(ctx, response.BodySHA256)
		if err != nil {
			continue
		}
		quotes = append(quotes, quotesFromArchivedOdds(response, body, pending, byID, byEventID)...)
	}

	lines := db.FoldHistoricalLines(quotes)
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
) []db.HistoricalQuote {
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
) []db.HistoricalQuote {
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

	var quotes []db.HistoricalQuote
	for _, line := range lines {
		game, ok := eventGames[line.EventID]
		if !ok || response.FetchedAt.After(game.Kickoff) || line.Line == nil {
			continue
		}
		team, ok := archivedLineTeam(game, line)
		if !ok {
			continue
		}
		quotes = append(quotes, db.HistoricalQuote{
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
) []db.HistoricalQuote {
	var quotes []db.HistoricalQuote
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
		quotes = append(quotes, db.HistoricalQuote{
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
