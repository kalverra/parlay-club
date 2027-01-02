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
type StatsCueKind = signals.CueKind

// The favorable stats cues in the order RowStatsCues returns them.
const (
	StatsCueLastFive   = signals.CueLastFive
	StatsCueUsage      = signals.CueUsage
	StatsCueDefense    = signals.CueDefense
	StatsCueVacated    = signals.CueVacated
	StatsCueGameEnv    = signals.CueGameEnv
	StatsCueRedZone    = signals.CueRedZone
	StatsCueSeparation = signals.CueSeparation
	StatsCueRevenge    = signals.CueRevenge
)

// StatsCue is one favorable research cue behind a Promising Picks row. The
// matching signal field is populated for the cue's kind.
type StatsCue = signals.Cue

func rowLegInput(row Row) signals.LegInput {
	return signals.LegInput{
		Market:     row.Market,
		Team:       row.Team,
		Side:       row.Side,
		Position:   row.Position,
		PlayerID:   row.PlayerID,
		PlayerName: row.PlayerName,
		Line:       row.Line,
	}
}

func rowIsRipOff(row Row) bool {
	return row.Report.Value.Tag == analyzer.PriceTagRipOff && row.DK != nil && row.FD != nil
}

// RowStatsCues returns the favorable cached deterministic research cues for a
// board row in a fixed order: last five, usage, defense, teammate out, game
// environment (pace/pass-rate/weather), and red-zone role.
func RowStatsCues(row Row, game analyzer.Game, stats analyzer.PlayerStats) []StatsCue {
	return signals.EvaluatePromising(rowLegInput(row), game, stats, false).Cues
}

// RowStory returns the lead narrative angle and deterministic ranking score
// for a Promising Picks row.
func RowStory(row Row, stats analyzer.PlayerStats, cues []StatsCue) signals.Story {
	l5, l5OK := signals.L5(row.Market, row.Side, row.Line, stats)
	var hasOpp, hasDef, hasVacated, hasEnv, hasRZ bool
	qualifyingCount := 0
	for _, cue := range cues {
		if signals.IsQualifyingCue(cue.Kind) {
			qualifyingCount++
		}
		switch cue.Kind {
		case StatsCueUsage:
			hasOpp = true
		case StatsCueDefense:
			hasDef = true
		case StatsCueVacated:
			hasVacated = true
		case StatsCueGameEnv:
			hasEnv = true
		case StatsCueRedZone:
			hasRZ = true
		case StatsCueLastFive, StatsCueSeparation, StatsCueRevenge:
		}
	}
	return signals.ClassifyStoryForSide(row.Side, qualifyingCount, l5, l5OK, hasOpp, hasDef, hasVacated, hasEnv, hasRZ)
}

// RowHasStatsEdge reports whether a board row qualifies for Promising Picks:
// either at least two independent favorable cues agree (not on a hot 4/5 or 5/5
// streak), or it is a Bounce-back spot (cold L5 with favorable usage or
// defense). Rip Off prices with both DraftKings and FanDuel quotes are
// always excluded.
func RowHasStatsEdge(row Row, game analyzer.Game, stats analyzer.PlayerStats) bool {
	return signals.EvaluatePromising(rowLegInput(row), game, stats, rowIsRipOff(row)).Promising
}
