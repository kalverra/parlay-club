package refresh

import (
	"context"
	"errors"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/oddsync"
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
	s.backfillHistoricalLines(ctx)
}

// backfillHistoricalLines lazily restores historical closing lines from the
// odds API archive once, when no historical lines exist yet. A sync_state
// marker prevents retrying the archive scan on every page load.
func (s *Service) backfillHistoricalLines(ctx context.Context) {
	if s.store == nil || s.stopping() {
		return
	}
	if _, err := s.store.SyncState(ctx, oddsync.HistoricalLinesBackfillSource); err == nil {
		return
	} else if !errors.Is(err, db.ErrSyncStateNotFound) {
		s.logger.Warn().Err(err).Msg("check historical line backfill")
		return
	}
	has, err := s.store.HasHistoricalLines(ctx)
	if err != nil {
		if !s.stopping() {
			s.logger.Warn().Err(err).Msg("check historical lines")
		}
		return
	}
	if has {
		return
	}
	written, err := oddsync.BackfillHistoricalLinesFromArchive(ctx, s.store)
	if err != nil {
		if !s.stopping() {
			s.logger.Warn().Err(err).Msg("backfill historical lines")
		}
		return
	}
	if err := s.store.RecordSync(ctx, oddsync.HistoricalLinesBackfillSource, s.now(), nil); err != nil {
		if !s.stopping() {
			s.logger.Warn().Err(err).Msg("record historical line backfill")
		}
		return
	}
	if written > 0 {
		s.logger.Info().Int("lines", written).Msg("backfilled historical lines")
	}
}
