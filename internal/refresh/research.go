package refresh

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
)

// rosterSource syncs one team's roster.
func (s *Service) rosterSource(teamAbbr, espnTeamID string, games []db.Game, now time.Time) source {
	return source{
		key: RosterSource(espnTeamID),
		due: func(_ context.Context, state db.SyncState) (bool, error) {
			return rosterStale(state.FetchedAt, now, games), nil
		},
		run: func(ctx context.Context) (bool, error) {
			return s.syncRoster(ctx, teamAbbr, espnTeamID, now)
		},
	}
}

// syncRoster fetches and writes one team's roster.
func (s *Service) syncRoster(ctx context.Context, teamAbbr, espnTeamID string, now time.Time) (bool, error) {
	if s.espn == nil {
		return false, nil
	}
	players, err := s.espn.Roster(ctx, espnTeamID)
	if err != nil {
		return false, fmt.Errorf("espn roster %s: %w", espnTeamID, err)
	}

	dbPlayers := make([]db.RosterPlayer, 0, len(players))
	for _, p := range players {
		dbPlayers = append(dbPlayers, db.RosterPlayer{
			AthleteID:    p.ID,
			Team:         teamAbbr,
			ESPNTeamID:   espnTeamID,
			FullName:     p.FullName,
			Position:     p.Position,
			Jersey:       p.Jersey,
			HeadshotURL:  p.HeadshotURL,
			InjuryStatus: p.InjuryStatus,
			InjuryDate:   p.InjuryDate,
			UpdatedAt:    now,
		})
	}

	err = s.store.TxNamed(ctx, "upsert_roster", func(tx *db.Store) error {
		if err := tx.UpsertRosterPlayers(ctx, dbPlayers); err != nil {
			return err
		}
		return tx.RecordSync(ctx, RosterSource(espnTeamID), now, nil)
	})
	if err != nil {
		return false, err
	}
	return len(dbPlayers) > 0, nil
}

// summarySource syncs one game's ESPN summary, injuries, and (when live) box score.
func (s *Service) summarySource(game db.Game, now time.Time, hasSlipLegs bool) source {
	return source{
		key: SummarySource(game.ID),
		due: func(_ context.Context, state db.SyncState) (bool, error) {
			return summaryStale(state.FetchedAt, now, game, hasSlipLegs), nil
		},
		run: func(ctx context.Context) (bool, error) {
			return s.syncSummary(ctx, game, now)
		},
	}
}

// syncSummary fetches one game's summary and writes injuries_json (and
// boxscore_json when the game is live).
func (s *Service) syncSummary(ctx context.Context, game db.Game, now time.Time) (bool, error) {
	if s.espn == nil || game.Status == db.GameFinal {
		return false, nil
	}

	var (
		rawInjuries  string
		boxscoreJSON *string
	)
	if sc, ok := s.espn.(summaryClient); ok {
		summary, err := sc.Summary(ctx, game.ID)
		if err != nil {
			return false, fmt.Errorf("summary %s: %w", game.ID, err)
		}
		rawInjuries = summary.InjuriesJSON
		if game.Status == db.GameLive {
			encoded, err := json.Marshal(summary.BoxScore)
			if err != nil {
				return false, fmt.Errorf("marshal boxscore %s: %w", game.ID, err)
			}
			encodedStr := string(encoded)
			boxscoreJSON = &encodedStr
		}
	} else {
		var err error
		rawInjuries, err = s.espn.SummaryInjuries(ctx, game.ID)
		if err != nil {
			return false, fmt.Errorf("summary %s: %w", game.ID, err)
		}
	}

	changed := false
	err := s.store.TxNamed(ctx, "set_game_summary", func(tx *db.Store) error {
		summaryChanged, err := tx.SetGameSummary(ctx, game.ID, rawInjuries, boxscoreJSON)
		if err != nil {
			return err
		}
		changed = summaryChanged
		return tx.RecordSync(ctx, SummarySource(game.ID), now, nil)
	})
	if err != nil {
		return changed, err
	}
	if changed {
		s.publishWeek(ctx, game.WeekID)
	}
	return changed, nil
}

// gameLogSource syncs one athlete's game log.
func (s *Service) gameLogSource(athleteID string, games []db.Game, now time.Time) source {
	return source{
		key: GameLogSource(athleteID),
		due: func(_ context.Context, state db.SyncState) (bool, error) {
			return gameLogStale(state.FetchedAt, now, games), nil
		},
		run: func(ctx context.Context) (bool, error) {
			return s.syncGameLog(ctx, athleteID, now)
		},
	}
}

