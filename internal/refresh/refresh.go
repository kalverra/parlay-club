// Package refresh decides when outside data is fetched and writes the results
// through the store. It owns the per-source staleness rules, single-flight
// keyed by source, and the in-memory backoff after a failure, delegating odds
// provider orchestration, credit floors, and row mapping to internal/oddsync.
// Callers kick it from a page load; it returns at once and does the work in
// the background.
package refresh

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	// Embed the zone database so America/New_York resolves in a container
	// without a separate tzdata package.
	_ "time/tzdata"

	"github.com/rs/zerolog"
	"golang.org/x/sync/singleflight"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/eval"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
	"github.com/kalverra/parlay-club/internal/ingest/weather"
	"github.com/kalverra/parlay-club/internal/oddsync"
	"github.com/kalverra/parlay-club/internal/slips"
)

// Source keys written to sync_state.
const (
	// ScoreboardSource is the current week's slate, scores, and status.
	ScoreboardSource = "espn:scoreboard"
	// OddsLinesSource is the week's game lines.
	OddsLinesSource = oddsync.OddsLinesSource
	// TheOddsAPISource is The Odds API's event list, lines, and props. Its
	// "odds:" prefix makes the archive label its responses as odds.
	TheOddsAPISource = oddsync.TheOddsAPISource
	// OddsLinesEnrichSource is the sync_state key for game-line link enrichment
	// from The Odds API.
	OddsLinesEnrichSource = oddsync.OddsLinesEnrichSource
	// GradeSource is the sync_state key for auto-grading pending legs on final games.
	GradeSource = "grade"
	// GameDayPrefillSource is the sync_state key for the one-shot per-game-day pre-fill.
	GameDayPrefillSource = "prefill:gameday"
	// EvalSnapshotSource is the in-memory backoff key for background market
	// eval snapshot refreshes.
	EvalSnapshotSource = "eval:snapshot"
	// weatherSourcePrefix keys per-game forecasts.
	weatherSourcePrefix = "weather:"
	// nflverseSourcePrefix keys per-season nflverse efficiency and usage syncs.
	nflverseSourcePrefix = "nflverse:season:"
)

// WeatherSource returns the sync_state key for one game's forecast.
func WeatherSource(gameID string) string {
	return weatherSourcePrefix + gameID
}

// OddsPropsSource returns the sync_state key for one game's props.
func OddsPropsSource(gameID string) string {
	return oddsync.OddsPropsSource(gameID)
}

// OddsPropsEnrichSource returns the sync_state key for one game's prop link enrichment.
func OddsPropsEnrichSource(gameID string) string {
	return oddsync.OddsPropsEnrichSource(gameID)
}

// OddsLinesMarketEnrichSource returns the sync_state key for one game-line
// market's lock-time link enrichment.
func OddsLinesMarketEnrichSource(market string) string {
	return oddsync.OddsLinesMarketEnrichSource(market)
}

// OddsPropsMarketEnrichSource returns the sync_state key for one game's
// per-market lock-time prop link enrichment.
func OddsPropsMarketEnrichSource(gameID, market string) string {
	return oddsync.OddsPropsMarketEnrichSource(gameID, market)
}

// RosterSource returns the sync_state key for one team's roster.
func RosterSource(teamID string) string {
	return db.ArchiveRosterKey(teamID)
}

// GameLogSource returns the sync_state key for one athlete's game log.
func GameLogSource(athleteID string) string {
	return db.ArchiveGameLogKey(athleteID)
}

// SummarySource returns the sync_state key for one game's summary.
func SummarySource(gameID string) string {
	return db.ArchiveSummaryKey(gameID)
}

// NFLverseSource returns the sync_state key for one season's nflverse sync.
func NFLverseSource(season int) string {
	return fmt.Sprintf("%s%d", nflverseSourcePrefix, season)
}

// Staleness windows and the failure backoff. The odds windows match the credit
// budget in docs/reference/data-sources.md.
const (
	scoreboardLiveAge       = 2 * time.Minute
	scoreboardGameDayAge    = 5 * time.Minute
	scoreboardIdleAge       = 15 * time.Minute
	weatherNearAge          = 15 * time.Minute
	weatherNearLookahead    = 6 * time.Hour
	weatherAge              = 30 * time.Minute
	weatherLookahead        = 48 * time.Hour
	oddsWeekdayAge          = 24 * time.Hour
	oddsEveAge              = 12 * time.Hour
	oddsGameDayAge          = 45 * time.Minute
	oddsLateAge             = 3 * time.Hour
	oddsPickLinesGameDayAge = 15 * time.Minute
	oddsPickLinesIdleAge    = 2 * time.Hour
	oddsPickLinesLookahead  = 2 * time.Hour
	oddsPropsAge            = 2 * time.Hour
	oddsPropsGameDayAge     = 30 * time.Minute
	oddsPropsNearKickoff    = 6 * time.Hour
	pickRefreshCooldown     = 2 * time.Minute
	rosterGameDayAge        = 2 * time.Hour
	rosterIdleAge           = 6 * time.Hour
	gameLogGameDayAge       = time.Hour
	gameLogIdleAge          = 4 * time.Hour
	summaryLiveAge          = 2 * time.Minute
	summaryGameDayAge       = 15 * time.Minute
	summaryIdleAge          = time.Hour
	summaryNearKickoff      = 4 * time.Hour
	nflverseActiveAge       = 6 * time.Hour
	nflverseIdleAge         = 24 * time.Hour
	nflversePostFinalWindow = 12 * time.Hour
	prefillIdempotencyAge   = 15 * time.Minute
	prefillConcurrency      = 4
	fastSourceConcurrency   = 4
	prefillKickTimeout      = 2 * time.Minute
	prefillStartHour        = 6
	failureBackoff          = 5 * time.Minute
	syncTimeout             = 30 * time.Second
	bulkSyncTimeout         = 90 * time.Second
	evalSnapshotTimeout     = 90 * time.Second
	requestTimeout          = 10 * time.Second
	defaultWeatherPace      = 250 * time.Millisecond
	// DisableWeatherPace disables inter-request pacing in laneWeather when
	// passed to Deps.WeatherPace (e.g., offline sandbox replay or tests).
	DisableWeatherPace time.Duration = -1
)

// Credit floors. The odds client uses the free event list first, so refresh
// can check a fresh balance before spending on game lines.
const (
	// OddsLinesFloor is the least remaining balance that permits the lines call.
	OddsLinesFloor = oddsync.LinesFloor
	// OddsPropsFloor is the least remaining balance that permits the props call.
	OddsPropsFloor = oddsync.PropsFloor
	// TheOddsAPIEnrichFloor is the least remaining The Odds API balance that
	// permits enrichment while Parlay API supplied the week's lines or game props.
	TheOddsAPIEnrichFloor = oddsync.EnrichFloor
	// TheOddsAPIFallbackFloor is the least remaining The Odds API balance that
	// lets it serve the week's lines or game props when Parlay API is unavailable.
	TheOddsAPIFallbackFloor = oddsync.FallbackFloor
)

// Clock returns the current time. The server passes time.Now; tests pass a
// clock they move by hand.
type Clock func() time.Time

// ScoreboardClient is the slice of *espn.Client refresh needs.
type ScoreboardClient interface {
	Scoreboard(ctx context.Context, params espn.ScoreboardParams) (espn.Scoreboard, error)
}

// ESPNResearchClient is the slice of *espn.Client refresh needs for rosters, summaries, and game logs.
type ESPNResearchClient interface {
	Roster(ctx context.Context, espnTeamID string) ([]espn.RosterPlayer, error)
	SummaryInjuries(ctx context.Context, eventID string) (string, error)
	GameLog(ctx context.Context, athleteID string) (espn.GameLog, error)
}

// summaryClient is optionally implemented by ESPNResearchClient (such as
// *espn.Client) to fetch both injuries and box score from one /summary call.
type summaryClient interface {
	Summary(ctx context.Context, eventID string) (espn.GameSummary, error)
}

