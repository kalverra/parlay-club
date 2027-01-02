package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Errors a caller can act on.
var (
	// ErrGameNotFound is returned when a game lookup matches no row.
	ErrGameNotFound = errors.New("game not found")
	// ErrGameStatusInvalid is returned when a status is not one the schema allows.
	ErrGameStatusInvalid = errors.New("invalid game status")
)

// GameStatus is where a game sits in its lifecycle.
type GameStatus string

// The statuses a game can carry.
const (
	GameScheduled GameStatus = "SCHEDULED"
	GameLive      GameStatus = "LIVE"
	GameFinal     GameStatus = "FINAL"
)

// Valid reports whether the status is one of GameScheduled, GameLive, or
// GameFinal.
func (s GameStatus) Valid() bool {
	switch s {
	case GameScheduled, GameLive, GameFinal:
		return true
	default:
		return false
	}
}

// Game is one NFL game. The slate sync owns the team, kickoff, status, venue,
// and score fields. Odds, weather, and injuries come from their own sources,
// so UpsertGame leaves them alone.
type Game struct {
	ID          string
	WeekID      int64
	OddsEventID *string
	HomeTeam    string
	AwayTeam    string
	HomeName    string
	AwayName    string
	HomeESPNID  string
	AwayESPNID  string
	HomeLogo    *string
	AwayLogo    *string
	// HomeColor, HomeAltColor, AwayColor, and AwayAltColor are the teams'
	// primary and alternate colors as CSS hex, NULL when ESPN sends none.
	HomeColor    *string
	HomeAltColor *string
	AwayColor    *string
	AwayAltColor *string
	Kickoff      time.Time
	Status       GameStatus
	VenueID      *string
	VenueName    *string
	Indoor       bool
	TempF        *float64
	WindMPH      *float64
	WindGustMPH  *float64
	PrecipIN     *float64
	HomeScore    *int
	AwayScore    *int
	Period       *int
	Clock        *string
	Situation    *string
	HomeTimeouts *int
	AwayTimeouts *int
	InjuriesJSON *string
	BoxScoreJSON *string
	UpdatedAt    time.Time
}

// gameColumns is the column list every game query scans, in scanGame order.
const gameColumns = `
	id, week_id, odds_event_id, home_team, away_team, home_name, away_name,
	home_espn_id, away_espn_id, home_logo, away_logo,
	home_color, home_alt_color, away_color, away_alt_color, kickoff_utc, status,
	venue_id, venue_name, is_indoor, temp_f, wind_mph, wind_gust_mph, precip_in,
	home_score, away_score, period, clock, situation, home_timeouts, away_timeouts,
	injuries_json, boxscore_json, updated_at`

