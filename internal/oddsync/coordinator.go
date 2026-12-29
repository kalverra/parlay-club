package oddsync

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/rs/zerolog"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
)

// Config configures a Coordinator. Store is required for sync methods; Primary
// and Fallback are optional.
type Config struct {
	Store    *db.Store
	Primary  Provider
	Fallback Provider
	Logger   zerolog.Logger
}

// Coordinator owns odds provider orchestration, credit-floor enforcement,
// fallback gating, lock-only market enrichment, and sync_state writes.
type Coordinator struct {
	store    *db.Store
	primary  Provider
	fallback Provider
	logger   zerolog.Logger
}

// New builds a Coordinator from cfg.
func New(cfg Config) *Coordinator {
	return &Coordinator{
		store:    cfg.Store,
		primary:  cfg.Primary,
		fallback: cfg.Fallback,
		logger:   cfg.Logger,
	}
}

// HasLinesProvider reports whether at least one provider can serve game lines.
func (c *Coordinator) HasLinesProvider() bool {
	return c != nil && (c.primary != nil || c.fallback != nil)
}

// HasPropsProvider reports whether at least one provider can serve props.
func (c *Coordinator) HasPropsProvider() bool {
	return c != nil && (c.primary != nil || c.fallback != nil)
}

// HasFallback reports whether the fallback provider is configured.
func (c *Coordinator) HasFallback() bool {
	return c != nil && c.fallback != nil
}

// linesFetch is one provider's contribution to a game-line sync. matches and
// rows are already normalized to ESPN game IDs and team abbreviations, so the
// two providers never need to agree on event IDs.
type linesFetch struct {
	matches     map[string]string
	rows        []db.Odds
	remaining   *int
	linesBought bool
	disabled    bool
	err         error
}

// propsFetch is one provider's prop fetch result.
type propsFetch struct {
	props    []odds.Prop
	bought   bool
	disabled bool
	err      error
}

// allKickedOff reports whether every game has reached its kickoff time.
func allKickedOff(games []db.Game, now time.Time) bool {
	for _, game := range games {
		if now.Before(game.Kickoff) {
			return false
		}
	}
	return true
}

func durationMS(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000.0
}

// fetchLines runs one provider's free event list and, when the balance permits,
// its paid lines call. record stores each response's reported balance. A
// missing provider and an empty API key are both "provider disabled", not a
// failure.
func (c *Coordinator) fetchLines(
	ctx context.Context,
	provider Provider,
	name string,
	floor int,
	games []db.Game,
	byID map[string]db.Game,
	record func(odds.Credits) error,
	now time.Time,
) linesFetch {
	if provider == nil {
		return linesFetch{disabled: true}
	}

	events, credits, err := provider.Events(ctx)
	if errors.Is(err, odds.ErrNoAPIKey) {
		return linesFetch{disabled: true}
	}
	if err != nil {
		return linesFetch{err: fmt.Errorf("%s events: %w", name, err)}
	}

	remaining := credits.Remaining
	fetch := linesFetch{remaining: &remaining}
	fetch.matches, _ = odds.MatchEvents(events, MatchGames(games))
	if err := record(credits); err != nil {
		fetch.err = err
		return fetch
	}

	if credits.Remaining < floor {
		c.logger.Warn().
			Str("provider", name).
			Int("remaining", credits.Remaining).
			Int("floor", floor).
			Msg("odds lines paused below credit floor")
		return fetch
	}

	lines, lineCredits, err := provider.Lines(ctx)
	if err != nil {
		fetch.err = fmt.Errorf("%s lines: %w", name, err)
		return fetch
	}
	if err := record(lineCredits); err != nil {
		fetch.err = err
		return fetch
	}

	lineRemaining := lineCredits.Remaining
	fetch.remaining = &lineRemaining
	fetch.linesBought = true
	fetch.rows, err = MapLines(lines, fetch.matches, byID, now)
	if err != nil {
		fetch.err = fmt.Errorf("%s: %w", name, err)
	}
	return fetch
}

