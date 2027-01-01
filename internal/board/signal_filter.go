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

// StatsCueKind names one favorable deterministic research cue.
type StatsCueKind string

// The favorable stats cues in the order RowStatsCues returns them.
const (
	StatsCueLastFive StatsCueKind = "last_five"
	StatsCueUsage    StatsCueKind = "usage"
	StatsCueDefense  StatsCueKind = "defense"
	StatsCueVacated  StatsCueKind = "vacated"
)

// StatsCue is one favorable research cue behind a Promising Picks row. The
// matching signal field is populated for the cue's kind.
type StatsCue struct {
	Kind        StatsCueKind
	L5          signals.L5Signal
	Opportunity signals.OpportunitySignal
	Defense     signals.DefenseSignal
	Out         []string
}

// RowStatsCues returns the favorable cached deterministic research cues for a
// board row in a fixed order: last five, usage, defense, teammate out.
func RowStatsCues(row Row, game analyzer.Game, stats analyzer.PlayerStats) []StatsCue {
	if row.Market == "" || row.Market == "OTHER" {
		return nil
	}
	var cues []StatsCue
	if l5, ok := signals.L5(row.Market, row.Side, row.Line, stats); ok && l5.Favorable {
		cues = append(cues, StatsCue{Kind: StatsCueLastFive, L5: l5})
	}
	if opp, ok := signals.Opportunity(row.Market, row.Side, stats); ok && opp.Favorable {
		cues = append(cues, StatsCue{Kind: StatsCueUsage, Opportunity: opp})
	}
	if def, ok := signals.DefenseMatchup(row.Market, row.Team, row.Side, game); ok && def.Tone == "positive" {
		cues = append(cues, StatsCue{Kind: StatsCueDefense, Defense: def})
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
		cues = append(cues, StatsCue{Kind: StatsCueVacated, Out: names})
	}
	return cues
}

// RowHasStatsEdge reports whether a board row qualifies for Promising Picks:
// at least two independent cached deterministic research signals agree, the
// price is not tagged Rip Off (with both DraftKings and FanDuel quotes), and
// the player is not on a hot L5 streak (4/5 or 5/5 hits).
func RowHasStatsEdge(row Row, game analyzer.Game, stats analyzer.PlayerStats) bool {
	if row.Market == "" || row.Market == "OTHER" {
		return false
	}
	ripOff := row.Report.Value.Tag == analyzer.PriceTagRipOff && row.DK != nil && row.FD != nil
	cues := RowStatsCues(row, game, stats)
	l5, l5OK := signals.L5(row.Market, row.Side, row.Line, stats)
	return signals.IsPromisingGate(len(cues), ripOff, l5, l5OK)
}
