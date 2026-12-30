package board

import (
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/market"
)

const signalL5MaxBars = 5

func countSignals(rows []Row) (ev, goodPrice, stats int) {
	for _, row := range rows {
		if row.MatchesSignal(SignalEV) {
			ev++
		}
		if row.MatchesSignal(SignalGoodPrice) {
			goodPrice++
		}
		if row.MatchesSignal(SignalStats) {
			stats++
		}
	}
	return ev, goodPrice, stats
}

func filterCardsBySignal(
	cards []GameCard,
	signal SignalFilter,
	rowsByGame map[string][]Row,
) []GameCard {
	if signal == SignalNone {
		return cards
	}
	out := make([]GameCard, 0, len(cards))
	for _, card := range cards {
		if gameHasUnpickedSignal(rowsByGame[card.ID], signal) {
			out = append(out, card)
		}
	}
	return out
}

func gameHasUnpickedSignal(rows []Row, signal SignalFilter) bool {
	for _, row := range rows {
		if row.Picked == 0 && row.MatchesSignal(signal) {
			return true
		}
	}
	return false
}

func lookupRowStats(row Row, all map[string]analyzer.PlayerStats) analyzer.PlayerStats {
	if len(all) == 0 {
		return analyzer.PlayerStats{}
	}
	if row.PlayerID != "" {
		if s, ok := all[row.PlayerID]; ok {
			return s
		}
	}
	if row.PlayerName != "" {
		if s, ok := all[db.NormalizePlayerName(row.PlayerName)]; ok {
			return s
		}
	}
	return analyzer.PlayerStats{}
}

// RowHasStatsEdge reports whether cached deterministic research signals back a
// board row: a favorable L5 hit rate, favorable actual-vs-expected usage, a
// positive opponent EPA matchup, or same-position vacated usage. It mirrors
// internal/research's Best Fits proof rules without any database work.
func RowHasStatsEdge(row Row, game analyzer.Game, stats analyzer.PlayerStats) bool {
	if row.Market == "" || row.Market == "OTHER" {
		return false
	}
	return l5SignalFavorable(row, stats) ||
		opportunitySignalFavorable(row, stats) ||
		defenseSignalPositive(row, game) ||
		vacatedUsageSignal(row, game, stats)
}

func l5SignalFavorable(row Row, stats analyzer.PlayerStats) bool {
	if row.Line == nil || len(stats.Games) == 0 {
		return false
	}
	series := stats.Games[row.Market]
	if len(series) < 2 {
		return false
	}
	n := min(len(series), signalL5MaxBars)
	vals := series[:n]
	line := *row.Line
	isUnder := strings.EqualFold(row.Side, "UNDER")
	hits := 0
	for _, v := range vals {
		if isUnder {
			if v < line {
				hits++
			}
		} else if v > line {
			hits++
		}
	}
	median := analyzer.Median(vals)
	favorable := median > line
	if isUnder {
		favorable = median < line
	}
	if !favorable && n >= 3 && hits >= (n+1)/2 {
		favorable = true
	}
	return favorable
}

func opportunitySignalFavorable(row Row, stats analyzer.PlayerStats) bool {
	ewma := stats.EWMA
	if ewma == nil || ewma.GamesPlayed < 3 {
		return false
	}
	var actual, exp float64
	switch strings.ToUpper(strings.TrimSpace(row.Market)) {
	case market.PassYds:
		actual, exp = ewma.PassYds, ewma.ExpPassYds
	case market.RushYds:
		actual, exp = ewma.RushYds, ewma.ExpRushYds
	case market.RecYds:
		actual, exp = ewma.RecYds, ewma.ExpRecYds
	case market.RushRecYds:
		actual, exp = ewma.RushYds+ewma.RecYds, ewma.ExpRushYds+ewma.ExpRecYds
	case market.Receptions:
		actual, exp = ewma.Receptions, ewma.ExpReceptions
	case market.PassTDs:
		actual, exp = ewma.PassTDs, ewma.ExpPassTDs
	case market.RushTDs:
		actual, exp = ewma.RushTDs, ewma.ExpRushTDs
	case market.RecTDs:
		actual, exp = ewma.RecTDs, ewma.ExpRecTDs
	case market.AnytimeTD:
		actual, exp = ewma.RushTDs+ewma.RecTDs, ewma.ExpRushTDs+ewma.ExpRecTDs
	default:
		return false
	}
	if exp <= 0 {
		return false
	}
	isUnder := strings.EqualFold(row.Side, "UNDER")
	favorable := exp > actual
	if isUnder {
		favorable = actual > exp
	}
	return favorable
}

func defenseSignalPositive(row Row, game analyzer.Game) bool {
	if row.Team == "" {
		return false
	}
	_, rank, ok := analyzer.MatchupDefenseRank(row.Market, game.OpponentEPA(row.Team))
	if !ok || rank <= 0 {
		return false
	}
	if strings.EqualFold(row.Side, "UNDER") {
		return rank <= 12
	}
	return rank >= 21
}

func vacatedUsageSignal(row Row, game analyzer.Game, stats analyzer.PlayerStats) bool {
	if !db.IsPlayerMarket(row.Market) || row.Team == "" || strings.EqualFold(row.Side, "UNDER") {
		return false
	}
	pos := db.NormalizePosition(row.Position)
	if pos == "" {
		pos = db.NormalizePosition(stats.Position)
	}
	if pos == "" {
		return false
	}
	for _, inj := range game.Injuries[row.Team] {
		if !isSignalOutStatus(inj.Status) {
			continue
		}
		if db.NormalizePosition(inj.Position) != pos {
			continue
		}
		if row.PlayerID != "" && inj.AthleteID == row.PlayerID {
			continue
		}
		if row.PlayerName != "" && strings.EqualFold(inj.FullName, row.PlayerName) {
			continue
		}
		if inj.FullName != "" {
			return true
		}
	}
	return false
}

func isSignalOutStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "out", "ir", "injured reserve":
		return true
	default:
		return false
	}
}
