// Package signals holds the deterministic cached-data predicates shared by the
// pick board and research, so both surfaces agree on what backs a stats edge.
package signals

import (
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/market"
)

// L5MaxBars caps how many recent game logs an L5 trend reads.
const L5MaxBars = 5

// MinOpportunityRelGap is the minimum relative difference between expected
// and actual EWMA output required for Opportunity to mark a leg favorable.
const MinOpportunityRelGap = 0.10

// L5Signal is a player's recent form against a line.
type L5Signal struct {
	Series    []float64 // oldest -> newest, capped at L5MaxBars
	Median    float64
	Hits      int
	Total     int
	Favorable bool
}

// L5 computes a player's last-five hitting trend against line for market and
// side. It returns false when the line or series is too thin to judge.
func L5(marketName, side string, line *float64, stats analyzer.PlayerStats) (L5Signal, bool) {
	if line == nil || len(stats.Games) == 0 {
		return L5Signal{}, false
	}
	series := stats.Games[marketName]
	if len(series) < 2 {
		return L5Signal{}, false
	}
	n := min(len(series), L5MaxBars)
	vals := make([]float64, n)
	for i := range n {
		vals[n-1-i] = series[i]
	}

	value := *line
	isUnder := strings.EqualFold(side, "UNDER")
	hits := 0
	for _, v := range vals {
		if isUnder {
			if v < value {
				hits++
			}
		} else if v > value {
			hits++
		}
	}
	med := analyzer.Median(vals)
	favorable := med > value
	if isUnder {
		favorable = med < value
	}
	if !favorable && n >= 3 && hits >= (n+1)/2 {
		favorable = true
	}
	return L5Signal{
		Series:    vals,
		Median:    med,
		Hits:      hits,
		Total:     n,
		Favorable: favorable,
	}, true
}

// OpportunitySignal compares a player's actual recent output against expected
// opportunity for a market.
type OpportunitySignal struct {
	Actual      float64
	Expected    float64
	Label       string
	Unit        string
	IsTD        bool
	IncludeCPOE bool
	IncludeWOPR bool
	Favorable   bool
}

// Opportunity computes actual-vs-expected usage for market and side. It
// returns false when EWMA usage is missing or the market has no expectation.
func Opportunity(marketName, side string, stats analyzer.PlayerStats) (OpportunitySignal, bool) {
	ewma := stats.EWMA
	if ewma == nil || ewma.GamesPlayed < 3 {
		return OpportunitySignal{}, false
	}
	var actual, expected float64
	var label, unit string
	var isTD, includeCPOE, includeWOPR bool
	switch strings.ToUpper(strings.TrimSpace(marketName)) {
	case market.PassYds:
		actual, expected, label, unit, includeCPOE = ewma.PassYds, ewma.ExpPassYds, "xYds", "yds/g", true
	case market.RushYds:
		actual, expected, label, unit = ewma.RushYds, ewma.ExpRushYds, "xYds", "yds/g"
	case market.RecYds:
		actual, expected, label, unit, includeWOPR = ewma.RecYds, ewma.ExpRecYds, "xYds", "yds/g", true
	case market.RushRecYds:
		actual, expected, label, unit = ewma.RushYds+ewma.RecYds, ewma.ExpRushYds+ewma.ExpRecYds, "xYds", "yds/g"
	case market.Receptions:
		actual, expected, label, unit, includeWOPR = ewma.Receptions, ewma.ExpReceptions, "xRec", "rec/g", true
	case market.PassTDs:
		actual, expected, label, unit, isTD, includeCPOE = ewma.PassTDs, ewma.ExpPassTDs, "xTD", "TD/g", true, true
	case market.RushTDs:
		actual, expected, label, unit, isTD = ewma.RushTDs, ewma.ExpRushTDs, "xTD", "TD/g", true
	case market.RecTDs:
		actual, expected, label, unit, isTD, includeWOPR = ewma.RecTDs, ewma.ExpRecTDs, "xTD", "TD/g", true, true
	case market.AnytimeTD:
		actual, expected, label, unit, isTD = ewma.RushTDs+ewma.RecTDs, ewma.ExpRushTDs+ewma.ExpRecTDs, "xTD", "TD/g", true
	default:
		return OpportunitySignal{}, false
	}
	if expected <= 0 {
		return OpportunitySignal{}, false
	}
	isUnder := strings.EqualFold(side, "UNDER")
	relGap := (expected - actual) / expected
	if isUnder {
		relGap = (actual - expected) / expected
	}
	favorable := relGap >= MinOpportunityRelGap
	return OpportunitySignal{
		Actual:      actual,
		Expected:    expected,
		Label:       label,
		Unit:        unit,
		IsTD:        isTD,
		IncludeCPOE: includeCPOE,
		IncludeWOPR: includeWOPR,
		Favorable:   favorable,
	}, true
}

