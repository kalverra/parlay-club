package oddsync

import (
	"fmt"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
)

// MatchGames adapts stored games to the event matcher's shape.
func MatchGames(games []db.Game) []odds.MatchGame {
	matches := make([]odds.MatchGame, 0, len(games))
	for _, game := range games {
		matches = append(matches, odds.MatchGame{
			ID:       game.ID,
			HomeName: game.HomeName,
			AwayName: game.AwayName,
			Kickoff:  game.Kickoff,
		})
	}
	return matches
}

// MapLine maps one game line onto a db.Odds row and converts the team display
// name or abbreviation to the game's ESPN abbreviation.
func MapLine(game db.Game, line odds.Line, fetchedAt time.Time) (db.Odds, error) {
	team := ""
	switch line.MarketType {
	case odds.MarketML, odds.MarketSpread:
		switch {
		case line.Team != "" && (line.Team == game.HomeName || line.Team == game.HomeTeam):
			team = game.HomeTeam
		case line.Team != "" && (line.Team == game.AwayName || line.Team == game.AwayTeam):
			team = game.AwayTeam
		default:
			return db.Odds{}, fmt.Errorf(
				"event %s team %q matches neither %q nor %q",
				line.EventID, line.Team, game.HomeName, game.AwayName,
			)
		}
	case odds.MarketTotal:
		if line.Team != "" {
			return db.Odds{}, fmt.Errorf("total event %s names team %q", line.EventID, line.Team)
		}
	default:
		return db.Odds{}, fmt.Errorf("event %s unknown market %q", line.EventID, line.MarketType)
	}

	return db.Odds{
		GameID:     game.ID,
		Book:       line.Book,
		MarketType: line.MarketType,
		Team:       team,
		PlayerName: "",
		Side:       line.Side,
		Line:       line.Line,
		Price:      line.Price,
		Link:       db.OptionalString(line.Link),
		Sid:        db.OptionalString(line.Sid),
		EventSid:   db.OptionalString(line.EventSid),
		FetchedAt:  fetchedAt,
	}, nil
}

// MapLines maps one provider's lines onto the week's games. Lines for other
// weeks are dropped. A game that is not scheduled or has kicked off keeps the
// lines stored before kickoff so a flat-rate slate fetch never rewrites live
// prices.
func MapLines(
	lines []odds.Line,
	matches map[string]string,
	byID map[string]db.Game,
	now time.Time,
) ([]db.Odds, error) {
	eventGames := make(map[string]db.Game, len(matches))
	for gameID, eventID := range matches {
		eventGames[eventID] = byID[gameID]
	}

	rows := make([]db.Odds, 0, len(lines))
	for _, line := range lines {
		game, ok := eventGames[line.EventID]
		if !ok {
			continue // another week's event
		}
		if game.Status != db.GameScheduled || !now.Before(game.Kickoff) {
			continue // started games keep their pre-kickoff lines
		}
		row, err := MapLine(game, line, now)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// MatchTeamTotalSubject resolves a book's team-total subject (such as
// "Philadelphia Eagles", "PHI", or DraftKings' "PHI Eagles") to the game's
// home or away team abbreviation.
func MatchTeamTotalSubject(subject string, game db.Game) (string, bool) {
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return "", false
	}
	homeMatch := matchesGameTeam(subject, game.HomeTeam, game.HomeName)
	awayMatch := matchesGameTeam(subject, game.AwayTeam, game.AwayName)
	switch {
	case homeMatch && !awayMatch:
		return game.HomeTeam, true
	case awayMatch && !homeMatch:
		return game.AwayTeam, true
	default:
		return "", false
	}
}

func matchesGameTeam(subject, abbr, fullName string) bool {
	if abbr != "" && strings.EqualFold(subject, abbr) {
		return true
	}
	if fullName != "" && strings.EqualFold(subject, fullName) {
		return true
	}
	tokens := strings.Fields(subject)
	if len(tokens) >= 2 && abbr != "" && strings.EqualFold(tokens[0], abbr) {
		return true
	}
	return false
}

// MapProps maps prop outcome rows onto db.Odds records, resolving team totals
// via MatchTeamTotalSubject and player names via resolver, and deduplicating
// colliding rows with db.PreferOddsCandidate. When a team-total subject matches
// neither team, onUnmatchedTeam (if non-nil) is invoked and the prop is skipped.
func MapProps(
	game db.Game,
	props []odds.Prop,
	resolver *db.BatchPlayerResolver,
	fetchedAt time.Time,
	onUnmatchedTeam func(subject string),
) []db.Odds {
	if len(props) == 0 {
		return nil
	}

	type propKey struct {
		gameID     string
		book       string
		marketType string
		team       string
		playerName string
		side       string
		lineKey    string
	}
	type mappedOdds struct {
		row  db.Odds
		pref db.OddsCandidate
	}

	mapped := make([]mappedOdds, 0, len(props))
	indexByKey := make(map[propKey]int, len(props))

	for _, prop := range props {
		row := db.Odds{
			GameID:     game.ID,
			Book:       prop.Book,
			MarketType: prop.MarketType,
			Side:       prop.Side,
			Line:       prop.Line,
			IsAlt:      prop.IsAlt,
			Price:      prop.Price,
			Link:       db.OptionalString(prop.Link),
			Sid:        db.OptionalString(prop.Sid),
			EventSid:   db.OptionalString(prop.EventSid),
			FetchedAt:  fetchedAt,
		}
		linked := false
		switch {
		case prop.MarketType == odds.MarketTeamTotal:
			team, ok := MatchTeamTotalSubject(prop.Team, game)
			if !ok {
				if onUnmatchedTeam != nil {
					onUnmatchedTeam(prop.Team)
				}
				continue
			}
			row.Team = team
		case resolver != nil:
			resolved := resolver.ResolveGamePlayer(game.ID, prop.PlayerName, "", game.HomeTeam, game.AwayTeam)
			row.PlayerName = resolved.Name
			row.Team = resolved.Team
			linked = resolved.Linked
		default:
			row.PlayerName = prop.PlayerName
		}

		cand := mappedOdds{
			row: row,
			pref: db.OddsCandidate{
				Linked:   linked,
				Richness: db.OddsRichness(row),
			},
		}
		key := propKey{
			gameID:     row.GameID,
			book:       row.Book,
			marketType: row.MarketType,
			team:       row.Team,
			playerName: row.PlayerName,
			side:       row.Side,
			lineKey:    db.FormatLineKey(row.Line),
		}
		if idx, exists := indexByKey[key]; exists {
			if db.PreferOddsCandidate(cand.pref, mapped[idx].pref) {
				mapped[idx] = cand
			}
			continue
		}
		indexByKey[key] = len(mapped)
		mapped = append(mapped, cand)
	}

	rows := make([]db.Odds, len(mapped))
	for i, m := range mapped {
		rows[i] = m.row
	}
	return rows
}
