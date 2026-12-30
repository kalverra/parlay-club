// Command server runs the Sunday Parlay Club web app.
package main

import (
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/rs/zerolog"

	"github.com/kalverra/parlay-club/internal/auth"
	"github.com/kalverra/parlay-club/internal/bugs"
	"github.com/kalverra/parlay-club/internal/cloudtasks"
	"github.com/kalverra/parlay-club/internal/config"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/eval"
	"github.com/kalverra/parlay-club/internal/groups"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
	"github.com/kalverra/parlay-club/internal/ingest/retry"
	"github.com/kalverra/parlay-club/internal/ingest/weather"
	"github.com/kalverra/parlay-club/internal/lease"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/push"
	"github.com/kalverra/parlay-club/internal/refresh"
	"github.com/kalverra/parlay-club/internal/reminders"
	"github.com/kalverra/parlay-club/internal/replay"
	"github.com/kalverra/parlay-club/internal/seed"
	"github.com/kalverra/parlay-club/internal/slips"
	"github.com/kalverra/parlay-club/internal/web"
	assets "github.com/kalverra/parlay-club/web"
)

// shutdownTimeout leaves two seconds of Cloud Run's ten before the instance is
// killed, so in-flight requests finish and Litestream can sync.
const shutdownTimeout = 8 * time.Second

// ingestTimeout bounds one outside API call. It matches the ingest clients'
// own defaults, which the shared client replaces.
const ingestTimeout = 10 * time.Second

// bulkIngestTimeout bounds one attempt for large season CSV downloads
// (nflverse).
const bulkIngestTimeout = 45 * time.Second

// healthzPingTimeout bounds a probe's database check, so a busy SQLite cannot
// hold Cloud Run's probe open.
const healthzPingTimeout = 2 * time.Second

// prefillTimeout caps one synchronous POST /internal/prefill sweep under Cloud
// Scheduler's 3-minute default deadline.
const prefillTimeout = 2 * time.Minute

// reminderTimeout caps one reminder fire. Sends have their own short cap, so
// this only bounds a slow database and a long member list.
const reminderTimeout = time.Minute

// refreshTaskTimeout caps one synchronous POST /internal/refresh sweep invoked
// by Cloud Tasks.
const refreshTaskTimeout = 3 * time.Minute

// kickDispatchCooldown limits on-demand Cloud Tasks refresh enqueues to at most
// one per minute per instance.
const kickDispatchCooldown = 60 * time.Second

// kickEnqueueTimeout bounds the Cloud Tasks enqueue call that overlaps with a
// full-page GET so a slow Cloud Tasks API cannot stall page rendering.
const kickEnqueueTimeout = 2 * time.Second

// preGameOddsTick is how often an open pick board's stream refreshes game
// lines. The refresh is a no-op while the cached lines are fresh, so this only
// spends Parlay API credits when the 15-minute game-day window lapses.
const preGameOddsTick = 60 * time.Second

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "-lease-acquire":
			if err := runLeaseAcquire(); err != nil {
				fmt.Fprintf(os.Stderr, "parlay-club: lease acquire: %v\n", err)
				os.Exit(1)
			}
			return
		case "-lease-release":
			if err := runLeaseRelease(); err != nil {
				fmt.Fprintf(os.Stderr, "parlay-club: lease release: %v\n", err)
				os.Exit(1)
			}
			return
		}
	}
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "parlay-club: %v\n", err)
		os.Exit(1)
	}
}

// run wires config, logging, the database, and the HTTP server, then serves
// until SIGINT or SIGTERM.
func run() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	for {
		nextDB, err := runOnce(cfg)
		if err != nil || nextDB == "" {
			return err
		}
		cfg.DBPath = nextDB
	}
}

