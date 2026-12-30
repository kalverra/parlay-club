package web

import (
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/market"
)

// dockTileCap is the most cells the dock bar's tile grid shows: three columns
// by two rows. Beyond the cap the last cell becomes an overflow tile.
const dockTileCap = 6

// TileLegs returns the legs the dock bar shows as tiles. When there are more
// than dockTileCap legs, the last cell is reserved for the overflow tile.
func (d PickDockView) TileLegs() []TrayLegView {
	if len(d.Legs) <= dockTileCap {
		return d.Legs
	}
	return d.Legs[:dockTileCap-1]
}

// TileOverflow returns how many legs the overflow tile stands in for, or zero
// when every leg fits.
func (d PickDockView) TileOverflow() int {
	return dockOverflowCount(len(d.Legs))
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
// or team market. Anything else keeps the selection whole as its name.
func legRowLabels(leg db.Leg) (name, line string) {
	selection := strings.TrimSpace(leg.Selection)
	for _, lead := range []string{
		strings.TrimSpace(db.StringValue(leg.PlayerName)),
		strings.TrimSpace(db.StringValue(leg.Team)),
	} {
		if lead == "" {
			continue
		}
		if rest := strings.TrimSpace(strings.TrimPrefix(selection, lead)); rest != selection && rest != "" {
			return lead, rest
		}
	}
	return selection, ""
}

func tileTop(leg db.Leg) string {
	if name := strings.TrimSpace(db.StringValue(leg.PlayerName)); name != "" {
		return playerLastName(name)
	}
	return strings.TrimSpace(db.StringValue(leg.Team))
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
		if side := tileSideCode(db.StringValue(leg.Side)); side != "" {
			return side + " " + number
		}
		return number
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
