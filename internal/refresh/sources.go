package refresh

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/ingest/weather"
)

// scoreboardSource syncs the current week's slate.
func (s *Service) scoreboardSource(games []db.Game, now time.Time) source {
	live := anyLive(games)
	return source{
		key: ScoreboardSource,
		due: func(_ context.Context, state db.SyncState) (bool, error) {
			return scoreboardStale(state.FetchedAt, now, games, live), nil
		},
		run: func(ctx context.Context) (bool, error) {
			return s.syncScoreboard(ctx, now)
		},
	}
}

// weatherSource syncs one game's kickoff-window forecast.
func (s *Service) weatherSource(game db.Game, now time.Time) source {
	return source{
		key:  WeatherSource(game.ID),
		lane: laneWeather,
		due: func(_ context.Context, state db.SyncState) (bool, error) {
			return weatherStale(state.FetchedAt, now, game), nil
		},
		run: func(ctx context.Context) (bool, error) {
			return s.syncWeather(ctx, game, now)
		},
	}
}

// oddsSource syncs the week's game lines. The sync checks the credit floor
// after the free event list reports a fresh balance.
func (s *Service) oddsSource(games []db.Game, now time.Time) source {
	return source{
		key: OddsLinesSource,
		due: func(_ context.Context, state db.SyncState) (bool, error) {
			return oddsStale(state.FetchedAt, now, games), nil
		},
		run: func(ctx context.Context) (bool, error) {
			return s.syncOdds(ctx, games, now)
		},
	}
}

// syncScoreboard writes the week and each game, and records the fetch. When all
// games on ESPN's default scoreboard are final (e.g., Tuesday before ESPN's
// weekly rollover), it also fetches the next week's slate so upcoming weeks are
// available for slip creation. A rerun of the same slate changes no rows.
func (s *Service) syncScoreboard(ctx context.Context, now time.Time) (bool, error) {
	if s.scoreboard == nil {
		return false, nil
	}
	board, err := s.scoreboard.Scoreboard(ctx, espn.ScoreboardParams{})
	if err != nil {
		return false, fmt.Errorf("scoreboard: %w", err)
	}

	boards := []espn.Scoreboard{board}
	if allBoardFinal(board.Games) {
		next, err := s.nextScoreboard(ctx, board)
		if err != nil {
			s.logger.Warn().Err(err).Int("week", board.Week.Number+1).Msg("fetch next scoreboard")
		} else if len(next.Games) > 0 && !sameScoreboardWeek(next, board) {
			boards = append(boards, next)
		}
	}

	changed := false
	var changedWeeks []int64
	err = s.store.TxNamed(ctx, "sync_scoreboard", func(tx *db.Store) error {
		for _, b := range boards {
			weekChanged, weekID, err := upsertScoreboard(ctx, tx, b, now)
			if err != nil {
				return err
			}
			if weekChanged {
				changed = true
				changedWeeks = append(changedWeeks, weekID)
			}
		}

		return tx.RecordSync(ctx, ScoreboardSource, now, nil)
	})
	if err != nil {
		return changed, err
	}
	for _, weekID := range changedWeeks {
		s.publishWeek(ctx, weekID)
	}
	return changed, nil
}

// nextScoreboard fetches the week following board, falling back from the end of
// the regular season (season type 2) to Wild Card weekend (season type 3, week 1).
func (s *Service) nextScoreboard(ctx context.Context, board espn.Scoreboard) (espn.Scoreboard, error) {
	next, err := s.scoreboard.Scoreboard(ctx, espn.ScoreboardParams{
		Season:     board.Season.Year,
		SeasonType: board.Season.Type,
		Week:       board.Week.Number + 1,
	})
	if err != nil {
		return espn.Scoreboard{}, fmt.Errorf("next scoreboard: %w", err)
	}
	if len(next.Games) == 0 && board.Season.Type == 2 {
		post, err := s.scoreboard.Scoreboard(ctx, espn.ScoreboardParams{
			Season:     board.Season.Year,
			SeasonType: 3,
			Week:       1,
		})
		if err != nil {
			return espn.Scoreboard{}, fmt.Errorf("postseason scoreboard: %w", err)
		}
		return post, nil
	}
	return next, nil
}