// runOnce wires config, logging, the database, and the HTTP server, then serves
// until SIGINT, SIGTERM, or a clone stage switch. When a clone stage switch is
// requested it returns the next database path for run to boot immediately.
func runOnce(cfg config.Config) (string, error) {
	var (
		switchMu sync.Mutex
		nextDB   string
	)

	logger := newLogger(cfg, os.Stdout)
	logger.Info().
		Str("env", cfg.AppEnv).
		Int("port", cfg.Port).
		Bool("sandbox", cfg.Sandbox).
		Bool("clone", cfg.CloneSandbox).
		Msg("starting")

	if cfg.CloneSandbox {
		if err := requireCloneDatabase(cfg.DBPath); err != nil {
			return "", err
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	database, err := db.Open(cfg.DBPath)
	if err != nil {
		return "", err
	}
	defer func() {
		if err := database.Close(); err != nil {
			logger.Error().Err(err).Msg("close database")
		}
	}()

	if err := db.Migrate(ctx, database); err != nil {
		return "", err
	}

	renderer, err := newRenderer(cfg)
	if err != nil {
		return "", err
	}

	store := db.NewStore(database).WithLogger(logger)
	defer func() {
		if err := store.Close(); err != nil {
			logger.Error().Err(err).Msg("close store read pool")
		}
	}()
	cookies := auth.NewCookies(cfg.SessionKey, cfg.IsProd())
	hub := &live.Hub{}
	replayCache := replay.NewCache()

	provider, devLogin, err := authSettings(ctx, cfg)
	if err != nil {
		return "", err
	}

	var (
		refresher     *refresh.Service
		slipService   *slips.Service
		reportCache   *eval.ReportCache
		sandboxRun    *sandboxRuntime
		appNow        func() time.Time
		kick          func()
		drain         func(context.Context) error
		sandboxApp    func(*http.ServeMux)
		sandboxChrome func(context.Context) *web.SandboxChrome
	)
	switch {
	case cfg.Sandbox:
		root, err := repoRoot()
		if err != nil {
			return "", err
		}
		runtime, err := newSandboxRuntime(ctx, database, store, hub, os.DirFS(root), logger)
		if err != nil {
			return "", err
		}
		runtime.cookies = cookies
		runtime.renderer = renderer
		runtime.replayCache = replayCache
		reportCache = runtime.evalCache
		refresher = runtime.refresher
		slipService = runtime.slips
		sandboxRun = runtime
		slipService.SetOnGradeChange(replayCache.InvalidateGroup)
		appNow = runtime.scenario.Now
		kick = runtime.Kick
		drain = runtime.Shutdown
		sandboxApp = runtime.MountRoutes
		sandboxChrome = runtime.Chrome
	case cfg.CloneSandbox:
		// A clone run has no refresher at all: no ingest clients, no page-load
		// kick, and no pass that could rewrite the frozen data.
		services, err := newCloneServices(ctx, database, store, hub, replayCache, cfg, logger)
		if err != nil {
			return "", err
		}
		services.runtime.renderer = renderer
		services.runtime.onSwitch = func(path string) {
			switchMu.Lock()
			nextDB = path
			switchMu.Unlock()
			cancel()
		}
		reportCache = services.evalCache
		slipService = services.slips
		appNow = services.now
		sandboxApp = services.runtime.MountRoutes
		sandboxChrome = services.runtime.Chrome
	default:
		loadHistory(ctx, logger, store)
		reportCache = newEvalReportCache(cfg, logger)
		refresher, slipService = newProdServices(
			cfg,
			store,
			hub,
			replayCache,
			newIngestClient(store, logger),
			logger,
		)
		kick = refresher.Kick
		drain = refresher.Shutdown
	}

	handlers := auth.NewHandlers(logger, store, cookies, renderer, provider, devLogin)
	scope := groups.Scope(logger, store, auth.UserFrom, cookies)
	groupHandlers := groups.NewHandlers(logger, store, auth.UserFrom, cookies, renderer, cfg.BaseURL)
	if sandboxChrome != nil {
		groupHandlers.SetSandboxChrome(sandboxChrome)
	}

	var streamOpts []live.StreamOption
	if !cfg.Offline() {
		streamOpts = append(
			streamOpts,
			live.WithLiveTick(25*time.Second, refresher.KickLive),
			live.WithPreGameOddsTick(preGameOddsTick, func(weekID int64) {
				refresher.KickPickLines(context.Background(), weekID)
			}),
		)
	}
	stream := live.NewStream(hub, liveWindowFor(refresher), streamOpts...)
	pushService := push.New(store, logger, pushKeysFor(cfg), push.Options{Subject: cfg.BaseURL})
	// Events send inside the request that caused them, because Cloud Run
	// throttles CPU after the response. An off server passes an untyped nil:
	// a typed nil pointer inside the Notifier interface is not nil.
	if pushService.Enabled() {
		slipService.SetNotifier(pushService)
	} else {
		slipService.SetNotifier(nil)
	}

	reminderService := reminders.New(reminders.Deps{
		Store:   store,
		Sender:  pushService,
		Results: resultsSyncerFor(refresher),
		Now:     appNow,
		Logger:  logger,
	})
	reminderService.SetScheduler(configureReminderScheduler(cfg, reminderService, logger))
	if sandboxRun != nil {
		sandboxRun.reminders = reminderService
	}
	if !cfg.Offline() && cfg.IsProd() && cfg.RefreshQueue != "" && cfg.RefreshToken != "" {
		client, err := cloudtasks.New(cfg.RefreshQueue)
		if err != nil {
			logger.Error().Err(err).Msg("refresh: cloud tasks client; falling back to in-process kick")
		} else {
			dispatcher := newRefreshDispatcher(refreshDispatcherConfig{
				enqueuer:  client,
				baseCtx:   ctx,
				targetURL: strings.TrimRight(cfg.BaseURL, "/") + "/internal/refresh",
				token:     cfg.RefreshToken,
				fallback:  refresher.Kick,
				logger:    logger,
			})
			kick = dispatcher.Dispatch
		}
	}
	setAfterPass(refresher, reminderService, logger)

	bugService := bugs.NewService(bugs.Deps{
		Store:       store,
		Repo:        cfg.GitHubRepo,
		BaseURL:     cfg.BaseURL,
		GitHubToken: githubTokenFor(cfg),
		Logger:      logger,
	})
	deps := web.Dependencies{
		Logger:        logger,
		Renderer:      renderer,
		UserFrom:      auth.UserFrom,
		GroupsFrom:    groups.Options,
		GroupFrom:     groups.From,
		SetGroup:      cookies.SetGroup,
		Store:         store,
		Slips:         slipService,
		Bugs:          bugService,
		Stream:        stream,
		Refresh:       webRefresherFor(refresher),
		Reminders:     reminderService,
		ReplayCache:   replayCache,
		EvalCache:     reportCache,
		Push:          pushService,
		Now:           appNow,
		SandboxChrome: sandboxChrome,
	}
	shell := web.NewWithDeps(deps)

	handler := web.WithHolidayPreview(appNow, cfg.HolidayPreview)(withPprof(
		withRequestTiming(logger, !cfg.IsProd())(withGzip(newMux(
			shell,
			web.StaticHandler(),
			web.ScreenshotHandler(store, logger),
			web.NewShareHandler(deps),
			newHealthzHandler(database, logger),
			newPrefillHandler(ctx, cfg.PrefillToken, cfg.Offline(), refresher, logger),
			newReminderHandler(cfg.ReminderToken, reminderService, logger),
			newRefreshHandler(ctx, cfg.RefreshToken, cfg.Offline(), refresher, logger),
			newResultsHandler(ctx, cfg.ReminderToken, cfg.Offline(), reminderService, logger),
			handlers,
			groupHandlers,
			scope,
			trackPageViews(logger, auth.UserFrom),
			kick,
			sandboxApp,
		))),
		cfg.IsProd(),
	))
	if watcher := startLeaseWatcher(ctx, cfg.DBPath, logger, cancel); watcher != nil {
		handler = withLeaseCheck(watcher, handler)
	}

	server := &http.Server{
		Addr:              net.JoinHostPort("", strconv.Itoa(cfg.Port)),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	err = listenAndServe(ctx, logger, server, shutdownHooks{
		beforeHTTP: stream.Shutdown,
		afterHTTP:  drain,
	})
	switchMu.Lock()
	chosen := nextDB
	switchMu.Unlock()
	return chosen, err
}

// configureReminderScheduler chooses the scheduler for timed reminder and
// results-check tasks. A dev server stays up, so an in-process timer can
// deliver them. Production enqueues Cloud Tasks tasks, because the instance
// scales to zero and a timer dies with it. Sandbox keeps its frozen clock and
// uses its Send reminders now button instead. Missing config leaves scheduling
// off rather than failing the boot.
func configureReminderScheduler(
	cfg config.Config,
	reminderService *reminders.Service,
	logger zerolog.Logger,
) reminders.Scheduler {
	if cfg.Offline() {
		return nil
	}
	if cfg.IsProd() {
		if cfg.ReminderQueue == "" || cfg.ReminderToken == "" {
			return nil
		}
		tasks, err := reminders.NewCloudTasks(reminders.CloudTasksConfig{
			Queue:   cfg.ReminderQueue,
			BaseURL: cfg.BaseURL,
			Token:   cfg.ReminderToken,
		})
		if err != nil {
			logger.Error().Err(err).Msg("reminders: cloud tasks scheduler; reminders are off")
			return nil
		}
		return tasks
	}
	if cfg.ReminderToken == "" {
		return nil
	}
	return reminders.NewLocalTimers(reminderService.Fire, reminderService.RunResults, logger)
}

// loadHistory imports seed/history.yaml after migrations. A bad file logs and
// lets the app serve: history is nice to have, and the rest of the app must
// still come up. With no group yet there is nowhere to put the slips, so it
// waits for a later boot.
func loadHistory(ctx context.Context, logger zerolog.Logger, store *db.Store) {
	group, err := seed.TargetGroup(ctx, store, seed.DefaultPath)
	if errors.Is(err, db.ErrGroupNotFound) {
		logger.Info().Msg("history: target group not found yet, skipping " + seed.DefaultPath)
		return
	}
	if err != nil {
		logger.Error().Err(err).Msg("history: resolve target group")
		return
	}

	report, err := seed.Load(ctx, store, group.ID, seed.DefaultPath)
	if err != nil {
		logger.Error().Err(err).Str("path", seed.DefaultPath).Msg("history: load")
		return
	}
	if report.Slips == 0 && report.Users == 0 {
		return
	}
	logger.Info().
		Int64("group", group.ID).
		Int("slips", report.Slips).
		Int("skipped", report.Skipped).
		Int("users", report.Users).
		Msg("history loaded")
}

// newIngestClient builds the HTTP client every ingest source shares. Its
// transport archives each successful response in the app's database, so the
// clients stay database-free and cannot forget to record a call. The auth
// package keeps its own client and never passes through this one.
func newIngestClient(store *db.Store, logger zerolog.Logger) *http.Client {
	return &http.Client{
		Timeout:   ingestTimeout,
		Transport: archive.NewTransport(http.DefaultTransport, store, nil).WithLogger(logger),
	}
}

// newFreeIngestClient wraps ingestClient's transport with bounded transient
// retries for free, idempotent GET sources (ESPN, Open-Meteo). Metered odds
// clients stay on ingestClient so they never retry automatically.
func newFreeIngestClient(ingestClient *http.Client) *http.Client {
	base := http.DefaultTransport
	attemptTimeout := ingestTimeout
	if ingestClient != nil {
		if ingestClient.Transport != nil {
			base = ingestClient.Transport
		}
		if ingestClient.Timeout > 0 {
			attemptTimeout = ingestClient.Timeout
		}
	}
	return &http.Client{
		Transport: retry.NewTransport(base, retry.Config{
			AttemptTimeout: attemptTimeout,
		}),
	}
}

// newBulkClient builds a non-archiving HTTP client for large season datasets
// (nflverse) that upsert directly into their parsed tables.
func newBulkClient(logger zerolog.Logger) *http.Client {
	return &http.Client{
		Transport: retry.NewTransport(
			&timingRoundTripper{base: http.DefaultTransport, logger: logger, provider: "nflverse"},
			retry.Config{AttemptTimeout: bulkIngestTimeout},
		),
	}
}

type timingRoundTripper struct {
	base     http.RoundTripper
	logger   zerolog.Logger
	provider string
}

func (t *timingRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	started := time.Now()
	resp, err := t.base.RoundTrip(req)
	durMS := durationMS(time.Since(started))
	if err != nil {
		t.logger.Warn().
			Str("provider", t.provider).
			Str("source", t.provider).
			Float64("duration_ms", durMS).
			Err(err).
			Msg("third party request")
		return resp, err
	}
	level := zerolog.InfoLevel
	if resp.StatusCode >= http.StatusBadRequest {
		level = zerolog.WarnLevel
	}
	t.logger.WithLevel(level).
		Str("provider", t.provider).
		Str("source", t.provider).
		Int("status", resp.StatusCode).
		Float64("duration_ms", durMS).
		Msg("third party request")
	return resp, nil
}

// newProdServices constructs the shared slip service before the refresh service
// so auto-grading and HTTP handlers share one instance and invalidate replayCache.
func newProdServices(
	cfg config.Config,
	store *db.Store,
	hub *live.Hub,
	replayCache *replay.Cache,
	ingestClient *http.Client,
	logger zerolog.Logger,
) (*refresh.Service, *slips.Service) {
	slipService := slips.New(store, hub, nil)
	if replayCache != nil {
		slipService.SetOnGradeChange(replayCache.InvalidateGroup)
	}
	freeIngestClient := newFreeIngestClient(ingestClient)
	bulkClient := newBulkClient(logger)
	refresher := refresh.New(refresh.Deps{
		Store:        store,
		Scoreboard:   espn.NewClient("", freeIngestClient),
		Forecast:     weather.NewClient("", freeIngestClient),
		PrimaryOdds:  odds.NewClient("", cfg.OddsAPIKey, ingestClient),
		FallbackOdds: odds.NewClient(odds.TheOddsAPIBaseURL, cfg.TheOddsAPIKey, ingestClient),
		NFLverse:     nflverse.NewClient("", bulkClient),
		Slips:        slipService,
		Publisher:    hub,
		Logger:       logger,
	})
	return refresher, slipService
}

// newEvalReportCache wires the market-wide eval report source. Production
// reads versioned immutable objects from the Litestream bucket; local dev and
// clone runs can point EVAL_REPORT_FILE at a snapshot produced by cmd/eval.
// Anything else serves the unavailable state until a report exists.
func newEvalReportCache(cfg config.Config, logger zerolog.Logger) *eval.ReportCache {
	if cfg.IsProd() {
		bucket, err := evalReportBucket(os.Getenv)
		if err != nil {
			logger.Error().Err(err).Msg("eval report: resolve GCS bucket")
			return eval.NewReportCache(nil)
		}
		if bucket == "" {
			logger.Warn().Msg("eval report: no GCS bucket configured; /docs/market-eval is unavailable")
			return eval.NewReportCache(nil)
		}
		return eval.NewReportCache(eval.NewGCSReportSource(nil, "", bucket))
	}
	if cfg.EvalReportFile != "" {
		return eval.NewReportCache(eval.NewFileReportSource(cfg.EvalReportFile))
	}
	return eval.NewReportCache(nil)
}

// evalReportBucket resolves the GCS bucket that holds Litestream and eval
// report objects, matching the writer lease's LITESTREAM_REPLICA_URL then
// LITESTREAM_BUCKET precedence.
func evalReportBucket(env config.Env) (string, error) {
	if env == nil {
		env = os.Getenv
	}
	replicaURL := strings.TrimSpace(env("LITESTREAM_REPLICA_URL"))
	if replicaURL != "" {
		if !strings.HasPrefix(replicaURL, "gs://") {
			return "", nil
		}
		bucket, _, err := lease.ParseGCSReplicaURL(replicaURL)
		if err != nil {
			return "", err
		}
		return bucket, nil
	}
	return strings.TrimSpace(env("LITESTREAM_BUCKET")), nil
}

// newProvider builds the Google sign-in provider, or returns nil when Google is
// not configured in dev.
func newProvider(ctx context.Context, cfg config.Config) (auth.Provider, error) {
	return newProviderForIssuer(ctx, cfg, "")
}

// newProviderForIssuer is newProvider with a testable issuer. An empty issuer
// means Google.
func newProviderForIssuer(
	ctx context.Context,
	cfg config.Config,
	issuer string,
) (auth.Provider, error) {
	if cfg.GoogleClientID == "" {
		return nil, nil //nolint:nilnil // no provider is the dev-only case.
	}

	provider, err := auth.NewGoogleProvider(
		ctx,
		cfg.GoogleClientID,
		cfg.GoogleClientSecret,
		strings.TrimRight(cfg.BaseURL, "/")+"/auth/google/callback",
		issuer,
	)
	if err != nil {
		return nil, fmt.Errorf("google sign-in: %w", err)
	}

	return provider, nil
}

// newRenderer reads templates from disk on every request in dev, so an edit
// shows up on reload, and from the binary in prod.
func newRenderer(cfg config.Config) (*web.Renderer, error) {
	if cfg.IsProd() {
		renderer, err := web.NewRenderer(assets.Templates, false)
		if err != nil {
			return nil, fmt.Errorf("load templates: %w", err)
		}

		return renderer, nil
	}

	renderer, err := web.NewRenderer(os.DirFS("web"), true)
	if err != nil {
		return nil, fmt.Errorf("load templates from web/ (run from the repo root): %w", err)
	}

	return renderer, nil
}

// newLogger writes JSON in prod for Cloud Run's log parser and a readable
// console format in dev. Prod events also carry Cloud Logging's severity
// field beside zerolog's level.
func newLogger(cfg config.Config, out io.Writer) zerolog.Logger {
	logger := zerolog.New(out)
	if !cfg.IsProd() {
		logger = zerolog.New(zerolog.ConsoleWriter{Out: out, TimeFormat: time.TimeOnly})
	} else {
		logger = logger.Hook(severityHook{})
	}
	return logger.Level(cfg.LogLevel).With().Timestamp().Logger()
}

// severityHook writes Cloud Logging's severity from zerolog's level.
type severityHook struct{}

// Run adds the severity field for leveled events.
func (severityHook) Run(e *zerolog.Event, level zerolog.Level, _ string) {
	if severity, ok := cloudSeverity(level); ok {
		e.Str("severity", severity)
	}
}

// cloudSeverity maps a zerolog level to a Cloud Logging severity.
func cloudSeverity(level zerolog.Level) (string, bool) {
	switch level {
	case zerolog.TraceLevel, zerolog.DebugLevel:
		return "DEBUG", true
	case zerolog.InfoLevel:
		return "INFO", true
	case zerolog.WarnLevel:
		return "WARNING", true
	case zerolog.ErrorLevel:
		return "ERROR", true
	case zerolog.FatalLevel, zerolog.PanicLevel:
		return "CRITICAL", true
	default:
		return "", false
	}
}

// newMux builds the routes. Health, static files, and the sign-in screens sit
// outside the shell's checks. POST /internal/prefill, POST /internal/reminders,
// POST /internal/results, and POST /internal/refresh sit outside cookie/CSRF
// middleware and use bearer auth instead. Everything else needs a signed-in
// user and an active group, and every non-GET form must come from HTMX or be
// one of the plain forms. mountExtra adds dev-only routes behind those same
// checks; it may be nil outside sandbox mode.
func newMux(
	shell, static, screenshots, share, healthz, prefill, reminders, refreshHandler, resultsHandler http.Handler,
	handlers *auth.Handlers,
	groupHandlers *groups.Handlers,
	scope func(http.Handler) http.Handler,
	pageViews func(http.Handler) http.Handler,
	kick func(),
	mountExtra func(*http.ServeMux),
) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /healthz", healthz)
	mux.Handle("GET /readyz", healthz)
	mux.Handle("GET /static/{path...}", static)
	favicon := web.FaviconHandler()
	mux.Handle("GET /favicon.ico", favicon)
	mux.Handle("GET /apple-touch-icon.png", favicon)
	mux.Handle("GET /apple-touch-icon-precomposed.png", favicon)
	mux.Handle("GET /manifest.webmanifest", web.ManifestHandler())
	mux.Handle("GET /sw.js", web.ServiceWorkerHandler())
	mux.Handle("GET /robots.txt", robotsHandler())
	mux.Handle("GET /screenshots/{file}", screenshots)
	if share != nil {
		mux.Handle("GET /s/{token}", share)
	}
	handlers.Routes(mux)

	app := http.NewServeMux()
	app.Handle("/", shell)
	if groupHandlers != nil {
		groupHandlers.Routes(app)
	}
	if mountExtra != nil {
		mountExtra(app)
	}
	protected := scope(kickOnPage(kick)(web.RecordMuxRoute(app)))
	if pageViews != nil {
		protected = pageViews(protected)
	}
	mux.Handle("/", handlers.RequireUser(protected))

	csrfProtected := handlers.CSRF(web.RecordMuxRoute(mux))
	outer := http.NewServeMux()
	mounted := false
	if prefill != nil {
		outer.Handle("POST /internal/prefill", prefill)
		mounted = true
	}
	if reminders != nil {
		outer.Handle("POST /internal/reminders", reminders)
		mounted = true
	}
	if refreshHandler != nil {
		outer.Handle("POST /internal/refresh", refreshHandler)
		mounted = true
	}
	if resultsHandler != nil {
		outer.Handle("POST /internal/results", resultsHandler)
		mounted = true
	}
	if !mounted {
		return csrfProtected
	}
	outer.Handle("/", csrfProtected)
	return web.RecordMuxRoute(outer)
}

type prefillRunner interface {
	RunPrefill(ctx context.Context) (refresh.PrefillReport, error)
}

// newPrefillHandler serves POST /internal/prefill synchronously with fail-closed
// constant-time bearer auth.
func newPrefillHandler(
	stopCtx context.Context,
	token string,
	sandbox bool,
	runner prefillRunner,
	logger zerolog.Logger,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			http.NotFound(w, r)
			return
		}
		if !validBearerToken(r.Header.Get("Authorization"), token) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
			return
		}
		if sandbox || runner == nil {
			http.Error(w, "prefill is disabled in sandbox mode", http.StatusServiceUnavailable)
			return
		}

		prefillCtx, cancel := context.WithTimeout(r.Context(), prefillTimeout)
		defer cancel()
		if stopCtx != nil {
			unregister := context.AfterFunc(stopCtx, cancel)
			defer unregister()
		}

		report, err := runner.RunPrefill(prefillCtx)
		if err != nil {
			logger.Error().Err(err).Msg("prefill: run")
			writeJSON(w, http.StatusInternalServerError, map[string]any{
				"error":  err.Error(),
				"report": report,
			})
			return
		}
		writeJSON(w, http.StatusOK, report)
	})
}