// SyncWeekLines matches Parlay API's free event list to the week's games and
// buys lines when the balance permits. The Odds API fallback runs only when
// primary is unconfigured, returns ErrNoAPIKey, fails, sits below its floor, or
// returns zero rows.
func (c *Coordinator) SyncWeekLines(ctx context.Context, games []db.Game, now time.Time) (bool, error) {
	if len(games) == 0 || allKickedOff(games, now) {
		return false, nil
	}
	start := time.Now()

	weekID := games[0].WeekID
	byID := make(map[string]db.Game, len(games))
	for _, game := range games {
		byID[game.ID] = game
	}

	primary := c.fetchLines(
		ctx,
		c.primary,
		"odds",
		LinesFloor,
		games,
		byID,
		func(credits odds.Credits) error {
			return c.store.SetSyncCredits(ctx, OddsLinesSource, credits.Remaining)
		},
		now,
	)

	fallback := linesFetch{disabled: true}
	needsFallback := primary.disabled || primary.err != nil || !primary.linesBought || len(primary.rows) == 0
	if c.fallback != nil && needsFallback {
		fallbackCtx := archive.WithKey(ctx, TheOddsAPISource)
		fallback = c.fetchLines(
			fallbackCtx,
			c.fallback,
			"fallback odds",
			FallbackFloor,
			games,
			byID,
			func(credits odds.Credits) error {
				remaining := credits.Remaining
				return c.store.RecordSync(fallbackCtx, TheOddsAPISource, now, &remaining)
			},
			now,
		)
	}

	configured, failures := 0, make([]error, 0, 2)
	for _, fetch := range []linesFetch{primary, fallback} {
		if fetch.disabled {
			continue
		}
		configured++
		if fetch.err != nil {
			failures = append(failures, fetch.err)
		}
	}
	if configured == 0 {
		return false, odds.ErrNoAPIKey
	}
	if len(failures) == configured {
		return false, errors.Join(failures...)
	}
	for _, failure := range failures {
		c.logger.Warn().
			Err(failure).
			Msg("odds provider unavailable; committing the other provider's lines")
	}

	matches := make(map[string]string, len(primary.matches)+len(fallback.matches))
	maps.Copy(matches, primary.matches)
	for gameID, eventID := range fallback.matches {
		if _, ok := primary.matches[gameID]; ok {
			continue
		}
		game, ok := byID[gameID]
		if !ok || game.OddsEventID != nil {
			continue // keep Parlay API's event ID through a transient outage
		}
		matches[gameID] = eventID
	}

	rows := MergeOdds(primary.rows, fallback.rows)
	changed, err := c.writeOdds(ctx, matches, rows, primary.remaining, now, fallback.linesBought)
	c.logger.Info().
		Float64("duration_ms", durationMS(time.Since(start))).
		Int64("week_id", weekID).
		Int("rows", len(rows)).
		Bool("changed", changed).
		Err(err).
		Msg("refresh sync odds")
	return changed, err
}

