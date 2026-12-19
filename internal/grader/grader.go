// Package grader evaluates parlay legs against final game scores and ESPN box
// scores. It is pure and deterministic: no database, HTTP, or clock access.
package grader

import (
	"math"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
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

	market := strings.ToUpper(strings.TrimSpace(leg.Market))
	switch market {
	case "SPREAD":
		return gradeSpread(leg, game)
	case "ML":
		return gradeMoneyline(leg, game)
	case "TOTAL":
		return gradeTotal(leg, game)
	case "TEAM_TOTAL":
		return gradeTeamTotal(leg, game)
	case "OTHER":
		return parlay.NeedsGrading
	default:
		if db.IsPlayerMarket(market) {
			return gradePlayerProp(market, leg, box)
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

func gradePlayerProp(market string, leg LegInput, box *espn.BoxScore) parlay.Result {
	side := strings.ToUpper(strings.TrimSpace(leg.Side))
	if market == "ANYTIME_TD" {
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

	if market == "ANYTIME_TD" {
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

	stat, ok := PlayerMarketStat(market, player)
	if !ok {
		return parlay.NeedsGrading
	}
	return gradeOverUnder(stat, *leg.Line, side)
}

// AnytimeTDCount returns the total non-passing touchdowns scored by p.
// Passing TDs do not count toward anytime TD scorer props.
func AnytimeTDCount(p espn.PlayerBoxStats) int {
	return p.Rushing.RushingTDs + p.Receiving.ReceivingTDs + p.OtherTDs
}

// PlayerMarketStat extracts the box-score stat corresponding to market for p.
func PlayerMarketStat(market string, p espn.PlayerBoxStats) (float64, bool) {
	switch strings.ToUpper(strings.TrimSpace(market)) {
	case "PASS_YDS":
		return float64(p.Passing.PassingYards), true
	case "PASS_TDS":
		return float64(p.Passing.PassingTDs), true
	case "PASS_COMP":
		return float64(p.Passing.Completions), true
	case "PASS_ATT":
		return float64(p.Passing.PassingAttempts), true
	case "PASS_INT":
		return float64(p.Passing.Interceptions), true
	case "PASS_RUSH_YDS":
		return float64(p.Passing.PassingYards + p.Rushing.RushingYards), true
	case "RUSH_YDS":
		return float64(p.Rushing.RushingYards), true
	case "RUSH_ATT":
		return float64(p.Rushing.RushingAttempts), true
	case "LONGEST_RUSH":
		return float64(p.Rushing.LongRushing), true
	case "RUSH_TDS":
		return float64(p.Rushing.RushingTDs), true
	case "REC_YDS":
		return float64(p.Receiving.ReceivingYards), true
	case "RUSH_REC_YDS":
		return float64(p.Rushing.RushingYards + p.Receiving.ReceivingYards), true
	case "RECEPTIONS":
		return float64(p.Receiving.Receptions), true
	case "TARGETS":
		return float64(p.Receiving.Targets), true
	case "LONGEST_REC":
		return float64(p.Receiving.LongReception), true
	case "REC_TDS":
		return float64(p.Receiving.ReceivingTDs), true
	case "ANYTIME_TD":
		return float64(AnytimeTDCount(p)), true
	case "KICKER_PTS":
		pts := p.Kicking.TotalKickingPoints
		if pts == 0 {
			pts = p.Kicking.FieldGoalsMade*3 + p.Kicking.ExtraPointsMade
		}
		return float64(pts), true
	case "FG_MADE":
		return float64(p.Kicking.FieldGoalsMade), true
	case "XP_MADE":
		return float64(p.Kicking.ExtraPointsMade), true
	case "SACKS":
		return p.Defense.Sacks, true
	case "SOLO_TACKLES":
		return float64(p.Defense.SoloTackles), true
	case "TACKLES_ASSISTS":
		return float64(p.Defense.TotalTackles), true
	default:
		return 0, false
	}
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
