// Package grader evaluates parlay legs against final game scores and ESPN box
// scores. It is pure and deterministic: no database, HTTP, or clock access.
package grader

import (
	"math"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/market"
	"github.com/kalverra/parlay-club/internal/parlay"
)

const floatEpsilon = 1e-9

// LegInput is the slice of a slip leg needed to grade it.
type LegInput struct {
	Market     string
	Team       string
	PlayerID   string
	PlayerName string
	Side       string
	Line       *float64
}

// GameScore is the final score state of one NFL game.
type GameScore struct {
	HomeTeam  string
	AwayTeam  string
	HomeScore *int
	AwayScore *int
	Final     bool
}

// GradeLeg evaluates leg against a final game score and optional ESPN box
// score. Non-final games return parlay.Pending. Missing scores, missing lines,
// unmatched teams, unpopulated box scores (HasStats == false), and OTHER
// markets return parlay.NeedsGrading. Absent players in a populated box score
// (HasStats == true) return parlay.Void (DNP).
func GradeLeg(leg LegInput, game GameScore, box *espn.BoxScore) parlay.Result {
	if !game.Final {
		return parlay.Pending
	}

	mkt := strings.ToUpper(strings.TrimSpace(leg.Market))
	switch mkt {
	case market.Spread:
		return gradeSpread(leg, game)
	case market.ML:
		return gradeMoneyline(leg, game)
	case market.Total:
		return gradeTotal(leg, game)
	case market.TeamTotal:
		return gradeTeamTotal(leg, game)
	case market.Other:
		return parlay.NeedsGrading
	default:
		if market.IsPlayer(mkt) {
			return gradePlayerProp(mkt, leg, box)
		}
		return parlay.NeedsGrading
	}
}

func gradeSpread(leg LegInput, game GameScore) parlay.Result {
	if leg.Line == nil {
		return parlay.NeedsGrading
	}
	teamScore, oppScore, ok := teamScores(leg.Team, game)
	if !ok {
		return parlay.NeedsGrading
	}
	margin := float64(teamScore) + *leg.Line - float64(oppScore)
	switch {
	case math.Abs(margin) < floatEpsilon:
		return parlay.Push
	case margin > 0:
		return parlay.Won
	default:
		return parlay.Lost
	}
}

func gradeMoneyline(leg LegInput, game GameScore) parlay.Result {
	teamScore, oppScore, ok := teamScores(leg.Team, game)
	if !ok {
		return parlay.NeedsGrading
	}
	switch {
	case teamScore > oppScore:
		return parlay.Won
	case teamScore < oppScore:
		return parlay.Lost
	default:
		return parlay.Push
	}
}

func gradeTotal(leg LegInput, game GameScore) parlay.Result {
	if leg.Line == nil || game.HomeScore == nil || game.AwayScore == nil {
		return parlay.NeedsGrading
	}
	total := float64(*game.HomeScore + *game.AwayScore)
	return gradeOverUnder(total, *leg.Line, leg.Side)
}

func gradeTeamTotal(leg LegInput, game GameScore) parlay.Result {
	if leg.Line == nil {
		return parlay.NeedsGrading
	}
	teamScore, _, ok := teamScores(leg.Team, game)
	if !ok {
		return parlay.NeedsGrading
	}
	return gradeOverUnder(float64(teamScore), *leg.Line, leg.Side)
}

func gradePlayerProp(mkt string, leg LegInput, box *espn.BoxScore) parlay.Result {
	side := strings.ToUpper(strings.TrimSpace(leg.Side))
	if mkt == market.AnytimeTD {
		if side == "" {
			side = "YES"
		}
		if side != "YES" && side != "NO" {
			return parlay.NeedsGrading
		}
	} else {
		if leg.Line == nil {
			return parlay.NeedsGrading
		}
		if side != "OVER" && side != "UNDER" {
			return parlay.NeedsGrading
		}
	}

	playerID := strings.TrimSpace(leg.PlayerID)
	normName := db.NormalizePlayerName(leg.PlayerName)
	if playerID == "" && normName == "" {
		return parlay.NeedsGrading
	}
	if box == nil || !box.HasStats {
		return parlay.NeedsGrading
	}

	team := leg.Team
	if strings.TrimSpace(team) == "" {
		_, team = db.StripPlayerTag(leg.PlayerName)
	}
	player, found := FindPlayer(box.Players, playerID, normName, team)
	if !found {
		return parlay.Void
	}

	if mkt == market.AnytimeTD {
		// Passing TDs do not count toward anytime TD scorer props.
		scored := AnytimeTDCount(player) >= db.TDTarget(leg.Line)
		if side == "NO" {
			if scored {
				return parlay.Lost
			}
			return parlay.Won
		}
		if scored {
			return parlay.Won
		}
		return parlay.Lost
	}

	stat, ok := PlayerMarketStat(mkt, player)
	if !ok {
		return parlay.NeedsGrading
	}
	return gradeOverUnder(stat, *leg.Line, side)
}