// BoxScoreClient is the slice of *espn.Client refresh needs to auto-grade
// player prop legs on final games.
type BoxScoreClient interface {
	BoxScore(ctx context.Context, eventID string) (espn.BoxScore, error)
}

// SlipGrader applies automatic leg grades through the slip service.
type SlipGrader interface {
	AutoGradeLegs(ctx context.Context, grades []slips.AutoGrade) error
	AutoLockVersusIfDue(ctx context.Context, slipID int64) error
}

// ForecastClient is the slice of *weather.Client refresh needs.
type ForecastClient interface {
	Forecast(ctx context.Context, venue weather.Venue, kickoff time.Time) (weather.Forecast, error)
}

// NFLverseClient is the slice of *nflverse.Client refresh needs.
type NFLverseClient interface {
	Players(ctx context.Context) ([]nflverse.Player, error)
	TeamStats(ctx context.Context, season int) ([]nflverse.TeamWeek, error)
	PlayerStats(ctx context.Context, season int) ([]nflverse.PlayerWeek, error)
	SnapCounts(ctx context.Context, season int) ([]nflverse.SnapCount, error)
	FFOpportunity(ctx context.Context, season int) ([]nflverse.PlayerOpportunity, error)
}

// Publisher receives live change signals. *live.Hub satisfies it.
type Publisher interface {
	Publish(topic string)
}

// Deps are the services refresh works with.
type Deps struct {
	Store        *db.Store
	Scoreboard   ScoreboardClient
	ESPN         ESPNResearchClient
	BoxScore     BoxScoreClient
	Forecast     ForecastClient
	PrimaryOdds  oddsync.Provider
	FallbackOdds oddsync.Provider
	NFLverse     NFLverseClient
	Slips        SlipGrader
	Publisher    Publisher
	EvalCache    *eval.SnapshotCache
	// WeatherPace is the delay between executed Open-Meteo fetches in
	// laneWeather. Zero defaults to 250ms; a negative value (such as
	// DisableWeatherPace) disables pacing.
	WeatherPace time.Duration
	Now         Clock
	Logger      zerolog.Logger
}

// Service runs background syncs. Its zero value is not usable; build one with
// New.
type Service struct {
	store       *db.Store
	scoreboard  ScoreboardClient
	espn        ESPNResearchClient
	boxScore    BoxScoreClient
	forecast    ForecastClient
	odds        *oddsync.Coordinator
	nflverse    NFLverseClient
	slips       SlipGrader
	publisher   Publisher
	evalCache   *eval.SnapshotCache
	evalRunning atomic.Bool
	// refreshEval defaults to evalCache.RefreshIfStale; tests override it to
	// block or count async eval runs.
	refreshEval func(context.Context, time.Time) (bool, error)
	weatherPace time.Duration
	now         Clock
	logger      zerolog.Logger

	flight        singleflight.Group
	inFlightProps sync.Map

	mu           sync.Mutex
	backoff      map[string]time.Time
	liveCooldown map[int64]time.Time
	afterPass    func(context.Context)

	// stopCtx cancels the work Shutdown must not outlive: a sync still
	// fetching or writing while the database closes. stopMu makes the check
	// in KickContext and the goroutine it starts one step, so Shutdown cannot
	// wait on a pass that starts just after the wait begins.
	stopCtx    context.Context
	stopCancel context.CancelFunc
	stopMu     sync.Mutex

	wg sync.WaitGroup
}

type sourceLane int

const (
	laneFast sourceLane = iota
	laneWeather
	laneBulk
)

// source is one unit of refresh work. due reads the source's sync_state and
// says whether it needs a fetch. run fetches and writes, and reports whether
// any row changed.
type source struct {
	key       string
	flightKey string // empty uses key; separates single-flight scopes sharing a source key
	lane      sourceLane
	timeout   time.Duration // 0 uses syncTimeout (30s)
	due       func(context.Context, db.SyncState) (bool, error)
	run       func(context.Context) (bool, error)
}

// flight returns the single-flight key for src. Sources that share a
// sync_state key but cover different scopes, such as one kickoff versus the
// whole week, set flightKey so one scope's in-flight work never satisfies
// another's.
func (src source) flight() string {
	if src.flightKey != "" {
		return src.flightKey
	}
	return src.key
}

// New builds a refresh service. A nil clock means time.Now.
func New(deps Deps) *Service {
	now := deps.Now
	if now == nil {
		now = time.Now
	}
	espn := deps.ESPN
	if espn == nil {
		if ec, ok := deps.Scoreboard.(ESPNResearchClient); ok {
			espn = ec
		}
	}
	boxScore := deps.BoxScore
	if boxScore == nil {
		if bc, ok := deps.Scoreboard.(BoxScoreClient); ok {
			boxScore = bc
		} else if bc, ok := espn.(BoxScoreClient); ok {
			boxScore = bc
		}
	}
	oddsCoord := oddsync.New(oddsync.Config{
		Store:    deps.Store,
		Primary:  deps.PrimaryOdds,
		Fallback: deps.FallbackOdds,
		Logger:   deps.Logger,
	})
	weatherPace := deps.WeatherPace
	switch {
	case weatherPace < 0:
		weatherPace = 0
	case weatherPace == 0:
		weatherPace = defaultWeatherPace
	}
	stopCtx, stopCancel := context.WithCancel(context.Background())
	return &Service{
		store:        deps.Store,
		scoreboard:   deps.Scoreboard,
		espn:         espn,
		boxScore:     boxScore,
		forecast:     deps.Forecast,
		odds:         oddsCoord,
		nflverse:     deps.NFLverse,
		slips:        deps.Slips,
		publisher:    deps.Publisher,
		evalCache:    deps.EvalCache,
		weatherPace:  weatherPace,
		now:          now,
		logger:       deps.Logger,
		backoff:      make(map[string]time.Time),
		liveCooldown: make(map[int64]time.Time),
		stopCtx:      stopCtx,
		stopCancel:   stopCancel,
	}
}

// SetAfterPass registers a callback that runs after a refresh pass has read and
// written its sources. Reminder scheduling uses it: a kickoff change lands in
// the slate sync, and the callback runs once the pass has done its work. A nil
// fn disables the callback.
func (s *Service) SetAfterPass(fn func(context.Context)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.afterPass = fn
}

// notifyAfterPass hands the finished pass to the callback under its own
// timeout. Shutdown cancels it, and the work detaches from the caller because a
// page request may already have returned.
func (s *Service) notifyAfterPass(parent context.Context) {
	s.mu.Lock()
	fn := s.afterPass
	s.mu.Unlock()
	if fn == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), syncTimeout)
	defer cancel()
	unregister := context.AfterFunc(s.stopCtx, cancel)
	defer unregister()
	fn(ctx)
}

// Kick starts a background refresh pass and returns at once. It detaches from
// the caller's context so a finished page request does not cancel a sync.
func (s *Service) Kick() {
	s.KickContext(context.Background())
}

// KickContext is Kick with a parent context. The work still detaches from its
// cancellation, so it runs until its own timeout. Shutdown does reach it, so a
// stopped service starts no new pass and an in-flight one ends promptly.
func (s *Service) KickContext(ctx context.Context) {
	s.stopMu.Lock()
	defer s.stopMu.Unlock()

	if s.stopping() {
		return // the server is stopping, so a new pass would only be cut short.
	}

	ctx = context.WithoutCancel(ctx)
	s.wg.Go(func() {
		s.kick(ctx)
	})
}

// RunKick runs the full kick pass synchronously under ctx (linked to s.stopCtx
// so Shutdown still cancels in-flight work). Individual source failures stay
// fail-soft (logged once and placed in backoff just like Kick); RunKick returns
// an error only when a currentWeek store read fails or the service is stopping.
func (s *Service) RunKick(ctx context.Context) error {
	s.stopMu.Lock()
	if s.stopping() {
		s.stopMu.Unlock()
		return context.Canceled
	}
	s.wg.Add(1)
	s.stopMu.Unlock()
	defer s.wg.Done()

	ctx, stopWork := context.WithCancel(ctx)
	defer stopWork()
	unregister := context.AfterFunc(s.stopCtx, stopWork)
	defer unregister()

	return s.runKickPass(ctx, true)
}