// reminderRunner delivers one reminder fire. *reminders.Service satisfies it.
type reminderRunner interface {
	Fire(ctx context.Context, slipID int64, start time.Time, leadMinutes int) (reminders.Report, error)
}

// newReminderHandler serves POST /internal/reminders?slip=&start=&lead= with
// the prefill handler's fail-closed bearer auth. The task only has to arrive on
// time: the fire rechecks the slip, its start, and the checkpoint window from
// SQLite, and push_log makes a retry send nothing.
func newReminderHandler(token string, runner reminderRunner, logger zerolog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			http.NotFound(w, r)
			return
		}
		if !validBearerToken(r.Header.Get("Authorization"), token) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
			return
		}
		if runner == nil {
			http.Error(w, "reminders are disabled", http.StatusServiceUnavailable)
			return
		}

		slipID, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("slip")), 10, 64)
		if err != nil || slipID <= 0 {
			http.Error(w, "slip must be a positive number", http.StatusBadRequest)
			return
		}
		startUnix, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("start")), 10, 64)
		if err != nil || startUnix <= 0 {
			http.Error(w, "start must be a unix timestamp", http.StatusBadRequest)
			return
		}
		rawLead := strings.TrimSpace(r.URL.Query().Get("lead"))
		if rawLead == "" {
			writeJSON(w, http.StatusOK, reminders.Report{Skipped: "stale"})
			return
		}
		leadMinutes, err := strconv.Atoi(rawLead)
		if err != nil {
			http.Error(w, "lead must be a known checkpoint in minutes", http.StatusBadRequest)
			return
		}
		if _, ok := reminders.CheckpointForLead(leadMinutes); !ok {
			http.Error(w, "lead must be a known checkpoint in minutes", http.StatusBadRequest)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), reminderTimeout)
		defer cancel()
		report, err := runner.Fire(ctx, slipID, time.Unix(startUnix, 0).UTC(), leadMinutes)
		if err != nil {
			logger.Error().Err(err).Int64("slip", slipID).Int("lead", leadMinutes).Msg("reminders: fire")
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, report)
	})
}

