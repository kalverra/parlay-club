package record

import (
	"context"
	"math"
	"strings"
	"sync"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/grader"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/market"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
	"github.com/kalverra/parlay-club/internal/replay"
)

type cachedArchivedBox struct {
	responseID int64
	bodySHA    string
	box        *espn.BoxScore
}

type archivedBoxCache struct {
	mu      sync.Mutex
	entries map[string]cachedArchivedBox
}

func (c *archivedBoxCache) get(gameID string, responseID int64, bodySHA string) (*espn.BoxScore, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[gameID]
	if !ok || entry.responseID != responseID || entry.bodySHA != bodySHA {
		return nil, false
	}
	return entry.box, true
}

func (c *archivedBoxCache) put(gameID string, responseID int64, bodySHA string, box *espn.BoxScore) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]cachedArchivedBox)
	}
	c.entries[gameID] = cachedArchivedBox{responseID: responseID, bodySHA: bodySHA, box: box}
}

// archivedBox returns the game's latest archived ESPN summary, caching only
// its parsed players so a replaced summary reloads.
func (s *Service) archivedBox(ctx context.Context, gameID string) (*espn.BoxScore, bool) {
	if s.store == nil || gameID == "" {
		return nil, false
	}
	resp, ok := replay.LatestArchivedBoxScoreResponse(ctx, s.store, gameID)
	if !ok {
		return nil, false
	}
	if box, hit := s.boxes.get(gameID, resp.ID, resp.BodySHA256); hit {
		return box, true
	}
	parsed := replay.ParseArchivedBoxScore(ctx, s.store, resp)
	if parsed == nil {
		return nil, false
	}
	box := &espn.BoxScore{
		Completed: parsed.Completed,
		HasStats:  parsed.HasStats,
		Players:   parsed.Players,
	}
	s.boxes.put(gameID, resp.ID, resp.BodySHA256, box)
	return box, true
}

// enrichCloseness fills each prop and game-line leg's Closeness score. It reads
// one game's archived box score at a time and stops when ctx ends.
func (s *Service) enrichCloseness(ctx context.Context, legGroups [][]ProfileLeg) error {
	boxByGame := make(map[string]*espn.BoxScore)
	missingGames := make(map[string]bool)
	for _, legs := range legGroups {
		for i := range legs {
			if err := ctx.Err(); err != nil {
				return err
			}
			leg := &legs[i]
			if leg.Result != parlay.Won && leg.Result != parlay.Lost {
				continue
			}
			if leg.Game == nil || leg.Game.Status != db.GameFinal ||
				leg.Game.HomeScore == nil || leg.Game.AwayScore == nil {
				continue
			}
			marketType := strings.ToUpper(strings.TrimSpace(leg.MarketType))
			if _, ok := progress.MarketSpread(marketType, leg.Line); !ok {
				continue
			}
			if marketType != market.ML && leg.Line == nil {
				continue
			}

			var box *espn.BoxScore
			if market.IsPlayer(marketType) {
				if leg.GameID == "" {
					continue
				}
				if cached, ok := boxByGame[leg.GameID]; ok {
					box = cached
				} else if !missingGames[leg.GameID] {
					loaded, found := s.archivedBox(ctx, leg.GameID)
					if !found {
						missingGames[leg.GameID] = true
					} else {
						boxByGame[leg.GameID] = loaded
						box = loaded
					}
				}
				if box == nil || !box.Completed || !box.HasStats {
					continue
				}
			}

			score, ok := legCloseness(*leg, box)
			if !ok {
				continue
			}
			value := score
			leg.Closeness = &value
		}
	}
	return nil
}