// DefenseSignal is the opposing defense matchup a row faces.
type DefenseSignal struct {
	Split    string
	Rank     int
	Opponent string
	Tone     string // "positive", "warning", or ""
}

// DefenseMatchup resolves the opposing defense's rank and whether it helps the
// row's side. It returns false when the game lacks a usable EPA profile.
func DefenseMatchup(marketName, team, side string, game analyzer.Game) (DefenseSignal, bool) {
	if team == "" {
		return DefenseSignal{}, false
	}
	split, rank, ok := analyzer.MatchupDefenseRank(marketName, game.OpponentEPA(team))
	if !ok || rank <= 0 {
		return DefenseSignal{}, false
	}
	opponent := ""
	switch team {
	case game.Home:
		opponent = game.Away
	case game.Away:
		opponent = game.Home
	}
	tone := ""
	if strings.EqualFold(side, "UNDER") {
		switch {
		case rank <= 12:
			tone = "positive"
		case rank >= 21:
			tone = "warning"
		}
	} else {
		switch {
		case rank >= 21:
			tone = "positive"
		case rank <= 12:
			tone = "warning"
		}
	}
	return DefenseSignal{
		Split:    split,
		Rank:     rank,
		Opponent: opponent,
		Tone:     tone,
	}, true
}

// OutSamePosTeammates lists up to two same-position teammates on team who are
// listed out, excluding the player themself.
func OutSamePosTeammates(game analyzer.Game, team, pos, playerID, playerName string) []string {
	if team == "" || pos == "" {
		return nil
	}
	var names []string
	for _, inj := range game.Injuries[team] {
		if !IsOutInjuryStatus(inj.Status) {
			continue
		}
		if db.NormalizePosition(inj.Position) != pos {
			continue
		}
		if playerID != "" && inj.AthleteID == playerID {
			continue
		}
		if playerName != "" && strings.EqualFold(inj.FullName, playerName) {
			continue
		}
		if inj.FullName == "" {
			continue
		}
		duplicate := slices.Contains(names, inj.FullName)
		if !duplicate {
			names = append(names, inj.FullName)
			if len(names) == 2 {
				break
			}
		}
	}
	return names
}

// VacatedUsage reports same-position teammates ruled out for a player prop,
// with the normalized position used to match them. Under bets and non-player
// markets never qualify.
func VacatedUsage(
	marketName, team, side, position, playerID, playerName string,
	game analyzer.Game,
	stats analyzer.PlayerStats,
) (string, []string) {
	if !db.IsPlayerMarket(marketName) || team == "" || strings.EqualFold(side, "UNDER") {
		return "", nil
	}
	pos := db.NormalizePosition(position)
	if pos == "" {
		pos = db.NormalizePosition(stats.Position)
	}
	names := OutSamePosTeammates(game, team, pos, playerID, playerName)
	return pos, names
}

// LookupPlayerStats finds a row's cached player stats by athlete ID, falling
// back to the normalized player name.
func LookupPlayerStats(playerID, playerName string, all map[string]analyzer.PlayerStats) analyzer.PlayerStats {
	if len(all) == 0 {
		return analyzer.PlayerStats{}
	}
	if playerID != "" {
		if s, ok := all[playerID]; ok {
			return s
		}
	}
	if playerName != "" {
		if s, ok := all[db.NormalizePlayerName(playerName)]; ok {
			return s
		}
	}
	return analyzer.PlayerStats{}
}

// IsHotL5 reports whether a 5-game sample is on a hot streak (4/5 or 5/5 hits)
// that books typically shade into the line.
func IsHotL5(l5 L5Signal) bool {
	return l5.Total == L5MaxBars && l5.Hits >= 4
}

// IsPromisingGate reports whether a leg with cueCount favorable stats cues
// qualifies for Promising Picks.
func IsPromisingGate(cueCount int, ripOff bool, l5 L5Signal, l5OK bool) bool {
	if cueCount < 2 || ripOff {
		return false
	}
	if l5OK && IsHotL5(l5) {
		return false
	}
	return true
}

// IsOutInjuryStatus reports whether an injury status rules a player out.
func IsOutInjuryStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "out", "ir", "injured reserve":
		return true
	default:
		return false
	}
}
