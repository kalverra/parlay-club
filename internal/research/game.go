package research

import (
	"context"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
)

// GameReport holds cached injuries, sportsbook prop matches, and roster match
// candidates for a single game.
type GameReport struct {
	Game          db.Game
	GameTitle     string
	HomeLogo      string
	AwayLogo      string
	Injuries      []TeamInjuries
	Matches       []PropMatch
	RosterOptions []RosterOption
	HasProps      bool
}

// TeamInjuries groups merged injury reports for one team in a game.
type TeamInjuries struct {
	Team         string
	Abbreviation string
	LogoURL      string
	Injuries     []Injury
}

// Injury is one athlete's injury report.
type Injury struct {
	AthleteID   string
	FullName    string
	Position    string
	HeadshotURL string
	Status      string
	Detail      string
}

// PropMatch describes one sportsbook prop player and their roster match state.
type PropMatch struct {
	OddsName      string
	Team          string
	ESPNAthleteID string
	AthleteName   string
	Position      string
	HeadshotURL   string
	Manual        bool
	Matched       bool
}

// RosterOption is one candidate athlete for manual player matching.
type RosterOption struct {
	AthleteID string
	FullName  string
	Team      string
	Position  string
}

// LoadGame builds a GameReport from cached game, roster, injury, alias, and
// odds rows, persisting newly resolved PlayerMatch rows.
func (s *Service) LoadGame(ctx context.Context, gameID string) (*GameReport, error) {
	game, err := s.store.GameByID(ctx, gameID)
	if err != nil {
		return nil, err
	}

	report := &GameReport{
		Game:      game,
		GameTitle: gameTitle(game),
		HomeLogo:  db.StringValue(game.HomeLogo),
		AwayLogo:  db.StringValue(game.AwayLogo),
	}

	teams := []string{game.HomeTeam, game.AwayTeam}
	rosterPlayers, err := s.store.RosterForTeams(ctx, teams)
	rosterMap := make(map[string]db.RosterPlayer, len(rosterPlayers))
	if err == nil {
		for _, p := range rosterPlayers {
			rosterMap[p.AthleteID] = p
			report.RosterOptions = append(report.RosterOptions, RosterOption{
				AthleteID: p.AthleteID,
				FullName:  p.FullName,
				Team:      p.Team,
				Position:  p.Position,
			})
		}
		slices.SortFunc(report.RosterOptions, func(a, b RosterOption) int {
			return strings.Compare(a.FullName, b.FullName)
		})
	}

	report.Injuries = buildTeamInjuries(game, rosterPlayers, rosterMap)

	playerMatches, err := s.store.PlayerMatchesForTeams(ctx, teams)
	matchesByNormTeam := make(map[string]db.PlayerMatch)
	if err == nil {
		for _, m := range playerMatches {
			matchesByNormTeam[m.OddsName+"|"+m.Team] = m
		}
	}

	oddsRows, err := s.store.OddsForGame(ctx, game.ID)
	if err == nil {
		aliases, aliasErr := s.store.NFLversePlayerAliasesForESPNIDs(ctx, db.RosterAthleteIDs(rosterPlayers))
		if aliasErr != nil {
			s.logger.Warn().
				Err(aliasErr).
				Str("game_id", game.ID).
				Msg("load nflverse player aliases for game research")
		}
		resolver := db.NewBatchPlayerResolver(rosterPlayers, playerMatches).WithAliases(aliases)
		seenPlayers := make(map[string]bool)
		for _, o := range oddsRows {
			name := strings.TrimSpace(o.PlayerName)
			if name == "" || seenPlayers[name] {
				continue
			}
			seenPlayers[name] = true
			report.HasProps = true

			resolved := resolver.ResolveGamePlayer(game.ID, name, o.Team, game.HomeTeam, game.AwayTeam)
			match := PropMatch{
				OddsName: name,
				Team:     resolved.Team,
			}
			if match.Team == "" {
				match.Team = o.Team
			}
			if resolved.Linked {
				match.Matched = true
				match.ESPNAthleteID = resolved.AthleteID
				match.AthleteName = resolved.Name
				match.Position = resolved.Position
				match.HeadshotURL = resolved.HeadshotURL
			}
			norm := db.NormalizePlayerName(name)
			if m, ok := matchesByNormTeam[norm+"|"+match.Team]; ok {
				match.Manual = m.Manual
			} else {
				for _, m := range playerMatches {
					if m.OddsName == norm && (m.Team == match.Team || m.ESPNAthleteID == resolved.AthleteID) {
						match.Manual = m.Manual
						break
					}
				}
			}
			report.Matches = append(report.Matches, match)
		}
		if newMatches := resolver.NewMatches(); len(newMatches) > 0 {
			if err := s.store.UpsertPlayerMatches(ctx, newMatches); err != nil {
				s.logger.Warn().Err(err).Str("game_id", gameID).Msg("upsert research player matches")
			}
		}
		slices.SortFunc(report.Matches, func(a, b PropMatch) int {
			return strings.Compare(a.OddsName, b.OddsName)
		})
	}

	return report, nil
}

