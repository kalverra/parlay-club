// Package research loads cached bet, player, game, and player-line research
// data from SQLite without triggering paid sportsbook syncs.
package research

import (
	"fmt"
	"time"

	"github.com/rs/zerolog"

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
)

// Service loads cached bet, player, game, and player-line research data.
// Every read path queries SQLite only and never triggers paid sportsbook syncs.
type Service struct {
	store  *db.Store
	board  *board.Loader
	now    func() time.Time
	logger zerolog.Logger
}

// New constructs a Service backed by store. When now is nil, time.Now is used.
func New(store *db.Store, now func() time.Time, logger zerolog.Logger) *Service {
	if now == nil {
		now = time.Now
	}
	var loader *board.Loader
	if store != nil {
		loader = board.NewLoader(store)
	}
	return &Service{
		store:  store,
		board:  loader,
		now:    now,
		logger: logger,
	}
}

// WithBoard configures the shared board.Loader used by LoadPlayerLines and
// LoadBet. A nil loader keeps the existing loader.
func (s *Service) WithBoard(loader *board.Loader) *Service {
	if s != nil && loader != nil {
		s.board = loader
	}
	return s
}

func (s *Service) boardLoader() *board.Loader {
	if s != nil && s.board != nil {
		return s.board
	}
	return board.NewLoader(s.store)
}

func (s *Service) currentTime() time.Time {
	if s != nil && s.now != nil {
		return s.now()
	}
	return time.Now()
}

func uniqueTeams(games []db.Game) []string {
	seen := make(map[string]bool, len(games)*2)
	teams := make([]string, 0, len(games)*2)
	for _, game := range games {
		for _, team := range []string{game.AwayTeam, game.HomeTeam} {
			if team == "" || seen[team] {
				continue
			}
			seen[team] = true
			teams = append(teams, team)
		}
	}
	return teams
}

func gameTitle(game db.Game) string {
	if game.AwayTeam == "" || game.HomeTeam == "" {
		return game.ID
	}
	return fmt.Sprintf("%s @ %s", game.AwayTeam, game.HomeTeam)
}

func gameTeamName(game db.Game, abbr string) string {
	switch {
	case abbr != "" && abbr == game.AwayTeam && game.AwayName != "":
		return game.AwayName
	case abbr != "" && abbr == game.HomeTeam && game.HomeName != "":
		return game.HomeName
	default:
		return abbr
	}
}

func gameTeamLogo(game db.Game, abbr, teamName string) string {
	switch {
	case abbr != "" && abbr == game.AwayTeam:
		return db.StringValue(game.AwayLogo)
	case abbr != "" && abbr == game.HomeTeam:
		return db.StringValue(game.HomeLogo)
	case teamName != "" && teamName == game.AwayName:
		return db.StringValue(game.AwayLogo)
	case teamName != "" && teamName == game.HomeName:
		return db.StringValue(game.HomeLogo)
	default:
		return ""
	}
}
