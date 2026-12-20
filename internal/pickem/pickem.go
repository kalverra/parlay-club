// Package pickem holds pure, deterministic rules for straight-up weekly
// Pick-Em game picks: kickoff locking and straight-up grading.
package pickem

import (
	"errors"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// ErrPickLocked is returned when a caller tries to pick, switch, or clear a
// Pick-Em game that has already kicked off or is no longer scheduled.
var ErrPickLocked = errors.New("that game has already kicked off")

// CanEdit reports whether a Pick-Em pick for game can still be created,
// changed, or cleared at now. A game stays editable only while scheduled and
// strictly before kickoff.
func CanEdit(game db.Game, now time.Time) bool {
	return game.Status == db.GameScheduled && now.Before(game.Kickoff)
}

// GradePick grades a straight-up winner selection against game's final score.
// Non-final games, missing scores, or unmatched team abbreviations return
// parlay.Pending.
func GradePick(pickedTeam string, game db.Game) parlay.Result {
	if game.Status != db.GameFinal || game.HomeScore == nil || game.AwayScore == nil {
		return parlay.Pending
	}

	picked := strings.ToUpper(strings.TrimSpace(pickedTeam))
	if picked == "" {
		return parlay.Pending
	}

	home := strings.ToUpper(strings.TrimSpace(game.HomeTeam))
	away := strings.ToUpper(strings.TrimSpace(game.AwayTeam))

	var teamScore, oppScore int
	switch picked {
	case home:
		teamScore = *game.HomeScore
		oppScore = *game.AwayScore
	case away:
		teamScore = *game.AwayScore
		oppScore = *game.HomeScore
	default:
		return parlay.Pending
	}

	switch {
	case teamScore > oppScore:
		return parlay.Won
	case teamScore < oppScore:
		return parlay.Lost
	default:
		return parlay.Push
	}
}
