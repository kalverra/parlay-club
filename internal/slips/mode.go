package slips

import "github.com/kalverra/parlay-club/internal/db"

// DisplayMode is the presentation style a slip wears in the UI.
// Single-Player is derived automatically from group and slip membership and
// is never stored in SQLite.
type DisplayMode string

// The display modes a slip can wear.
const (
	DisplayModeSinglePlayer DisplayMode = "single_player"
	DisplayModeCoOp         DisplayMode = "coop"
	DisplayModeVersus       DisplayMode = "versus"
)

// Label returns the human-readable badge text for the display mode.
func (m DisplayMode) Label() string {
	switch m {
	case DisplayModeSinglePlayer:
		return "Single-Player"
	case DisplayModeVersus:
		return "Versus"
	default:
		return "Co-Op"
	}
}

// EffectiveDisplayMode derives the UI display mode for slip from its stored
// mode and membership counts. Versus slips always stay Versus; Co-Op slips
// automatically wear Single-Player when the group or slip has at most one
// member.
func EffectiveDisplayMode(slip db.Slip, groupMemberCount, slipMemberCount int) DisplayMode {
	if slip.Mode.IsVersus() {
		return DisplayModeVersus
	}
	if groupMemberCount <= 1 || slipMemberCount <= 1 {
		return DisplayModeSinglePlayer
	}
	return DisplayModeCoOp
}