// syncGameLog fetches and writes one athlete's game log.
func (s *Service) syncGameLog(ctx context.Context, athleteID string, now time.Time) (bool, error) {
	if s.espn == nil {
		return false, nil
	}
	log, err := s.espn.GameLog(ctx, athleteID)
	if err != nil {
		return false, fmt.Errorf("espn gamelog %s: %w", athleteID, err)
	}

	statsBytes, err := json.Marshal(log.Markets)
	if err != nil {
		return false, fmt.Errorf("marshal gamelog stats %s: %w", athleteID, err)
	}

	entries := log.Entries
	if entries == nil {
		entries = []espn.GameLogEntry{}
	}
	gamesBytes, err := json.Marshal(entries)
	if err != nil {
		return false, fmt.Errorf("marshal gamelog entries %s: %w", athleteID, err)
	}

	dbLog := db.PlayerGameLog{
		AthleteID:   athleteID,
		GamesPlayed: log.GamesPlayed,
		StatsJSON:   string(statsBytes),
		GamesJSON:   string(gamesBytes),
		UpdatedAt:   now,
	}

	err = s.store.TxNamed(ctx, "upsert_game_log", func(tx *db.Store) error {
		if err := tx.UpsertPlayerGameLog(ctx, dbLog); err != nil {
			return err
		}
		return tx.RecordSync(ctx, GameLogSource(athleteID), now, nil)
	})
	if err != nil {
		return false, err
	}
	return true, nil
}

// oddsPropsSource syncs one game's prop odds.
func (s *Service) oddsPropsSource(game db.Game, now time.Time) source {
	return source{
		key: OddsPropsSource(game.ID),
		due: func(_ context.Context, state db.SyncState) (bool, error) {
			return oddsPropsStale(state.FetchedAt, now, game), nil
		},
		run: func(ctx context.Context) (bool, error) {
			return s.syncOddsProps(ctx, game, now)
		},
	}
}

// syncOddsProps syncs rosters for both teams when ESPN is configured, then
// delegates prop fetching and writing to the odds coordinator.
func (s *Service) syncOddsProps(ctx context.Context, game db.Game, now time.Time) (bool, error) {
	if !now.Before(game.Kickoff) {
		return false, nil
	}

	if s.espn != nil {
		gameSlice := []db.Game{game}
		if game.HomeESPNID != "" && game.HomeTeam != "" {
			if err := s.refreshSync(
				ctx,
				s.rosterSource(game.HomeTeam, game.HomeESPNID, gameSlice, now),
				now,
			); err != nil {
				s.logger.Warn().Err(err).Str("team", game.HomeTeam).Msg("sync home roster")
			}
		}
		if game.AwayESPNID != "" && game.AwayTeam != "" {
			if err := s.refreshSync(
				ctx,
				s.rosterSource(game.AwayTeam, game.AwayESPNID, gameSlice, now),
				now,
			); err != nil {
				s.logger.Warn().Err(err).Str("team", game.AwayTeam).Msg("sync away roster")
			}
		}
	}

	changed, err := s.odds.SyncGameProps(ctx, game, now)
	if err == nil && changed {
		s.afterOddsChange(ctx, game.WeekID)
	}
	return changed, err
}

// prefillProps warms Parlay API bulk props for upcoming games using a bounded
// worker pool. It never calls The Odds API fallback EventProps and respects the
// 15-minute idempotency window.
func (s *Service) prefillProps(
	ctx context.Context,
	games []db.Game,
	now time.Time,
) (synced, skipped, failed int, errs []error) {
	workers := min(prefillConcurrency, len(games))
	jobs := make(chan db.Game, len(games))
	for _, game := range games {
		jobs <- game
	}
	close(jobs)

	var (
		wg sync.WaitGroup
		mu sync.Mutex
	)
	for range workers {
		wg.Go(func() {
			for game := range jobs {
				if ctx.Err() != nil {
					return
				}
				bought := false
				src := source{
					key: OddsPropsSource(game.ID),
					due: func(_ context.Context, state db.SyncState) (bool, error) {
						return prefillStale(state.FetchedAt, now), nil
					},
					run: func(ctx context.Context) (bool, error) {
						didBuy, changed, err := s.odds.PrefillGameProps(ctx, game, now)
						if err != nil {
							return false, err
						}
						if changed {
							s.afterOddsChange(ctx, game.WeekID)
						}
						bought = didBuy
						return changed, nil
					},
				}
				err := s.refreshWithTimeout(ctx, src, now)
				mu.Lock()
				switch {
				case err != nil:
					failed++
					errs = append(errs, err)
				case bought:
					synced++
				default:
					skipped++
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return synced, skipped, failed, errs
}