// writeOdds records event matches, chunked odds upserts, and sync state.
// UpsertOdds runs outside an outer transaction so large batches chunk into
// 250-row commits and release db.Store's write gate between chunks. A nil rows
// slice is the below-floor case: free matches are still stored, but no lines
// were bought. When enriched is true, OddsLinesEnrichSource is also recorded.
func (c *Coordinator) writeOdds(
	ctx context.Context,
	matches map[string]string,
	rows []db.Odds,
	remaining *int,
	now time.Time,
	enriched bool,
) (bool, error) {
	changed := false
	if len(matches) > 0 {
		if err := c.store.TxNamed(ctx, "set_game_odds_events", func(tx *db.Store) error {
			for gameID, eventID := range matches {
				matchChanged, err := tx.SetGameOddsEvent(ctx, gameID, eventID)
				if err != nil {
					return err
				}
				changed = changed || matchChanged
			}
			return nil
		}); err != nil {
			return changed, err
		}
	}

	rowsChanged, err := c.store.UpsertOdds(ctx, rows)
	if err != nil {
		return changed, err
	}
	changed = changed || rowsChanged

	newestLineFetch := make(map[string]time.Time)
	for _, row := range rows {
		if row.GameID == "" || row.FetchedAt.IsZero() || db.IsPropRow(row) {
			continue
		}
		if row.FetchedAt.After(newestLineFetch[row.GameID]) {
			newestLineFetch[row.GameID] = row.FetchedAt
		}
	}
	for gameID, keepAt := range newestLineFetch {
		if _, err := c.store.PruneSupersededOdds(ctx, gameID, false, keepAt); err != nil {
			return changed, err
		}
	}

	err = c.store.TxNamed(ctx, "record_odds_sync", func(tx *db.Store) error {
		if err := tx.RecordSync(ctx, OddsLinesSource, now, remaining); err != nil {
			return err
		}
		if enriched {
			return tx.RecordSync(ctx, OddsLinesEnrichSource, now, nil)
		}
		return nil
	})
	if err != nil {
		return changed, err
	}
	return changed, nil
}

// fetchParlayProps fetches bulk props from Parlay API if configured and the
// balance meets PropsFloor. It reuses cached game.OddsEventID and
// OddsLinesSource credit balance when both are present.
func (c *Coordinator) fetchParlayProps(ctx context.Context, game *db.Game) propsFetch {
	if c.primary == nil {
		return propsFetch{disabled: true}
	}

	linesState, err := c.store.SyncState(ctx, OddsLinesSource)
	hasBalance := err == nil && linesState.OddsCreditsRemaining != nil
	eventID := ""
	if game.OddsEventID != nil {
		eventID = *game.OddsEventID
	}

	if eventID == "" || !hasBalance {
		events, credits, err := c.primary.Events(ctx)
		switch {
		case errors.Is(err, odds.ErrNoAPIKey):
			return propsFetch{disabled: true}
		case err != nil:
			return propsFetch{err: fmt.Errorf("parlay api events: %w", err)}
		default:
			_ = c.store.SetSyncCredits(ctx, OddsLinesSource, credits.Remaining)
			linesState.OddsCreditsRemaining = &credits.Remaining
			matches, _ := odds.MatchEvents(events, MatchGames([]db.Game{*game}))
			if mID, ok := matches[game.ID]; ok {
				_, _ = c.store.SetGameOddsEvent(ctx, game.ID, mID)
				eventID = mID
				game.OddsEventID = &mID
			}
		}
	}

	remaining := 0
	if linesState.OddsCreditsRemaining != nil {
		remaining = *linesState.OddsCreditsRemaining
	}
	switch {
	case remaining < PropsFloor:
		c.logger.Warn().
			Int("remaining", remaining).
			Int("floor", PropsFloor).
			Msg("odds props paused below credit floor")
		return propsFetch{}
	case eventID == "":
		c.logger.Warn().
			Str("game_id", game.ID).
			Msg("odds props skipped: no Parlay API event matched")
		return propsFetch{}
	default:
		props, lineCredits, err := c.primary.Props(ctx, eventID)
		if err != nil {
			return propsFetch{err: fmt.Errorf("parlay api props: %w", err)}
		}
		_ = c.store.SetSyncCredits(ctx, OddsLinesSource, lineCredits.Remaining)
		return propsFetch{props: props, bought: true}
	}
}

