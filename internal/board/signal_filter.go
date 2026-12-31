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

// RowHasStatsEdge reports whether at least two independent cached deterministic
// research signals agree in favor of a board row (and the price is not tagged
// Rip Off): favorable L5 hit rate, favorable actual-vs-expected usage, a
// positive opponent EPA matchup, or same-position vacated usage. Requiring two
// signals keeps Stats Edge selective rather than lighting up on a single cue
// the market already prices in.
func RowHasStatsEdge(row Row, game analyzer.Game, stats analyzer.PlayerStats) bool {
	if row.Market == "" || row.Market == "OTHER" {
		return false
	}
	if row.Report.Value.Tag == analyzer.PriceTagRipOff && row.DK != nil && row.FD != nil {
		return false
	}
	count := 0
	if l5, ok := signals.L5(row.Market, row.Side, row.Line, stats); ok && l5.Favorable {
		count++
	}
	if opp, ok := signals.Opportunity(row.Market, row.Side, stats); ok && opp.Favorable {
		count++
	}
	if def, ok := signals.DefenseMatchup(row.Market, row.Team, row.Side, game); ok && def.Tone == "positive" {
		count++
	}
	if _, names := signals.VacatedUsage(
		row.Market,
		row.Team,
		row.Side,
		row.Position,
		row.PlayerID,
		row.PlayerName,
		game,
		stats,
	); len(names) > 0 {
		count++
	}
	return count >= 2
}