// Shutdown stops starting passes, cancels the ones in flight, and waits for
// them to finish. It returns ctx's error when the wait outlives the caller's
// deadline, so a source that ignores its context cannot hold the process open
// past Cloud Run's kill window. Calling it twice is safe.
func (s *Service) Shutdown(ctx context.Context) error {
	s.stopMu.Lock()
	s.stopCancel()
	s.stopMu.Unlock()

	return waitFor(ctx, &s.wg)
}

// stopping reports whether Shutdown has begun.
func (s *Service) stopping() bool {
	return s.stopCtx.Err() != nil
}

// kickCancelled checks ctx first so a caller deadline wins over shutdown. It
// also checks s.stopping() directly because RunKick and refreshWithTimeoutReport
// attach separate context.AfterFunc callbacks to s.stopCtx, so a source can
// exit from shutdown before RunKick's own ctx is cancelled.
func (s *Service) kickCancelled(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.stopping() {
		return context.Canceled
	}
	return nil
}

// waitFor blocks until wg is done or ctx is cancelled. An expired ctx leaves
// one goroutine behind until the work it waits on finishes.
func waitFor(ctx context.Context, wg *sync.WaitGroup) error {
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

func durationMS(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000.0
}

// kick runs the slate first, then the free sources that depend on it.
func (s *Service) kick(ctx context.Context) {
	_ = s.runKickPass(ctx, false)
}

// runKickPass runs the slate first, then the free sources that depend on it.
// The slate sync may add or change the week's games, so the free-source pass
// reads them again. Page-load kicks omit odds:lines to avoid spending credits
// outside RunPrefill, RunOnce, and pick-time refreshes.
func (s *Service) runKickPass(ctx context.Context, syncEval bool) error {
	start := time.Now()
	sourcesCount := 0
	defer func() {
		s.logger.Debug().
			Float64("duration_ms", durationMS(time.Since(start))).
			Int("sources", sourcesCount).
			Msg("refresh kick")
	}()
	defer s.notifyAfterPass(ctx)

	now := s.now()

	_, games, err := s.currentWeek(ctx)
	if err != nil {
		s.logger.Error().Err(err).Msg("read current games")
		return fmt.Errorf("read current games: %w", err)
	}
	s.refresh(ctx, s.scoreboardSource(games, now), now)
	if err := s.kickCancelled(ctx); err != nil {
		return err
	}

	week, games, err := s.currentWeek(ctx)
	if err != nil {
		s.logger.Error().Err(err).Msg("read current games")
		return fmt.Errorf("read current games: %w", err)
	}
	s.pruneSettledWeeks(ctx, week)

	prefillRan, prefillNFLverseRan := s.maybeRunGameDayPrefill(ctx, games, now)
	if prefillRan {
		if err := s.kickCancelled(ctx); err != nil {
			return err
		}
		s.maybeRefreshEval(ctx, now, syncEval, prefillNFLverseRan)
		return s.kickCancelled(ctx)
	}

	var nflverseRan atomic.Bool
	sources, err := s.freeSourcesFor(ctx, week, games, now)
	if err != nil {
		s.logger.Error().Err(err).Msg("build refresh sources")
	}
	if syncEval {
		trackNFLverseRun(sources, &nflverseRan)
	}
	sourcesCount = len(sources)
	_ = s.runScheduledSources(ctx, now, sources)
	if err := s.kickCancelled(ctx); err != nil {
		return err
	}
	s.maybeRefreshEval(ctx, now, syncEval, prefillNFLverseRan || nflverseRan.Load())
	return s.kickCancelled(ctx)
}

func trackNFLverseRun(sources []source, ran *atomic.Bool) {
	for i := range sources {
		if !strings.HasPrefix(sources[i].key, nflverseSourcePrefix) {
			continue
		}
		origRun := sources[i].run
		sources[i].run = func(runCtx context.Context) (bool, error) {
			ran.Store(true)
			return origRun(runCtx)
		}
	}
}

func (s *Service) maybeRefreshEval(ctx context.Context, now time.Time, syncEval, nflverseRan bool) {
	if syncEval {
		if nflverseRan {
			s.logger.Debug().Msg("defer eval snapshot refresh after nflverse sync")
			return
		}
		s.refreshEvalSnapshotSync(ctx, now)
		return
	}
	s.triggerEvalSnapshot(now)
}

func (s *Service) hasEvalRefresher() bool {
	return s.store != nil && (s.evalCache != nil || s.refreshEval != nil)
}

// refreshEvalSnapshotSync runs refreshEvalSnapshot synchronously when no other
// eval refresh is in flight and EvalSnapshotSource is not in backoff.
func (s *Service) refreshEvalSnapshotSync(ctx context.Context, now time.Time) {
	if !s.hasEvalRefresher() || s.paused(EvalSnapshotSource, now) || s.stopping() {
		return
	}
	if !s.evalRunning.CompareAndSwap(false, true) {
		return
	}
	defer s.evalRunning.Store(false)
	s.refreshEvalSnapshot(ctx, now)
}

// triggerEvalSnapshot launches refreshEvalSnapshot in a background goroutine
// tracked by s.wg and bounded by s.stopCtx. Concurrent kicks coalesce while a
// refresh is already running, and recent failures pause retries for
// failureBackoff.
func (s *Service) triggerEvalSnapshot(now time.Time) {
	if !s.hasEvalRefresher() || s.paused(EvalSnapshotSource, now) {
		return
	}

	s.stopMu.Lock()
	defer s.stopMu.Unlock()
	if s.stopping() {
		return
	}
	if !s.evalRunning.CompareAndSwap(false, true) {
		return
	}

	s.wg.Go(func() {
		defer s.evalRunning.Store(false)
		s.refreshEvalSnapshot(s.stopCtx, now)
	})
}

// refreshEvalSnapshot updates the cached market-wide evaluation snapshot when
// the settled-data watermark or SnapshotVersion has changed. It runs off the
// request path with a shutdown-aware context (SnapshotCache applies separate
// replay and save timeouts) and pauses background retries after failures.
func (s *Service) refreshEvalSnapshot(ctx context.Context, now time.Time) {
	if !s.hasEvalRefresher() || s.stopping() {
		return
	}

	baseCtx, cancelBase := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelBase()
	unregister := context.AfterFunc(s.stopCtx, cancelBase)
	defer unregister()

	start := time.Now()
	var (
		rebuilt bool
		err     error
	)
	if s.refreshEval != nil {
		evalCtx, cancel := context.WithTimeout(baseCtx, evalSnapshotTimeout)
		defer cancel()
		rebuilt, err = s.refreshEval(evalCtx, now)
	} else {
		rebuilt, err = s.evalCache.RefreshIfStale(baseCtx, s.store, now)
	}
	if err != nil {
		if !s.stopping() {
			s.logger.Warn().
				Err(err).
				Float64("duration_ms", durationMS(time.Since(start))).
				Msg("eval snapshot refresh failed")
			s.backOff(EvalSnapshotSource, s.now())
		}
		return
	}
	s.clearBackoff(EvalSnapshotSource)
	if rebuilt {
		s.logger.Info().
			Float64("duration_ms", durationMS(time.Since(start))).
			Msg("eval snapshot refreshed")
	}
}

type prefillFlightResult struct {
	ran         bool
	nflverseRan bool
}

// maybeRunGameDayPrefill triggers RunPrefill once per Eastern game date when
// upcoming games remain on that date, deduplicating concurrent page loads with
// singleflight and backing off for 5 minutes on zero-progress failures so
// kick can still fall back to freeSourcesFor.
func (s *Service) maybeRunGameDayPrefill(ctx context.Context, games []db.Game, now time.Time) (bool, bool) {
	if !gameDayPrefillWindow(games, now) || s.paused(GameDayPrefillSource, now) {
		return false, false
	}

	src := source{
		key: GameDayPrefillSource,
		due: func(_ context.Context, state db.SyncState) (bool, error) {
			return gameDayPrefillStale(state.FetchedAt, now), nil
		},
	}
	due, err := s.shouldRun(ctx, src)
	if err != nil {
		if !s.stopping() {
			s.logger.Error().Err(err).Str("source", GameDayPrefillSource).Msg("check game-day prefill")
			s.backOff(GameDayPrefillSource, now)
		}
		return false, false
	}
	if !due {
		return false, false
	}

	res, err, _ := s.flight.Do(GameDayPrefillSource, func() (any, error) {
		due, err := s.shouldRun(ctx, src)
		if err != nil || !due {
			return prefillFlightResult{}, err
		}

		prefillCtx, cancel := context.WithTimeout(ctx, prefillKickTimeout)
		defer cancel()

		report, nflverseRan, err := s.runPrefill(prefillCtx)
		if err != nil && !report.LinesSynced && report.PropsSynced == 0 {
			return prefillFlightResult{nflverseRan: nflverseRan}, err
		}
		if err != nil && !s.stopping() {
			s.logger.Error().Err(err).Str("source", GameDayPrefillSource).Msg("game-day prefill partial failure")
		}
		return prefillFlightResult{ran: true, nflverseRan: nflverseRan}, nil
	})
	got, _ := res.(prefillFlightResult)
	if err != nil {
		if !s.stopping() {
			s.logger.Error().Err(err).Str("source", GameDayPrefillSource).Msg("game-day prefill failed")
			s.backOff(GameDayPrefillSource, now)
		}
		return false, got.nflverseRan
	}
	s.clearBackoff(GameDayPrefillSource)
	return got.ran, got.nflverseRan
}

// RunOnce is the synchronous counterpart used by sandbox bootstrap and tests.
// It runs the scoreboard-first pass followed by all free sources plus
// odds:lines, waits for every source it starts, and returns the failures
// joined.
func (s *Service) RunOnce(ctx context.Context) error {
	now := s.now()
	defer s.notifyAfterPass(ctx)

	_, games, err := s.currentWeek(ctx)
	if err != nil {
		return fmt.Errorf("read current games: %w", err)
	}

	var errs []error
	if err := s.refreshWithTimeout(ctx, s.scoreboardSource(games, now), now); err != nil {
		errs = append(errs, err)
	}

	week, games, err := s.currentWeek(ctx)
	if err != nil {
		return errors.Join(append(errs, fmt.Errorf("read current games: %w", err))...)
	}
	s.pruneSettledWeeks(ctx, week)
	sources, err := s.freeSourcesFor(ctx, week, games, now)
	if err != nil {
		errs = append(errs, err)
	}
	sources = append(sources, s.oddsSource(games, now))
	errs = append(errs, s.runScheduledSources(ctx, now, sources)...)
	s.refreshEvalSnapshot(ctx, now)
	return errors.Join(errs...)
}

// PrefillReport summarizes one RunPrefill sweep.
type PrefillReport struct {
	WeekID          int64 `json:"week_id"`
	UpcomingGames   int   `json:"upcoming_games"`
	LinesSynced     bool  `json:"lines_synced"`
	PropsSynced     int   `json:"props_synced"`
	PropsSkipped    int   `json:"props_skipped"`
	PropsFailed     int   `json:"props_failed"`
	FreeSourcesRun  int   `json:"free_sources_run"`
	ParlayRemaining *int  `json:"parlay_remaining,omitempty"`
}

// RunPrefill runs the game-day pre-fill sweep synchronously: scoreboard first,
// then odds:lines (with 15m idempotency so retries do not double-spend), then
// free sources (weather, summaries, unique week-team rosters, grade,
// gamelogs), and finally bounded-parallel Parlay-only bulk props for today's
// upcoming games in America/New_York (falling back to all upcoming week games
// when invoked manually with no upcoming games today, always with 15m
// idempotency and no fallback EventProps calls).
func (s *Service) RunPrefill(ctx context.Context) (PrefillReport, error) {
	report, _, err := s.runPrefill(ctx)
	return report, err
}

func (s *Service) runPrefill(ctx context.Context) (PrefillReport, bool, error) {
	s.stopMu.Lock()
	if s.stopping() {
		s.stopMu.Unlock()
		return PrefillReport{}, false, context.Canceled
	}
	s.wg.Add(1)
	s.stopMu.Unlock()
	defer s.wg.Done()

	ctx, stopWork := context.WithCancel(ctx)
	defer stopWork()
	unregister := context.AfterFunc(s.stopCtx, stopWork)
	defer unregister()

	now := s.now()
	var report PrefillReport
	var errs []error
	var nflverseRan atomic.Bool

	_, games, err := s.currentWeek(ctx)
	if err != nil {
		return report, false, fmt.Errorf("read current games: %w", err)
	}
	if err := s.refreshWithTimeout(ctx, s.scoreboardSource(games, now), now); err != nil {
		errs = append(errs, err)
	}

	week, games, err := s.currentWeek(ctx)
	if err != nil {
		return report, false, errors.Join(append(errs, fmt.Errorf("read current games: %w", err))...)
	}
	report.WeekID = week.ID
	s.pruneSettledWeeks(ctx, week)

	if len(games) > 0 && !allKickedOff(games, now) {
		linesRan := false
		linesSrc := source{
			key: OddsLinesSource,
			due: func(_ context.Context, state db.SyncState) (bool, error) {
				return prefillStale(state.FetchedAt, now), nil
			},
			run: func(ctx context.Context) (bool, error) {
				linesRan = true
				return s.syncOdds(ctx, games, now)
			},
		}
		if err := s.refreshWithTimeout(ctx, linesSrc, now); err != nil {
			if !errors.Is(err, odds.ErrNoAPIKey) {
				errs = append(errs, err)
			}
		} else if linesRan {
			report.LinesSynced = true
		}

		if refreshedWeek, refreshedGames, err := s.currentWeek(ctx); err != nil {
			errs = append(errs, fmt.Errorf("reload games after lines: %w", err))
		} else {
			week, games = refreshedWeek, refreshedGames
		}
	}

	freeSources, err := s.freeSourcesFor(ctx, week, games, now)
	if err != nil {
		errs = append(errs, err)
	}
	trackNFLverseRun(freeSources, &nflverseRan)
	report.FreeSourcesRun = len(freeSources)
	errs = append(errs, s.runScheduledSources(ctx, now, freeSources)...)

	upcoming := upcomingGamesOnDate(games, now)
	if len(upcoming) == 0 {
		upcoming = upcomingWeekGames(games, now)
	}
	report.UpcomingGames = len(upcoming)

	if s.odds.HasPropsProvider() && len(upcoming) > 0 {
		synced, skipped, failed, propErrs := s.prefillProps(ctx, upcoming, now)
		report.PropsSynced = synced
		report.PropsSkipped = skipped
		report.PropsFailed = failed
		errs = append(errs, propErrs...)
	} else {
		report.PropsSkipped = len(upcoming)
	}

	if state, err := s.store.SyncState(ctx, OddsLinesSource); err == nil && state.OddsCreditsRemaining != nil {
		report.ParlayRemaining = state.OddsCreditsRemaining
	}

	if !s.stopping() && (len(errs) == 0 || report.LinesSynced || report.PropsSynced > 0) {
		recordCtx, cancelRecord := context.WithTimeout(s.stopCtx, syncTimeout)
		defer cancelRecord()
		if err := s.store.RecordSync(recordCtx, GameDayPrefillSource, now, nil); err != nil {
			errs = append(errs, fmt.Errorf("record %s: %w", GameDayPrefillSource, err))
		}
	}

	return report, nflverseRan.Load(), errors.Join(errs...)
}

func upcomingWeekGames(games []db.Game, now time.Time) []db.Game {
	upcoming := make([]db.Game, 0, len(games))
	for _, game := range games {
		if game.Status != db.GameFinal && now.Before(game.Kickoff) {
			upcoming = append(upcoming, game)
		}
	}
	return upcoming
}

// runScheduledSources partitions sources into laneFast (bounded 4-worker
// pool), laneWeather (serialized worker with skip-aware pacing), and laneBulk
// (isolated sequential worker with bulk timeout), running the non-empty lanes
// concurrently and returning any errors collected.
func (s *Service) runScheduledSources(ctx context.Context, now time.Time, sources []source) []error {
	if len(sources) == 0 {
		return nil
	}

	var fastSources, weatherSources, bulkSources []source
	for _, src := range sources {
		switch src.lane {
		case laneWeather:
			weatherSources = append(weatherSources, src)
		case laneBulk:
			bulkSources = append(bulkSources, src)
		default:
			fastSources = append(fastSources, src)
		}
	}

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
	)
	appendErrs := func(newErrs ...error) {
		if len(newErrs) == 0 {
			return
		}
		mu.Lock()
		errs = append(errs, newErrs...)
		mu.Unlock()
	}

	if len(fastSources) > 0 {
		wg.Go(func() {
			appendErrs(s.runBoundedSources(ctx, now, fastSources, fastSourceConcurrency)...)
		})
	}
	if len(weatherSources) > 0 {
		wg.Go(func() {
			for i, src := range weatherSources {
				if ctx.Err() != nil || s.stopping() {
					return
				}
				ran, err := s.refreshWithTimeoutReport(ctx, src, now)
				if err != nil {
					appendErrs(err)
				}
				if ran && i < len(weatherSources)-1 && s.weatherPace > 0 {
					if !s.sleepPace(ctx, s.weatherPace) {
						return
					}
				}
			}
		})
	}
	if len(bulkSources) > 0 {
		wg.Go(func() {
			for _, src := range bulkSources {
				if ctx.Err() != nil || s.stopping() {
					return
				}
				if err := s.refreshWithTimeout(ctx, src, now); err != nil {
					appendErrs(err)
				}
			}
		})
	}

	wg.Wait()
	return errs
}

