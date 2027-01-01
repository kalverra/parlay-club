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
	StatsCueGameEnv  StatsCueKind = "game_env"
	StatsCueRedZone  StatsCueKind = "red_zone"
)

// StatsCue is one favorable research cue behind a Promising Picks row. The
// matching signal field is populated for the cue's kind.
type StatsCue struct {
	Kind        StatsCueKind
	L5          signals.L5Signal
	Opportunity signals.OpportunitySignal
	Defense     signals.DefenseSignal
	Out         []string
	Env         signals.GameEnvSignal
	RedZone     signals.RedZoneSignal
}

// RowStatsCues returns the favorable cached deterministic research cues for a
// board row in a fixed order: last five, usage, defense, teammate out, game
// environment (pace/pass-rate/weather), and red-zone role.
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
	if env, ok := signals.GameEnvironment(row.Market, row.Team, row.Side, game); ok {
		cues = append(cues, StatsCue{Kind: StatsCueGameEnv, Env: env})
	}
	if rz, ok := signals.RedZoneRole(row.Market, row.Side, stats); ok {
		cues = append(cues, StatsCue{Kind: StatsCueRedZone, RedZone: rz})
	}
	return cues
}

// RowStory returns the lead narrative angle and deterministic ranking score
// for a Promising Picks row.
func RowStory(row Row, stats analyzer.PlayerStats, cues []StatsCue) signals.Story {
	l5, l5OK := signals.L5(row.Market, row.Side, row.Line, stats)
	var hasOpp, hasDef, hasVacated, hasEnv, hasRZ bool
	for _, cue := range cues {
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
		case StatsCueLastFive:
		}
	}
	return signals.ClassifyStory(len(cues), l5, l5OK, hasOpp, hasDef, hasVacated, hasEnv, hasRZ)
}

// RowHasStatsEdge reports whether a board row qualifies for Promising Picks:
// either at least two independent favorable cues agree (not on a hot 4/5 or 5/5
// streak), or it is a Bounce-back spot (cold L5 with favorable usage or
// defense). Rip Off prices with both DraftKings and FanDuel quotes are
// always excluded.
func RowHasStatsEdge(row Row, game analyzer.Game, stats analyzer.PlayerStats) bool {
	if row.Market == "" || row.Market == "OTHER" {
		return false
	}
	ripOff := row.Report.Value.Tag == analyzer.PriceTagRipOff && row.DK != nil && row.FD != nil
	if ripOff {
		return false
	}
	cues := RowStatsCues(row, game, stats)
	l5, l5OK := signals.L5(row.Market, row.Side, row.Line, stats)
	if signals.IsPromisingGate(len(cues), false, l5, l5OK) {
		return true
	}
	story := RowStory(row, stats, cues)
	return story.Kind == signals.StoryBounceBack
}
