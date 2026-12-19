package analyzer

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
)

// Market names, matching docs/concepts/slips.md.
const (
	marketSpread         = "SPREAD"
	marketML             = "ML"
	marketTotal          = "TOTAL"
	marketTeamTotal      = "TEAM_TOTAL"
	marketPassYds        = "PASS_YDS"
	marketPassTDs        = "PASS_TDS"
	marketPassComp       = "PASS_COMP"
	marketPassAtt        = "PASS_ATT"
	marketPassInt        = "PASS_INT"
	marketPassRushYds    = "PASS_RUSH_YDS"
	marketRushYds        = "RUSH_YDS"
	marketRushRecYds     = "RUSH_REC_YDS"
	marketRushAtt        = "RUSH_ATT"
	marketLongestRush    = "LONGEST_RUSH"
	marketRushTDs        = "RUSH_TDS"
	marketRecYds         = "REC_YDS"
	marketReceptions     = "RECEPTIONS"
	marketTargets        = "TARGETS"
	marketLongestRec     = "LONGEST_REC"
	marketRecTDs         = "REC_TDS"
	marketAnytimeTD      = "ANYTIME_TD"
	marketKickerPts      = "KICKER_PTS"
	marketFGMade         = "FG_MADE"
	marketXPMade         = "XP_MADE"
	marketSacks          = "SACKS"
	marketSoloTackles    = "SOLO_TACKLES"
	marketTacklesAssists = "TACKLES_ASSISTS"
	marketOther          = "OTHER"
)

// Sides a leg can carry.
const (
	sideOver  = "OVER"
	sideUnder = "UNDER"
	sideYes   = "YES"
)

// Thresholds the construction linter reads.
const (
	blowoutSpread    = -9.5
	trailingSpread   = 4.5
	trailingML       = 175
	middleSpreadMax  = 3.5
	clearFavSpread   = -2.5
	clearFavML       = -140
	dogPassingSpread = 6.5
	floatEps         = 1e-9
)

// Median computes the median of values.
func Median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	middle := len(sorted) / 2
	if len(sorted)%2 == 0 {
		return (sorted[middle-1] + sorted[middle]) / 2
	}
	return sorted[middle]
}

// Mean computes the arithmetic mean of values.
func Mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	var sum float64
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

// MatchupDefenseRank returns the opposing defense's EPA-allowed split ("pass"
// or "rush") and league rank (1..32) for a yardage, TD, or reception market.
func MatchupDefenseRank(market string, oppEPA *TeamDefenseProfile) (split string, rank int, ok bool) {
	if oppEPA == nil {
		return "", 0, false
	}
	switch market {
	case marketPassYds, marketPassTDs, marketPassComp, marketPassAtt, marketPassInt,
		marketRecYds, marketReceptions, marketTargets, marketLongestRec, marketRecTDs:
		if oppEPA.DefPassEPAAllowedRank <= 0 {
			return "", 0, false
		}
		return "pass", oppEPA.DefPassEPAAllowedRank, true
	case marketRushYds, marketRushRecYds, marketRushAtt,
		marketLongestRush, marketRushTDs, marketPassRushYds:
		if oppEPA.DefRushEPAAllowedRank <= 0 {
			return "", 0, false
		}
		return "rush", oppEPA.DefRushEPAAllowedRank, true
	default:
		return "", 0, false
	}
}

// sameGame reports whether both legs are tied to the same known game.
func sameGame(left, right Leg) bool {
	return left.GameID != "" && left.GameID == right.GameID
}

// sameTeam reports whether both legs are about the same known team.
func sameTeam(left, right Leg) bool {
	return left.Team != "" && left.Team == right.Team
}

// samePlayer reports whether both legs name the same player. When either ID is
// missing it falls back to the name; two unknown players are different.
func samePlayer(left, right Leg) bool {
	if left.PlayerID != "" && right.PlayerID != "" {
		return left.PlayerID == right.PlayerID
	}
	if left.PlayerName == "" || right.PlayerName == "" {
		return false
	}
	return left.PlayerName == right.PlayerName
}

// favorite reports a spread with a negative line or a moneyline with negative
// odds.
func favorite(leg Leg) bool {
	switch leg.Market {
	case marketSpread:
		return leg.Line != nil && *leg.Line < 0
	case marketML:
		return leg.Odds < 0
	default:
		return false
	}
}

// clearFavorite narrows favorite to spreads of -2.5 or shorter or moneylines
// of -140 or shorter, skipping near-pick'em lines.
func clearFavorite(leg Leg) bool {
	switch leg.Market {
	case marketSpread:
		return leg.Line != nil && *leg.Line <= clearFavSpread+lineMatchEpsilon
	case marketML:
		return leg.Odds <= clearFavML
	default:
		return false
	}
}

// underdog reports a spread with a positive line or a moneyline with positive
// odds.
func underdog(leg Leg) bool {
	switch leg.Market {
	case marketSpread:
		return leg.Line != nil && *leg.Line > 0
	case marketML:
		return leg.Odds > 0
	default:
		return false
	}
}

// trailingUnderdog narrows underdog to the legs that ask for a trailing script:
// a spread of +4.5 or more, or a moneyline of +175 or longer.
func trailingUnderdog(leg Leg) bool {
	if !underdog(leg) {
		return false
	}
	if leg.Market == marketSpread {
		return *leg.Line >= trailingSpread-lineMatchEpsilon
	}
	return leg.Odds >= trailingML
}

