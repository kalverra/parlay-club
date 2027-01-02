// Package signals holds the deterministic cached-data predicates shared by the
// pick board and research, so both surfaces agree on what backs a stats edge.
package signals

import (
	"fmt"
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

const (
	// MinOpportunityYdsGap is the minimum absolute yardage gap (yds/g) required
	// for Opportunity to mark a leg favorable.
	MinOpportunityYdsGap = 4.0
	// MinOpportunityTDGap is the minimum absolute touchdown gap (TD/g) required
	// for Opportunity to mark a leg favorable.
	MinOpportunityTDGap = 0.15
	// MinOpportunityRecGap is the minimum absolute receptions gap (rec/g)
	// required for Opportunity to mark a leg favorable.
	MinOpportunityRecGap = 0.4
	// MaxVacatedLineBumpRatio caps how far above a player's EWMA baseline a
	// prop line may already be bumped and still qualify for CueVacated.
	MaxVacatedLineBumpRatio = 1.10
)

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
	diff := expected - actual
	if isUnder {
		diff = actual - expected
	}
	minAbsGap := MinOpportunityYdsGap
	switch {
	case isTD:
		minAbsGap = MinOpportunityTDGap
	case unit == "rec/g":
		minAbsGap = MinOpportunityRecGap
	}
	relGap := diff / expected
	favorable := relGap >= MinOpportunityRelGap && diff >= minAbsGap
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
// listed out, excluding the player themself. When team nflverse usage history
// is attached to injuries, practice-squad, low-usage depth, and stale
// multi-week IR entries are filtered out.
func OutSamePosTeammates(game analyzer.Game, team, pos, playerID, playerName string) []string {
	if team == "" || pos == "" {
		return nil
	}
	var names []string
	for _, inj := range game.Injuries[team] {
		if !IsOutInjuryStatus(inj.Status) {
			continue
		}
		if !analyzer.IsInjuryMeaningfulAndFresh(inj) {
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

// VacatedUsage reports teammates ruled out who vacate meaningful volume for a
// player prop, with the normalized position used to match them. Under bets and
// non-player markets never qualify.
func VacatedUsage(
	marketName, team, side, position, playerID, playerName string,
	game analyzer.Game,
	stats analyzer.PlayerStats,
) (string, []string) {
	return vacatedUsageWithLine(marketName, team, side, position, playerID, playerName, nil, game, stats)
}

func vacatedUsageWithLine(
	marketName, team, side, position, playerID, playerName string,
	line *float64,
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
	if game.HasVacatedHistory[team] {
		imp, ok := game.LookupVacatedImpact(team, playerID, playerName)
		if !ok {
			return pos, nil
		}
		names := vacatedOutForMarket(marketName, pos, imp)
		if len(names) == 0 {
			return pos, nil
		}
		if lineAlreadyBumped(marketName, line, stats) {
			return pos, nil
		}
		return pos, names
	}
	names := OutSamePosTeammates(game, team, pos, playerID, playerName)
	return pos, names
}

func vacatedOutForMarket(marketName, pos string, imp analyzer.VacatedImpact) []string {
	switch strings.ToUpper(strings.TrimSpace(marketName)) {
	case market.RecYds, market.Receptions:
		if imp.Receiving {
			return imp.ReceivingOut
		}
	case market.RushYds, market.RushAtt:
		if imp.Rushing {
			return imp.RushingOut
		}
	case market.RushRecYds:
		if pos == "RB" {
			if imp.Rushing {
				return imp.RushingOut
			}
			if imp.Receiving {
				return imp.ReceivingOut
			}
		} else {
			if imp.Receiving {
				return imp.ReceivingOut
			}
			if imp.Rushing {
				return imp.RushingOut
			}
		}
	}
	return nil
}

func lineAlreadyBumped(marketName string, line *float64, stats analyzer.PlayerStats) bool {
	if line == nil || stats.EWMA == nil || stats.EWMA.GamesPlayed < 2 {
		return false
	}
	var base float64
	switch strings.ToUpper(strings.TrimSpace(marketName)) {
	case market.RecYds:
		base = stats.EWMA.RecYds
	case market.Receptions:
		base = stats.EWMA.Receptions
	case market.RushYds:
		base = stats.EWMA.RushYds
	case market.RushAtt:
		base = stats.EWMA.Carries
	case market.RushRecYds:
		base = stats.EWMA.RushYds + stats.EWMA.RecYds
	default:
		return false
	}
	if base <= 0 {
		return false
	}
	return *line > base*MaxVacatedLineBumpRatio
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

// IsColdL5 reports whether a player has been cold against the line recently
// (at most 1 hit in a 3-5 game sample), flagging a potential bounce-back spot.
func IsColdL5(l5 L5Signal) bool {
	return l5.Total >= 3 && l5.Hits <= 1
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

const (
	// MaxEnvRank is the top-N league rank (1 = fastest / most pass-heavy) for
	// pace and pass-rate environment cues.
	MaxEnvRank = 10
	// MinWindMPH is the outdoor wind threshold for weather Under cues.
	MinWindMPH = 15.0
	// MinPrecipIn is the outdoor precipitation threshold for weather Under cues.
	MinPrecipIn = 0.05
	// MinRedZoneOpps is the EWMA red-zone opportunities per game required for
	// the touchdown red-zone role cue.
	MinRedZoneOpps = 1.5
	// MinNGSSeparation is the minimum average NGS separation (yards) required
	// for the receiving separation context cue.
	MinNGSSeparation = 3.2
	// MinSeparationGames is the minimum games with NGS separation data.
	MinSeparationGames = 3
	// MinRevengeGames is the minimum prior games played for the opposing team
	// required for the Revenge Game context cue.
	MinRevengeGames = 3
)

// GameEnvSignal describes cached pace, pass-rate, or outdoor weather context
// that supports a market side.
type GameEnvSignal struct {
	Kind  string // "pace", "pass_rate", or "weather"
	Label string // short chip label
	Line  string // plain-English reason
}

// GameEnvironment returns cached pace, pass-rate, or outdoor weather context
// supporting marketName and side.
func GameEnvironment(marketName, team, side string, game analyzer.Game) (GameEnvSignal, bool) {
	mkt := strings.ToUpper(strings.TrimSpace(marketName))
	if strings.EqualFold(side, "UNDER") {
		switch mkt {
		case market.PassYds, market.PassTDs, market.RecYds, market.Receptions,
			market.RushRecYds, market.Total, market.KickerPts:
		default:
			return GameEnvSignal{}, false
		}
		if game.Indoor || game.Weather == nil {
			return GameEnvSignal{}, false
		}
		if game.Weather.WindMPH >= MinWindMPH {
			return GameEnvSignal{
				Kind:  "weather",
				Label: fmt.Sprintf("%.0f mph", game.Weather.WindMPH),
				Line:  fmt.Sprintf("Windy %.0f mph outdoors", game.Weather.WindMPH),
			}, true
		}
		if game.Weather.PrecipIn >= MinPrecipIn {
			return GameEnvSignal{
				Kind:  "weather",
				Label: "Wet",
				Line:  "Rain/snow forecast outdoors",
			}, true
		}
		return GameEnvSignal{}, false
	}

	teamEPA := game.TeamEPA(team)
	oppEPA := game.OpponentEPA(team)
	switch mkt {
	case market.PassYds, market.PassTDs, market.RecYds, market.Receptions:
		if teamEPA != nil && teamEPA.PassRateRank >= 1 && teamEPA.PassRateRank <= MaxEnvRank {
			return GameEnvSignal{
				Kind:  "pass_rate",
				Label: fmt.Sprintf("Pass #%d", teamEPA.PassRateRank),
				Line:  fmt.Sprintf("Pass-heavy offense (#%d)", teamEPA.PassRateRank),
			}, true
		}
		return paceSignal(teamEPA, oppEPA)
	case market.RushYds, market.RushAtt, market.RushRecYds, market.RushTDs, market.RecTDs, market.AnytimeTD:
		return paceSignal(teamEPA, oppEPA)
	case market.Total:
		if game.HomeEPA != nil && game.AwayEPA != nil &&
			game.HomeEPA.PlaysPerGameRank >= 1 && game.HomeEPA.PlaysPerGameRank <= MaxEnvRank &&
			game.AwayEPA.PlaysPerGameRank >= 1 && game.AwayEPA.PlaysPerGameRank <= MaxEnvRank {
			avg := (game.HomeEPA.PlaysPerGameRank + game.AwayEPA.PlaysPerGameRank) / 2
			return GameEnvSignal{
				Kind:  "pace",
				Label: fmt.Sprintf("Pace #%d", avg),
				Line:  "Both teams play fast",
			}, true
		}
		return GameEnvSignal{}, false
	default:
		return GameEnvSignal{}, false
	}
}

func paceSignal(teamEPA, oppEPA *analyzer.TeamDefenseProfile) (GameEnvSignal, bool) {
	if teamEPA != nil && teamEPA.PlaysPerGameRank >= 1 && teamEPA.PlaysPerGameRank <= MaxEnvRank {
		return GameEnvSignal{
			Kind:  "pace",
			Label: fmt.Sprintf("Pace #%d", teamEPA.PlaysPerGameRank),
			Line:  fmt.Sprintf("Fast-paced offense (#%d)", teamEPA.PlaysPerGameRank),
		}, true
	}
	if oppEPA != nil && oppEPA.PlaysPerGameRank >= 1 && oppEPA.PlaysPerGameRank <= MaxEnvRank {
		return GameEnvSignal{
			Kind:  "pace",
			Label: fmt.Sprintf("Pace #%d", oppEPA.PlaysPerGameRank),
			Line:  fmt.Sprintf("Fast-paced opponent (#%d)", oppEPA.PlaysPerGameRank),
		}, true
	}
	return GameEnvSignal{}, false
}

// RedZoneSignal reports a player's red-zone role for touchdown markets.
type RedZoneSignal struct {
	RZOpps float64
}

// RedZoneRole reports whether a player has a meaningful red-zone workload
// (EWMA RZOpps >= MinRedZoneOpps over >= 3 games) for touchdown props.
func RedZoneRole(marketName, side string, stats analyzer.PlayerStats) (RedZoneSignal, bool) {
	if strings.EqualFold(side, "UNDER") || stats.EWMA == nil || stats.EWMA.GamesPlayed < 3 {
		return RedZoneSignal{}, false
	}
	switch strings.ToUpper(strings.TrimSpace(marketName)) {
	case market.AnytimeTD, market.RushTDs, market.RecTDs:
	default:
		return RedZoneSignal{}, false
	}
	if stats.EWMA.RZOpps < MinRedZoneOpps {
		return RedZoneSignal{}, false
	}
	return RedZoneSignal{RZOpps: stats.EWMA.RZOpps}, true
}

// SeparationSignal reports a pass-catcher's NGS average separation.
type SeparationSignal struct {
	AvgYards float64
	Games    int
}

// Separation reports whether a pass-catcher averages at least MinNGSSeparation
// yards of separation over at least MinSeparationGames for receiving OVER props.
func Separation(marketName, side string, stats analyzer.PlayerStats) (SeparationSignal, bool) {
	if strings.EqualFold(side, "UNDER") ||
		stats.SeparationGames < MinSeparationGames ||
		stats.AvgSeparation < MinNGSSeparation {
		return SeparationSignal{}, false
	}
	switch strings.ToUpper(strings.TrimSpace(marketName)) {
	case market.RecYds, market.Receptions, market.RecTDs:
		return SeparationSignal{AvgYards: stats.AvgSeparation, Games: stats.SeparationGames}, true
	default:
		return SeparationSignal{}, false
	}
}

// RevengeSignal reports a player facing a former team they played meaningful
// games for in prior seasons.
type RevengeSignal struct {
	Opponent   string
	PriorGames int
}

// Revenge reports whether a player prop OVER/YES faces an opponent the player
// appeared in at least MinRevengeGames for.
func Revenge(marketName, team, side string, game analyzer.Game, stats analyzer.PlayerStats) (RevengeSignal, bool) {
	if !db.IsPlayerMarket(marketName) || team == "" || strings.EqualFold(side, "UNDER") || len(stats.FormerTeams) == 0 {
		return RevengeSignal{}, false
	}
	opponent := ""
	switch team {
	case game.Home:
		opponent = game.Away
	case game.Away:
		opponent = game.Home
	default:
		return RevengeSignal{}, false
	}
	if opponent == "" || opponent == team {
		return RevengeSignal{}, false
	}
	priorGames := stats.FormerTeams[opponent]
	if priorGames < MinRevengeGames {
		return RevengeSignal{}, false
	}
	return RevengeSignal{Opponent: opponent, PriorGames: priorGames}, true
}

// StoryKind names the lead narrative angle for a Promising Picks row.
type StoryKind string

// Named story angles ordered by narrative strength.
const (
	StoryBounceBack StoryKind = "bounce_back"
	StoryCoolOff    StoryKind = "cool_off"
	StoryNextManUp  StoryKind = "next_man_up"
	StoryDueVolume  StoryKind = "due_volume"
	StoryToughSpot  StoryKind = "tough_spot"
	StoryRedZone    StoryKind = "red_zone"
	StoryEnvFunnel  StoryKind = "env_funnel"
)

// StoryOrder lists the named story angles in canonical display order.
var StoryOrder = []StoryKind{
	StoryBounceBack,
	StoryCoolOff,
	StoryNextManUp,
	StoryDueVolume,
	StoryToughSpot,
	StoryRedZone,
	StoryEnvFunnel,
}

// ParseStoryKind normalizes a raw story filter string, returning empty when
// unrecognized.
func ParseStoryKind(raw string) StoryKind {
	switch StoryKind(strings.ToLower(strings.TrimSpace(raw))) {
	case StoryBounceBack:
		return StoryBounceBack
	case StoryCoolOff:
		return StoryCoolOff
	case StoryNextManUp:
		return StoryNextManUp
	case StoryDueVolume:
		return StoryDueVolume
	case StoryToughSpot:
		return StoryToughSpot
	case StoryRedZone:
		return StoryRedZone
	case StoryEnvFunnel:
		return StoryEnvFunnel
	default:
		return ""
	}
}

// StoryLabel returns the display label for a named story angle.
func StoryLabel(kind StoryKind) string {
	switch kind {
	case StoryBounceBack:
		return "Bounce-back"
	case StoryCoolOff:
		return "Cool-off"
	case StoryNextManUp:
		return "Next man up"
	case StoryDueVolume:
		return "Due for volume"
	case StoryToughSpot:
		return "Tough spot"
	case StoryRedZone:
		return "Red-zone role"
	case StoryEnvFunnel:
		return "Game script"
	default:
		return ""
	}
}

// CueKind names one favorable deterministic research cue.
type CueKind string

// The favorable stats cues in the order EvaluatePromising returns them.
const (
	CueLastFive   CueKind = "last_five"
	CueUsage      CueKind = "usage"
	CueDefense    CueKind = "defense"
	CueVacated    CueKind = "vacated"
	CueGameEnv    CueKind = "game_env"
	CueRedZone    CueKind = "red_zone"
	CueSeparation CueKind = "separation"
	CueRevenge    CueKind = "revenge"
)

// IsQualifyingCue reports whether kind counts toward the two-cue Promising
// Picks gate. Last 5, Game script, NGS separation, and Revenge game are
// context-only cues: they display on qualifying rows without widening the gate.
func IsQualifyingCue(kind CueKind) bool {
	switch kind {
	case CueUsage, CueDefense, CueVacated, CueRedZone:
		return true
	default:
		return false
	}
}

// Cue is one favorable research cue behind a Promising Picks evaluation. The
// matching signal field is populated for the cue's kind.
type Cue struct {
	Kind        CueKind
	L5          L5Signal
	Opportunity OpportunitySignal
	Defense     DefenseSignal
	Out         []string
	Env         GameEnvSignal
	RedZone     RedZoneSignal
	Separation  SeparationSignal
	Revenge     RevengeSignal
}

// LegInput holds the leg fields required to evaluate Promising Picks cues,
// narrative story, and qualification gate.
type LegInput struct {
	Market     string
	Team       string
	Side       string
	Position   string
	PlayerID   string
	PlayerName string
	Line       *float64
}

// PromisingEval is the complete single-pass Promising Picks evaluation for a
// leg.
type PromisingEval struct {
	L5        L5Signal
	L5OK      bool
	Cues      []Cue
	Story     Story
	Promising bool
}

// EvaluatePromising computes L5 once, evaluates all six favorable cues in
// fixed order (last_five, usage, defense, vacated, game_env, red_zone),
// classifies the lead story, and evaluates the Promising Picks gate
// (including the Bounce-back exception).
func EvaluatePromising(in LegInput, game analyzer.Game, stats analyzer.PlayerStats, ripOff bool) PromisingEval {
	if in.Market == "" || in.Market == market.Other {
		return PromisingEval{}
	}
	l5, l5OK := L5(in.Market, in.Side, in.Line, stats)
	var cues []Cue
	var hasOpp, hasDef, hasVacated, hasEnv, hasRZ bool
	if l5OK && l5.Favorable {
		cues = append(cues, Cue{Kind: CueLastFive, L5: l5})
	}
	if opp, ok := Opportunity(in.Market, in.Side, stats); ok && opp.Favorable {
		hasOpp = true
		cues = append(cues, Cue{Kind: CueUsage, Opportunity: opp})
	}
	if def, ok := DefenseMatchup(in.Market, in.Team, in.Side, game); ok && def.Tone == "positive" {
		hasDef = true
		cues = append(cues, Cue{Kind: CueDefense, Defense: def})
	}
	if _, names := vacatedUsageWithLine(
		in.Market,
		in.Team,
		in.Side,
		in.Position,
		in.PlayerID,
		in.PlayerName,
		in.Line,
		game,
		stats,
	); len(names) > 0 {
		hasVacated = true
		cues = append(cues, Cue{Kind: CueVacated, Out: names})
	}
	if env, ok := GameEnvironment(in.Market, in.Team, in.Side, game); ok {
		hasEnv = true
		cues = append(cues, Cue{Kind: CueGameEnv, Env: env})
	}
	if rz, ok := RedZoneRole(in.Market, in.Side, stats); ok {
		hasRZ = true
		cues = append(cues, Cue{Kind: CueRedZone, RedZone: rz})
	}
	if sep, ok := Separation(in.Market, in.Side, stats); ok {
		cues = append(cues, Cue{Kind: CueSeparation, Separation: sep})
	}
	if rev, ok := Revenge(in.Market, in.Team, in.Side, game, stats); ok {
		cues = append(cues, Cue{Kind: CueRevenge, Revenge: rev})
	}
	qualifyingCount := 0
	for _, cue := range cues {
		if IsQualifyingCue(cue.Kind) {
			qualifyingCount++
		}
	}
	story := ClassifyStoryForSide(in.Side, qualifyingCount, l5, l5OK, hasOpp, hasDef, hasVacated, hasEnv, hasRZ)
	promising := !ripOff && (IsPromisingGate(qualifyingCount, false, l5, l5OK) ||
		story.Kind == StoryBounceBack || story.Kind == StoryCoolOff)
	return PromisingEval{
		L5:        l5,
		L5OK:      l5OK,
		Cues:      cues,
		Story:     story,
		Promising: promising,
	}
}

// Story pairs a short display label with a deterministic ranking score.
type Story struct {
	Kind  StoryKind
	Label string
	Score int
}

// ClassifyStory picks the strongest readable story label and score for an OVER
// Promising Picks leg from its already-computed deterministic signals.
func ClassifyStory(
	cueCount int,
	l5 L5Signal,
	l5OK bool,
	hasOpp, hasDef, hasVacated, hasEnv, hasRZ bool,
) Story {
	return ClassifyStoryForSide("OVER", cueCount, l5, l5OK, hasOpp, hasDef, hasVacated, hasEnv, hasRZ)
}

// ClassifyStoryForSide picks the strongest readable story label and score for a
// Promising Picks leg, choosing side-appropriate labels for UNDER regressions.
func ClassifyStoryForSide(
	side string,
	cueCount int,
	l5 L5Signal,
	l5OK bool,
	hasOpp, hasDef, hasVacated, hasEnv, hasRZ bool,
) Story {
	isUnder := strings.EqualFold(strings.TrimSpace(side), "UNDER")
	var story Story
	switch {
	case l5OK && IsColdL5(l5) && (hasOpp || hasDef):
		if isUnder {
			story = Story{Kind: StoryCoolOff, Label: "Cool-off", Score: 40}
		} else {
			story = Story{Kind: StoryBounceBack, Label: "Bounce-back", Score: 40}
		}
	case hasVacated && (hasDef || hasOpp):
		story = Story{Kind: StoryNextManUp, Label: "Next man up", Score: 35}
	case hasOpp && hasDef:
		if isUnder {
			story = Story{Kind: StoryToughSpot, Label: "Tough spot", Score: 30}
		} else {
			story = Story{Kind: StoryDueVolume, Label: "Due for volume", Score: 30}
		}
	case hasRZ:
		story = Story{Kind: StoryRedZone, Label: "Red-zone role", Score: 25}
	case hasEnv:
		story = Story{Kind: StoryEnvFunnel, Label: "Game script", Score: 20}
	}
	story.Score += cueCount * 5
	if cueCount >= 3 {
		story.Score += 5
	}
	return story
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
