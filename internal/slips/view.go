package slips

import (
	"context"
	"fmt"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
)

// ViewStore is the slice of storage the viewer-facing loads need. *db.Store
// implements it.
type ViewStore interface {
	GamesForWeek(ctx context.Context, weekID int64) ([]db.Game, error)
}

var _ ViewStore = (*db.Store)(nil)

// LegVisible reports whether viewerID may see leg on slip at now. A leg from
// another slip is never visible. On an open Versus slip, a non-owner sees no
// leg until the reveal time; a missing week game leaves the slip hidden.
func LegVisible(
	ctx context.Context,
	s ViewStore,
	slip db.Slip,
	leg db.Leg,
	viewerID int64,
	now time.Time,
) (bool, error) {
	if leg.SlipID != slip.ID {
		return false, nil
	}
	if !slip.Mode.IsVersus() || slip.Status != db.SlipOpen {
		return true, nil
	}
	if viewerID > 0 && leg.UserID == viewerID {
		return true, nil
	}
	games, err := s.GamesForWeek(ctx, slip.WeekID)
	if err != nil {
		return false, fmt.Errorf("load week %d games for slip %d: %w", slip.WeekID, slip.ID, err)
	}
	return IsVersusRevealed(slip, games, now), nil
}
