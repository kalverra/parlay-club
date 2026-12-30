package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/rs/zerolog"

	"github.com/kalverra/parlay-club/internal/config"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/eval"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/prodclone"
	"github.com/kalverra/parlay-club/internal/push"
	"github.com/kalverra/parlay-club/internal/refresh"
	"github.com/kalverra/parlay-club/internal/reminders"
	"github.com/kalverra/parlay-club/internal/replay"
	"github.com/kalverra/parlay-club/internal/slips"
	"github.com/kalverra/parlay-club/internal/web"
)

// cloneRuntime serves one prod clone stage: a frozen clock, no ingest clients,
// and no background refresh. Everything a page shows comes from the database
// the clone tool prepared, so a clone run cannot call a provider, spend an API
// credit, or send a push.
type cloneRuntime struct {
	now   func() time.Time
	state prodclone.State
}

// newCloneRuntime reads the stage clock the clone database carries. The clock
// stays frozen for the life of the process, so kickoff locks, pickers, and the
// export card all agree with the data they show.
func newCloneRuntime(
	ctx context.Context,
	database *sql.DB,
	cfg config.Config,
	logger zerolog.Logger,
) (*cloneRuntime, error) {
	state, err := prodclone.LoadState(ctx, database)
	switch {
	case errors.Is(err, prodclone.ErrNoState) && cfg.CloneNow == "":
		return nil, errors.New(
			"clone sandbox: this database has no stage clock; run `mise run clone` first, or set PROD_CLONE_NOW",
		)
	case errors.Is(err, prodclone.ErrNoState):
		state = prodclone.State{Stage: "custom"}
	case err != nil:
		return nil, fmt.Errorf("clone sandbox: %w", err)
	}

	if cfg.CloneNow != "" {
		now, err := time.Parse(time.RFC3339, cfg.CloneNow)
		if err != nil {
			return nil, fmt.Errorf("clone sandbox: PROD_CLONE_NOW: %w", err)
		}
		state.Now = now.UTC()
	}

	logger.Info().
		Str("stage", state.Stage).
		Str("db", cfg.DBPath).
		Time("clock", state.Now).
		Int64("week", state.WeekID).
		Msg("clone sandbox: serving a frozen prod clone offline")

	return &cloneRuntime{
		now:   func() time.Time { return state.Now },
		state: state,
	}, nil
}

// requireCloneDatabase refuses to start a clone run against a missing file.
// The database opener would otherwise create an empty one and serve a blank
// app, which reads as a broken clone.
func requireCloneDatabase(path string) error {
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("clone sandbox: %s: %w", path, err)
	}
	return nil
}

// cloneServices is what a clone run wires in place of the prod services: a
// frozen clock, the slip service, and the eval cache. There is no refresher.
type cloneServices struct {
	now       func() time.Time
	slips     *slips.Service
	evalCache *eval.SnapshotCache
}

// newCloneServices wires a prod clone stage.
func newCloneServices(
	ctx context.Context,
	database *sql.DB,
	store *db.Store,
	hub *live.Hub,
	replayCache *replay.Cache,
	cfg config.Config,
	logger zerolog.Logger,
) (cloneServices, error) {
	runtime, err := newCloneRuntime(ctx, database, cfg, logger)
	if err != nil {
		return cloneServices{}, err
	}
	slipService := slips.New(store, hub, runtime.now)
	slipService.SetOnGradeChange(replayCache.InvalidateGroup)
	return cloneServices{
		now:       runtime.now,
		slips:     slipService,
		evalCache: eval.NewSnapshotCache(eval.WithGamePace(15 * time.Millisecond)),
	}, nil
}

// The helpers below keep a nil refresher from reaching an interface. A typed
// nil pointer inside an interface is not nil, so a clone run passes nothing
// rather than a nil *refresh.Service.

// liveWindowFor reports whether a week is live, or never when there is no
// refresher.
func liveWindowFor(refresher *refresh.Service) live.IsLive {
	if refresher == nil {
		return nil
	}
	return refresher.LiveWindow
}

// webRefresherFor is the refresher pages may call, or nil in a clone run.
func webRefresherFor(refresher *refresh.Service) web.Refresher {
	if refresher == nil {
		return nil
	}
	return refresher
}

// resultsSyncerFor is the results syncer reminders may run, or nil in a clone
// run.
func resultsSyncerFor(refresher *refresh.Service) reminders.ResultsSyncer {
	if refresher == nil {
		return nil
	}
	return refresher
}

// setAfterPass wires the after-pass hook when a refresher exists.
func setAfterPass(refresher *refresh.Service, reminderService *reminders.Service, logger zerolog.Logger) {
	if refresher == nil {
		return
	}
	refresher.SetAfterPass(func(passCtx context.Context) {
		if err := reminderService.SyncNow(passCtx); err != nil {
			logger.Warn().Err(err).Msg("reminders: sync after refresh")
		}
	})
}

// pushKeysFor drops the VAPID pair in an offline run, so it can never send a
// real push.
func pushKeysFor(cfg config.Config) push.Keys {
	if cfg.Offline() {
		return push.Keys{}
	}
	return push.Keys{Public: cfg.VAPIDPublicKey, Private: cfg.VAPIDPrivateKey}
}

// githubTokenFor drops the token in an offline run, so a bug report cannot
// open a real GitHub issue.
func githubTokenFor(cfg config.Config) string {
	if cfg.Offline() {
		return ""
	}
	return cfg.GitHubToken
}