func buildTeamInjuries(
	game db.Game,
	rosterPlayers []db.RosterPlayer,
	rosterMap map[string]db.RosterPlayer,
) []TeamInjuries {
	mergedByTeam := analyzer.MergeGameInjuries(game, rosterPlayers)
	rawInjuries := ""
	if game.InjuriesJSON != nil {
		rawInjuries = *game.InjuriesJSON
	}
	teamInjuries, err := espn.ParseInjuries(rawInjuries)
	if err != nil {
		teamInjuries = nil
	}

	toInjuries := func(injuries []espn.Injury) []Injury {
		out := make([]Injury, 0, len(injuries))
		for _, inj := range injuries {
			headshotURL := inj.HeadshotURL
			if headshotURL == "" {
				if rp, ok := rosterMap[inj.AthleteID]; ok {
					headshotURL = rp.HeadshotURL
				}
			}
			out = append(out, Injury{
				AthleteID:   inj.AthleteID,
				FullName:    inj.FullName,
				Position:    inj.Position,
				HeadshotURL: headshotURL,
				Status:      inj.Status,
				Detail:      inj.Detail,
			})
		}
		return out
	}

	out := make([]TeamInjuries, 0, len(teamInjuries)+len(mergedByTeam))
	seenTeams := make(map[string]struct{}, len(teamInjuries)+len(mergedByTeam))
	for _, ti := range teamInjuries {
		if ti.Abbreviation != "" {
			seenTeams[ti.Abbreviation] = struct{}{}
		}
		logoURL := ti.LogoURL
		if logoURL == "" {
			logoURL = gameTeamLogo(game, ti.Abbreviation, ti.Team)
		}
		injuries := ti.Injuries
		if merged, ok := mergedByTeam[ti.Abbreviation]; ok {
			injuries = merged
		}
		out = append(out, TeamInjuries{
			Team:         ti.Team,
			Abbreviation: ti.Abbreviation,
			LogoURL:      logoURL,
			Injuries:     toInjuries(injuries),
		})
	}

	for _, abbr := range []string{game.AwayTeam, game.HomeTeam} {
		if abbr == "" {
			continue
		}
		if _, ok := seenTeams[abbr]; ok {
			continue
		}
		injuries := mergedByTeam[abbr]
		if len(injuries) == 0 {
			continue
		}
		seenTeams[abbr] = struct{}{}
		teamName := gameTeamName(game, abbr)
		out = append(out, TeamInjuries{
			Team:         teamName,
			Abbreviation: abbr,
			LogoURL:      gameTeamLogo(game, abbr, teamName),
			Injuries:     toInjuries(injuries),
		})
	}

	return out
}
