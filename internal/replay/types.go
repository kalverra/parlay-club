// Package replay replays settled slips from the response archive, rebuilds
// their pre-kickoff games and odds, and grades them for the Record Book.
package replay

import (
	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// ReplayedLeg pairs a settled leg with its decimal odds and outcome.
type ReplayedLeg struct {
	Leg         analyzer.Leg  `json:"leg"`
	Result      parlay.Result `json:"result"`
	DecimalOdds float64       `json:"decimal_odds,omitempty"`
}

// ReplayedSlip holds one settled slip and its legs for a replayed week.
type ReplayedSlip struct {
	SlipID       int64         `json:"slip_id"`
	Result       parlay.Result `json:"result"`
	CombinedOdds float64       `json:"combined_odds,omitempty"`
	Legs         []ReplayedLeg `json:"legs"`
}

// ReplayedWeek holds the pre-kickoff games, roster positions, and settled slips
// for one week. Stats carries only positions, the player data the review needs.
type ReplayedWeek struct {
	Season   int                             `json:"season"`
	WeekNum  int                             `json:"week_num"`
	WeekType string                          `json:"week_type,omitempty"`
	Games    map[string]analyzer.Game        `json:"games"`
	Stats    map[string]analyzer.PlayerStats `json:"stats"`
	Slips    []ReplayedSlip                  `json:"slips"`
}

// ReplayDataset is the leak-free historical input consumed by the Record Book.
type ReplayDataset struct { //nolint:revive // Kept from the eval package so callers keep their names.
	Weeks []ReplayedWeek `json:"weeks"`
}
