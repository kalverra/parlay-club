package web

import (
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/market"
)

// dockTileCap is the most cells the dock bar's tile grid shows: three columns
// by two rows. Beyond the cap the last cell becomes an overflow tile.
const dockTileCap = 6

// TileLegs returns the ticket legs the dock bar shows as tiles. When there are
// more than dockTileCap legs, the last cell is reserved for the overflow tile.
func (t TicketView) TileLegs() []TicketLegView {
	if len(t.Legs) <= dockTileCap {
		return t.Legs
	}
	return t.Legs[:dockTileCap-1]
}

// dockOverflowCount returns how many legs the bar's +N overflow tile stands in
// for. Past the cap the last cell is the overflow tile, so it counts the legs
// that do not get their own cell.
func dockOverflowCount(legCount int) int {
	if legCount <= dockTileCap {
		return 0
	}
	return legCount - (dockTileCap - 1)
}

// tileLabels derives the short top and line strings a leg tile shows from the
// leg's own columns and the market catalog, with no extra read.
func tileLabels(leg db.Leg) (top, line string) {
	return tileTop(leg), tileLine(leg)
}

// legRowLabels splits a leg's selection into the full name and line the sheet
// row shows. A player's full name leads their prop line; a team leads a game
// or team market. When the leg carries an OVER/UNDER side badge, redundant
// leading "Over "/"Under " text is trimmed so the row does not repeat it.
func legRowLabels(leg db.Leg) (name, line string) {
	selection := strings.TrimSpace(leg.Selection)
	sideWord := legSideWord(db.StringValue(leg.Side))
	marketType := strings.ToUpper(strings.TrimSpace(leg.MarketType))
	for _, lead := range []string{
		strings.TrimSpace(db.StringValue(leg.PlayerName)),
		strings.TrimSpace(db.StringValue(leg.Team)),
	} {
		if lead == "" {
			continue
		}
		if rest := strings.TrimSpace(strings.TrimPrefix(selection, lead)); rest != selection && rest != "" {
			return lead, trimDuplicateSideWord(rest, sideWord)
		}
	}
	if sideWord != "" && marketType == market.Total {
		if rest := trimLeadingSideWord(selection, sideWord); rest != selection && rest != "" {
			return "Total " + rest, ""
		}
	}
	return selection, ""
}

func isTotalMarket(leg db.Leg) bool {
	return strings.ToUpper(strings.TrimSpace(leg.MarketType)) == market.Total
}

func legSideWord(side string) string {
	switch strings.ToUpper(strings.TrimSpace(side)) {
	case "OVER":
		return "over"
	case "UNDER":
		return "under"
	default:
		return ""
	}
}

func trimLeadingSideWord(text, sideWord string) string {
	if sideWord == "" {
		return text
	}
	lower := strings.ToLower(text)
	prefix := sideWord + " "
	if strings.HasPrefix(lower, prefix) {
		return strings.TrimSpace(text[len(prefix):])
	}
	return text
}

func trimDuplicateSideWord(text, sideWord string) string {
	if sideWord == "" {
		return text
	}
	if trimmed := trimLeadingSideWord(text, sideWord); trimmed != text {
		return trimmed
	}
	lower := strings.ToLower(text)
	marker := " " + sideWord + " "
	if idx := strings.Index(lower, marker); idx >= 0 {
		return strings.TrimSpace(text[:idx] + " " + text[idx+len(marker):])
	}
	return text
}

func tileTop(leg db.Leg) string {
	if name := strings.TrimSpace(db.StringValue(leg.PlayerName)); name != "" {
		return playerLastName(name)
	}
	if team := strings.TrimSpace(db.StringValue(leg.Team)); team != "" {
		return team
	}
	if strings.ToUpper(strings.TrimSpace(leg.MarketType)) == market.Total {
		return "Total"
	}
	return ""
}

func playerLastName(name string) string {
	fields := strings.Fields(name)
	if len(fields) == 0 {
		return ""
	}
	if len(fields) > 1 {
		suffix := strings.ToLower(strings.Trim(fields[len(fields)-1], "."))
		switch suffix {
		case "jr", "sr", "ii", "iii", "iv", "v":
			fields = fields[:len(fields)-1]
		}
	}
	return fields[len(fields)-1]
}

func tileLine(leg db.Leg) string {
	marketType := strings.ToUpper(strings.TrimSpace(leg.MarketType))
	if leg.Line != nil {
		if marketType == market.Spread {
			return signedLine(*leg.Line)
		}
		if marketType == market.AnytimeTD {
			if tier := db.MultiTDLabel(leg.Line); tier != "" {
				return tier
			}
		}
		number := formatFloat(*leg.Line)
		parts := make([]string, 0, 3)
		if side := tileSideCode(db.StringValue(leg.Side)); side != "" {
			parts = append(parts, side)
		}
		parts = append(parts, number)
		if abbr := tileMarketAbbr(marketType); abbr != "" {
			parts = append(parts, abbr)
		}
		return strings.Join(parts, " ")
	}
	if marketType == market.ML || marketType == "MONEYLINE" {
		return "ML"
	}
	if label := db.MarketLabel(marketType); label != "" {
		return label
	}
	switch marketType {
	case market.Spread:
		return "Spread"
	case market.Total:
		return "Total"
	case market.TeamTotal:
		return "Team total"
	case market.Other:
		return "Other"
	}
	return marketType
}

func tileSideCode(side string) string {
	switch strings.ToUpper(strings.TrimSpace(side)) {
	case "OVER":
		return "O"
	case "UNDER":
		return "U"
	case "YES":
		return "Y"
	default:
		return ""
	}
}

func tileMarketAbbr(marketType string) string {
	switch marketType {
	case market.TeamTotal:
		return "TT"
	case market.PassYds:
		return "Pass"
	case market.PassTDs:
		return "Pass TD"
	case market.PassAtt:
		return "Pass Att"
	case market.PassComp:
		return "Comp"
	case market.PassInt:
		return "INT"
	case market.PassRushYds:
		return "P+R"
	case market.RushYds:
		return "Rush"
	case market.RushAtt:
		return "Rush Att"
	case market.RushRecYds:
		return "R+R"
	case market.RushTDs:
		return "Rush TD"
	case market.LongestRush:
		return "Lng Rush"
	case market.RecYds:
		return "Rec"
	case market.Receptions:
		return "Recept"
	case market.RecTDs:
		return "Rec TD"
	case market.Targets:
		return "Tgt"
	case market.LongestRec:
		return "Lng Rec"
	case market.KickerPts:
		return "Kick Pts"
	case market.FGMade:
		return "FG"
	case market.XPMade:
		return "XP"
	case market.Sacks:
		return "Sacks"
	case market.SoloTackles:
		return "Solo Tkl"
	case market.TacklesAssists:
		return "Tkl+Ast"
	default:
		return ""
	}
}
