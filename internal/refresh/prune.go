package refresh

import (
	"context"

	"github.com/kalverra/parlay-club/internal/db"
)

// pruneSettledWeeks drops stored prices and injury blocks from prior weeks
// whose games are all final. The rows are re-fetchable cache, not history, so a
// failure only logs; the pass carries on with the week it was asked to refresh.
func (s *Service) pruneSettledWeeks(ctx context.Context, week db.Week) {
	if week.ID == 0 {
		return
	}
	changed, err := s.store.PruneSettledWeeks(ctx, week.ID)
	if err != nil {
		if !s.stopping() {
			s.logger.Warn().Err(err).Int64("week_id", week.ID).Msg("prune settled weeks")
		}
		return
	}
	if changed {
		s.logger.Debug().Int64("week_id", week.ID).Msg("pruned settled prior-week odds and injuries")
	}
}
