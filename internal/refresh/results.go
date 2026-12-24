package refresh

import (
	"context"
	"errors"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
)

// resultsSyncTimeout bounds one results check pass.
const resultsSyncTimeout = 60 * time.Second

// SyncResults forces a scoreboard sync and grades pending legs and Pick-Em
// picks on final games kicking off at kickoff, under a 60-second limit. It
// makes no paid odds calls.
func (s *Service) SyncResults(ctx context.Context, kickoff time.Time) error {
	if s.stopping() {
		return context.Canceled
	}
	now := s.now()
	ctx, cancel := context.WithTimeout(ctx, resultsSyncTimeout)
	defer cancel()

	ctx, stopWork := context.WithCancel(ctx)
	defer stopWork()
	unregister := context.AfterFunc(s.stopCtx, stopWork)
	defer unregister()

	var errs []error
	if s.scoreboard != nil {
		sbSource := source{
			key: ScoreboardSource,
			due: func(context.Context, db.SyncState) (bool, error) {
				return true, nil
			},
			run: func(ctx context.Context) (bool, error) {
				return s.syncScoreboard(ctx, now)
			},
		}
		if err := s.refreshSync(ctx, sbSource, now); err != nil {
			errs = append(errs, err)
		}
	}

	if err := s.refreshSync(ctx, s.gradeSource(now, &kickoff), now); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
