package analyzer_test

import (
	"github.com/kalverra/parlay-club/internal/analyzer"
)

// games is the two-game slate every test shares. BUF visits MIA, DAL visits PHI.
func games() map[string]analyzer.Game {
	return map[string]analyzer.Game{
		"buf-mia": {ID: "buf-mia", Home: "MIA", Away: "BUF"},
		"dal-phi": {ID: "dal-phi", Home: "PHI", Away: "DAL"},
	}
}

// leg builds one analyzer leg with the fields a rule reads.
func leg(
	id int64,
	owner, game, market, team, player, side string,
	line *float64,
	odds int,
) analyzer.Leg {
	return analyzer.Leg{
		ID: id, Owner: owner, GameID: game, Market: market, Team: team,
		PlayerName: player, Side: side, Line: line, Odds: odds,
	}
}

// withPlayerID gives a leg an ESPN athlete ID.
func withPlayerID(leg analyzer.Leg, id string) analyzer.Leg {
	leg.PlayerID = id
	return leg
}