func upsertScoreboard(
	ctx context.Context,
	tx *db.Store,
	board espn.Scoreboard,
	now time.Time,
) (changed bool, weekID int64, err error) {
	week, err := tx.UpsertWeek(ctx, board.Season.Year, board.Season.Type, board.Week.Number)
	if err != nil {
		return false, 0, err
	}
	existing, err := tx.GamesForWeek(ctx, week.ID)
	if err != nil {
		return false, 0, err
	}
	before := make(map[string]db.Game, len(existing))
	for _, game := range existing {
		before[game.ID] = game
	}

	for _, game := range board.Games {
		stored, err := tx.UpsertGame(ctx, slateGame(game, week.ID, now))
		if err != nil {
			return false, 0, err
		}
		old, found := before[game.ID]
		if !found || !reflect.DeepEqual(old, stored) {
			changed = true
		}
	}
	return changed, week.ID, nil
}

func allBoardFinal(games []espn.Game) bool {
	if len(games) == 0 {
		return false
	}
	for _, game := range games {
		if game.Status != espn.Final {
			return false
		}
	}
	return true
}

func sameScoreboardWeek(a, b espn.Scoreboard) bool {
	return a.Season.Year == b.Season.Year &&
		a.Season.Type == b.Season.Type &&
		a.Week.Number == b.Week.Number
}

// slateGame maps one ESPN game to a games row.
func slateGame(game espn.Game, weekID int64, now time.Time) db.Game {
	return db.Game{
		ID:           game.ID,
		WeekID:       weekID,
		HomeTeam:     game.Home.Abbreviation,
		AwayTeam:     game.Away.Abbreviation,
		HomeName:     game.Home.Name,
		AwayName:     game.Away.Name,
		HomeESPNID:   game.Home.ID,
		AwayESPNID:   game.Away.ID,
		HomeLogo:     db.OptionalString(game.Home.Logo),
		AwayLogo:     db.OptionalString(game.Away.Logo),
		HomeColor:    db.OptionalString(game.Home.Color),
		HomeAltColor: db.OptionalString(game.Home.AltColor),
		AwayColor:    db.OptionalString(game.Away.Color),
		AwayAltColor: db.OptionalString(game.Away.AltColor),
		Kickoff:      game.Kickoff,
		Status:       db.GameStatus(game.Status),
		Period:       game.Period,
		Clock:        game.Clock,
		Situation:    game.Situation,
		HomeTimeouts: game.HomeTimeouts,
		AwayTimeouts: game.AwayTimeouts,
		VenueID:      db.OptionalString(game.Venue.ID),
		VenueName:    db.OptionalString(game.Venue.Name),
		Indoor:       game.Venue.Indoor,
		HomeScore:    game.Home.Score,
		AwayScore:    game.Away.Score,
		UpdatedAt:    now,
	}
}

// syncWeather fetches one game's forecast and writes it.
func (s *Service) syncWeather(ctx context.Context, game db.Game, now time.Time) (bool, error) {
	if s.forecast == nil || game.Indoor || game.VenueID == nil {
		return false, nil
	}
	if now.Before(game.Kickoff.Add(-weatherLookahead)) || !now.Before(game.Kickoff) {
		return false, nil
	}
	venue, ok := weather.VenueByID(*game.VenueID)
	if !ok {
		return false, nil
	}

	forecast, err := s.forecast.Forecast(ctx, venue, game.Kickoff)
	if err != nil {
		return false, fmt.Errorf("game %s forecast: %w", game.ID, err)
	}

	changed := false
	err = s.store.TxNamed(ctx, "set_game_weather", func(tx *db.Store) error {
		weatherChanged, err := tx.SetGameWeather(
			ctx,
			game.ID,
			forecast.TempF,
			forecast.WindMPH,
			forecast.WindGustMPH,
			forecast.PrecipIN,
			now,
		)
		if err != nil {
			return err
		}
		changed = weatherChanged
		return tx.RecordSync(ctx, WeatherSource(game.ID), now, nil)
	})
	if err != nil {
		return changed, err
	}
	if changed {
		s.publishWeek(ctx, game.WeekID)
	}
	return changed, nil
}

// syncOdds delegates the week's game-line sync to the odds coordinator and
// propagates updates to unplaced slip legs and live subscribers.
func (s *Service) syncOdds(ctx context.Context, games []db.Game, now time.Time) (bool, error) {
	if len(games) == 0 || allKickedOff(games, now) {
		return false, nil
	}
	weekID := games[0].WeekID
	changed, err := s.odds.SyncWeekLines(ctx, games, now)
	if err == nil && changed {
		s.afterOddsChange(ctx, weekID)
	}
	return changed, err
}

func (s *Service) afterOddsChange(ctx context.Context, weekID int64) {
	if err := s.syncUnplacedLegLines(ctx, weekID); err != nil {
		s.logger.Error().Err(err).Int64("week", weekID).Msg("sync unplaced leg lines")
	}
	s.publishWeek(ctx, weekID)
}