func (s *Service) sleepPace(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return true
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	case <-s.stopCtx.Done():
		return false
	}
}

// runBoundedSources runs sources across at most limit concurrent workers.
func (s *Service) runBoundedSources(ctx context.Context, now time.Time, sources []source, limit int) []error {
	if len(sources) == 0 {
		return nil
	}
	if limit <= 0 || limit > len(sources) {
		limit = len(sources)
	}

	jobs := make(chan source, len(sources))
	for _, src := range sources {
		jobs <- src
	}
	close(jobs)

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
	)
	for range limit {
		wg.Go(func() {
			for src := range jobs {
				if ctx.Err() != nil {
					return
				}
				if err := s.refreshWithTimeout(ctx, src, now); err != nil {
					mu.Lock()
					errs = append(errs, err)
					mu.Unlock()
				}
			}
		})
	}
	wg.Wait()
	return errs
}

// freeSourcesFor builds the free/unmetered sources that depend on the slate.
// A store read failure is joined but does not hide the sources that were built.
func (s *Service) freeSourcesFor(
	ctx context.Context,
	week db.Week,
	games []db.Game,
	now time.Time,
) ([]source, error) {
	sources := make([]source, 0, len(games)*2+2)
	for _, game := range games {
		sources = append(sources, s.weatherSource(game, now))
	}
	var errs []error
	if s.espn != nil {
		var liveWithLegs map[string]bool
		if week.ID != 0 {
			var err error
			liveWithLegs, err = s.store.LiveGameIDsWithSlipLegs(ctx, week.ID)
			if err != nil {
				errs = append(errs, fmt.Errorf("live games with slip legs: %w", err))
			}
		}
		seenTeams := make(map[string]struct{}, len(games)*2)
		for _, game := range games {
			if game.Status == db.GameFinal {
				continue
			}
			sources = append(sources, s.summarySource(game, now, liveWithLegs[game.ID]))
			if game.HomeESPNID != "" && game.HomeTeam != "" {
				if _, seen := seenTeams[game.HomeESPNID]; !seen {
					seenTeams[game.HomeESPNID] = struct{}{}
					sources = append(sources, s.rosterSource(game.HomeTeam, game.HomeESPNID, games, now))
				}
			}
			if game.AwayESPNID != "" && game.AwayTeam != "" {
				if _, seen := seenTeams[game.AwayESPNID]; !seen {
					seenTeams[game.AwayESPNID] = struct{}{}
					sources = append(sources, s.rosterSource(game.AwayTeam, game.AwayESPNID, games, now))
				}
			}
		}
	}
	if s.nflverse != nil && week.ID != 0 {
		sources = append(sources, s.nflverseSource(week, games, now))
	}
	if week.ID != 0 {
		sources = append(sources, s.gradeSource(now, nil))
	}
	if s.espn == nil || week.ID == 0 {
		return sources, errors.Join(errs...)
	}

	slipIDs, err := s.store.SlipIDsForWeek(ctx, week.ID)
	if err != nil {
		errs = append(errs, fmt.Errorf("list slips for gamelogs: %w", err))
		return sources, errors.Join(errs...)
	}
	athletes := make(map[string]struct{})
	for _, slipID := range slipIDs {
		legs, err := s.store.LegsForSlip(ctx, slipID)
		if err != nil {
			errs = append(errs, fmt.Errorf("read slip %d legs for gamelogs: %w", slipID, err))
			continue
		}
		for _, leg := range legs {
			if leg.PlayerID != nil && *leg.PlayerID != "" {
				athletes[*leg.PlayerID] = struct{}{}
			}
		}
	}
	for athleteID := range athletes {
		sources = append(sources, s.gameLogSource(athleteID, games, now))
	}
	return sources, errors.Join(errs...)
}