type refreshRunner interface {
	RunKick(ctx context.Context) error
}

// newRefreshHandler serves POST /internal/refresh synchronously with fail-closed
// constant-time bearer auth. Individual source failures are fail-soft inside
// RunKick; only fatal store errors or cancellation return 500 so Cloud Tasks
// retries transient failures without storming upstream APIs.
func newRefreshHandler(
	stopCtx context.Context,
	token string,
	sandbox bool,
	runner refreshRunner,
	logger zerolog.Logger,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			http.NotFound(w, r)
			return
		}
		if !validBearerToken(r.Header.Get("Authorization"), token) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
			return
		}
		if sandbox || runner == nil {
			http.Error(w, "refresh is disabled in sandbox mode", http.StatusServiceUnavailable)
			return
		}

		refreshCtx, cancel := context.WithTimeout(r.Context(), refreshTaskTimeout)
		defer cancel()
		if stopCtx != nil {
			unregister := context.AfterFunc(stopCtx, cancel)
			defer unregister()
		}

		if err := runner.RunKick(refreshCtx); err != nil {
			logger.Error().Err(err).Msg("refresh: run")
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
}

type taskEnqueuer interface {
	Enqueue(ctx context.Context, spec cloudtasks.TaskSpec) error
}

type refreshDispatcherConfig struct {
	enqueuer  taskEnqueuer
	baseCtx   context.Context
	targetURL string
	token     string
	fallback  func()
	now       func() time.Time
	cooldown  time.Duration
	timeout   time.Duration
	logger    zerolog.Logger
}