// UpsertGame inserts a game, or updates the fields the slate sync owns when
// they changed. A rerun with the same data leaves the row and its updated_at
// untouched. Weather, injuries, box score, and the odds event match stay put.
func (s *Store) UpsertGame(ctx context.Context, game Game) (Game, error) {
	if !game.Status.Valid() {
		return Game{}, fmt.Errorf("game %s: %w", game.ID, ErrGameStatusInvalid)
	}

	_, err := s.conn().ExecContext(ctx, `
		INSERT INTO games (
			id, week_id, home_team, away_team, home_name, away_name,
			home_espn_id, away_espn_id, home_logo, away_logo,
			home_color, home_alt_color, away_color, away_alt_color, kickoff_utc,
			status, venue_id, venue_name, is_indoor, home_score, away_score,
			period, clock, situation, home_timeouts, away_timeouts, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET
			week_id = excluded.week_id,
			home_team = excluded.home_team,
			away_team = excluded.away_team,
			home_name = excluded.home_name,
			away_name = excluded.away_name,
			home_espn_id = excluded.home_espn_id,
			away_espn_id = excluded.away_espn_id,
			home_logo = excluded.home_logo,
			away_logo = excluded.away_logo,
			home_color = excluded.home_color,
			home_alt_color = excluded.home_alt_color,
			away_color = excluded.away_color,
			away_alt_color = excluded.away_alt_color,
			kickoff_utc = excluded.kickoff_utc,
			status = excluded.status,
			venue_id = excluded.venue_id,
			venue_name = excluded.venue_name,
			is_indoor = excluded.is_indoor,
			home_score = excluded.home_score,
			away_score = excluded.away_score,
			period = excluded.period,
			clock = excluded.clock,
			situation = excluded.situation,
			home_timeouts = excluded.home_timeouts,
			away_timeouts = excluded.away_timeouts,
			updated_at = excluded.updated_at
		WHERE games.week_id IS NOT excluded.week_id
			OR games.home_team IS NOT excluded.home_team
			OR games.away_team IS NOT excluded.away_team
			OR games.home_name IS NOT excluded.home_name
			OR games.away_name IS NOT excluded.away_name
			OR games.home_espn_id IS NOT excluded.home_espn_id
			OR games.away_espn_id IS NOT excluded.away_espn_id
			OR games.home_logo IS NOT excluded.home_logo
			OR games.away_logo IS NOT excluded.away_logo
			OR games.home_color IS NOT excluded.home_color
			OR games.home_alt_color IS NOT excluded.home_alt_color
			OR games.away_color IS NOT excluded.away_color
			OR games.away_alt_color IS NOT excluded.away_alt_color
			OR games.kickoff_utc IS NOT excluded.kickoff_utc
			OR games.status IS NOT excluded.status
			OR games.venue_id IS NOT excluded.venue_id
			OR games.venue_name IS NOT excluded.venue_name
			OR games.is_indoor IS NOT excluded.is_indoor
			OR games.home_score IS NOT excluded.home_score
			OR games.away_score IS NOT excluded.away_score
			OR games.period IS NOT excluded.period
			OR games.clock IS NOT excluded.clock
			OR games.situation IS NOT excluded.situation
			OR games.home_timeouts IS NOT excluded.home_timeouts
			OR games.away_timeouts IS NOT excluded.away_timeouts`,
		game.ID,
		game.WeekID,
		game.HomeTeam,
		game.AwayTeam,
		game.HomeName,
		game.AwayName,
		game.HomeESPNID,
		game.AwayESPNID,
		nullableString(game.HomeLogo),
		nullableString(game.AwayLogo),
		nullableString(game.HomeColor),
		nullableString(game.HomeAltColor),
		nullableString(game.AwayColor),
		nullableString(game.AwayAltColor),
		formatTimestamp(game.Kickoff),
		game.Status,
		nullableString(game.VenueID),
		nullableString(game.VenueName),
		game.Indoor,
		nullableInt(game.HomeScore),
		nullableInt(game.AwayScore),
		nullableInt(game.Period),
		nullableString(game.Clock),
		nullableString(game.Situation),
		nullableInt(game.HomeTimeouts),
		nullableInt(game.AwayTimeouts),
		formatTimestamp(game.UpdatedAt),
	)
	if err != nil {
		return Game{}, fmt.Errorf("upsert game %s: %w", game.ID, err)
	}
	s.bumpSignalsVersion()
	return s.GameByID(ctx, game.ID)
}

// GameByID returns the game with the given ID. A missing row wraps
// ErrGameNotFound.
func (s *Store) GameByID(ctx context.Context, id string) (Game, error) {
	game, err := scanGame(s.readConn().QueryRowContext(ctx,
		"SELECT"+gameColumns+" FROM games WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return Game{}, fmt.Errorf("game %s: %w", id, ErrGameNotFound)
	}
	if err != nil {
		return Game{}, fmt.Errorf("game %s: %w", id, err)
	}
	return game, nil
}

// GameKickoff returns a game's kickoff time in UTC. A missing row wraps
// ErrGameNotFound.
func (s *Store) GameKickoff(ctx context.Context, id string) (time.Time, error) {
	var kickoff string
	err := s.readConn().QueryRowContext(ctx,
		"SELECT kickoff_utc FROM games WHERE id = ?", id).Scan(&kickoff)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, fmt.Errorf("game %s: %w", id, ErrGameNotFound)
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("game %s: %w", id, err)
	}

	parsed, err := scanTimestamp(kickoff)
	if err != nil {
		return time.Time{}, fmt.Errorf("game %s: %w", id, err)
	}
	return parsed, nil
}