// currentWeek returns the latest week and its games. Before the first slate
// sync there is no week, which is not an error.
func (s *Service) currentWeek(ctx context.Context) (db.Week, []db.Game, error) {
	week, err := s.store.LatestWeek(ctx)
	if errors.Is(err, db.ErrWeekNotFound) {
		return db.Week{}, nil, nil
	}
	if err != nil {
		return db.Week{}, nil, fmt.Errorf("latest week: %w", err)
	}

	games, err := s.store.GamesForWeek(ctx, week.ID)
	if err != nil {
		return db.Week{}, nil, fmt.Errorf("week %d games: %w", week.ID, err)
	}
	return week, games, nil
}

// runSources starts one goroutine per source.
func (s *Service) runSources(ctx context.Context, now time.Time, sources []source) {
	for _, src := range sources {
		s.wg.Go(func() {
			s.refresh(ctx, src, now)
		})
	}
}

// wait blocks until every sync this service started has finished. It exists
// for tests that keep the service running; the server calls Shutdown instead.
func (s *Service) wait() {
	s.wg.Wait()
}

// refresh runs one source when it is due, unless a failure has paused it.
func (s *Service) refresh(parent context.Context, src source, now time.Time) {
	_ = s.refreshWithTimeout(parent, src, now)
}

// refreshWithTimeout runs one source under the shared per-source timeout. Kick
// and RunOnce both come through here, so neither can hold a caller's lock
// forever on a stuck store call or fetch. Shutdown cancels it too, so a stop
// ends the fetch instead of waiting out the timeout.
func (s *Service) refreshWithTimeout(parent context.Context, src source, now time.Time) error {
	_, err := s.refreshWithTimeoutReport(parent, src, now)
	return err
}