// refreshDispatcher enqueues at most one Cloud Task per cooldown window to run
// POST /internal/refresh at unthrottled CPU, falling back to an in-process kick
// if the enqueue fails.
type refreshDispatcher struct {
	enqueuer  taskEnqueuer
	baseCtx   context.Context
	targetURL string
	token     string
	fallback  func()
	now       func() time.Time
	cooldown  time.Duration
	timeout   time.Duration
	logger    zerolog.Logger

	mu           sync.Mutex
	lastEnqueued time.Time
}

func newRefreshDispatcher(cfg refreshDispatcherConfig) *refreshDispatcher {
	baseCtx := cfg.baseCtx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	now := cfg.now
	if now == nil {
		now = time.Now
	}
	cooldown := cfg.cooldown
	if cooldown <= 0 {
		cooldown = kickDispatchCooldown
	}
	timeout := cfg.timeout
	if timeout <= 0 {
		timeout = kickEnqueueTimeout
	}
	return &refreshDispatcher{
		enqueuer:  cfg.enqueuer,
		baseCtx:   baseCtx,
		targetURL: cfg.targetURL,
		token:     cfg.token,
		fallback:  cfg.fallback,
		now:       now,
		cooldown:  cooldown,
		timeout:   timeout,
		logger:    cfg.logger,
	}
}