// WeekPast reports whether every game in the week has kicked off by now. A week
// with no games is not past: there is nothing to lock, so its legs stay
// editable. Past weeks skip the kickoff lock so history can be entered.
func (s *Store) WeekPast(ctx context.Context, weekID int64, now time.Time) (bool, error) {
	var (
		games  int
		latest sql.NullString
	)
	err := s.readConn().QueryRowContext(ctx,
		"SELECT count(*), MAX(kickoff_utc) FROM games WHERE week_id = ?", weekID).
		Scan(&games, &latest)
	if err != nil {
		return false, fmt.Errorf("week %d kickoff: %w", weekID, err)
	}
	if games == 0 {
		return false, nil
	}

	kickoff, err := scanTimestamp(latest.String)
	if err != nil {
		return false, fmt.Errorf("week %d kickoff: %w", weekID, err)
	}
	return !now.Before(kickoff), nil
}

// GamesByIDs returns the games matching the given IDs, keyed by game ID.
// Missing IDs are omitted without error.
func (s *Store) GamesByIDs(ctx context.Context, ids []string) (map[string]Game, error) {
	unique := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return map[string]Game{}, nil
	}

	placeholders := strings.Repeat("?,", len(unique))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]any, len(unique))
	for i, id := range unique {
		args[i] = id
	}

	rows, err := s.readConn().QueryContext(ctx,
		"SELECT"+gameColumns+" FROM games WHERE id IN ("+placeholders+")", args...)
	if err != nil {
		return nil, fmt.Errorf("games by ids: %w", err)
	}
	defer func() { _ = rows.Close() }()

	games, err := scanGames(rows)
	if err != nil {
		return nil, fmt.Errorf("games by ids: %w", err)
	}
	byID := make(map[string]Game, len(games))
	for _, g := range games {
		byID[g.ID] = g
	}
	return byID, nil
}

// slimGameColumns selects only the game fields Record Book highlights and
// Pick-Em history need, leaving out the large boxscore_json and other blobs.
const slimGameColumns = `
	id, week_id, home_team, away_team, home_name, away_name, home_logo, away_logo,
	home_color, home_alt_color, away_color, away_alt_color,
	kickoff_utc, status, home_score, away_score`

// SlimGamesByIDs returns the games matching ids keyed by game ID, selecting
// only the fields Record Book highlights and Pick-Em history use. Missing IDs
// are omitted without error.
func (s *Store) SlimGamesByIDs(ctx context.Context, ids []string) (map[string]Game, error) {
	unique := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	out := make(map[string]Game, len(unique))
	const chunkSize = 500
	for start := 0; start < len(unique); start += chunkSize {
		end := min(start+chunkSize, len(unique))
		chunk := unique[start:end]
		placeholders := strings.Repeat("?,", len(chunk))
		placeholders = placeholders[:len(placeholders)-1]
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}

		rows, err := s.readConn().QueryContext(ctx,
			"SELECT"+slimGameColumns+" FROM games WHERE id IN ("+placeholders+")", args...)
		if err != nil {
			return nil, fmt.Errorf("slim games by ids: %w", err)
		}
		for rows.Next() {
			game, scanErr := scanSlimGame(rows)
			if scanErr != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("slim games by ids: %w", scanErr)
			}
			out[game.ID] = game
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("slim games by ids: %w", err)
		}
		_ = rows.Close()
	}
	return out, nil
}

func scanSlimGame(row rowScanner) (Game, error) {
	var (
		game         Game
		homeLogo     sql.NullString
		awayLogo     sql.NullString
		homeColor    sql.NullString
		homeAltColor sql.NullString
		awayColor    sql.NullString
		awayAltColor sql.NullString
		kickoff      string
		status       string
		homeScore    sql.NullInt64
		awayScore    sql.NullInt64
	)
	if err := row.Scan(
		&game.ID,
		&game.WeekID,
		&game.HomeTeam,
		&game.AwayTeam,
		&game.HomeName,
		&game.AwayName,
		&homeLogo,
		&awayLogo,
		&homeColor,
		&homeAltColor,
		&awayColor,
		&awayAltColor,
		&kickoff,
		&status,
		&homeScore,
		&awayScore,
	); err != nil {
		return Game{}, err
	}
	kickoffTime, err := scanTimestamp(kickoff)
	if err != nil {
		return Game{}, err
	}
	game.HomeLogo = nullableStringPtr(homeLogo)
	game.AwayLogo = nullableStringPtr(awayLogo)
	game.HomeColor = nullableStringPtr(homeColor)
	game.HomeAltColor = nullableStringPtr(homeAltColor)
	game.AwayColor = nullableStringPtr(awayColor)
	game.AwayAltColor = nullableStringPtr(awayAltColor)
	game.Kickoff = kickoffTime
	game.Status = GameStatus(status)
	game.HomeScore = nullableIntPtr(homeScore)
	game.AwayScore = nullableIntPtr(awayScore)
	return game, nil
}