func (s *Service) refreshWithTimeoutReport(parent context.Context, src source, now time.Time) (bool, error) {
	if err := parent.Err(); err != nil {
		return false, fmt.Errorf("refresh %s: %w", src.key, err)
	}
	if s.stopping() {
		// A pass that outlived the stop starts no further source work.
		return false, fmt.Errorf("refresh %s: %w", src.key, context.Canceled)
	}
	timeout := src.timeout
	if timeout <= 0 {
		timeout = syncTimeout
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	ctx, stopWork := context.WithCancel(ctx)
	defer stopWork()
	unregister := context.AfterFunc(s.stopCtx, stopWork)
	defer unregister()

	return s.refreshSyncReport(ctx, src, now)
}

// refreshSync runs one source synchronously when it is due, respecting the failure
// backoff and single-flight deduplication.
func (s *Service) refreshSync(parent context.Context, src source, now time.Time) error {
	_, err := s.refreshSyncReport(parent, src, now)
	return err
}

func (s *Service) refreshSyncReport(parent context.Context, src source, now time.Time) (bool, error) {
	if s.paused(src.key, now) {
		return false, nil
	}

	// Label every outside call with the same key sync_state uses, so the
	// archive and the sync record join cleanly.
	ctx := archive.WithKey(parent, src.key)

	due, err := s.shouldRun(ctx, src)
	if err != nil {
		if s.stopping() {
			return false, err // a shutdown cancelled the read; do not pause the source.
		}
		s.logger.Error().Err(err).Str("source", src.key).Msg("check refresh source")
		s.backOff(src.key, now)
		return false, err
	}
	if !due {
		return false, nil
	}

	executed := false
	_, err, _ = s.flight.Do(src.flight(), func() (any, error) {
		// A second page load may have joined the flight after the first run
		// finished. Read the state again so only a still-stale source fetches.
		due, err := s.shouldRun(ctx, src)
		if err == nil && due {
			executed = true
			_, err = src.run(ctx)
		}
		if err != nil {
			if !s.stopping() {
				// A shutdown cancellation is not a source failure, so it neither
				// logs an outage nor pauses a source the next boot retries.
				s.logger.Error().Err(err).Str("source", src.key).Msg("refresh failed")
				s.backOff(src.key, now)
			}
			return nil, err
		}
		s.clearBackoff(src.key)
		return nil, nil
	})
	return executed, err
}

// SyncGameProps fetches and writes props for one game if stale.
func (s *Service) SyncGameProps(ctx context.Context, gameID string) error {
	_, _, err := s.syncGameProps(ctx, gameID)
	return err
}

func (s *Service) syncGameProps(ctx context.Context, gameID string) (db.Game, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	game, err := s.store.GameByID(ctx, gameID)
	if err != nil {
		return db.Game{}, false, fmt.Errorf("game %s: %w", gameID, err)
	}

	now := s.now()
	src := s.oddsPropsSource(game, now)
	changed := false
	origRun := src.run
	src.run = func(runCtx context.Context) (bool, error) {
		c, err := origRun(runCtx)
		changed = c
		return c, err
	}
	err = s.refreshSync(ctx, src, now)
	return game, changed, err
}

// KickGameProps starts a background prop sync for gameID and returns at once.
// Concurrent callers share one run via singleflight, Shutdown waits for or
// cancels in-flight work, and SSE board-updated is published for the game's
// week on success (whether props changed or were already fresh).
func (s *Service) KickGameProps(ctx context.Context, gameID string) {
	if gameID == "" {
		return
	}
	if _, loaded := s.inFlightProps.LoadOrStore(gameID, struct{}{}); loaded {
		return
	}
	started := s.kickAsync(
		ctx,
		func(err error) {
			s.logger.Warn().
				Err(err).
				Str("game_id", gameID).
				Msg("kick game props")
		},
		func(runCtx context.Context) error {
			defer s.inFlightProps.Delete(gameID)
			_, err, _ := s.flight.Do("kick:props:"+gameID, func() (any, error) {
				game, changed, err := s.syncGameProps(runCtx, gameID)
				if err != nil {
					return nil, err
				}
				if !changed && game.WeekID != 0 {
					s.publishWeek(runCtx, game.WeekID)
				}
				return nil, nil
			})
			return err
		},
	)
	if !started {
		s.inFlightProps.Delete(gameID)
	}
}

// SyncGameResearch syncs injuries, rosters, and props for one game if stale.
//
// No production route calls it now that research sheets read cached SQLite only.
// It stays for the sandbox replay tests, which seed a full research sheet.
func (s *Service) SyncGameResearch(ctx context.Context, gameID string) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	game, err := s.store.GameByID(ctx, gameID)
	if err != nil {
		return fmt.Errorf("game %s: %w", gameID, err)
	}

	now := s.now()
	hasSlipLegs := false
	if game.Status == db.GameLive && game.WeekID != 0 {
		if liveWithLegs, err := s.store.LiveGameIDsWithSlipLegs(ctx, game.WeekID); err == nil {
			hasSlipLegs = liveWithLegs[game.ID]
		}
	}
	var errs []error
	if err := s.refreshSync(ctx, s.summarySource(game, now, hasSlipLegs), now); err != nil {
		errs = append(errs, err)
	}
	if err := s.refreshSync(ctx, s.oddsPropsSource(game, now), now); err != nil && !errors.Is(err, odds.ErrNoAPIKey) {
		errs = append(errs, err)
	}
	if !now.Before(game.Kickoff) {
		gameSlice := []db.Game{game}
		if game.HomeESPNID != "" && game.HomeTeam != "" {
			if err := s.refreshSync(
				ctx,
				s.rosterSource(game.HomeTeam, game.HomeESPNID, gameSlice, now),
				now,
			); err != nil {
				errs = append(errs, err)
			}
		}
		if game.AwayESPNID != "" && game.AwayTeam != "" {
			if err := s.refreshSync(
				ctx,
				s.rosterSource(game.AwayTeam, game.AwayESPNID, gameSlice, now),
				now,
			); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// SyncPlayerResearch syncs one athlete's game log if stale.
//
// No production route calls it now that player sheets read cached SQLite only.
// It stays for the sandbox replay tests, which seed a full research sheet.
func (s *Service) SyncPlayerResearch(ctx context.Context, athleteID string) error {
	if athleteID == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	_, games, err := s.currentWeek(ctx)
	if err != nil {
		return err
	}

	now := s.now()
	return s.refreshSync(ctx, s.gameLogSource(athleteID, games, now), now)
}

// SyncPickLines refreshes the week's game lines for an open pick screen if
// stale under pick-time rules (15m on game days or within 2h of kickoff, 2h
// midweek).
func (s *Service) SyncPickLines(ctx context.Context, weekID int64) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	return s.syncPickLines(ctx, weekID, s.now(), false)
}

// SyncPickGame refreshes pick-time lines for the week (if stale) and props for
// one upcoming game (if stale under 30m/2h rules).
func (s *Service) SyncPickGame(ctx context.Context, weekID int64, gameID string) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	now := s.now()
	var errs []error
	if weekID != 0 {
		if err := s.syncPickLines(ctx, weekID, now, false); err != nil {
			errs = append(errs, err)
		}
	}
	if gameID != "" {
		if err := s.syncPickProps(ctx, weekID, gameID, now, false); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// KickPickLines starts a background pick-time lines refresh for weekID if stale
// and returns immediately. Concurrent callers share one upstream fetch via
// singleflight, and Shutdown waits for or cancels in-flight work.
func (s *Service) KickPickLines(ctx context.Context, weekID int64) {
	if weekID == 0 || !s.odds.HasLinesProvider() {
		return
	}
	s.kickPick(ctx, "kick pick lines", weekID, "", func(runCtx context.Context) error {
		return s.SyncPickLines(runCtx, weekID)
	})
}

// KickPickGame starts a background pick-time refresh for weekID's lines and
// gameID's props if stale, and returns immediately. Concurrent callers share
// upstream fetches via singleflight, and Shutdown waits for or cancels in-flight
// work.
func (s *Service) KickPickGame(ctx context.Context, weekID int64, gameID string) {
	if weekID == 0 && gameID == "" {
		return
	}
	s.kickPick(ctx, "kick pick game", weekID, gameID, func(runCtx context.Context) error {
		return s.SyncPickGame(runCtx, weekID, gameID)
	})
}

// KickSlipExportEnrich starts a background export-link enrichment pass for a
// locked slip's upcoming game-line and prop legs that lack DraftKings links or
// carry non-42 FanDuel marketId prefixes. Concurrent callers share upstream
// fetches via singleflight, and Shutdown waits for or cancels in-flight work.
func (s *Service) KickSlipExportEnrich(ctx context.Context, slipID int64) {
	if slipID == 0 || !s.odds.HasFallback() {
		return
	}
	s.kickAsync(
		ctx,
		func(err error) {
			s.logger.Warn().
				Err(err).
				Int64("slip_id", slipID).
				Msg("kick slip export enrich")
		},
		func(runCtx context.Context) error {
			runCtx, cancel := context.WithTimeout(runCtx, syncTimeout)
			defer cancel()
			return s.syncSlipExportEnrich(runCtx, slipID)
		},
	)
}

func (s *Service) kickPick(
	ctx context.Context,
	msg string,
	weekID int64,
	gameID string,
	run func(context.Context) error,
) {
	s.kickAsync(
		ctx,
		func(err error) {
			s.logger.Warn().
				Err(err).
				Int64("week_id", weekID).
				Str("game_id", gameID).
				Msg(msg)
		},
		run,
	)
}

func (s *Service) kickAsync(
	ctx context.Context,
	onErr func(error),
	run func(context.Context) error,
) bool {
	s.stopMu.Lock()
	defer s.stopMu.Unlock()

	if s.stopping() {
		return false
	}

	parent := context.WithoutCancel(ctx)
	s.wg.Go(func() {
		runCtx, stopWork := context.WithCancel(parent)
		defer stopWork()
		unregister := context.AfterFunc(s.stopCtx, stopWork)
		defer unregister()

		if err := run(runCtx); err != nil && !s.stopping() {
			onErr(err)
		}
	})
	return true
}

func (s *Service) syncSlipExportEnrich(ctx context.Context, slipID int64) error {
	slip, err := s.store.SlipByID(ctx, slipID)
	if err != nil {
		return fmt.Errorf("slip %d: %w", slipID, err)
	}
	if slip.Status != db.SlipLocked {
		return nil
	}

	legs, err := s.store.LegsForSlip(ctx, slipID)
	if err != nil {
		return fmt.Errorf("slip %d legs: %w", slipID, err)
	}
	games, err := s.store.GamesForWeek(ctx, slip.WeekID)
	if err != nil {
		return fmt.Errorf("week %d games: %w", slip.WeekID, err)
	}

	now := s.now()
	lineMarkets, propGames, propMarketsByGame, err := s.collectMissingExportMarkets(ctx, legs, games, now)
	if err != nil {
		return err
	}

	dueLineMarkets, duePropGames, duePropMarketsByGame, err := s.dueExportEnrichTargets(
		ctx, games, lineMarkets, propGames, propMarketsByGame, now,
	)
	runLines := len(dueLineMarkets) > 0
	if err != nil || (!runLines && len(duePropGames) == 0) {
		return err
	}

	matches, ok, err := s.odds.FetchEnrichMatches(ctx, games, now)
	if err != nil || !ok {
		return err
	}

	var errs []error
	if runLines {
		flightKey := enrichLinesFlightKey(dueLineMarkets)
		err := s.runFlightEnrich(ctx, flightKey, now, func(runCtx context.Context) (bool, error) {
			stillDue, err := s.dueLineEnrichMarkets(runCtx, games, dueLineMarkets, now)
			if err != nil || len(stillDue) == 0 {
				return false, err
			}
			changed, err := s.odds.EnrichWeekLines(runCtx, slip.WeekID, games, matches, stillDue, now)
			if err == nil && changed {
				s.afterOddsChange(runCtx, slip.WeekID)
			}
			return changed, err
		})
		if err != nil && !errors.Is(err, odds.ErrNoAPIKey) {
			errs = append(errs, err)
		}
	}
	for _, game := range duePropGames {
		toaEventID, hasToa := matches[game.ID]
		if !hasToa {
			s.logger.Warn().
				Str("game_id", game.ID).
				Msg("fallback props skipped: no fallback event matched")
			continue
		}
		markets := duePropMarketsByGame[game.ID]
		flightKey := enrichPropsFlightKey(game.ID, markets)
		err := s.runFlightEnrich(ctx, flightKey, now, func(runCtx context.Context) (bool, error) {
			stillDue, err := s.duePropEnrichMarkets(runCtx, game, markets, now)
			if err != nil || len(stillDue) == 0 {
				return false, err
			}
			changed, err := s.odds.EnrichGameProps(runCtx, game, toaEventID, stillDue, now)
			if err == nil && changed {
				s.afterOddsChange(runCtx, game.WeekID)
			}
			return changed, err
		})
		if err != nil && !errors.Is(err, odds.ErrNoAPIKey) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Service) collectMissingExportMarkets(
	ctx context.Context,
	legs []db.Leg,
	games []db.Game,
	now time.Time,
) ([]string, []db.Game, map[string][]string, error) {
	gameByID := make(map[string]db.Game, len(games))
	for _, game := range games {
		gameByID[game.ID] = game
	}

	oddsByGame := make(map[string][]db.Odds)
	var lineMarkets []string
	seenLineMarket := make(map[string]bool)
	propMarketsByGame := make(map[string][]string)
	seenPropMarket := make(map[string]map[string]bool)
	var propGames []db.Game

	for _, leg := range legs {
		if leg.GameID == nil || *leg.GameID == "" {
			continue
		}
		gameID := *leg.GameID
		game, ok := gameByID[gameID]
		if !ok || !now.Before(game.Kickoff) {
			continue
		}
		oddsRows, loaded := oddsByGame[gameID]
		if !loaded {
			var err error
			oddsRows, err = s.store.OddsForGame(ctx, gameID)
			if err != nil {
				return nil, nil, nil, fmt.Errorf("game %s odds: %w", gameID, err)
			}
			oddsByGame[gameID] = oddsRows
		}
		if !legNeedsExportEnrich(leg, oddsRows, game, games, now) {
			continue
		}
		marketKey, ok := odds.APIMarketKey(leg.MarketType)
		if !ok {
			continue
		}
		if db.IsPropLeg(leg) {
			if seenPropMarket[gameID] == nil {
				seenPropMarket[gameID] = make(map[string]bool)
				propGames = append(propGames, game)
			}
			if !seenPropMarket[gameID][marketKey] {
				seenPropMarket[gameID][marketKey] = true
				propMarketsByGame[gameID] = append(propMarketsByGame[gameID], marketKey)
			}
		} else if !seenLineMarket[marketKey] {
			seenLineMarket[marketKey] = true
			lineMarkets = append(lineMarkets, marketKey)
		}
	}

	return lineMarkets, propGames, propMarketsByGame, nil
}

func (s *Service) dueExportEnrichTargets(
	ctx context.Context,
	games []db.Game,
	lineMarkets []string,
	propGames []db.Game,
	propMarketsByGame map[string][]string,
	now time.Time,
) ([]string, []db.Game, map[string][]string, error) {
	dueLineMarkets, err := s.dueLineEnrichMarkets(ctx, games, lineMarkets, now)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(dueLineMarkets) > 0 && s.paused(enrichLinesFlightKey(dueLineMarkets), now) {
		dueLineMarkets = nil
	}

	var duePropGames []db.Game
	duePropMarketsByGame := make(map[string][]string, len(propGames))
	for _, game := range propGames {
		dueMarkets, err := s.duePropEnrichMarkets(ctx, game, propMarketsByGame[game.ID], now)
		if err != nil {
			return nil, nil, nil, err
		}
		if len(dueMarkets) == 0 || s.paused(enrichPropsFlightKey(game.ID, dueMarkets), now) {
			continue
		}
		duePropGames = append(duePropGames, game)
		duePropMarketsByGame[game.ID] = dueMarkets
	}

	return dueLineMarkets, duePropGames, duePropMarketsByGame, nil
}

func (s *Service) dueLineEnrichMarkets(
	ctx context.Context,
	games []db.Game,
	markets []string,
	now time.Time,
) ([]string, error) {
	if !s.odds.HasFallback() || len(games) == 0 || len(markets) == 0 || allKickedOff(games, now) {
		return nil, nil
	}
	coarseFetchedAt, err := s.syncStateTime(ctx, OddsLinesEnrichSource)
	if err != nil {
		return nil, err
	}
	linesFetchedAt, err := s.syncStateTime(ctx, OddsLinesSource)
	if err != nil {
		return nil, err
	}

	var due []string
	for _, market := range markets {
		marketFetchedAt, err := s.syncStateTime(ctx, OddsLinesMarketEnrichSource(market))
		if err != nil {
			return nil, err
		}
		fetchedAt := maxTime(marketFetchedAt, coarseFetchedAt)
		if fetchedAt.IsZero() ||
			(!linesFetchedAt.IsZero() && fetchedAt.Before(linesFetchedAt)) ||
			oddsPickLinesStale(fetchedAt, now, games) {
			due = append(due, market)
		}
	}
	return due, nil
}

func (s *Service) duePropEnrichMarkets(
	ctx context.Context,
	game db.Game,
	markets []string,
	now time.Time,
) ([]string, error) {
	if !now.Before(game.Kickoff) || !s.odds.HasFallback() || len(markets) == 0 {
		return nil, nil
	}
	propsFetchedAt, err := s.syncStateTime(ctx, OddsPropsSource(game.ID))
	if err != nil {
		return nil, err
	}
	if propsFetchedAt.IsZero() {
		return nil, nil
	}
	coarseFetchedAt, err := s.syncStateTime(ctx, OddsPropsEnrichSource(game.ID))
	if err != nil {
		return nil, err
	}

	var due []string
	for _, market := range markets {
		marketFetchedAt, err := s.syncStateTime(ctx, OddsPropsMarketEnrichSource(game.ID, market))
		if err != nil {
			return nil, err
		}
		fetchedAt := maxTime(marketFetchedAt, coarseFetchedAt)
		if fetchedAt.IsZero() ||
			fetchedAt.Before(propsFetchedAt) ||
			oddsPropsStale(fetchedAt, now, game) {
			due = append(due, market)
		}
	}
	return due, nil
}

func (s *Service) syncStateTime(ctx context.Context, key string) (time.Time, error) {
	state, err := s.store.SyncState(ctx, key)
	if errors.Is(err, db.ErrSyncStateNotFound) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return state.FetchedAt, nil
}

func maxTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func enrichLinesFlightKey(markets []string) string {
	sorted := slices.Clone(markets)
	slices.Sort(sorted)
	return OddsLinesEnrichSource + ":" + strings.Join(sorted, ",")
}

func enrichPropsFlightKey(gameID string, markets []string) string {
	sorted := slices.Clone(markets)
	slices.Sort(sorted)
	return OddsPropsEnrichSource(gameID) + ":" + strings.Join(sorted, ",")
}

func (s *Service) runFlightEnrich(
	parent context.Context,
	key string,
	now time.Time,
	run func(context.Context) (bool, error),
) error {
	ctx := archive.WithKey(parent, key)
	_, err, _ := s.flight.Do(key, func() (any, error) {
		changed, err := run(ctx)
		if err != nil {
			if !s.stopping() {
				s.logger.Error().Err(err).Str("source", key).Msg("refresh failed")
				s.backOff(key, now)
			}
			return changed, err
		}
		s.clearBackoff(key)
		return changed, nil
	})
	return err
}

func legNeedsExportEnrich(
	leg db.Leg,
	oddsRows []db.Odds,
	game db.Game,
	games []db.Game,
	now time.Time,
) bool {
	if leg.IsAlt {
		return false
	}
	isProp := db.IsPropLeg(leg)
	for _, book := range []string{"draftkings", "fanduel"} {
		row, ok := db.MatchBookOdds(leg, oddsRows, book)
		if !ok || row.Link == nil || strings.TrimSpace(*row.Link) == "" {
			return true
		}
		if row.Sid == nil || strings.TrimSpace(*row.Sid) == "" {
			return true
		}
		if book == "fanduel" && !odds.HasPreferredFanDuelPrefix(*row.Link) {
			return true
		}
		if isProp {
			if oddsPropsStale(row.FetchedAt, now, game) {
				return true
			}
		} else if oddsPickLinesStale(row.FetchedAt, now, games) {
			return true
		}
	}
	return false
}

// ForcePickRefresh refreshes the week's lines and, when gameID is non-empty,
// that game's props, subject to a 2-minute cooldown per source so rapid
// clicks cannot drain credits.
func (s *Service) ForcePickRefresh(ctx context.Context, weekID int64, gameID string) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	now := s.now()
	var errs []error
	if weekID != 0 {
		if err := s.syncPickLines(ctx, weekID, now, true); err != nil {
			errs = append(errs, err)
		}
	}
	if gameID != "" {
		if err := s.syncPickProps(ctx, weekID, gameID, now, true); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Service) syncPickLines(ctx context.Context, weekID int64, now time.Time, force bool) error {
	if weekID == 0 || !s.odds.HasLinesProvider() {
		return nil
	}
	games, err := s.store.GamesForWeek(ctx, weekID)
	if err != nil {
		return fmt.Errorf("week %d games: %w", weekID, err)
	}
	if len(games) == 0 || allKickedOff(games, now) {
		return nil
	}
	src := source{
		key: OddsLinesSource,
		due: func(_ context.Context, state db.SyncState) (bool, error) {
			if force {
				return pickCooldownStale(state.FetchedAt, now), nil
			}
			return oddsPickLinesStale(state.FetchedAt, now, games), nil
		},
		run: func(ctx context.Context) (bool, error) {
			return s.syncOdds(ctx, games, now)
		},
	}
	err = s.refreshSync(ctx, src, now)
	if errors.Is(err, odds.ErrNoAPIKey) {
		return nil
	}
	return err
}

func (s *Service) syncPickProps(ctx context.Context, weekID int64, gameID string, now time.Time, force bool) error {
	game, err := s.store.GameByID(ctx, gameID)
	if err != nil {
		return fmt.Errorf("game %s: %w", gameID, err)
	}
	if weekID != 0 && game.WeekID != weekID {
		return nil
	}
	if !now.Before(game.Kickoff) {
		return nil
	}
	src := source{
		key: OddsPropsSource(game.ID),
		due: func(_ context.Context, state db.SyncState) (bool, error) {
			if force {
				return pickCooldownStale(state.FetchedAt, now), nil
			}
			return oddsPropsStale(state.FetchedAt, now, game), nil
		},
		run: func(ctx context.Context) (bool, error) {
			return s.syncOddsProps(ctx, game, now)
		},
	}
	err = s.refreshSync(ctx, src, now)
	if errors.Is(err, odds.ErrNoAPIKey) {
		return nil
	}
	return err
}

// shouldRun reads a source's state and applies its due rule. Credit floors are
// checked by the odds sync itself, after the free event list refreshes the
// balance; a stored low balance must not pause the source forever.
func (s *Service) shouldRun(ctx context.Context, src source) (bool, error) {
	state, err := s.store.SyncState(ctx, src.key)
	if errors.Is(err, db.ErrSyncStateNotFound) {
		state = db.SyncState{Source: src.key}
	} else if err != nil {
		return false, err
	}
	return src.due(ctx, state)
}

// paused reports whether a source is still inside its failure backoff.
func (s *Service) paused(key string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	until, ok := s.backoff[key]
	return ok && now.Before(until)
}

// backOff pauses a source for five minutes after a failure.
func (s *Service) backOff(key string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.backoff[key] = now.Add(failureBackoff)
}

// clearBackoff forgets a source's failure after a successful run.
func (s *Service) clearBackoff(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.backoff, key)
}

// ClearBackoff forgets every source's failure pause. A sandbox reset calls it
// after clearing sync_state so an old failure cannot skip the fresh pass.
func (s *Service) ClearBackoff() {
	s.mu.Lock()
	defer s.mu.Unlock()

	clear(s.backoff)
	clear(s.liveCooldown)
}