func (d *refreshDispatcher) Dispatch() {
	if d == nil || d.enqueuer == nil {
		if d != nil && d.fallback != nil {
			d.fallback()
		}
		return
	}

	now := d.now()
	d.mu.Lock()
	if !d.lastEnqueued.IsZero() && now.Sub(d.lastEnqueued) < d.cooldown {
		d.mu.Unlock()
		return
	}
	prevEnqueued := d.lastEnqueued
	d.lastEnqueued = now
	d.mu.Unlock()

	ctx, cancel := context.WithTimeout(d.baseCtx, d.timeout)
	defer cancel()

	key := fmt.Sprintf("refresh-%d", now.UTC().Unix()/60)
	err := d.enqueuer.Enqueue(ctx, cloudtasks.TaskSpec{
		Key:              key,
		URL:              d.targetURL,
		BearerToken:      d.token,
		DispatchDeadline: refreshTaskTimeout,
	})
	if err == nil || errors.Is(err, cloudtasks.ErrAlreadyExists) {
		return
	}

	d.mu.Lock()
	if d.lastEnqueued.Equal(now) {
		d.lastEnqueued = prevEnqueued
	}
	d.mu.Unlock()

	d.logger.Warn().
		Err(err).
		Str("task_key", key).
		Msg("refresh: cloud tasks enqueue failed; falling back to in-process kick")
	if d.fallback != nil {
		d.fallback()
	}
}

func validBearerToken(header, want string) bool {
	if want == "" {
		return false
	}
	const prefix = "Bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return false
	}
	got := header[len(prefix):]
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// kickOnPage starts a refresh pass for full-page GETs concurrently with page
// rendering and waits for the dispatch to finish before returning, so an
// on-demand Cloud Tasks enqueue completes while request CPU is unthrottled.
// HTMX partials and SSE streams skip it: the page load that mounted them
// already kicked, and an open stream must not trigger a sync on every reconnect.
func kickOnPage(kick func()) func(http.Handler) http.Handler {
	if kick == nil {
		return func(next http.Handler) http.Handler { return next }
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isFullPageGet(r) {
				next.ServeHTTP(w, r)
				return
			}
			done := make(chan struct{})
			go func() {
				defer close(done)
				kick()
			}()
			next.ServeHTTP(w, r)
			<-done
		})
	}
}

// isFullPageGet reports whether a request is a browser page load rather than an
// HTMX partial or an EventSource stream.
func isFullPageGet(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	if r.Header.Get("Hx-Request") == "true" {
		return false
	}
	if strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		return false
	}
	return !strings.HasSuffix(r.URL.Path, "/events")
}

// newHealthzHandler answers Cloud Run's startup and liveness probes. It pings
// SQLite, so a revision whose database is closed or unreachable is replaced
// instead of serving errors. The body is a fixed word: the SQLite error goes to
// the log, never to the probe.
func newHealthzHandler(database *sql.DB, logger zerolog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), healthzPingTimeout)
		defer cancel()

		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if err := database.PingContext(ctx); err != nil {
			logger.Error().Err(err).Msg("healthz: ping database")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("unavailable"))
			return
		}
		_, _ = w.Write([]byte("ok"))
	})
}

// shutdownHooks are the drains serve runs around http.Server.Shutdown. Both use
// the same shutdown context, so the whole stop fits Cloud Run's kill window.
type shutdownHooks struct {
	// beforeHTTP ends handlers that would otherwise hold the drain open, such
	// as open SSE streams. It may be nil.
	beforeHTTP func()
	// afterHTTP waits for background work that writes to SQLite, so it cannot
	// outlive the database. It may be nil.
	afterHTTP func(context.Context) error
}

// listenAndServe serves server.Addr until ctx is cancelled. The hooks drain the
// server's long-lived handlers and its background work; either may be nil.
func listenAndServe(
	ctx context.Context,
	logger zerolog.Logger,
	server *http.Server,
	hooks shutdownHooks,
) error {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", server.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", server.Addr, err)
	}
	return serve(ctx, logger, server, listener, hooks)
}

// serve serves until ctx is cancelled, then drains for up to shutdownTimeout.
// The hooks end long-lived handlers and background writers in that order.
func serve(
	ctx context.Context,
	logger zerolog.Logger,
	server *http.Server,
	listener net.Listener,
	hooks shutdownHooks,
) error {
	logger.Info().Str("addr", listener.Addr().String()).Msg("listening")

	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}

	logger.Info().Msg("shutting down")
	if hooks.beforeHTTP != nil {
		hooks.beforeHTTP()
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	shutdownErr := server.Shutdown(shutdownCtx)
	if shutdownErr != nil {
		shutdownErr = fmt.Errorf("shut down: %w", shutdownErr)
	}
	// The background drain runs even when the HTTP drain expired: a sync still
	// writing is the worst thing to leave open while the database closes.
	if hooks.afterHTTP != nil {
		if err := hooks.afterHTTP(shutdownCtx); err != nil {
			return errors.Join(shutdownErr, fmt.Errorf("drain refresh: %w", err))
		}
	}
	if shutdownErr != nil {
		return shutdownErr
	}
	if err := <-done; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// waitForGroup blocks until wg is done or ctx is cancelled. An expired ctx
// leaves one goroutine behind until the work it waits on finishes.
func waitForGroup(ctx context.Context, wg *sync.WaitGroup) error {
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

const slowRequestThreshold = 250 * time.Millisecond

func durationMS(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000.0
}

// withRequestTiming logs HTTP request durations with per-phase breakdowns
// (db_ms, board_ms, render_ms) and emits Server-Timing headers when
// emitServerTiming is true. Long-lived SSE streams are skipped.
func withRequestTiming(logger zerolog.Logger, emitServerTiming bool) func(http.Handler) http.Handler {
	return withRequestTimingThreshold(logger, emitServerTiming, slowRequestThreshold)
}

func withRequestTimingThreshold(
	logger zerolog.Logger,
	emitServerTiming bool,
	slowThreshold time.Duration,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isSSEStream(r) {
				next.ServeHTTP(w, r)
				return
			}
			ctx, timings := web.WithPhaseTimings(r.Context())
			start := time.Now()
			rw := &timingResponseWriter{
				ResponseWriter:   w,
				status:           http.StatusOK,
				start:            start,
				timings:          timings,
				emitServerTiming: emitServerTiming,
			}
			reqWithCtx := r.WithContext(ctx)
			next.ServeHTTP(rw, reqWithCtx)

			duration := time.Since(start)
			route := routeLabel(reqWithCtx, timings.Route())
			level := zerolog.InfoLevel
			if isNoiseRoute(route) && rw.status < http.StatusInternalServerError {
				level = zerolog.DebugLevel
			}
			if duration >= slowThreshold {
				level = zerolog.WarnLevel
			}
			logger.WithLevel(level).
				Str("method", r.Method).
				Str("path", r.URL.Path).
				Str("route", route).
				Int("status", rw.status).
				Float64("duration_ms", durationMS(duration)).
				Float64("db_ms", durationMS(timings.DB())).
				Float64("board_ms", durationMS(timings.Board())).
				Float64("render_ms", durationMS(timings.Render())).
				Bool("full_page", isFullPageGet(r)).
				Msg("http request")
		})
	}
}