func legCloseness(leg ProfileLeg, box *espn.BoxScore) (float64, bool) {
	if leg.Result != parlay.Won && leg.Result != parlay.Lost {
		return 0, false
	}
	if leg.Game == nil || leg.Game.Status != db.GameFinal ||
		leg.Game.HomeScore == nil || leg.Game.AwayScore == nil {
		return 0, false
	}
	marketType := strings.ToUpper(strings.TrimSpace(leg.MarketType))
	if marketType == "" || marketType == market.Other || marketType == market.AnytimeTD {
		return 0, false
	}
	if marketType != market.ML && leg.Line == nil {
		return 0, false
	}
	spread, ok := progress.MarketSpread(marketType, leg.Line)
	if !ok || spread <= 0 {
		return 0, false
	}
	isPlayer := market.IsPlayer(marketType)
	switch {
	case isPlayer:
		if box == nil || !box.Completed || !box.HasStats {
			return 0, false
		}
	case marketType != market.Spread && marketType != market.ML &&
		marketType != market.Total && marketType != market.TeamTotal:
		return 0, false
	}

	gameScore := grader.GameScore{
		HomeTeam:  leg.Game.HomeTeam,
		AwayTeam:  leg.Game.AwayTeam,
		HomeScore: leg.Game.HomeScore,
		AwayScore: leg.Game.AwayScore,
		Final:     true,
	}
	expected := grader.GradeLeg(grader.LegInput{
		Market:     marketType,
		Team:       leg.Team,
		PlayerID:   leg.PlayerID,
		PlayerName: leg.PlayerName,
		Side:       leg.Side,
		Line:       leg.Line,
	}, gameScore, box)
	if expected != leg.Result {
		return 0, false
	}

	gap, ok := closenessGap(marketType, leg, box)
	if !ok || gap <= 0 || math.IsNaN(gap) || math.IsInf(gap, 0) {
		return 0, false
	}
	return gap / spread, true
}

func closenessGap(marketType string, leg ProfileLeg, box *espn.BoxScore) (float64, bool) {
	game := leg.Game
	if game == nil || game.HomeScore == nil || game.AwayScore == nil {
		return 0, false
	}
	switch marketType {
	case market.Spread, market.ML:
		teamScore, oppScore, ok := profileTeamScores(leg.Team, game)
		if !ok {
			return 0, false
		}
		margin := float64(teamScore - oppScore)
		if marketType == market.Spread {
			if leg.Line == nil {
				return 0, false
			}
			margin += *leg.Line
		}
		return math.Abs(margin), true
	case market.Total:
		if leg.Line == nil {
			return 0, false
		}
		return math.Abs(float64(*game.HomeScore+*game.AwayScore) - *leg.Line), true
	case market.TeamTotal:
		if leg.Line == nil {
			return 0, false
		}
		teamScore, _, ok := profileTeamScores(leg.Team, game)
		if !ok {
			return 0, false
		}
		return math.Abs(float64(teamScore) - *leg.Line), true
	default:
		if !market.IsPlayer(marketType) || box == nil || !box.Completed || !box.HasStats || leg.Line == nil {
			return 0, false
		}
		team := leg.Team
		if strings.TrimSpace(team) == "" {
			_, team = db.StripPlayerTag(leg.PlayerName)
		}
		player, found := grader.FindPlayer(
			box.Players,
			strings.TrimSpace(leg.PlayerID),
			db.NormalizePlayerName(leg.PlayerName),
			team,
		)
		if !found {
			return 0, false
		}
		stat, ok := grader.PlayerMarketStat(marketType, player)
		if !ok {
			return 0, false
		}
		return math.Abs(stat - *leg.Line), true
	}
}

func profileTeamScores(team string, game *ProfileGame) (teamScore, oppScore int, ok bool) {
	if game == nil || game.HomeScore == nil || game.AwayScore == nil {
		return 0, 0, false
	}
	t := normalizeTeam(team)
	if t == "" {
		return 0, 0, false
	}
	switch t {
	case normalizeTeam(game.HomeTeam):
		return *game.HomeScore, *game.AwayScore, true
	case normalizeTeam(game.AwayTeam):
		return *game.AwayScore, *game.HomeScore, true
	default:
		return 0, 0, false
	}
}
