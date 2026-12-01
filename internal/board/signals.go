package board

import (
	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
)

// ApplySignals evaluates open-slip combo warnings for one game's rows and
// returns a copy with Row.ComboWarning populated.
func ApplySignals(_ db.Game, rows []Row, signals BoardSignals) []Row {
	out := make([]Row, len(rows))
	copy(out, rows)
	if len(signals.SlipLegs) == 0 {
		return out
	}
	pickedByKey := pickedLegByLineKey(out)
	for i := range out {
		out[i].ComboWarning = comboWarning(out[i], signals.SlipLegs, pickedByKey[lineKey(out[i])])
	}
	return out
}

// pickedLegByLineKey maps each lineKey to the sole viewer-picked leg ID in that
// group. Groups with zero or multiple picked rows map to <= 0 so only
// unambiguous tap-to-switch targets are treated as replacements.
func pickedLegByLineKey(rows []Row) map[string]int64 {
	byKey := make(map[string]int64, len(rows))
	for _, row := range rows {
		if row.Picked == 0 {
			continue
		}
		key := lineKey(row)
		if _, seen := byKey[key]; seen {
			byKey[key] = -1
			continue
		}
		byKey[key] = row.Picked
	}
	return byKey
}

// comboWarning returns a non-blocking sportsbook combo heads-up message when
// an unpicked board row conflicts with a leg already on the open slip,
// excluding the leg it would replace when switching sides in a line group.
func comboWarning(row Row, slipLegs []analyzer.Leg, replacedID int64) string {
	if row.Picked != 0 || len(slipLegs) == 0 {
		return ""
	}
	candidate := RowToAnalyzerLeg(row)
	if replacedID > 0 {
		candidate.ID = replacedID
	}
	if w, ok := analyzer.CheckComboConflict(candidate, slipLegs); ok {
		return w.Message
	}
	return ""
}

func groupSignalScore(game db.Game, group LineGroup, signals BoardSignals) int {
	if len(signals.TeamEPA) == 0 {
		return 0
	}
	best := 0
	for _, option := range group.Options {
		if score := rowSignalScore(game, option, signals); score > best {
			best = score
		}
	}
	return best
}

func playerSignalScore(game db.Game, player PlayerGroup, signals BoardSignals) int {
	if len(signals.TeamEPA) == 0 {
		return 0
	}
	best := 0
	for _, line := range player.Lines {
		if score := groupSignalScore(game, line, signals); score > best {
			best = score
		}
	}
	return best
}

func rowSignalScore(game db.Game, row Row, signals BoardSignals) int {
	rank := opposingDefenseRank(game.HomeTeam, game.AwayTeam, row, signals.TeamEPA)
	if rank <= 0 {
		return 0
	}
	switch row.Side {
	case "OVER":
		return rank
	case "UNDER":
		return 33 - rank
	default:
		return 0
	}
}

func opposingDefenseRank(home, away string, row Row, teamEPA map[string]*analyzer.TeamDefenseProfile) int {
	if len(teamEPA) == 0 || row.Team == "" {
		return 0
	}
	var opponent string
	switch row.Team {
	case home:
		opponent = away
	case away:
		opponent = home
	default:
		return 0
	}
	_, rank, ok := analyzer.MatchupDefenseRank(row.Market, teamEPA[opponent])
	if !ok {
		return 0
	}
	return rank
}

func rowSelectionKey(row Row) db.SelectionKey {
	return db.SelectionKey{
		GameID:     row.GameID,
		MarketType: row.Market,
		Team:       row.Team,
		PlayerName: row.PlayerName,
		PlayerID:   row.PlayerID,
		Side:       row.Side,
	}
}

func analyzerLegSelectionKey(leg analyzer.Leg) db.SelectionKey {
	return db.SelectionKey{
		GameID:     leg.GameID,
		MarketType: leg.Market,
		Team:       leg.Team,
		PlayerName: leg.PlayerName,
		PlayerID:   leg.PlayerID,
		Side:       leg.Side,
	}
}

func rowMatchesAnalyzerLeg(row Row, leg analyzer.Leg) bool {
	return db.SameSelection(rowSelectionKey(row), analyzerLegSelectionKey(leg))
}