// GamesForWeek returns one week's games in kickoff order.
func (s *Store) GamesForWeek(ctx context.Context, weekID int64) ([]Game, error) {
	rows, err := s.readConn().QueryContext(ctx, "SELECT"+gameColumns+`
		FROM games
		WHERE week_id = ?
		ORDER BY kickoff_utc, id`, weekID)
	if err != nil {
		return nil, fmt.Errorf("list games for week %d: %w", weekID, err)
	}
	defer func() { _ = rows.Close() }()

	games, err := scanGames(rows)
	if err != nil {
		return nil, fmt.Errorf("list games for week %d: %w", weekID, err)
	}
	return games, nil
}

// GamesForWeeks returns the games for any of the given week IDs in kickoff order.
func (s *Store) GamesForWeeks(ctx context.Context, weekIDs []int64) ([]Game, error) {
	unique := make([]int64, 0, len(weekIDs))
	seen := make(map[int64]struct{}, len(weekIDs))
	for _, id := range weekIDs {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return nil, nil
	}

	placeholders := strings.Repeat("?,", len(unique))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]any, len(unique))
	for i, id := range unique {
		args[i] = id
	}

	rows, err := s.readConn().QueryContext(ctx, "SELECT"+gameColumns+`
		FROM games
		WHERE week_id IN (`+placeholders+`)
		ORDER BY kickoff_utc, id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list games for weeks: %w", err)
	}
	defer func() { _ = rows.Close() }()

	games, err := scanGames(rows)
	if err != nil {
		return nil, fmt.Errorf("list games for weeks: %w", err)
	}
	return games, nil
}

func scanGames(rows *sql.Rows) ([]Game, error) {
	games := make([]Game, 0)
	for rows.Next() {
		game, err := scanGame(rows)
		if err != nil {
			return nil, err
		}
		games = append(games, game)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return games, nil
}

// SetGameWeather stores a game's kickoff-window forecast and reports whether
// any value changed. It leaves updated_at alone when every value matches, so a
// repeated forecast is not a board change. A missing game wraps
// ErrGameNotFound.
func (s *Store) SetGameWeather(
	ctx context.Context,
	gameID string,
	tempF, windMPH, windGustMPH, precipIN float64,
	updatedAt time.Time,
) (bool, error) {
	result, err := s.conn().ExecContext(ctx, `
		UPDATE games SET
			temp_f = ?,
			wind_mph = ?,
			wind_gust_mph = ?,
			precip_in = ?,
			updated_at = ?
		WHERE id = ?
			AND (
				temp_f IS NOT ?
				OR wind_mph IS NOT ?
				OR wind_gust_mph IS NOT ?
				OR precip_in IS NOT ?
			)`,
		tempF,
		windMPH,
		windGustMPH,
		precipIN,
		formatTimestamp(updatedAt),
		gameID,
		tempF,
		windMPH,
		windGustMPH,
		precipIN,
	)
	if err != nil {
		return false, fmt.Errorf("set game %s weather: %w", gameID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("set game %s weather: %w", gameID, err)
	}
	if affected > 0 {
		s.bumpSignalsVersion()
		return true, nil
	}
	if _, err := s.GameKickoff(ctx, gameID); err != nil {
		return false, err
	}
	return false, nil
}

// SetGameOddsEvent records which Odds API event matches a game and reports
// whether the match changed. A missing game wraps ErrGameNotFound.
func (s *Store) SetGameOddsEvent(ctx context.Context, gameID, eventID string) (bool, error) {
	result, err := s.conn().ExecContext(ctx, `
		UPDATE games
		SET odds_event_id = ?
		WHERE id = ? AND odds_event_id IS NOT ?`,
		eventID, gameID, eventID)
	if err != nil {
		return false, fmt.Errorf("set game %s odds event %s: %w", gameID, eventID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("set game %s odds event %s: %w", gameID, eventID, err)
	}
	if affected > 0 {
		return true, nil
	}
	if _, err := s.GameKickoff(ctx, gameID); err != nil {
		return false, err
	}
	return false, nil
}

// SetGameInjuries stores a game's raw ESPN injuries JSON array and reports
// whether the value changed. A missing game wraps ErrGameNotFound.
func (s *Store) SetGameInjuries(ctx context.Context, gameID, injuriesJSON string) (bool, error) {
	result, err := s.conn().ExecContext(ctx, `
		UPDATE games
		SET injuries_json = ?
		WHERE id = ? AND injuries_json IS NOT ?`,
		injuriesJSON, gameID, injuriesJSON)
	if err != nil {
		return false, fmt.Errorf("set game %s injuries: %w", gameID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("set game %s injuries: %w", gameID, err)
	}
	if affected > 0 {
		s.bumpSignalsVersion()
		return true, nil
	}
	if _, err := s.GameKickoff(ctx, gameID); err != nil {
		return false, err
	}
	return false, nil
}

// SetGameSummary stores a game's raw ESPN injuries JSON and optional live box
// score JSON, reporting whether either column changed. When boxscoreJSON is
// nil, any existing boxscore_json is preserved. A missing game wraps
// ErrGameNotFound.
func (s *Store) SetGameSummary(
	ctx context.Context,
	gameID, injuriesJSON string,
	boxscoreJSON *string,
) (bool, error) {
	result, err := s.conn().ExecContext(ctx, `
		UPDATE games SET
			injuries_json = ?,
			boxscore_json = COALESCE(?, boxscore_json)
		WHERE id = ?
			AND (
				injuries_json IS NOT ?
				OR (? IS NOT NULL AND boxscore_json IS NOT ?)
			)`,
		injuriesJSON,
		nullableString(boxscoreJSON),
		gameID,
		injuriesJSON,
		nullableString(boxscoreJSON),
		nullableString(boxscoreJSON),
	)
	if err != nil {
		return false, fmt.Errorf("set game %s summary: %w", gameID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("set game %s summary: %w", gameID, err)
	}
	if affected > 0 {
		s.bumpSignalsVersion()
		return true, nil
	}
	if _, err := s.GameKickoff(ctx, gameID); err != nil {
		return false, err
	}
	return false, nil
}

// PruneSettledWeeks snapshots compact primary closing lines into
// historical_lines, deletes stored prices and odds_history snapshots, clears
// injury blocks, and removes abandoned DRAFT slips for prior weeks whose games
// are all FINAL, reporting whether any row changed. The current week never
// qualifies, and box scores stay for the Record Book.
func (s *Store) PruneSettledWeeks(ctx context.Context, currentWeekID int64) (bool, error) {
	if currentWeekID == 0 {
		return false, nil
	}

	changed := false
	err := s.TxNamed(ctx, "prune_settled_weeks", func(tx *Store) error {
		const settledWeeks = `
			SELECT week_id
			FROM games
			WHERE week_id < ?
			GROUP BY week_id
			HAVING COUNT(*) > 0
				AND SUM(CASE WHEN status = ? THEN 1 ELSE 0 END) = COUNT(*)`

		if _, err := snapshotSettledHistoricalLines(
			ctx, tx, settledWeeks, currentWeekID, GameFinal,
		); err != nil {
			return fmt.Errorf("prune settled odds: %w", err)
		}

		result, err := tx.conn().ExecContext(ctx, `
			DELETE FROM odds
			WHERE game_id IN (
				SELECT id FROM games WHERE week_id IN (`+settledWeeks+`)
			)`, currentWeekID, GameFinal)
		if err != nil {
			return fmt.Errorf("prune settled odds: %w", err)
		}
		deleted, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("prune settled odds: %w", err)
		}

		result, err = tx.conn().ExecContext(ctx, `
			DELETE FROM odds_history
			WHERE game_id IN (
				SELECT id FROM games WHERE week_id IN (`+settledWeeks+`)
			)`, currentWeekID, GameFinal)
		if err != nil {
			return fmt.Errorf("prune settled odds history: %w", err)
		}
		historyDeleted, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("prune settled odds history: %w", err)
		}

		result, err = tx.conn().ExecContext(ctx, `
			UPDATE games SET injuries_json = NULL
			WHERE injuries_json IS NOT NULL
				AND week_id IN (`+settledWeeks+`)`, currentWeekID, GameFinal)
		if err != nil {
			return fmt.Errorf("clear settled injuries: %w", err)
		}
		cleared, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("clear settled injuries: %w", err)
		}

		result, err = tx.conn().ExecContext(ctx, `
			DELETE FROM slips
			WHERE status = ?
				AND week_id IN (`+settledWeeks+`)`, SlipDraft, currentWeekID, GameFinal)
		if err != nil {
			return fmt.Errorf("prune settled drafts: %w", err)
		}
		draftsDeleted, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("prune settled drafts: %w", err)
		}

		changed = deleted > 0 || historyDeleted > 0 || cleared > 0 || draftsDeleted > 0
		if deleted > 0 && tx.txOddsInv != nil {
			tx.markOddsAllDirty()
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return changed, nil
}

// LiveGameIDsWithSlipLegs returns the IDs of LIVE games in weekID that are
// referenced by at least one non-draft slip leg.
func (s *Store) LiveGameIDsWithSlipLegs(ctx context.Context, weekID int64) (map[string]bool, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT DISTINCT g.id
		FROM games g
		JOIN legs l ON l.game_id = g.id
		JOIN slips s ON s.id = l.slip_id
		WHERE g.week_id = ? AND g.status = ? AND s.status != ?`,
		weekID, GameLive, SlipDraft)
	if err != nil {
		return nil, fmt.Errorf("live games with slip legs for week %d: %w", weekID, err)
	}
	defer func() { _ = rows.Close() }()

	ids := make(map[string]bool)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("live games with slip legs for week %d: %w", weekID, err)
		}
		ids[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("live games with slip legs for week %d: %w", weekID, err)
	}
	return ids, nil
}

