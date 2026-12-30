package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// oddsHistoryColumns is the column list every odds_history query scans, in
// scanOddsHistory order.
const oddsHistoryColumns = `
	id, game_id, book, market_type, team, player_name, side, line_key, line,
	price, recorded_at`

// OddsHistoryPoint is one deduplicated pre-kickoff snapshot of a primary
// odds row. LineKey is stored alongside Line so the exact selection key
// survives even when the line moves.
type OddsHistoryPoint struct {
	ID         int64
	GameID     string
	Book       string
	MarketType string
	Team       string
	PlayerName string
	Side       string
	LineKey    string
	Line       *float64
	Price      int
	RecordedAt time.Time
}

// PreKickoffGame is the game state needed to decide whether an incoming odds
// row belongs in odds_history.
type PreKickoffGame struct {
	Status  GameStatus
	Kickoff time.Time
}

// recordOddsHistory writes pre-kickoff primary odds snapshots for rows in one
// upsert batch. A quote is stored when its selection has no earlier snapshot
// or its line or price differs from the newest stored snapshot for that
// selection.
func recordOddsHistory(ctx context.Context, tx *Store, rows []Odds) error {
	var gameIDs []string
	seenGames := make(map[string]struct{})
	for _, row := range rows {
		if row.IsAlt || row.GameID == "" {
			continue
		}
		if _, ok := seenGames[row.GameID]; ok {
			continue
		}
		seenGames[row.GameID] = struct{}{}
		gameIDs = append(gameIDs, row.GameID)
	}
	if len(gameIDs) == 0 {
		return nil
	}

	games, err := preKickoffGames(ctx, tx, gameIDs)
	if err != nil {
		return err
	}

	lookup, err := tx.conn().PrepareContext(ctx, `
		SELECT line, price
		FROM odds_history
		WHERE game_id = ? AND book = ? AND market_type = ? AND team = ?
			AND player_name = ? AND side = ?
		ORDER BY id DESC
		LIMIT 1`)
	if err != nil {
		return fmt.Errorf("prepare odds history lookup: %w", err)
	}
	defer func() { _ = lookup.Close() }()

	insert, err := tx.conn().PrepareContext(ctx, `
		INSERT INTO odds_history (
			game_id, book, market_type, team, player_name, side, line_key,
			line, price, recorded_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare odds history insert: %w", err)
	}
	defer func() { _ = insert.Close() }()

	for _, row := range rows {
		if row.IsAlt || row.Price == 0 {
			continue
		}
		game, ok := games[row.GameID]
		if !ok || game.Status != GameScheduled {
			continue
		}
		if row.FetchedAt.IsZero() || !row.FetchedAt.Before(game.Kickoff) {
			continue
		}

		lineKey := FormatLineKey(row.Line)
		var (
			prevLine  sql.NullFloat64
			prevPrice int
		)
		err := lookup.QueryRowContext(ctx,
			row.GameID, row.Book, row.MarketType, row.Team, row.PlayerName, row.Side,
		).Scan(&prevLine, &prevPrice)
		switch {
		case err == nil:
			if SameLine(nullableFloatPtr(prevLine), row.Line) && prevPrice == row.Price {
				continue
			}
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf(
				"lookup odds history %s %s %s %s %s %s: %w",
				row.GameID, row.Book, row.MarketType, row.Team, row.PlayerName, row.Side, err,
			)
		}

		if _, err := insert.ExecContext(ctx,
			row.GameID,
			row.Book,
			row.MarketType,
			row.Team,
			row.PlayerName,
			row.Side,
			lineKey,
			nullableFloat(row.Line),
			row.Price,
			formatTimestamp(row.FetchedAt),
		); err != nil {
			return fmt.Errorf(
				"record odds history %s %s %s %s %s %s: %w",
				row.GameID, row.Book, row.MarketType, row.Team, row.PlayerName, row.Side, err,
			)
		}
	}
	return nil
}

func preKickoffGames(
	ctx context.Context,
	tx *Store,
	gameIDs []string,
) (map[string]PreKickoffGame, error) {
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(gameIDs)), ",")
	args := make([]any, len(gameIDs))
	for i, id := range gameIDs {
		args[i] = id
	}
	rows, err := tx.conn().QueryContext(ctx,
		`SELECT id, status, kickoff_utc FROM games WHERE id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("load games for odds history: %w", err)
	}
	defer func() { _ = rows.Close() }()

	games := make(map[string]PreKickoffGame, len(gameIDs))
	for rows.Next() {
		var (
			id         string
			status     string
			kickoffRaw string
		)
		if err := rows.Scan(&id, &status, &kickoffRaw); err != nil {
			return nil, fmt.Errorf("scan game for odds history: %w", err)
		}
		kickoff, err := scanTimestamp(kickoffRaw)
		if err != nil {
			return nil, fmt.Errorf("parse game kickoff for odds history: %w", err)
		}
		games[id] = PreKickoffGame{Status: GameStatus(status), Kickoff: kickoff}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate games for odds history: %w", err)
	}
	return games, nil
}

