package web

import (
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/market"
)

// tileLabels derives the short top and line strings a leg tile shows from the
// leg's own columns and the market catalog, with no extra read.
func tileLabels(leg db.Leg) (top, line string) {
	return tileTop(leg), tileLine(leg)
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
	if marketType == market.ML {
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
