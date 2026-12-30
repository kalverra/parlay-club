package record

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/grader"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/market"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
)

// LegFinal is the settled number behind one decided leg and how far it landed
// from the line.
type LegFinal struct {
	// Stat is the final number, such as "BUF 24, MIA 17" or "84 Rec Yds".
	Stat string
	// Gap says how the number landed against the line, such as "Covered by
	// 6.5" or "Missed by 3". It is empty when the market has no gap.
	Gap string
	// Detail is the full box-score line for a player prop, when one exists.
	Detail string
}

// LegFinalFor returns the settled number and gap for one decided leg on a
// final game. It returns false when the leg is undecided, the game is not
// final, a player prop has no completed box score, or the archived numbers
// disagree with the graded result.
func LegFinalFor(leg ProfileLeg, box *espn.BoxScore) (LegFinal, bool) {
	if leg.Result != parlay.Won && leg.Result != parlay.Lost {
		return LegFinal{}, false
	}
	game := leg.Game
	if game == nil || game.Status != db.GameFinal ||
		game.HomeScore == nil || game.AwayScore == nil {
		return LegFinal{}, false
	}

	marketType := strings.ToUpper(strings.TrimSpace(leg.MarketType))
	if marketType == "" || marketType == market.Other {
		return LegFinal{}, false
	}
	isPlayer := market.IsPlayer(marketType)
	if marketType != market.ML && !isPlayer && leg.Line == nil {
		return LegFinal{}, false
	}
	if isPlayer && (box == nil || !box.Completed || !box.HasStats) {
		return LegFinal{}, false
	}

	expected := grader.GradeLeg(grader.LegInput{
		Market:     marketType,
		Team:       leg.Team,
		PlayerID:   leg.PlayerID,
		PlayerName: leg.PlayerName,
		Side:       leg.Side,
		Line:       leg.Line,
	}, grader.GameScore{
		HomeTeam:  game.HomeTeam,
		AwayTeam:  game.AwayTeam,
		HomeScore: game.HomeScore,
		AwayScore: game.AwayScore,
		Final:     true,
	}, box)
	if expected != leg.Result {
		return LegFinal{}, false
	}

	won := leg.Result == parlay.Won
	switch marketType {
	case market.Spread, market.ML:
		return teamLineFinal(marketType, leg, game, won)
	case market.Total:
		total := float64(*game.HomeScore + *game.AwayScore)
		return LegFinal{
			Stat: formatFinalNumber(total) + " pts",
			Gap:  gapText(won, math.Abs(total-*leg.Line)),
		}, true
	case market.TeamTotal:
		teamScore, _, ok := profileTeamScores(leg.Team, game)
		if !ok {
			return LegFinal{}, false
		}
		return LegFinal{
			Stat: fmt.Sprintf("%s %d pts", teamLabel(leg.Team), teamScore),
			Gap:  gapText(won, math.Abs(float64(teamScore)-*leg.Line)),
		}, true
	default:
		return playerPropFinal(marketType, leg, box, won)
	}
}

func teamLineFinal(
	marketType string,
	leg ProfileLeg,
	game *ProfileGame,
	won bool,
) (LegFinal, bool) {
	teamScore, oppScore, ok := profileTeamScores(leg.Team, game)
	if !ok {
		return LegFinal{}, false
	}
	opponent, ok := opponentTeam(leg.Team, game)
	if !ok {
		return LegFinal{}, false
	}
	stat := fmt.Sprintf("%s %d, %s %d", teamLabel(leg.Team), teamScore, opponent, oppScore)

	margin := float64(teamScore - oppScore)
	if marketType == market.Spread {
		margin += *leg.Line
	}
	gap := math.Abs(margin)
	if gap == 0 {
		return LegFinal{}, false
	}
	if marketType == market.ML {
		verb := "Won"
		if !won {
			verb = "Lost"
		}
		return LegFinal{Stat: stat, Gap: verb + " by " + formatFinalNumber(gap)}, true
	}
	verb := "Covered"
	if !won {
		verb = "Missed"
	}
	return LegFinal{Stat: stat, Gap: verb + " by " + formatFinalNumber(gap)}, true
}

func playerPropFinal(
	marketType string,
	leg ProfileLeg,
	box *espn.BoxScore,
	won bool,
) (LegFinal, bool) {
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
		return LegFinal{}, false
	}

	if marketType == market.AnytimeTD {
		scores := grader.AnytimeTDCount(player)
		unit := "TD"
		if scores != 1 {
			unit = "TDs"
		}
		gap := "No TD"
		if scores > 0 {
			gap = "Scored"
		}
		return LegFinal{
			Stat:   fmt.Sprintf("%d %s", scores, unit),
			Gap:    gap,
			Detail: progress.FormatPlayerStatLine(player),
		}, true
	}

	stat, ok := grader.PlayerMarketStat(marketType, player)
	if !ok {
		return LegFinal{}, false
	}
	final := LegFinal{
		Stat:   fmt.Sprintf("%s %s", formatFinalNumber(stat), market.ShortLabel(marketType)),
		Detail: progress.FormatPlayerStatLine(player),
	}
	if leg.Line != nil {
		final.Gap = gapText(won, math.Abs(stat-*leg.Line))
	}
	return final, true
}

func gapText(won bool, gap float64) string {
	if gap <= 0 || math.IsNaN(gap) || math.IsInf(gap, 0) {
		return ""
	}
	verb := "Cleared"
	if !won {
		verb = "Missed"
	}
	return verb + " by " + formatFinalNumber(gap)
}

func teamLabel(team string) string {
	return strings.ToUpper(strings.TrimSpace(team))
}

func formatFinalNumber(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}
