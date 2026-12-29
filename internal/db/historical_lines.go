package db

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"
)

// HistoricalLine is one compact primary closing line preserved for a settled
// game. Line is the consensus fallback: the DK/FD average when both books are
// present, otherwise the median across books. DKLine and FDLine hold those
// books' own closing lines when available.
type HistoricalLine struct {
	GameID     string
	MarketType string
	Team       string
	PlayerID   string
	PlayerName string
	Line       float64
	DKLine     *float64
	FDLine     *float64
	CapturedAt time.Time
}

// PreferredLine returns the row's closing line for a person's home book when
// stored, otherwise the consensus fallback.
func (h HistoricalLine) PreferredLine(homeBook string) float64 {
	switch NormalizeBook(homeBook) {
	case "draftkings":
		if h.DKLine != nil {
			return *h.DKLine
		}
	case "fanduel":
		if h.FDLine != nil {
			return *h.FDLine
		}
	}
	return h.Line
}

const historicalLineColumns = `
	game_id, market_type, team, player_id, player_name, line, dk_line, fd_line, captured_at`

// HistoricalLinesForGamesMarket returns stored closing lines for the given
// game IDs, filtered to market when non-empty, ordered by game, market, team,
// and player.
func (s *Store) HistoricalLinesForGamesMarket(
	ctx context.Context,
	gameIDs []string,
	market string,
) ([]HistoricalLine, error) {
	unique := make([]string, 0, len(gameIDs))
	seen := make(map[string]struct{}, len(gameIDs))
	for _, id := range gameIDs {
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
		return nil, nil
	}

	placeholders := strings.Repeat("?,", len(unique))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]any, 0, len(unique)+1)
	for _, id := range unique {
		args = append(args, id)
	}

	query := "SELECT" + historicalLineColumns + `
		FROM historical_lines
		WHERE game_id IN (` + placeholders + `)`
	if market = strings.TrimSpace(market); market != "" {
		query += " AND market_type = ?"
		args = append(args, market)
	}
	query += " ORDER BY game_id, market_type, team, player_name"

	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list historical lines for games: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var lines []HistoricalLine
	for rows.Next() {
		line, err := scanHistoricalLine(rows)
		if err != nil {
			return nil, fmt.Errorf("list historical lines for games: %w", err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list historical lines for games: %w", err)
	}
	return lines, nil
}

// HasHistoricalLines reports whether any historical closing line is stored.
func (s *Store) HasHistoricalLines(ctx context.Context) (bool, error) {
	var exists int
	if err := s.readConn().QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM historical_lines)`).Scan(&exists); err != nil {
		return false, fmt.Errorf("check historical lines: %w", err)
	}
	return exists != 0, nil
}

// HistoricalLineGameIDs returns the game IDs that already have at least one
// stored historical closing line.
func (s *Store) HistoricalLineGameIDs(ctx context.Context) (map[string]struct{}, error) {
	rows, err := s.readConn().QueryContext(ctx, `SELECT DISTINCT game_id FROM historical_lines`)
	if err != nil {
		return nil, fmt.Errorf("list historical line games: %w", err)
	}
	defer func() { _ = rows.Close() }()

	ids := make(map[string]struct{})
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("list historical line games: %w", err)
		}
		ids[id] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list historical line games: %w", err)
	}
	return ids, nil
}

// SettledGamesBeforeWeek returns every game in prior weeks whose games are all
// FINAL, in kickoff order. It feeds the historical-line archive backfill.
func (s *Store) SettledGamesBeforeWeek(ctx context.Context, currentWeekID int64) ([]Game, error) {
	rows, err := s.readConn().QueryContext(ctx, `
		SELECT id, week_id, odds_event_id, home_team, away_team, home_name, away_name, kickoff_utc
		FROM games
		WHERE week_id IN (
			SELECT week_id
			FROM games
			WHERE week_id < ?
			GROUP BY week_id
			HAVING COUNT(*) > 0
				AND SUM(CASE WHEN status = ? THEN 1 ELSE 0 END) = COUNT(*)
		)
		ORDER BY kickoff_utc, id`, currentWeekID, GameFinal)
	if err != nil {
		return nil, fmt.Errorf("list settled games: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var games []Game
	for rows.Next() {
		var (
			game       Game
			oddsEvent  sql.NullString
			kickoffRaw string
		)
		if err := rows.Scan(
			&game.ID,
			&game.WeekID,
			&oddsEvent,
			&game.HomeTeam,
			&game.AwayTeam,
			&game.HomeName,
			&game.AwayName,
			&kickoffRaw,
		); err != nil {
			return nil, fmt.Errorf("list settled games: %w", err)
		}
		kickoff, err := scanTimestamp(kickoffRaw)
		if err != nil {
			return nil, fmt.Errorf("list settled games: %w", err)
		}
		game.OddsEventID = nullableStringPtr(oddsEvent)
		game.Kickoff = kickoff
		games = append(games, game)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list settled games: %w", err)
	}
	return games, nil
}

// UpsertHistoricalLines writes historical closing lines in one transaction,
// resolving player IDs from stored roster and player-match rows when unset.
func (s *Store) UpsertHistoricalLines(ctx context.Context, lines []HistoricalLine) (int, error) {
	if len(lines) == 0 {
		return 0, nil
	}
	written := 0
	err := s.TxNamed(ctx, "upsert_historical_lines", func(tx *Store) error {
		prepared, err := prepareHistoricalLines(ctx, tx, lines)
		if err != nil {
			return err
		}
		written, err = writeHistoricalLines(ctx, tx, prepared)
		return err
	})
	if err != nil {
		return 0, err
	}
	return written, nil
}

func scanHistoricalLine(row rowScanner) (HistoricalLine, error) {
	var (
		line       HistoricalLine
		dkLine     sql.NullFloat64
		fdLine     sql.NullFloat64
		capturedAt string
	)
	if err := row.Scan(
		&line.GameID,
		&line.MarketType,
		&line.Team,
		&line.PlayerID,
		&line.PlayerName,
		&line.Line,
		&dkLine,
		&fdLine,
		&capturedAt,
	); err != nil {
		return HistoricalLine{}, err
	}
	parsed, err := scanTimestamp(capturedAt)
	if err != nil {
		return HistoricalLine{}, err
	}
	line.DKLine = nullableFloatPtr(dkLine)
	line.FDLine = nullableFloatPtr(fdLine)
	line.CapturedAt = parsed
	return line, nil
}

// historicalQuoteRow is one primary odds quote considered for snapshotting.
type historicalQuoteRow struct {
	GameID     string
	Book       string
	MarketType string
	Team       string
	PlayerName string
	Side       string
	Line       float64
	FetchedAt  time.Time
}

type historicalQuoteKey struct {
	gameID     string
	marketType string
	team       string
	playerName string
	book       string
	side       string
}

type historicalGroupKey struct {
	gameID     string
	marketType string
	team       string
	playerName string
}

type historicalGroup struct {
	dk         *float64
	fd         *float64
	books      map[string]float64
	capturedAt time.Time
}

// buildHistoricalLines folds raw primary quotes into one closing row per
// (game, market, team, player). For each book and side it keeps the newest
// fetched quote, then records that book's line alongside DK, FD, and consensus.
func buildHistoricalLines(quotes []historicalQuoteRow) []HistoricalLine {
	if len(quotes) == 0 {
		return nil
	}

	latest := make(map[historicalQuoteKey]historicalQuoteRow, len(quotes))
	for _, quote := range quotes {
		quote.Book = NormalizeBook(quote.Book)
		key := historicalQuoteKey{
			gameID:     quote.GameID,
			marketType: quote.MarketType,
			team:       quote.Team,
			playerName: quote.PlayerName,
			book:       quote.Book,
			side:       quote.Side,
		}
		existing, ok := latest[key]
		if !ok || quote.FetchedAt.After(existing.FetchedAt) {
			latest[key] = quote
		}
	}

	keys := make([]historicalQuoteKey, 0, len(latest))
	for key := range latest {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.gameID != b.gameID {
			return a.gameID < b.gameID
		}
		if a.marketType != b.marketType {
			return a.marketType < b.marketType
		}
		if a.team != b.team {
			return a.team < b.team
		}
		if a.playerName != b.playerName {
			return a.playerName < b.playerName
		}
		if a.book != b.book {
			return a.book < b.book
		}
		return a.side < b.side
	})

	groups := make(map[historicalGroupKey]*historicalGroup)
	var order []historicalGroupKey
	for _, key := range keys {
		quote := latest[key]
		groupKey := historicalGroupKey{
			gameID:     key.gameID,
			marketType: key.marketType,
			team:       key.team,
			playerName: key.playerName,
		}
		group, ok := groups[groupKey]
		if !ok {
			group = &historicalGroup{books: make(map[string]float64)}
			groups[groupKey] = group
			order = append(order, groupKey)
		}
		if quote.FetchedAt.After(group.capturedAt) {
			group.capturedAt = quote.FetchedAt
		}
		if _, seen := group.books[quote.Book]; !seen {
			group.books[quote.Book] = quote.Line
		}
		switch quote.Book {
		case "draftkings":
			if group.dk == nil {
				v := quote.Line
				group.dk = &v
			}
		case "fanduel":
			if group.fd == nil {
				v := quote.Line
				group.fd = &v
			}
		}
	}

	lines := make([]HistoricalLine, 0, len(order))
	for _, key := range order {
		group := groups[key]
		lines = append(lines, HistoricalLine{
			GameID:     key.gameID,
			MarketType: key.marketType,
			Team:       key.team,
			PlayerName: key.playerName,
			Line:       consensusHistoricalLine(group),
			DKLine:     group.dk,
			FDLine:     group.fd,
			CapturedAt: group.capturedAt,
		})
	}
	return lines
}

func consensusHistoricalLine(group *historicalGroup) float64 {
	if group.dk != nil && group.fd != nil {
		return (*group.dk + *group.fd) / 2
	}
	values := make([]float64, 0, len(group.books))
	for _, value := range group.books {
		values = append(values, value)
	}
	if len(values) == 0 {
		return 0
	}
	sort.Float64s(values)
	mid := len(values) / 2
	if len(values)%2 == 1 {
		return values[mid]
	}
	return (values[mid-1] + values[mid]) / 2
}

// snapshotSettledHistoricalLines snapshots primary closing lines for the
// settled-week subquery before PruneSettledWeeks deletes raw odds rows.
func snapshotSettledHistoricalLines(
	ctx context.Context,
	tx *Store,
	settledWeeksSQL string,
	args ...any,
) (int, error) {
	rows, err := tx.conn().QueryContext(ctx, `
		SELECT game_id, book, market_type, team, player_name, side, line, fetched_at
		FROM odds
		WHERE game_id IN (SELECT id FROM games WHERE week_id IN (`+settledWeeksSQL+`))
			AND is_alt = 0
			AND line IS NOT NULL`, args...)
	if err != nil {
		return 0, fmt.Errorf("snapshot historical lines: %w", err)
	}
	var quotes []historicalQuoteRow
	for rows.Next() {
		var (
			quote     historicalQuoteRow
			fetchedAt string
		)
		if err := rows.Scan(
			&quote.GameID,
			&quote.Book,
			&quote.MarketType,
			&quote.Team,
			&quote.PlayerName,
			&quote.Side,
			&quote.Line,
			&fetchedAt,
		); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("snapshot historical lines: %w", err)
		}
		parsed, err := scanTimestamp(fetchedAt)
		if err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("snapshot historical lines: %w", err)
		}
		quote.FetchedAt = parsed
		quotes = append(quotes, quote)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, fmt.Errorf("snapshot historical lines: %w", err)
	}
	if err := rows.Close(); err != nil {
		return 0, fmt.Errorf("snapshot historical lines: %w", err)
	}

	lines, err := prepareHistoricalLines(ctx, tx, buildHistoricalLines(quotes))
	if err != nil {
		return 0, err
	}
	return writeHistoricalLines(ctx, tx, lines)
}

func prepareHistoricalLines(
	ctx context.Context,
	tx *Store,
	lines []HistoricalLine,
) ([]HistoricalLine, error) {
	if len(lines) == 0 {
		return lines, nil
	}
	lookup, err := loadHistoricalPlayerLookup(ctx, tx)
	if err != nil {
		return nil, err
	}
	for i := range lines {
		if lines[i].PlayerName == "" || lines[i].PlayerID != "" {
			continue
		}
		lines[i].PlayerID = lookup.id(lines[i].Team, lines[i].PlayerName)
	}
	return lines, nil
}

func writeHistoricalLines(ctx context.Context, tx *Store, lines []HistoricalLine) (int, error) {
	if len(lines) == 0 {
		return 0, nil
	}
	stmt, err := tx.conn().PrepareContext(ctx, `
		INSERT INTO historical_lines (
			game_id, market_type, team, player_id, player_name,
			line, dk_line, fd_line, captured_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (game_id, market_type, team, player_name) DO UPDATE SET
			player_id = excluded.player_id,
			line = excluded.line,
			dk_line = excluded.dk_line,
			fd_line = excluded.fd_line,
			captured_at = excluded.captured_at`)
	if err != nil {
		return 0, fmt.Errorf("write historical lines: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	for _, line := range lines {
		if _, err := stmt.ExecContext(ctx,
			line.GameID,
			line.MarketType,
			line.Team,
			line.PlayerID,
			line.PlayerName,
			line.Line,
			nullableFloat(line.DKLine),
			nullableFloat(line.FDLine),
			formatTimestamp(line.CapturedAt),
		); err != nil {
			return 0, fmt.Errorf("write historical line %s %s: %w",
				line.GameID, line.MarketType, err)
		}
	}
	return len(lines), nil
}

type historicalPlayerLookup struct {
	byTeam map[string]string
	byName map[string]string
}

func loadHistoricalPlayerLookup(ctx context.Context, tx *Store) (*historicalPlayerLookup, error) {
	lookup := &historicalPlayerLookup{
		byTeam: make(map[string]string),
		byName: make(map[string]string),
	}
	ambiguous := make(map[string]bool)
	add := func(team, rawName, athleteID string) {
		if athleteID == "" {
			return
		}
		norm := NormalizePlayerName(rawName)
		if norm == "" {
			return
		}
		if team != "" {
			lookup.byTeam[team+"\x00"+norm] = athleteID
		}
		if existing, ok := lookup.byName[norm]; ok && existing != athleteID {
			ambiguous[norm] = true
		}
		lookup.byName[norm] = athleteID
	}

	rows, err := tx.conn().QueryContext(ctx, `
		SELECT norm_name, team, athlete_id FROM roster_players`)
	if err != nil {
		return nil, fmt.Errorf("load historical player lookup: %w", err)
	}
	for rows.Next() {
		var normName, team, athleteID string
		if err := rows.Scan(&normName, &team, &athleteID); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("load historical player lookup: %w", err)
		}
		add(team, normName, athleteID)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("load historical player lookup: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("load historical player lookup: %w", err)
	}

	rows, err = tx.conn().QueryContext(ctx, `
		SELECT odds_name, team, espn_athlete_id FROM player_matches`)
	if err != nil {
		return nil, fmt.Errorf("load historical player lookup: %w", err)
	}
	for rows.Next() {
		var oddsName, team, athleteID string
		if err := rows.Scan(&oddsName, &team, &athleteID); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("load historical player lookup: %w", err)
		}
		add(team, oddsName, athleteID)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("load historical player lookup: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("load historical player lookup: %w", err)
	}

	for norm := range ambiguous {
		delete(lookup.byName, norm)
	}
	return lookup, nil
}

func (l *historicalPlayerLookup) id(team, playerName string) string {
	norm := NormalizePlayerName(playerName)
	if norm == "" {
		return ""
	}
	if team != "" {
		if id, ok := l.byTeam[team+"\x00"+norm]; ok {
			return id
		}
	}
	return l.byName[norm]
}
