package oddsync

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/ingest/odds"
)

// FetchEnrichMatches fetches fallback event IDs, records TheOddsAPISource
// credits, and enforces EnrichFloor. It returns matched game-to-event IDs and
// true when enrichment may proceed.
func (c *Coordinator) FetchEnrichMatches(
	ctx context.Context,
	games []db.Game,
	now time.Time,
) (map[string]string, bool, error) {
	if c.fallback == nil {
		return nil, false, nil
	}
	fallbackCtx := archive.WithKey(ctx, TheOddsAPISource)
	events, credits, err := c.fallback.Events(fallbackCtx)
	if errors.Is(err, odds.ErrNoAPIKey) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("fallback events: %w", err)
	}
	remaining := credits.Remaining
	if err := c.store.RecordSync(fallbackCtx, TheOddsAPISource, now, &remaining); err != nil {
		return nil, false, err
	}
	if credits.Remaining < EnrichFloor {
		c.logger.Warn().
			Int("remaining", credits.Remaining).
			Int("floor", EnrichFloor).
			Msg("odds enrich paused below credit floor")
		return nil, false, nil
	}
	matches, _ := odds.MatchEvents(events, MatchGames(games))
	return matches, true, nil
}

// EnrichWeekLines fetches only the requested game-line markets from the
// fallback provider for EnrichBookmakers using pre-matched event IDs, merges
// them into existing non-prop rows, and records per-market enrichment keys.
func (c *Coordinator) EnrichWeekLines(
	ctx context.Context,
	weekID int64,
	games []db.Game,
	matches map[string]string,
	markets []string,
	now time.Time,
) (bool, error) {
	if c.fallback == nil || len(games) == 0 || len(markets) == 0 || allKickedOff(games, now) {
		return false, nil
	}
	start := time.Now()

	byID := make(map[string]db.Game, len(games))
	for _, game := range games {
		byID[game.ID] = game
	}

	fallbackCtx := archive.WithKey(ctx, TheOddsAPISource)
	lines, lineCredits, err := c.fallback.LinesForMarkets(fallbackCtx, markets, EnrichBookmakers)
	if err != nil {
		return false, fmt.Errorf("fallback odds lines: %w", err)
	}
	remaining := lineCredits.Remaining
	if err := c.store.RecordSync(fallbackCtx, TheOddsAPISource, now, &remaining); err != nil {
		return false, err
	}

	rows, err := MapLines(lines, matches, byID, now)
	if err != nil {
		return false, fmt.Errorf("fallback odds: %w", err)
	}

	existingOdds, err := c.store.OddsForWeek(ctx, weekID)
	if err != nil {
		return false, fmt.Errorf("load existing lines for week %d: %w", weekID, err)
	}
	var existingLines []db.Odds
	for _, row := range existingOdds {
		if !db.IsPropRow(row) {
			existingLines = append(existingLines, row)
		}
	}

	merged := MergeEnrichedOdds(existingLines, rows)
	for i := range merged {
		merged[i].FetchedAt = now
	}

	changed := false
	if len(matches) > 0 {
		if err := c.store.TxNamed(ctx, "set_game_odds_events", func(tx *db.Store) error {
			for gameID, eventID := range matches {
				game, ok := byID[gameID]
				if !ok || game.OddsEventID != nil {
					continue // preserve Parlay API event IDs
				}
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
	if len(merged) > 0 {
		rowsChanged, err := c.store.UpsertOdds(ctx, merged)
		if err != nil {
			return changed, err
		}
		changed = changed || rowsChanged
	}
	if len(markets) > 0 {
		if err := c.store.TxNamed(ctx, "record_odds_lines_enrich", func(tx *db.Store) error {
			for _, market := range markets {
				if err := tx.RecordSync(ctx, OddsLinesMarketEnrichSource(market), now, nil); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return changed, err
		}
	}

	c.logger.Info().
		Float64("duration_ms", durationMS(time.Since(start))).
		Int64("week_id", weekID).
		Strs("markets", markets).
		Int("rows", len(merged)).
		Bool("changed", changed).
		Msg("refresh enrich week lines")
	return changed, nil
}

// EnrichGameProps fetches only the requested prop markets for one upcoming
// game from the fallback provider for EnrichBookmakers, merges them into
// existing prop rows, and records per-market enrichment keys without bumping
// OddsPropsSource.
func (c *Coordinator) EnrichGameProps(
	ctx context.Context,
	game db.Game,
	eventID string,
	markets []string,
	now time.Time,
) (bool, error) {
	if !now.Before(game.Kickoff) || c.fallback == nil || eventID == "" || len(markets) == 0 {
		return false, nil
	}
	start := time.Now()
	fallbackCtx := archive.WithKey(ctx, TheOddsAPISource)

	props, credits, err := c.fallback.EventPropsForMarkets(fallbackCtx, eventID, markets, EnrichBookmakers)
	if err != nil {
		return false, fmt.Errorf("fallback event props: %w", err)
	}
	_ = c.store.RecordSync(fallbackCtx, TheOddsAPISource, now, &credits.Remaining)

	existingOdds, err := c.store.OddsForGame(ctx, game.ID)
	if err != nil {
		return false, fmt.Errorf("load existing props for %s: %w", game.ID, err)
	}
	var existingProps []db.Odds
	for _, row := range existingOdds {
		if db.IsPropRow(row) {
			existingProps = append(existingProps, row)
		}
	}

	enrichedRows := c.mapPropsToOdds(ctx, game, props, now)
	merged := MergeEnrichedOdds(existingProps, enrichedRows)
	for i := range merged {
		merged[i].FetchedAt = now
	}

	changed, err := c.writeOddsProps(ctx, game, merged, now, false, markets...)
	c.logger.Info().
		Float64("duration_ms", durationMS(time.Since(start))).
		Str("game_id", game.ID).
		Strs("markets", markets).
		Int("rows", len(merged)).
		Bool("changed", changed).
		Err(err).
		Msg("refresh enrich game props")
	return changed, err
}