func toMarketBoxStats(p espn.PlayerBoxStats) market.BoxStats {
	return market.BoxStats{
		PassingYards:       p.Passing.PassingYards,
		PassingTDs:         p.Passing.PassingTDs,
		Completions:        p.Passing.Completions,
		PassingAttempts:    p.Passing.PassingAttempts,
		Interceptions:      p.Passing.Interceptions,
		RushingYards:       p.Rushing.RushingYards,
		RushingAttempts:    p.Rushing.RushingAttempts,
		LongRushing:        p.Rushing.LongRushing,
		RushingTDs:         p.Rushing.RushingTDs,
		ReceivingYards:     p.Receiving.ReceivingYards,
		Receptions:         p.Receiving.Receptions,
		Targets:            p.Receiving.Targets,
		LongReception:      p.Receiving.LongReception,
		ReceivingTDs:       p.Receiving.ReceivingTDs,
		OtherTDs:           p.OtherTDs,
		TotalKickingPoints: p.Kicking.TotalKickingPoints,
		FieldGoalsMade:     p.Kicking.FieldGoalsMade,
		ExtraPointsMade:    p.Kicking.ExtraPointsMade,
		Sacks:              p.Defense.Sacks,
		SoloTackles:        p.Defense.SoloTackles,
		TotalTackles:       p.Defense.TotalTackles,
	}
}

// AnytimeTDCount returns the total non-passing touchdowns scored by p.
// Passing TDs do not count toward anytime TD scorer props.
func AnytimeTDCount(p espn.PlayerBoxStats) int {
	return market.AnytimeTDCount(toMarketBoxStats(p))
}

// PlayerMarketStat extracts the box-score stat corresponding to mkt for p.
func PlayerMarketStat(mkt string, p espn.PlayerBoxStats) (float64, bool) {
	return market.PlayerStat(mkt, toMarketBoxStats(p))
}

func gradeOverUnder(stat, line float64, side string) parlay.Result {
	diff := stat - line
	if math.Abs(diff) < floatEpsilon {
		return parlay.Push
	}
	switch strings.ToUpper(strings.TrimSpace(side)) {
	case "OVER":
		if diff > 0 {
			return parlay.Won
		}
		return parlay.Lost
	case "UNDER":
		if diff < 0 {
			return parlay.Won
		}
		return parlay.Lost
	default:
		return parlay.NeedsGrading
	}
}

func teamScores(team string, game GameScore) (teamScore, oppScore int, ok bool) {
	if game.HomeScore == nil || game.AwayScore == nil {
		return 0, 0, false
	}
	t := strings.ToUpper(strings.TrimSpace(team))
	if t == "" {
		return 0, 0, false
	}
	switch t {
	case strings.ToUpper(strings.TrimSpace(game.HomeTeam)):
		return *game.HomeScore, *game.AwayScore, true
	case strings.ToUpper(strings.TrimSpace(game.AwayTeam)):
		return *game.AwayScore, *game.HomeScore, true
	default:
		return 0, 0, false
	}
}

// FindPlayer locates a player in an ESPN box score by ESPN ID first, then by
// normalized display name (filtered by team when both are present).
func FindPlayer(players []espn.PlayerBoxStats, playerID, normName, team string) (espn.PlayerBoxStats, bool) {
	if playerID != "" {
		for _, p := range players {
			if strings.TrimSpace(p.PlayerID) == playerID {
				return p, true
			}
		}
	}
	if normName == "" {
		return espn.PlayerBoxStats{}, false
	}
	teamNorm := strings.ToUpper(strings.TrimSpace(team))
	for _, p := range players {
		if teamNorm != "" && p.TeamAbbrev != "" && !strings.EqualFold(strings.TrimSpace(p.TeamAbbrev), teamNorm) {
			continue
		}
		if db.NormalizePlayerName(p.DisplayName) == normName {
			return p, true
		}
	}
	return espn.PlayerBoxStats{}, false
}