// TeamLogos returns the most recent non-empty logo URL for each team
// abbreviation stored in games.
func (s *Store) TeamLogos(ctx context.Context) (map[string]string, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT team, logo FROM (
			SELECT home_team AS team, home_logo AS logo, kickoff_utc
			FROM games
			WHERE home_team != '' AND home_logo IS NOT NULL AND home_logo != ''
			UNION ALL
			SELECT away_team AS team, away_logo AS logo, kickoff_utc
			FROM games
			WHERE away_team != '' AND away_logo IS NOT NULL AND away_logo != ''
		)
		ORDER BY kickoff_utc DESC`)
	if err != nil {
		return nil, fmt.Errorf("team logos: %w", err)
	}
	defer func() { _ = rows.Close() }()

	logos := make(map[string]string)
	for rows.Next() {
		var team, logo string
		if err := rows.Scan(&team, &logo); err != nil {
			return nil, fmt.Errorf("team logos: %w", err)
		}
		if _, ok := logos[team]; !ok {
			logos[team] = logo
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("team logos: %w", err)
	}
	return logos, nil
}

// TeamColors returns the most recent non-empty primary color for each team
// abbreviation stored in games.
func (s *Store) TeamColors(ctx context.Context) (map[string]string, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT team, color FROM (
			SELECT home_team AS team, home_color AS color, kickoff_utc
			FROM games
			WHERE home_team != '' AND home_color IS NOT NULL AND home_color != ''
			UNION ALL
			SELECT away_team AS team, away_color AS color, kickoff_utc
			FROM games
			WHERE away_team != '' AND away_color IS NOT NULL AND away_color != ''
		)
		ORDER BY kickoff_utc DESC`)
	if err != nil {
		return nil, fmt.Errorf("team colors: %w", err)
	}
	defer func() { _ = rows.Close() }()

	colors := make(map[string]string)
	for rows.Next() {
		var team, color string
		if err := rows.Scan(&team, &color); err != nil {
			return nil, fmt.Errorf("team colors: %w", err)
		}
		if _, ok := colors[team]; !ok {
			colors[team] = color
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("team colors: %w", err)
	}
	return colors, nil
}