// fetchFallbackProps fetches per-event props from The Odds API if configured
// and the balance meets floor.
func (c *Coordinator) fetchFallbackProps(ctx context.Context, game db.Game, floor int, now time.Time) propsFetch {
	if c.fallback == nil {
		return propsFetch{disabled: true}
	}

	fallbackCtx := archive.WithKey(ctx, TheOddsAPISource)
	events, credits, err := c.fallback.Events(fallbackCtx)
	switch {
	case errors.Is(err, odds.ErrNoAPIKey):
		return propsFetch{disabled: true}
	case err != nil:
		return propsFetch{err: fmt.Errorf("fallback events: %w", err)}
	default:
		_ = c.store.RecordSync(fallbackCtx, TheOddsAPISource, now, &credits.Remaining)
		matches, _ := odds.MatchEvents(events, MatchGames([]db.Game{game}))
		toaEventID, hasToa := matches[game.ID]

		switch {
		case credits.Remaining < floor:
			c.logger.Warn().
				Int("remaining", credits.Remaining).
				Int("floor", floor).
				Msg("fallback props paused below credit floor")
			return propsFetch{}
		case !hasToa:
			c.logger.Warn().
				Str("game_id", game.ID).
				Msg("fallback props skipped: no fallback event matched")
			return propsFetch{}
		default:
			secProps, secCredits, err := c.fallback.EventProps(fallbackCtx, toaEventID)
			if err != nil {
				return propsFetch{err: fmt.Errorf("fallback event props: %w", err)}
			}
			_ = c.store.RecordSync(fallbackCtx, TheOddsAPISource, now, &secCredits.Remaining)
			return propsFetch{props: secProps, bought: true}
		}
	}
}

// SyncGameProps fetches and writes props for one upcoming game using primary
// Parlay API props and falling back to The Odds API when primary is
// unconfigured, failed, below PropsFloor, or returned zero props.
func (c *Coordinator) SyncGameProps(ctx context.Context, game db.Game, now time.Time) (bool, error) {
	if !now.Before(game.Kickoff) {
		return false, nil
	}
	start := time.Now()

	primary := c.fetchParlayProps(ctx, &game)

	fallback := propsFetch{disabled: true}
	if !primary.bought || len(primary.props) == 0 {
		fallback = c.fetchFallbackProps(ctx, game, FallbackFloor, now)
	}

	var finalProps []odds.Prop
	switch {
	case primary.bought && len(primary.props) > 0:
		if fallback.bought {
			finalProps = odds.MergeProps(primary.props, fallback.props)
		} else {
			finalProps = primary.props
		}
	case fallback.bought:
		finalProps = fallback.props
	}

	configured := 0
	var failures []error
	for _, fetch := range []propsFetch{primary, fallback} {
		if fetch.disabled {
			continue
		}
		configured++
		if fetch.err != nil {
			failures = append(failures, fetch.err)
		}
	}
	if configured == 0 {
		if c.primary == nil && c.fallback == nil {
			return false, nil
		}
		return false, odds.ErrNoAPIKey
	}
	if len(failures) == configured {
		return false, errors.Join(failures...)
	}
	for _, failure := range failures {
		c.logger.Warn().Err(failure).Msg("props provider unavailable; using surviving provider's props")
	}

	rows := c.mapPropsToOdds(ctx, game, finalProps, now)
	changed, err := c.writeOddsProps(ctx, game, rows, now, fallback.bought)
	c.logger.Info().
		Float64("duration_ms", durationMS(time.Since(start))).
		Str("game_id", game.ID).
		Int("rows", len(rows)).
		Bool("changed", changed).
		Err(err).
		Msg("refresh sync odds props")
	return changed, err
}

// PrefillGameProps fetches and writes Parlay-only bulk props for morning
// pre-fill. It never calls the fallback provider.
func (c *Coordinator) PrefillGameProps(
	ctx context.Context,
	game db.Game,
	now time.Time,
) (bought, changed bool, err error) {
	if !now.Before(game.Kickoff) {
		return false, false, nil
	}
	primary := c.fetchParlayProps(ctx, &game)
	if primary.disabled || !primary.bought {
		return false, false, primary.err
	}
	rows := c.mapPropsToOdds(ctx, game, primary.props, now)
	changed, err = c.writeOddsProps(ctx, game, rows, now, false)
	if err != nil {
		return false, false, err
	}
	return true, changed, nil
}