// OddsHistoryForGame returns every stored odds_history snapshot for gameID in
// chronological order by row ID.
func (s *Store) OddsHistoryForGame(ctx context.Context, gameID string) ([]OddsHistoryPoint, error) {
	rows, err := s.readConn().QueryContext(ctx, "SELECT"+oddsHistoryColumns+`
		FROM odds_history
		WHERE game_id = ?
		ORDER BY id`, gameID)
	if err != nil {
		return nil, fmt.Errorf("list odds history for game %s: %w", gameID, err)
	}
	defer func() { _ = rows.Close() }()

	var points []OddsHistoryPoint
	for rows.Next() {
		point, err := scanOddsHistory(rows)
		if err != nil {
			return nil, fmt.Errorf("list odds history for game %s: %w", gameID, err)
		}
		points = append(points, point)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate odds history for game %s: %w", gameID, err)
	}
	return points, nil
}

// FirstSeenOddsForWeek returns the earliest pre-kickoff snapshot for each
// game, book, market, team, player, and side belonging to weekID, ordered by
// game, book, market, team, player, and side. Each Odds row carries the
// opening line and price, with FetchedAt set to the snapshot time.
func (s *Store) FirstSeenOddsForWeek(ctx context.Context, weekID int64) ([]Odds, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT h.game_id, h.book, h.market_type, h.team, h.player_name, h.side,
			h.line, h.price, h.recorded_at
		FROM odds_history h
		JOIN (
			SELECT game_id, book, market_type, team, player_name, side, MIN(id) AS first_id
			FROM odds_history
			WHERE game_id IN (SELECT id FROM games WHERE week_id = ?)
			GROUP BY game_id, book, market_type, team, player_name, side
		) first ON h.id = first.first_id
		ORDER BY h.game_id, h.book, h.market_type, h.team, h.player_name, h.side`, weekID)
	if err != nil {
		return nil, fmt.Errorf("list first-seen odds for week %d: %w", weekID, err)
	}
	defer func() { _ = rows.Close() }()

	odds := make([]Odds, 0)
	for rows.Next() {
		var (
			row        Odds
			line       sql.NullFloat64
			recordedAt string
		)
		if err := rows.Scan(
			&row.GameID,
			&row.Book,
			&row.MarketType,
			&row.Team,
			&row.PlayerName,
			&row.Side,
			&line,
			&row.Price,
			&recordedAt,
		); err != nil {
			return nil, fmt.Errorf("list first-seen odds for week %d: %w", weekID, err)
		}
		parsed, err := scanTimestamp(recordedAt)
		if err != nil {
			return nil, fmt.Errorf("list first-seen odds for week %d: %w", weekID, err)
		}
		row.Line = nullableFloatPtr(line)
		row.FetchedAt = parsed
		odds = append(odds, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate first-seen odds for week %d: %w", weekID, err)
	}
	return odds, nil
}

func scanOddsHistory(row rowScanner) (OddsHistoryPoint, error) {
	var (
		point      OddsHistoryPoint
		line       sql.NullFloat64
		recordedAt string
	)
	if err := row.Scan(
		&point.ID,
		&point.GameID,
		&point.Book,
		&point.MarketType,
		&point.Team,
		&point.PlayerName,
		&point.Side,
		&point.LineKey,
		&line,
		&point.Price,
		&recordedAt,
	); err != nil {
		return OddsHistoryPoint{}, err
	}
	parsed, err := scanTimestamp(recordedAt)
	if err != nil {
		return OddsHistoryPoint{}, err
	}
	point.Line = nullableFloatPtr(line)
	point.RecordedAt = parsed
	return point, nil
}
