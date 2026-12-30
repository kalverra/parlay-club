package board

import (
	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/signals"
)

// countSignals tallies unpicked matching rows per signal so the chip counts
// equal what slate and detail filtering can show.
func countSignals(rows []Row) map[SignalFilter]int {
	counts := make(map[SignalFilter]int, len(SignalFilters))
	for _, row := range rows {
		if row.Picked != 0 {
			continue
		}
		for _, signal := range SignalFilters {
			if row.MatchesSignal(signal) {
				counts[signal]++
			}
		}
	}
	return counts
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

// RowHasStatsEdge reports whether cached deterministic research signals back a
// board row: a favorable L5 hit rate, favorable actual-vs-expected usage, a
// positive opponent EPA matchup, or same-position vacated usage. It shares its
// predicates with internal/research so both surfaces agree.
func RowHasStatsEdge(row Row, game analyzer.Game, stats analyzer.PlayerStats) bool {
	if row.Market == "" || row.Market == "OTHER" {
		return false
	}
	if l5, ok := signals.L5(row.Market, row.Side, row.Line, stats); ok && l5.Favorable {
		return true
	}
	if opp, ok := signals.Opportunity(row.Market, row.Side, stats); ok && opp.Favorable {
		return true
	}
	if def, ok := signals.DefenseMatchup(row.Market, row.Team, row.Side, game); ok && def.Tone == "positive" {
		return true
	}
	_, names := signals.VacatedUsage(
		row.Market,
		row.Team,
		row.Side,
		row.Position,
		row.PlayerID,
		row.PlayerName,
		game,
		stats,
	)
	return len(names) > 0
}