// passOrRecYardsOver reports an over on passing or receiving yards.
func passOrRecYardsOver(leg Leg) bool {
	if leg.Side != sideOver {
		return false
	}
	return leg.Market == marketPassYds || leg.Market == marketRecYds
}

// passingOrReceivingOver reports an over on a passing or receiving market.
func passingOrReceivingOver(leg Leg) bool {
	if leg.Side != sideOver {
		return false
	}
	switch leg.Market {
	case marketPassYds, marketPassTDs, marketRecYds, marketReceptions:
		return true
	default:
		return false
	}
}

// receivingOver reports an over on a receiving market.
func receivingOver(leg Leg) bool {
	if leg.Side != sideOver {
		return false
	}
	return leg.Market == marketRecYds || leg.Market == marketReceptions
}

// rushOver reports an over on a rushing market.
func rushOver(leg Leg) bool {
	if leg.Side != sideOver {
		return false
	}
	return leg.Market == marketRushYds || leg.Market == marketRushRecYds || leg.Market == marketRushAtt
}

// isPlayerPropMarket reports a market tied to one player's stat line.
func isPlayerPropMarket(market string) bool {
	switch market {
	case marketPassYds, marketPassTDs, marketRushYds, marketRushRecYds, marketRushAtt,
		marketRecYds, marketReceptions:
		return true
	default:
		return false
	}
}

// selection spells a leg the way the slip shows it.
func selection(leg Leg) string {
	switch leg.Market {
	case marketSpread:
		return words(leg.Team, signedLine(leg.Line))
	case marketML:
		return words(leg.Team, "ML")
	case marketTotal:
		return words(sideWord(leg.Side), lineText(leg.Line))
	case marketTeamTotal:
		return words(leg.Team, "Team Total", sideWord(leg.Side), lineText(leg.Line))
	case marketAnytimeTD:
		return words(playerName(leg), "Anytime TD")
	default:
		return words(playerName(leg), sideWord(leg.Side), lineText(leg.Line), marketLabel(leg.Market))
	}
}

// underdogSubject spells an underdog leg and shows moneyline odds when there
// are no points to show.
func underdogSubject(leg Leg, owners bool) string {
	subject := selection(leg)
	if leg.Market == marketML {
		subject = fmt.Sprintf("%s %+d", subject, leg.Odds)
	}
	if owners && leg.Owner != "" {
		return leg.Owner + "'s " + subject
	}
	return subject
}

// describe joins legs for a message, naming owners when owners is set.
func describe(legs []Leg, owners bool) string {
	labels := make([]string, len(legs))
	for i, leg := range legs {
		if owners {
			labels[i] = ownedSelection(leg)
		} else {
			labels[i] = selection(leg)
		}
	}
	return humanJoin(labels)
}

// describePlayers joins the players on legs for a message, naming owners when
// owners is set.
func describePlayers(legs []Leg, owners bool) string {
	names := make([]string, len(legs))
	for i, leg := range legs {
		if owners && leg.Owner != "" {
			names[i] = leg.Owner + "'s " + playerName(leg)
		} else {
			names[i] = playerName(leg)
		}
	}
	return humanJoin(names)
}

// ownedSelection precedes a selection with its owner when one is known.
func ownedSelection(leg Leg) string {
	if leg.Owner == "" {
		return selection(leg)
	}
	return leg.Owner + "'s " + selection(leg)
}

// mixedOwners reports whether the legs belong to more than one person.
func mixedOwners(legs []Leg) bool {
	if len(legs) < 2 {
		return false
	}
	for _, leg := range legs[1:] {
		if leg.Owner != legs[0].Owner {
			return true
		}
	}
	return false
}

// playerName falls back to the team when a leg has no player.
func playerName(leg Leg) string {
	if leg.PlayerName != "" {
		return leg.PlayerName
	}
	return leg.Team
}

// humanJoin joins labels in a short list: "a", "a and b", "a, b, and c".
func humanJoin(labels []string) string {
	switch len(labels) {
	case 0:
		return ""
	case 1:
		return labels[0]
	case 2:
		return labels[0] + " and " + labels[1]
	default:
		return strings.Join(labels[:len(labels)-1], ", ") + ", and " + labels[len(labels)-1]
	}
}

// words joins the non-empty parts with single spaces.
func words(parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, " ")
}

// lineText prints an optional line without trailing zeros.
func lineText(line *float64) string {
	if line == nil {
		return ""
	}
	return number(*line)
}

// number prints a float without trailing zeros.
func number(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// signedLine keeps the plus on a positive spread.
func signedLine(line *float64) string {
	if line == nil {
		return ""
	}
	text := lineText(line)
	if *line > 0 {
		return "+" + text
	}
	return text
}

// sideWord spells a side for a message.
func sideWord(side string) string {
	switch side {
	case sideOver:
		return "Over"
	case sideUnder:
		return "Under"
	case sideYes:
		return "Yes"
	default:
		return side
	}
}

// marketLabel is the short market suffix a selection shows.
func marketLabel(market string) string {
	if label := db.MarketLabel(market); label != "" {
		return label
	}
	return market
}