func routeLabel(r *http.Request, recorded string) string {
	pattern := recorded
	if pattern == "" {
		pattern = r.Pattern
	}
	if pattern != "" {
		if _, rest, ok := strings.Cut(pattern, " "); ok && strings.HasPrefix(rest, "/") {
			pattern = rest
		}
		if pattern == "/{$}" {
			return "/"
		}
		return pattern
	}
	return r.URL.Path
}

func isNoiseRoute(route string) bool {
	switch route {
	case "/healthz", "/readyz", "/sw.js", "/manifest.webmanifest", "/robots.txt",
		"/favicon.ico", "/apple-touch-icon.png", "/apple-touch-icon-precomposed.png",
		"/static/{path...}", "/client-timing", "/engagement":
		return true
	default:
		return strings.HasPrefix(route, "/static/")
	}
}

type timingResponseWriter struct {
	http.ResponseWriter
	status           int
	wroteHeader      bool
	start            time.Time
	timings          *web.PhaseTimings
	emitServerTiming bool
}

func (w *timingResponseWriter) WriteHeader(statusCode int) {
	if w.wroteHeader {
		return
	}
	w.status = statusCode
	w.wroteHeader = true
	if w.emitServerTiming {
		w.Header().Set("Server-Timing", formatServerTiming(w.timings, time.Since(w.start)))
	}
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *timingResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}

func (w *timingResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func formatServerTiming(timings *web.PhaseTimings, total time.Duration) string {
	return fmt.Sprintf(
		"db;dur=%.2f, board;dur=%.2f, render;dur=%.2f, total;dur=%.2f",
		durationMS(timings.DB()),
		durationMS(timings.Board()),
		durationMS(timings.Render()),
		durationMS(total),
	)
}

func isSSEStream(r *http.Request) bool {
	if strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		return true
	}
	return strings.HasSuffix(r.URL.Path, "/events")
}

// robotsHandler disallows crawlers on all routes without requiring a session.
func robotsHandler() http.Handler {
	const body = "User-agent: *\nDisallow: /\n"
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, body)
	})
}

const gzipMinBytes = 1024

var gzipWriterPool = sync.Pool{
	New: func() any {
		w, err := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		if err != nil {
			panic(err)
		}
		return w
	},
}

// withGzip compresses eligible responses >= 1 KB when the client accepts gzip,
// bypassing SSE streams, static assets, already-encoded responses, and bodyless statuses.
func withGzip(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead ||
			!strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") ||
			isSSEStream(r) ||
			strings.HasPrefix(r.URL.Path, "/static/") {
			next.ServeHTTP(w, r)
			return
		}
		grw := &gzipResponseWriter{
			ResponseWriter: w,
			status:         http.StatusOK,
		}
		defer grw.close()
		next.ServeHTTP(grw, r)
	})
}

type gzipResponseWriter struct {
	http.ResponseWriter
	gz          *gzip.Writer
	buf         []byte
	status      int
	wroteHeader bool
	decided     bool
}

func (w *gzipResponseWriter) WriteHeader(statusCode int) {
	if w.wroteHeader {
		return
	}
	w.status = statusCode
	w.wroteHeader = true
	if w.decided {
		w.ResponseWriter.WriteHeader(statusCode)
	}
}

func (w *gzipResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.status = http.StatusOK
		w.wroteHeader = true
	}
	if w.decided {
		if w.gz != nil {
			return w.gz.Write(p)
		}
		return w.ResponseWriter.Write(p)
	}
	if w.shouldBypassGzip() {
		if err := w.startRaw(); err != nil {
			return 0, err
		}
		return w.ResponseWriter.Write(p)
	}
	if len(w.buf)+len(p) < gzipMinBytes {
		w.buf = append(w.buf, p...)
		return len(p), nil
	}
	w.startGzip(p)
	return w.gz.Write(p)
}