func (c *Coordinator) mapPropsToOdds(
	ctx context.Context,
	game db.Game,
	props []odds.Prop,
	now time.Time,
) []db.Odds {
	if len(props) == 0 {
		return nil
	}

	resolver := c.newBatchPlayerResolver(ctx, game)
	rows := MapProps(game, props, resolver, now, func(subject string) {
		c.logger.Warn().
			Str("game_id", game.ID).
			Str("team", subject).
			Msg("team total subject matches neither home nor away team")
	})

	if matches := resolver.NewMatches(); len(matches) > 0 {
		if err := c.store.UpsertPlayerMatches(ctx, matches); err != nil {
			c.logger.Warn().Err(err).Str("game_id", game.ID).Msg("upsert player matches")
		}
	}
	return rows
}

func (c *Coordinator) newBatchPlayerResolver(ctx context.Context, game db.Game) *db.BatchPlayerResolver {
	var teams []string
	if game.HomeTeam != "" {
		teams = append(teams, game.HomeTeam)
	}
	if game.AwayTeam != "" && game.AwayTeam != game.HomeTeam {
		teams = append(teams, game.AwayTeam)
	}

	rosterPlayers, err := c.store.RosterForTeams(ctx, teams)
	if err != nil {
		c.logger.Warn().Err(err).Str("game_id", game.ID).Msg("load rosters for prop matching")
	}
	playerMatches, err := c.store.PlayerMatchesForTeams(ctx, teams)
	if err != nil {
		c.logger.Warn().Err(err).Str("game_id", game.ID).Msg("load player matches for prop matching")
	}
	aliases, err := c.store.NFLversePlayerAliasesForESPNIDs(ctx, db.RosterAthleteIDs(rosterPlayers))
	if err != nil {
		c.logger.Warn().Err(err).Str("game_id", game.ID).Msg("load nflverse player aliases for prop matching")
	}

	return db.NewBatchPlayerResolver(rosterPlayers, playerMatches).WithAliases(aliases)
}

// writeOddsProps writes prop rows and records sync state. UpsertOdds runs
// outside an outer transaction so large prop sets chunk into 250-row commits
// and release db.Store's write gate between chunks. When enrichMarkets is
// empty it records OddsPropsSource(game.ID) (and OddsPropsEnrichSource(game.ID)
// when enriched is true). When enrichMarkets is non-empty (lock-time
// enrichment), it records only per-market enrichment keys without bumping
// OddsPropsSource(game.ID).
func (c *Coordinator) writeOddsProps(
	ctx context.Context,
	game db.Game,
	rows []db.Odds,
	now time.Time,
	enriched bool,
	enrichMarkets ...string,
) (bool, error) {
	changed := false
	if len(rows) > 0 {
		rowsChanged, err := c.store.UpsertOdds(ctx, rows)
		if err != nil {
			return changed, err
		}
		changed = rowsChanged
		if len(enrichMarkets) == 0 {
			var newestPropFetch time.Time
			for _, row := range rows {
				if row.GameID == game.ID && !row.FetchedAt.IsZero() && db.IsPropRow(row) &&
					row.FetchedAt.After(newestPropFetch) {
					newestPropFetch = row.FetchedAt
				}
			}
			if !newestPropFetch.IsZero() {
				if _, err := c.store.PruneSupersededOdds(ctx, game.ID, true, newestPropFetch); err != nil {
					return changed, err
				}
			}
		}
	}
	err := c.store.TxNamed(ctx, "record_odds_props_sync", func(tx *db.Store) error {
		if len(enrichMarkets) == 0 {
			if err := tx.RecordSync(ctx, OddsPropsSource(game.ID), now, nil); err != nil {
				return err
			}
		}
		if enriched {
			if err := tx.RecordSync(ctx, OddsPropsEnrichSource(game.ID), now, nil); err != nil {
				return err
			}
		}
		for _, market := range enrichMarkets {
			if err := tx.RecordSync(ctx, OddsPropsMarketEnrichSource(game.ID, market), now, nil); err != nil {
				return err
			}
		}
		return nil
	})
	return changed, err
}
