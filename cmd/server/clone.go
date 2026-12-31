package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"github.com/kalverra/parlay-club/internal/auth"
	"github.com/kalverra/parlay-club/internal/config"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/eval"
	"github.com/kalverra/parlay-club/internal/groups"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/prodclone"
	"github.com/kalverra/parlay-club/internal/push"
	"github.com/kalverra/parlay-club/internal/refresh"
	"github.com/kalverra/parlay-club/internal/reminders"
	"github.com/kalverra/parlay-club/internal/replay"
	"github.com/kalverra/parlay-club/internal/sandbox"
	"github.com/kalverra/parlay-club/internal/slips"
	"github.com/kalverra/parlay-club/internal/web"
)

// cloneRuntime serves one prod clone stage: a frozen clock, no ingest clients,
// and no background refresh. Everything a page shows comes from the database
// the clone tool prepared, so a clone run cannot call a provider, spend an API
// credit, or send a push.
type cloneRuntime struct {
	now      func() time.Time
	state    prodclone.State
	dir      string
	renderer *web.Renderer
	logger   zerolog.Logger
	onSwitch func(nextDB string)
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
		now:    func() time.Time { return state.Now },
		state:  state,
		dir:    filepath.Dir(cfg.DBPath),
		logger: logger,
	}, nil
}

// Chrome returns the compact header pill shown while serving a prod clone.
func (r *cloneRuntime) Chrome(context.Context) *web.SandboxChrome {
	return &web.SandboxChrome{
		StageLabel: cloneStageLabel(r.state.Stage),
	}
}

// MountRoutes adds the clone drawer and stage switcher inside the signed-in,
// group-scoped middleware so auth and CSRF behave like the rest of the app.
func (r *cloneRuntime) MountRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /dev/sandbox/drawer", r.drawer)
	mux.HandleFunc("GET /dev/sandbox/phone", r.phone)
	mux.HandleFunc("POST /dev/sandbox/stage", r.selectStage)
}

// phone renders the same phone preview shell as the synthetic sandbox, without
// the link to the clone's absent controls page.
func (r *cloneRuntime) phone(w http.ResponseWriter, req *http.Request) {
	serveSandboxPhone(w, req, r.renderer, r.logger, false)
}

func (r *cloneRuntime) drawer(w http.ResponseWriter, req *http.Request) {
	if r.renderer == nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	user, ok := auth.UserFrom(req.Context())
	if !ok {
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}

	page := r.buildControlsPage(req, user)
	html, err := r.renderer.RenderPartial("sandbox-drawer", page)
	if err != nil {
		r.logger.Error().Err(err).Msg("render clone sandbox drawer")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	//nolint:gosec // G705: html/template escapes all rendered values.
	_, _ = w.Write(html)
}

func (r *cloneRuntime) selectStage(w http.ResponseWriter, req *http.Request) {
	if err := req.ParseForm(); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	fileName, ok := cloneStageFile(strings.TrimSpace(req.PostForm.Get("stage")))
	if !ok {
		http.Error(w, "Unknown clone stage.", http.StatusUnprocessableEntity)
		return
	}
	nextDB := filepath.Join(r.dir, fileName)
	if _, err := os.Stat(nextDB); err != nil {
		http.Error(w, "Clone stage database not found.", http.StatusNotFound)
		return
	}
	if r.onSwitch == nil {
		http.Error(w, "Stage switching is unavailable.", http.StatusServiceUnavailable)
		return
	}

	w.Header().Set("Hx-Refresh", "true")
	w.WriteHeader(http.StatusOK)
	go r.onSwitch(nextDB)
}

func (r *cloneRuntime) buildControlsPage(req *http.Request, user db.User) sandboxControlsPage {
	view := web.NewUser(user)
	//nolint:modernize // naming the embedded layout field keeps the data readable.
	page := sandboxControlsPage{
		Page: web.Page{
			Title:   "Sandbox",
			User:    &view,
			Back:    &web.BackLink{Href: "/"},
			Groups:  groups.Options(req.Context()),
			Theme:   web.ThemeFromRequest(req),
			Sandbox: r.Chrome(req.Context()),
		},
		Clone:        true,
		Stage:        r.state.Stage,
		WhenISO:      r.state.Now.UTC().Format(time.RFC3339),
		WhenLabel:    r.state.Now.UTC().Format("Mon Jan 2, 3:04 PM MST"),
		CurrentName:  user.Name,
		CurrentEmail: user.Email,
		Stages:       cloneStageViews(r.dir, r.state.Stage),
	}
	if group, ok := groups.From(req.Context()); ok {
		page.GroupName = group.Name
	}
	return page
}

func cloneStageFile(stage string) (string, bool) {
	switch stage {
	case prodclone.StageBefore:
		return prodclone.StageBefore + ".db", true
	case prodclone.StageDuring:
		return prodclone.StageDuring + ".db", true
	case prodclone.StageAfter:
		return prodclone.StageAfter + ".db", true
	default:
		return "", false
	}
}

func cloneStageLabel(stage string) string {
	switch stage {
	case prodclone.StageBefore:
		return "Before"
	case prodclone.StageDuring:
		return "During"
	case prodclone.StageAfter:
		return "After"
	default:
		return "Clone"
	}
}

func cloneStageViews(dir, current string) []sandboxStageView {
	specs := []struct {
		id    string
		phase string
		name  string
	}{
		{id: prodclone.StageBefore, phase: "Before", name: "Pre-game"},
		{id: prodclone.StageDuring, phase: "During", name: "Live"},
		{id: prodclone.StageAfter, phase: "After", name: "Settled"},
	}
	views := make([]sandboxStageView, 0, len(specs))
	for _, spec := range specs {
		if _, err := os.Stat(filepath.Join(dir, spec.id+".db")); err != nil {
			continue
		}
		views = append(views, sandboxStageView{
			ID:      sandbox.Stage(spec.id),
			Phase:   spec.phase,
			Name:    spec.name,
			Current: spec.id == current,
		})
	}
	return views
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
// frozen clock, the slip service, and the eval report cache. There is no
// refresher.
type cloneServices struct {
	now       func() time.Time
	slips     *slips.Service
	evalCache *eval.ReportCache
	runtime   *cloneRuntime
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
		evalCache: newEvalReportCache(cfg, logger),
		runtime:   runtime,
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