func (w *gzipResponseWriter) Flush() {
	if !w.decided {
		if !w.wroteHeader {
			w.status = http.StatusOK
			w.wroteHeader = true
		}
		_ = w.startRaw()
	} else if w.gz != nil {
		_ = w.gz.Flush()
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *gzipResponseWriter) shouldBypassGzip() bool {
	if w.status == http.StatusNoContent || w.status == http.StatusNotModified || (w.status >= 100 && w.status < 200) {
		return true
	}
	if w.Header().Get("Content-Encoding") != "" {
		return true
	}
	return strings.Contains(w.Header().Get("Content-Type"), "text/event-stream")
}

func (w *gzipResponseWriter) startRaw() error {
	w.decided = true
	w.ResponseWriter.WriteHeader(w.status)
	if len(w.buf) > 0 {
		//nolint:gosec // G705: middleware flushes the downstream handler's own buffered bytes.
		_, err := w.ResponseWriter.Write(w.buf)
		w.buf = nil
		return err
	}
	return nil
}

func (w *gzipResponseWriter) startGzip(firstChunk []byte) {
	w.decided = true
	h := w.Header()
	if h.Get("Content-Type") == "" {
		sample := w.buf
		if len(sample) < 512 {
			need := min(len(firstChunk), 512-len(sample))
			combined := make([]byte, len(sample)+need)
			copy(combined, sample)
			copy(combined[len(sample):], firstChunk[:need])
			sample = combined
		}
		h.Set("Content-Type", http.DetectContentType(sample))
	}
	h.Set("Content-Encoding", "gzip")
	h.Del("Content-Length")
	if !strings.Contains(strings.Join(h.Values("Vary"), ","), "Accept-Encoding") {
		h.Add("Vary", "Accept-Encoding")
	}
	w.ResponseWriter.WriteHeader(w.status)

	gz := gzipWriterPool.Get().(*gzip.Writer)
	gz.Reset(w.ResponseWriter)
	w.gz = gz
	if len(w.buf) > 0 {
		_, _ = w.gz.Write(w.buf)
		w.buf = nil
	}
}

func (w *gzipResponseWriter) close() {
	if w.gz != nil {
		_ = w.gz.Close()
		w.gz.Reset(io.Discard)
		gzipWriterPool.Put(w.gz)
		w.gz = nil
		return
	}
	if !w.decided {
		if w.wroteHeader {
			w.ResponseWriter.WriteHeader(w.status)
		}
		if len(w.buf) > 0 {
			_, _ = w.ResponseWriter.Write(w.buf)
			w.buf = nil
		}
	}
}

// withPprof exposes net/http/pprof under /debug/pprof/ in non-prod
// environments and returns 404 in prod.
func withPprof(next http.Handler, isProd bool) http.Handler {
	mux := http.NewServeMux()
	if !isProd {
		mux.HandleFunc("GET /debug/pprof/", pprof.Index)
		mux.HandleFunc("GET /debug/pprof/cmdline", pprof.Cmdline)
		mux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
		mux.HandleFunc("GET /debug/pprof/symbol", pprof.Symbol)
		mux.HandleFunc("GET /debug/pprof/trace", pprof.Trace)
	} else {
		mux.Handle("/debug/pprof/", http.NotFoundHandler())
	}
	mux.Handle("/", next)
	return mux
}

func leaseStatePath(dbPath string) string {
	if dbPath == "" {
		dbPath = "/data/parlay.db"
	}
	return filepath.Join(filepath.Dir(dbPath), ".writer.lease")
}

func newLeaseManager(ctx context.Context, holder string) (*lease.Manager, bool, error) {
	replicaURL := strings.TrimSpace(os.Getenv("LITESTREAM_REPLICA_URL"))
	if replicaURL == "" {
		if bucket := strings.TrimSpace(os.Getenv("LITESTREAM_BUCKET")); bucket != "" {
			replicaURL = "gs://" + bucket + "/parlay.db"
		}
	}
	if !strings.HasPrefix(replicaURL, "gs://") {
		return nil, false, nil
	}
	if strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV"))) != "prod" &&
		strings.TrimSpace(os.Getenv("ALLOW_GCS_LEASE")) != "1" {
		return nil, false, fmt.Errorf(
			"refusing GCS writer lease %s when APP_ENV!=prod (set ALLOW_GCS_LEASE=1 to override)",
			replicaURL,
		)
	}
	bucket, object, err := lease.ParseGCSReplicaURL(replicaURL)
	if err != nil {
		return nil, false, err
	}
	client, err := lease.DefaultGCSClient(ctx)
	if err != nil {
		return nil, false, err
	}
	store := lease.NewGCSStore(client, "", bucket, object)
	return lease.NewManager(store, holder, lease.DefaultTTL), true, nil
}

func newHolderID() string {
	prefix := strings.TrimSpace(os.Getenv("K_REVISION"))
	if prefix == "" {
		host, _ := os.Hostname()
		prefix = strings.TrimSpace(host)
	}
	if prefix == "" {
		prefix = "unknown"
	}
	var buf [6]byte
	_, _ = rand.Read(buf[:])
	return fmt.Sprintf("%s-%d-%s", prefix, os.Getpid(), hex.EncodeToString(buf[:]))
}

func newLeaseWaitLogger(w io.Writer) func(lease.Record) {
	return func(rec lease.Record) {
		_, _ = fmt.Fprintf(
			w,
			"parlay-club: lease held by %s until %s; waiting\n",
			rec.Holder,
			rec.ExpiresAt.UTC().Format(time.RFC3339),
		)
	}
}

func runLeaseAcquire() error {
	ctx, cancel := context.WithTimeout(context.Background(), lease.DefaultAcquireWait+10*time.Second)
	defer cancel()

	mgr, enabled, err := newLeaseManager(ctx, newHolderID())
	if err != nil || !enabled {
		return err
	}
	mgr.OnWait = newLeaseWaitLogger(os.Stderr)
	st, err := mgr.Acquire(ctx, lease.DefaultAcquireWait, lease.DefaultPollInterval)
	if err != nil {
		return err
	}
	_ = mgr.ClearDrain(ctx)
	return lease.SaveState(leaseStatePath(os.Getenv("DB_PATH")), st)
}

func runLeaseRelease() error {
	path := leaseStatePath(os.Getenv("DB_PATH"))
	st, err := lease.LoadState(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer func() { _ = os.Remove(path) }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	mgr, enabled, err := newLeaseManager(ctx, st.Holder)
	if err != nil || !enabled {
		return err
	}
	return mgr.Release(ctx, st)
}

func startLeaseWatcher(ctx context.Context, dbPath string, logger zerolog.Logger, onDrain func()) *lease.Watcher {
	path := leaseStatePath(dbPath)
	st, err := lease.LoadState(path)
	if err != nil {
		return nil
	}
	mgr, enabled, err := newLeaseManager(ctx, st.Holder)
	if err != nil || !enabled {
		if err != nil {
			logger.Error().Err(err).Msg("init lease manager")
		}
		return nil
	}
	w := lease.NewWatcher(mgr, path, st, lease.DefaultRenewInterval, func(err error) {
		logger.Error().Err(err).Str("holder", st.Holder).Msg("writer lease lost; exiting to prevent split-brain")
		os.Exit(1)
	})
	if onDrain != nil {
		w.SetOnDrain(func() {
			logger.Info().Str("holder", st.Holder).Msg("drain requested; shutting down gracefully")
			onDrain()
		})
	}
	go w.Run(ctx)
	return w
}

func withLeaseCheck(w *lease.Watcher, next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" && r.URL.Path != "/readyz" {
			_ = w.EnsureFresh(r.Context())
		}
		next.ServeHTTP(rw, r)
	})
}