// scanGame reads the columns every game query selects, in order.
func scanGame(row rowScanner) (Game, error) {
	var (
		game         Game
		oddsEventID  sql.NullString
		homeLogo     sql.NullString
		awayLogo     sql.NullString
		homeColor    sql.NullString
		homeAltColor sql.NullString
		awayColor    sql.NullString
		awayAltColor sql.NullString
		kickoff      string
		status       string
		venueID      sql.NullString
		venueName    sql.NullString
		tempF        sql.NullFloat64
		windMPH      sql.NullFloat64
		windGustMPH  sql.NullFloat64
		precipIN     sql.NullFloat64
		homeScore    sql.NullInt64
		awayScore    sql.NullInt64
		period       sql.NullInt64
		clock        sql.NullString
		situation    sql.NullString
		homeTimeouts sql.NullInt64
		awayTimeouts sql.NullInt64
		injuries     sql.NullString
		boxscore     sql.NullString
		updatedAt    string
	)
	if err := row.Scan(
		&game.ID,
		&game.WeekID,
		&oddsEventID,
		&game.HomeTeam,
		&game.AwayTeam,
		&game.HomeName,
		&game.AwayName,
		&game.HomeESPNID,
		&game.AwayESPNID,
		&homeLogo,
		&awayLogo,
		&homeColor,
		&homeAltColor,
		&awayColor,
		&awayAltColor,
		&kickoff,
		&status,
		&venueID,
		&venueName,
		&game.Indoor,
		&tempF,
		&windMPH,
		&windGustMPH,
		&precipIN,
		&homeScore,
		&awayScore,
		&period,
		&clock,
		&situation,
		&homeTimeouts,
		&awayTimeouts,
		&injuries,
		&boxscore,
		&updatedAt,
	); err != nil {
		return Game{}, err
	}

	kickoffTime, err := scanTimestamp(kickoff)
	if err != nil {
		return Game{}, err
	}
	updateTime, err := scanTimestamp(updatedAt)
	if err != nil {
		return Game{}, err
	}

	game.OddsEventID = nullableStringPtr(oddsEventID)
	game.HomeLogo = nullableStringPtr(homeLogo)
	game.AwayLogo = nullableStringPtr(awayLogo)
	game.HomeColor = nullableStringPtr(homeColor)
	game.HomeAltColor = nullableStringPtr(homeAltColor)
	game.AwayColor = nullableStringPtr(awayColor)
	game.AwayAltColor = nullableStringPtr(awayAltColor)
	game.Kickoff = kickoffTime
	game.Status = GameStatus(status)
	game.VenueID = nullableStringPtr(venueID)
	game.VenueName = nullableStringPtr(venueName)
	game.TempF = nullableFloatPtr(tempF)
	game.WindMPH = nullableFloatPtr(windMPH)
	game.WindGustMPH = nullableFloatPtr(windGustMPH)
	game.PrecipIN = nullableFloatPtr(precipIN)
	game.HomeScore = nullableIntPtr(homeScore)
	game.AwayScore = nullableIntPtr(awayScore)
	game.Period = nullableIntPtr(period)
	game.Clock = nullableStringPtr(clock)
	game.Situation = nullableStringPtr(situation)
	game.HomeTimeouts = nullableIntPtr(homeTimeouts)
	game.AwayTimeouts = nullableIntPtr(awayTimeouts)
	game.InjuriesJSON = nullableStringPtr(injuries)
	game.BoxScoreJSON = nullableStringPtr(boxscore)
	game.UpdatedAt = updateTime
	return game, nil
}

// formatTimestamp writes one of the RFC 3339 UTC strings the schema stores.
func formatTimestamp(value time.Time) string {
	return value.UTC().Format(time.RFC3339)
}

// nullableInt turns a pointer into the value or NULL for a query argument.
func nullableInt(value *int) any {
	if value == nil {
		return nil
	}
	return *value
}

// nullableIntPtr turns a scanned NULL-able integer back into a pointer.
func nullableIntPtr(value sql.NullInt64) *int {
	if !value.Valid {
		return nil
	}
	converted := int(value.Int64)
	return &converted
}

// nullableFloatPtr turns a scanned NULL-able float back into a pointer.
func nullableFloatPtr(value sql.NullFloat64) *float64 {
	if !value.Valid {
		return nil
	}
	return &value.Float64
}
