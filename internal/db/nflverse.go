package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// NFLversePlayerID maps one player's ESPN athlete ID to nflverse's GSIS and
// PFR identifiers.
type NFLversePlayerID struct {
	ESPNID    string
	GSISID    string
	PFRID     string
	UpdatedAt time.Time
}

// NFLversePlayerAlias maps one normalized nflverse name variant to a player's
// ESPN athlete ID.
type NFLversePlayerAlias struct {
	ESPNID    string
	NormName  string
	UpdatedAt time.Time
}

// NFLverseTeamWeek holds one team's offensive and defensive-allowed efficiency
// and pace for one week of a season.
type NFLverseTeamWeek struct {
	Season            int
	SeasonType        int // 2 = regular, 3 = postseason
	WeekNum           int
	Team              string // ESPN abbreviation
	OffPassEPA        float64
	OffRushEPA        float64
	DefPassEPAAllowed float64
	DefRushEPAAllowed float64
	PlaysPerGame      float64
	PassRate          float64
	SacksSuffered     int
	DefSacks          float64
	DefQBHits         int
	UpdatedAt         time.Time
}

// NFLversePlayerWeek holds one player's weekly snap share, target/air-yards
// usage, matchup context, and box-score production from nflverse.
type NFLversePlayerWeek struct {
	ESPNID        string
	Season        int
	SeasonType    int // 2 = regular, 3 = postseason
	WeekNum       int
	Team          string // ESPN abbreviation
	Opponent      string // ESPN abbreviation
	PlayerName    string
	Position      string
	OffenseSnaps  int
	OffensePct    float64
	TargetShare   float64
	AirYardsShare float64
	WOPR          float64
	PassAtt       int
	PassYds       int
	PassTDs       int
	Carries       int
	RushYds       int
	RushTDs       int
	Targets       int
	Receptions    int
	RecYds        int
	RecTDs        int
	KickerPts     int
	TotalEPA      float64
	RZOpps        int
	ExpPassYds    float64
	ExpRushYds    float64
	ExpRecYds     float64
	ExpReceptions float64
	ExpPassTDs    float64
	ExpRushTDs    float64
	ExpRecTDs     float64
	CarryShare    float64
	CPOE          float64
	DefenseSnaps  int
	DefensePct    float64
	PassAirYards  int
	PassYAC       int
	PassInts      int
	ExpPassInts   float64
	SacksSuffered int
	RecAirYards   int
	RecYAC        int
	Pass20        int
	Rush20        int
	Rec20         int
	Rec40         int

	NGSTimeToThrow      *float64
	NGSAggressiveness   *float64
	NGSIntendedAirYards *float64
	NGSStackedBoxPct    *float64
	NGSRYOEPerAtt       *float64
	NGSRushEfficiency   *float64
	NGSAvgSeparation    *float64
	NGSAvgCushion       *float64
	NGSYACAboveExp      *float64

	UpdatedAt time.Time
}

const nflverseTeamWeekColumns = `
	season, season_type, week_num, team, off_pass_epa, off_rush_epa,
	def_pass_epa_allowed, def_rush_epa_allowed, plays_per_game, pass_rate,
	sacks_suffered, def_sacks, def_qb_hits, updated_at`

const nflversePlayerWeekColumns = `
	espn_id, season, season_type, week_num, team, opponent, player_name,
	position, offense_snaps, offense_pct, target_share, air_yards_share, wopr,
	pass_att, pass_yds, pass_tds, carries, rush_yds, rush_tds, targets,
	receptions, rec_yds, rec_tds, kicker_pts, total_epa, rz_opps,
	exp_pass_yds, exp_rush_yds, exp_rec_yds, exp_receptions,
	exp_pass_tds, exp_rush_tds, exp_rec_tds, carry_share, cpoe,
	defense_snaps, defense_pct, pass_air_yards, pass_yac, pass_ints,
	exp_pass_ints, sacks_suffered, rec_air_yards, rec_yac, pass_20, rush_20,
	rec_20, rec_40, ngs_time_to_throw, ngs_aggressiveness,
	ngs_intended_air_yards, ngs_stacked_box_pct, ngs_ryoe_per_att,
	ngs_rush_efficiency, ngs_avg_separation, ngs_avg_cushion,
	ngs_yac_above_exp, updated_at`

// valueTuples builds a multi-row SQL VALUES placeholder list for rows tuples of
// cols parameters each.
func valueTuples(cols, rows int) string {
	tuple := "(" + strings.Repeat("?, ", cols-1) + "?)"
	return strings.Repeat(tuple+", ", rows-1) + tuple
}

// UpsertNFLversePlayerIDs writes each player crosswalk row and reports whether
// any row changed. Identical rows keep their existing updated_at.
func (s *Store) UpsertNFLversePlayerIDs(ctx context.Context, rows []NFLversePlayerID) (bool, error) {
	if len(rows) == 0 {
		return false, nil
	}
	const (
		cols      = 4
		batchSize = 200
		prefix    = `INSERT INTO nflverse_player_ids (espn_id, gsis_id, pfr_id, updated_at) VALUES `
		suffix    = ` ON CONFLICT (espn_id) DO UPDATE SET
			gsis_id = excluded.gsis_id,
			pfr_id = excluded.pfr_id,
			updated_at = excluded.updated_at
		WHERE nflverse_player_ids.gsis_id IS NOT excluded.gsis_id
			OR nflverse_player_ids.pfr_id IS NOT excluded.pfr_id`
	)

	changed := false
	err := s.TxNamed(ctx, "upsert_nflverse_player_ids", func(tx *Store) error {
		var fullStmt *sql.Stmt
		if len(rows) >= batchSize {
			var err error
			fullStmt, err = tx.conn().PrepareContext(ctx, prefix+valueTuples(cols, batchSize)+suffix)
			if err != nil {
				return fmt.Errorf("prepare upsert nflverse player ids: %w", err)
			}
			defer func() { _ = fullStmt.Close() }()
		}

		args := make([]any, 0, min(len(rows), batchSize)*cols)
		for start := 0; start < len(rows); start += batchSize {
			batch := rows[start:min(start+batchSize, len(rows))]
			args = args[:0]
			for _, row := range batch {
				args = append(args, row.ESPNID, row.GSISID, row.PFRID, formatTimestamp(row.UpdatedAt))
			}

			var (
				result sql.Result
				err    error
			)
			if len(batch) == batchSize && fullStmt != nil {
				result, err = fullStmt.ExecContext(ctx, args...)
			} else {
				result, err = tx.conn().ExecContext(ctx, prefix+valueTuples(cols, len(batch))+suffix, args...)
			}
			if err != nil {
				return fmt.Errorf("upsert nflverse player ids batch: %w", err)
			}
			affected, err := result.RowsAffected()
			if err != nil {
				return fmt.Errorf("upsert nflverse player ids batch: %w", err)
			}
			if affected > 0 {
				changed = true
			}
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return changed, nil
}

// nflversePruneChunk bounds the ESPN IDs in one delete so the statement stays
// under SQLite's bound-parameter limit.
const nflversePruneChunk = 400

// PruneNFLversePlayers deletes player crosswalk and alias rows whose ESPN ID is
// absent from keepESPNIDs, and reports whether any row was removed. An empty
// keep list is a no-op so a failed or empty nflverse fetch cannot wipe the
// tables.
func (s *Store) PruneNFLversePlayers(ctx context.Context, keepESPNIDs []string) (bool, error) {
	keep := make(map[string]struct{}, len(keepESPNIDs))
	for _, id := range keepESPNIDs {
		if id == "" {
			continue
		}
		keep[id] = struct{}{}
	}
	if len(keep) == 0 {
		return false, nil
	}

	removed := false
	err := s.TxNamed(ctx, "prune_nflverse_players", func(tx *Store) error {
		for _, table := range []string{"nflverse_player_ids", "nflverse_player_aliases"} {
			stale, err := staleESPNIDs(ctx, tx.conn(), table, keep)
			if err != nil {
				return err
			}
			for start := 0; start < len(stale); start += nflversePruneChunk {
				end := min(start+nflversePruneChunk, len(stale))
				chunk := stale[start:end]
				placeholders := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
				args := make([]any, 0, len(chunk))
				for _, id := range chunk {
					args = append(args, id)
				}
				// #nosec G202 -- placeholders contains only static "?,..." tokens.
				result, err := tx.conn().ExecContext(ctx,
					`DELETE FROM `+table+` WHERE espn_id IN (`+placeholders+`)`, args...)
				if err != nil {
					return fmt.Errorf("prune %s: %w", table, err)
				}
				affected, err := result.RowsAffected()
				if err != nil {
					return fmt.Errorf("prune %s: %w", table, err)
				}
				if affected > 0 {
					removed = true
				}
			}
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return removed, nil
}

// staleESPNIDs returns the ESPN IDs stored in table that are absent from keep.
func staleESPNIDs(
	ctx context.Context,
	conn queryer,
	table string,
	keep map[string]struct{},
) ([]string, error) {
	// #nosec G202 -- table is one of two static table names.
	rows, err := conn.QueryContext(ctx, `SELECT espn_id FROM `+table)
	if err != nil {
		return nil, fmt.Errorf("read %s for prune: %w", table, err)
	}
	defer func() { _ = rows.Close() }()

	var stale []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan %s for prune: %w", table, err)
		}
		if _, ok := keep[id]; !ok {
			stale = append(stale, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read %s for prune: %w", table, err)
	}
	return stale, nil
}

// NFLversePlayerIDByESPN returns the crosswalk row for one ESPN athlete ID.
func (s *Store) NFLversePlayerIDByESPN(ctx context.Context, espnID string) (NFLversePlayerID, bool, error) {
	var (
		row       NFLversePlayerID
		updatedAt string
	)
	err := s.readConn().QueryRowContext(ctx, `
		SELECT espn_id, gsis_id, pfr_id, updated_at
		FROM nflverse_player_ids
		WHERE espn_id = ?`, espnID).Scan(
		&row.ESPNID,
		&row.GSISID,
		&row.PFRID,
		&updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return NFLversePlayerID{}, false, nil
	}
	if err != nil {
		return NFLversePlayerID{}, false, fmt.Errorf("nflverse player id %s: %w", espnID, err)
	}
	parsed, err := scanTimestamp(updatedAt)
	if err != nil {
		return NFLversePlayerID{}, false, fmt.Errorf("nflverse player id %s: %w", espnID, err)
	}
	row.UpdatedAt = parsed
	return row, true, nil
}

// UpsertNFLversePlayerAliases writes each player name alias and reports
// whether any new row was inserted. Existing (espn_id, norm_name) pairs keep
// their original updated_at.
func (s *Store) UpsertNFLversePlayerAliases(ctx context.Context, rows []NFLversePlayerAlias) (bool, error) {
	valid := make([]NFLversePlayerAlias, 0, len(rows))
	for _, row := range rows {
		if row.ESPNID == "" || row.NormName == "" {
			continue
		}
		valid = append(valid, row)
	}
	if len(valid) == 0 {
		return false, nil
	}

	const (
		cols      = 3
		batchSize = 250
		prefix    = `INSERT OR IGNORE INTO nflverse_player_aliases (espn_id, norm_name, updated_at) VALUES `
	)

	changed := false
	err := s.TxNamed(ctx, "upsert_nflverse_player_aliases", func(tx *Store) error {
		var fullStmt *sql.Stmt
		if len(valid) >= batchSize {
			var err error
			fullStmt, err = tx.conn().PrepareContext(ctx, prefix+valueTuples(cols, batchSize))
			if err != nil {
				return fmt.Errorf("prepare upsert nflverse player aliases: %w", err)
			}
			defer func() { _ = fullStmt.Close() }()
		}

		args := make([]any, 0, min(len(valid), batchSize)*cols)
		for start := 0; start < len(valid); start += batchSize {
			batch := valid[start:min(start+batchSize, len(valid))]
			args = args[:0]
			for _, row := range batch {
				args = append(args, row.ESPNID, row.NormName, formatTimestamp(row.UpdatedAt))
			}

			var (
				result sql.Result
				err    error
			)
			if len(batch) == batchSize && fullStmt != nil {
				result, err = fullStmt.ExecContext(ctx, args...)
			} else {
				result, err = tx.conn().ExecContext(ctx, prefix+valueTuples(cols, len(batch)), args...)
			}
			if err != nil {
				return fmt.Errorf("upsert nflverse player aliases batch: %w", err)
			}
			affected, err := result.RowsAffected()
			if err != nil {
				return fmt.Errorf("upsert nflverse player aliases batch: %w", err)
			}
			if affected > 0 {
				changed = true
			}
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return changed, nil
}

// NFLversePlayerAliasesForESPNIDs returns all stored nflverse name aliases for
// the given ESPN athlete IDs, ordered by ESPN ID then normalized name.
func (s *Store) NFLversePlayerAliasesForESPNIDs(ctx context.Context, espnIDs []string) ([]NFLversePlayerAlias, error) {
	if len(espnIDs) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(espnIDs))
	args := make([]any, 0, len(espnIDs))
	for _, id := range espnIDs {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		args = append(args, id)
	}
	if len(args) == 0 {
		return nil, nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(args)), ",")
	// #nosec G202 -- placeholders contains only static "?,..." tokens.
	query := `
		SELECT espn_id, norm_name, updated_at
		FROM nflverse_player_aliases
		WHERE espn_id IN (` + placeholders + `)
		ORDER BY espn_id, norm_name`

	rows, err := s.readConn().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("nflverse player aliases for espn ids: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []NFLversePlayerAlias
	for rows.Next() {
		var (
			item      NFLversePlayerAlias
			updatedAt string
		)
		if err := rows.Scan(&item.ESPNID, &item.NormName, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan nflverse player alias: %w", err)
		}
		parsed, err := scanTimestamp(updatedAt)
		if err != nil {
			return nil, fmt.Errorf("scan nflverse player alias timestamp: %w", err)
		}
		item.UpdatedAt = parsed
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("nflverse player aliases for espn ids: %w", err)
	}
	return out, nil
}

// UpsertNFLverseTeamWeeks writes each team-week row and reports whether any row
// changed. Identical rows keep their existing updated_at.
func (s *Store) UpsertNFLverseTeamWeeks(ctx context.Context, rows []NFLverseTeamWeek) (bool, error) {
	if len(rows) == 0 {
		return false, nil
	}
	changed := false
	err := s.TxNamed(ctx, "upsert_nflverse_team_weeks", func(tx *Store) error {
		stmt, err := tx.conn().PrepareContext(ctx, `
			INSERT INTO nflverse_team_weeks (
				season, season_type, week_num, team, off_pass_epa, off_rush_epa,
				def_pass_epa_allowed, def_rush_epa_allowed, plays_per_game,
				pass_rate, sacks_suffered, def_sacks, def_qb_hits, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (season, season_type, week_num, team) DO UPDATE SET
				off_pass_epa = excluded.off_pass_epa,
				off_rush_epa = excluded.off_rush_epa,
				def_pass_epa_allowed = excluded.def_pass_epa_allowed,
				def_rush_epa_allowed = excluded.def_rush_epa_allowed,
				plays_per_game = excluded.plays_per_game,
				pass_rate = excluded.pass_rate,
				sacks_suffered = excluded.sacks_suffered,
				def_sacks = excluded.def_sacks,
				def_qb_hits = excluded.def_qb_hits,
				updated_at = excluded.updated_at
			WHERE nflverse_team_weeks.off_pass_epa IS NOT excluded.off_pass_epa
				OR nflverse_team_weeks.off_rush_epa IS NOT excluded.off_rush_epa
				OR nflverse_team_weeks.def_pass_epa_allowed IS NOT excluded.def_pass_epa_allowed
				OR nflverse_team_weeks.def_rush_epa_allowed IS NOT excluded.def_rush_epa_allowed
				OR nflverse_team_weeks.plays_per_game IS NOT excluded.plays_per_game
				OR nflverse_team_weeks.pass_rate IS NOT excluded.pass_rate
				OR nflverse_team_weeks.sacks_suffered IS NOT excluded.sacks_suffered
				OR nflverse_team_weeks.def_sacks IS NOT excluded.def_sacks
				OR nflverse_team_weeks.def_qb_hits IS NOT excluded.def_qb_hits`)
		if err != nil {
			return fmt.Errorf("prepare upsert nflverse team weeks: %w", err)
		}
		defer func() { _ = stmt.Close() }()

		for _, row := range rows {
			result, err := stmt.ExecContext(ctx,
				row.Season,
				row.SeasonType,
				row.WeekNum,
				row.Team,
				row.OffPassEPA,
				row.OffRushEPA,
				row.DefPassEPAAllowed,
				row.DefRushEPAAllowed,
				row.PlaysPerGame,
				row.PassRate,
				row.SacksSuffered,
				row.DefSacks,
				row.DefQBHits,
				formatTimestamp(row.UpdatedAt),
			)
			if err != nil {
				return fmt.Errorf(
					"upsert nflverse team week %d/%d/w%d/%s: %w",
					row.Season,
					row.SeasonType,
					row.WeekNum,
					row.Team,
					err,
				)
			}
			affected, err := result.RowsAffected()
			if err != nil {
				return fmt.Errorf(
					"upsert nflverse team week %d/%d/w%d/%s: %w",
					row.Season,
					row.SeasonType,
					row.WeekNum,
					row.Team,
					err,
				)
			}
			if affected > 0 {
				changed = true
			}
		}
		if changed {
			tx.bumpSignalsVersion()
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return changed, nil
}

// NFLverseTeamWeeksForSeason returns all stored team-week rows for one season
// and season type, ordered by week ascending then team.
func (s *Store) NFLverseTeamWeeksForSeason(ctx context.Context, season, seasonType int) ([]NFLverseTeamWeek, error) {
	return s.NFLverseTeamWeeksForSeasonTypes(ctx, season, seasonType)
}

// NFLverseTeamWeeksForSeasonTypes returns all stored team-week rows for one
// season across the given season types, ordered by season type ascending, week
// ascending, then team.
func (s *Store) NFLverseTeamWeeksForSeasonTypes(
	ctx context.Context,
	season int,
	seasonTypes ...int,
) ([]NFLverseTeamWeek, error) {
	if len(seasonTypes) == 0 {
		return nil, nil
	}
	placeholders := strings.Repeat("?,", len(seasonTypes))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]any, 0, 1+len(seasonTypes))
	args = append(args, season)
	for _, st := range seasonTypes {
		args = append(args, st)
	}

	rows, err := s.readConn().QueryContext(ctx, "SELECT"+nflverseTeamWeekColumns+`
		FROM nflverse_team_weeks
		WHERE season = ? AND season_type IN (`+placeholders+`)
		ORDER BY season_type ASC, week_num ASC, team ASC`, args...)
	if err != nil {
		return nil, fmt.Errorf("nflverse team weeks %d/%v: %w", season, seasonTypes, err)
	}
	defer func() { _ = rows.Close() }()

	var out []NFLverseTeamWeek
	for rows.Next() {
		var (
			item      NFLverseTeamWeek
			updatedAt string
		)
		if err := rows.Scan(
			&item.Season,
			&item.SeasonType,
			&item.WeekNum,
			&item.Team,
			&item.OffPassEPA,
			&item.OffRushEPA,
			&item.DefPassEPAAllowed,
			&item.DefRushEPAAllowed,
			&item.PlaysPerGame,
			&item.PassRate,
			&item.SacksSuffered,
			&item.DefSacks,
			&item.DefQBHits,
			&updatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan nflverse team week: %w", err)
		}
		parsed, err := scanTimestamp(updatedAt)
		if err != nil {
			return nil, fmt.Errorf("scan nflverse team week: %w", err)
		}
		item.UpdatedAt = parsed
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("nflverse team weeks %d/%v: %w", season, seasonTypes, err)
	}
	return out, nil
}

// UpsertNFLversePlayerWeeks writes each player-week row and reports whether
// any row changed. Identical rows keep their existing updated_at.
func (s *Store) UpsertNFLversePlayerWeeks(ctx context.Context, rows []NFLversePlayerWeek) (bool, error) {
	if len(rows) == 0 {
		return false, nil
	}
	const (
		cols      = 58
		batchSize = 100
		prefix    = `
			INSERT INTO nflverse_player_weeks (
				espn_id, season, season_type, week_num, team, opponent,
				player_name, position, offense_snaps, offense_pct,
				target_share, air_yards_share, wopr, pass_att, pass_yds,
				pass_tds, carries, rush_yds, rush_tds, targets,
				receptions, rec_yds, rec_tds, kicker_pts, total_epa,
				rz_opps, exp_pass_yds, exp_rush_yds, exp_rec_yds,
				exp_receptions, exp_pass_tds, exp_rush_tds, exp_rec_tds,
				carry_share, cpoe, defense_snaps, defense_pct, pass_air_yards,
				pass_yac, pass_ints, exp_pass_ints, sacks_suffered,
				rec_air_yards, rec_yac, pass_20, rush_20, rec_20, rec_40,
				ngs_time_to_throw, ngs_aggressiveness, ngs_intended_air_yards,
				ngs_stacked_box_pct, ngs_ryoe_per_att, ngs_rush_efficiency,
				ngs_avg_separation, ngs_avg_cushion, ngs_yac_above_exp, updated_at
			) VALUES `
		suffix = `
			ON CONFLICT (espn_id, season, season_type, week_num) DO UPDATE SET
				team = excluded.team,
				opponent = excluded.opponent,
				player_name = excluded.player_name,
				position = excluded.position,
				offense_snaps = excluded.offense_snaps,
				offense_pct = excluded.offense_pct,
				target_share = excluded.target_share,
				air_yards_share = excluded.air_yards_share,
				wopr = excluded.wopr,
				pass_att = excluded.pass_att,
				pass_yds = excluded.pass_yds,
				pass_tds = excluded.pass_tds,
				carries = excluded.carries,
				rush_yds = excluded.rush_yds,
				rush_tds = excluded.rush_tds,
				targets = excluded.targets,
				receptions = excluded.receptions,
				rec_yds = excluded.rec_yds,
				rec_tds = excluded.rec_tds,
				kicker_pts = excluded.kicker_pts,
				total_epa = excluded.total_epa,
				rz_opps = excluded.rz_opps,
				exp_pass_yds = excluded.exp_pass_yds,
				exp_rush_yds = excluded.exp_rush_yds,
				exp_rec_yds = excluded.exp_rec_yds,
				exp_receptions = excluded.exp_receptions,
				exp_pass_tds = excluded.exp_pass_tds,
				exp_rush_tds = excluded.exp_rush_tds,
				exp_rec_tds = excluded.exp_rec_tds,
				carry_share = excluded.carry_share,
				cpoe = excluded.cpoe,
				defense_snaps = excluded.defense_snaps,
				defense_pct = excluded.defense_pct,
				pass_air_yards = excluded.pass_air_yards,
				pass_yac = excluded.pass_yac,
				pass_ints = excluded.pass_ints,
				exp_pass_ints = excluded.exp_pass_ints,
				sacks_suffered = excluded.sacks_suffered,
				rec_air_yards = excluded.rec_air_yards,
				rec_yac = excluded.rec_yac,
				pass_20 = excluded.pass_20,
				rush_20 = excluded.rush_20,
				rec_20 = excluded.rec_20,
				rec_40 = excluded.rec_40,
				ngs_time_to_throw = excluded.ngs_time_to_throw,
				ngs_aggressiveness = excluded.ngs_aggressiveness,
				ngs_intended_air_yards = excluded.ngs_intended_air_yards,
				ngs_stacked_box_pct = excluded.ngs_stacked_box_pct,
				ngs_ryoe_per_att = excluded.ngs_ryoe_per_att,
				ngs_rush_efficiency = excluded.ngs_rush_efficiency,
				ngs_avg_separation = excluded.ngs_avg_separation,
				ngs_avg_cushion = excluded.ngs_avg_cushion,
				ngs_yac_above_exp = excluded.ngs_yac_above_exp,
				updated_at = excluded.updated_at
			WHERE nflverse_player_weeks.team IS NOT excluded.team
				OR nflverse_player_weeks.opponent IS NOT excluded.opponent
				OR nflverse_player_weeks.player_name IS NOT excluded.player_name
				OR nflverse_player_weeks.position IS NOT excluded.position
				OR nflverse_player_weeks.offense_snaps IS NOT excluded.offense_snaps
				OR nflverse_player_weeks.offense_pct IS NOT excluded.offense_pct
				OR nflverse_player_weeks.target_share IS NOT excluded.target_share
				OR nflverse_player_weeks.air_yards_share IS NOT excluded.air_yards_share
				OR nflverse_player_weeks.wopr IS NOT excluded.wopr
				OR nflverse_player_weeks.pass_att IS NOT excluded.pass_att
				OR nflverse_player_weeks.pass_yds IS NOT excluded.pass_yds
				OR nflverse_player_weeks.pass_tds IS NOT excluded.pass_tds
				OR nflverse_player_weeks.carries IS NOT excluded.carries
				OR nflverse_player_weeks.rush_yds IS NOT excluded.rush_yds
				OR nflverse_player_weeks.rush_tds IS NOT excluded.rush_tds
				OR nflverse_player_weeks.targets IS NOT excluded.targets
				OR nflverse_player_weeks.receptions IS NOT excluded.receptions
				OR nflverse_player_weeks.rec_yds IS NOT excluded.rec_yds
				OR nflverse_player_weeks.rec_tds IS NOT excluded.rec_tds
				OR nflverse_player_weeks.kicker_pts IS NOT excluded.kicker_pts
				OR nflverse_player_weeks.total_epa IS NOT excluded.total_epa
				OR nflverse_player_weeks.rz_opps IS NOT excluded.rz_opps
				OR nflverse_player_weeks.exp_pass_yds IS NOT excluded.exp_pass_yds
				OR nflverse_player_weeks.exp_rush_yds IS NOT excluded.exp_rush_yds
				OR nflverse_player_weeks.exp_rec_yds IS NOT excluded.exp_rec_yds
				OR nflverse_player_weeks.exp_receptions IS NOT excluded.exp_receptions
				OR nflverse_player_weeks.exp_pass_tds IS NOT excluded.exp_pass_tds
				OR nflverse_player_weeks.exp_rush_tds IS NOT excluded.exp_rush_tds
				OR nflverse_player_weeks.exp_rec_tds IS NOT excluded.exp_rec_tds
				OR nflverse_player_weeks.carry_share IS NOT excluded.carry_share
				OR nflverse_player_weeks.cpoe IS NOT excluded.cpoe
				OR nflverse_player_weeks.defense_snaps IS NOT excluded.defense_snaps
				OR nflverse_player_weeks.defense_pct IS NOT excluded.defense_pct
				OR nflverse_player_weeks.pass_air_yards IS NOT excluded.pass_air_yards
				OR nflverse_player_weeks.pass_yac IS NOT excluded.pass_yac
				OR nflverse_player_weeks.pass_ints IS NOT excluded.pass_ints
				OR nflverse_player_weeks.exp_pass_ints IS NOT excluded.exp_pass_ints
				OR nflverse_player_weeks.sacks_suffered IS NOT excluded.sacks_suffered
				OR nflverse_player_weeks.rec_air_yards IS NOT excluded.rec_air_yards
				OR nflverse_player_weeks.rec_yac IS NOT excluded.rec_yac
				OR nflverse_player_weeks.pass_20 IS NOT excluded.pass_20
				OR nflverse_player_weeks.rush_20 IS NOT excluded.rush_20
				OR nflverse_player_weeks.rec_20 IS NOT excluded.rec_20
				OR nflverse_player_weeks.rec_40 IS NOT excluded.rec_40
				OR nflverse_player_weeks.ngs_time_to_throw IS NOT excluded.ngs_time_to_throw
				OR nflverse_player_weeks.ngs_aggressiveness IS NOT excluded.ngs_aggressiveness
				OR nflverse_player_weeks.ngs_intended_air_yards IS NOT excluded.ngs_intended_air_yards
				OR nflverse_player_weeks.ngs_stacked_box_pct IS NOT excluded.ngs_stacked_box_pct
				OR nflverse_player_weeks.ngs_ryoe_per_att IS NOT excluded.ngs_ryoe_per_att
				OR nflverse_player_weeks.ngs_rush_efficiency IS NOT excluded.ngs_rush_efficiency
				OR nflverse_player_weeks.ngs_avg_separation IS NOT excluded.ngs_avg_separation
				OR nflverse_player_weeks.ngs_avg_cushion IS NOT excluded.ngs_avg_cushion
				OR nflverse_player_weeks.ngs_yac_above_exp IS NOT excluded.ngs_yac_above_exp`
	)

	changed := false
	err := s.TxNamed(ctx, "upsert_nflverse_player_weeks", func(tx *Store) error {
		var fullStmt *sql.Stmt
		if len(rows) >= batchSize {
			var err error
			fullStmt, err = tx.conn().PrepareContext(ctx, prefix+valueTuples(cols, batchSize)+suffix)
			if err != nil {
				return fmt.Errorf("prepare upsert nflverse player weeks: %w", err)
			}
			defer func() { _ = fullStmt.Close() }()
		}

		args := make([]any, 0, min(len(rows), batchSize)*cols)
		for start := 0; start < len(rows); start += batchSize {
			batch := rows[start:min(start+batchSize, len(rows))]
			args = args[:0]
			for _, row := range batch {
				args = append(args,
					row.ESPNID,
					row.Season,
					row.SeasonType,
					row.WeekNum,
					row.Team,
					row.Opponent,
					row.PlayerName,
					NormalizePosition(row.Position),
					row.OffenseSnaps,
					row.OffensePct,
					row.TargetShare,
					row.AirYardsShare,
					row.WOPR,
					row.PassAtt,
					row.PassYds,
					row.PassTDs,
					row.Carries,
					row.RushYds,
					row.RushTDs,
					row.Targets,
					row.Receptions,
					row.RecYds,
					row.RecTDs,
					row.KickerPts,
					row.TotalEPA,
					row.RZOpps,
					row.ExpPassYds,
					row.ExpRushYds,
					row.ExpRecYds,
					row.ExpReceptions,
					row.ExpPassTDs,
					row.ExpRushTDs,
					row.ExpRecTDs,
					row.CarryShare,
					row.CPOE,
					row.DefenseSnaps,
					row.DefensePct,
					row.PassAirYards,
					row.PassYAC,
					row.PassInts,
					row.ExpPassInts,
					row.SacksSuffered,
					row.RecAirYards,
					row.RecYAC,
					row.Pass20,
					row.Rush20,
					row.Rec20,
					row.Rec40,
					row.NGSTimeToThrow,
					row.NGSAggressiveness,
					row.NGSIntendedAirYards,
					row.NGSStackedBoxPct,
					row.NGSRYOEPerAtt,
					row.NGSRushEfficiency,
					row.NGSAvgSeparation,
					row.NGSAvgCushion,
					row.NGSYACAboveExp,
					formatTimestamp(row.UpdatedAt),
				)
			}

			var (
				result sql.Result
				err    error
			)
			if len(batch) == batchSize && fullStmt != nil {
				result, err = fullStmt.ExecContext(ctx, args...)
			} else {
				result, err = tx.conn().ExecContext(ctx, prefix+valueTuples(cols, len(batch))+suffix, args...)
			}
			if err != nil {
				return fmt.Errorf("upsert nflverse player weeks batch: %w", err)
			}
			affected, err := result.RowsAffected()
			if err != nil {
				return fmt.Errorf("upsert nflverse player weeks batch: %w", err)
			}
			if affected > 0 {
				changed = true
			}
		}
		if changed {
			tx.bumpSignalsVersion()
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return changed, nil
}

// NFLversePlayerWeeksForPlayer returns one player's weekly nflverse rows for
// a season and season type, ordered most recent week first.
func (s *Store) NFLversePlayerWeeksForPlayer(
	ctx context.Context,
	espnID string,
	season, seasonType int,
) ([]NFLversePlayerWeek, error) {
	return s.NFLversePlayerWeeksForPlayerTypes(ctx, espnID, season, seasonType)
}

// NFLversePlayerWeeksForPlayerTypes returns one player's weekly nflverse rows
// for a season across the given season types, ordered most recent season type
// and week first.
func (s *Store) NFLversePlayerWeeksForPlayerTypes(
	ctx context.Context,
	espnID string,
	season int,
	seasonTypes ...int,
) ([]NFLversePlayerWeek, error) {
	if len(seasonTypes) == 0 {
		return nil, nil
	}
	placeholders := strings.Repeat("?,", len(seasonTypes))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]any, 0, 2+len(seasonTypes))
	args = append(args, espnID, season)
	for _, st := range seasonTypes {
		args = append(args, st)
	}

	rows, err := s.readConn().QueryContext(ctx, "SELECT"+nflversePlayerWeekColumns+`
		FROM nflverse_player_weeks
		WHERE espn_id = ? AND season = ? AND season_type IN (`+placeholders+`)
		ORDER BY season_type DESC, week_num DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("nflverse player weeks %s/%d/%v: %w", espnID, season, seasonTypes, err)
	}
	defer func() { _ = rows.Close() }()
	return scanNFLversePlayerWeeks(rows)
}

// NFLversePlayerWeeksForPlayers returns weekly nflverse rows for multiple
// ESPN athlete IDs in a season and season type, ordered most recent week first
// per player.
func (s *Store) NFLversePlayerWeeksForPlayers(
	ctx context.Context,
	espnIDs []string,
	season, seasonType int,
) (map[string][]NFLversePlayerWeek, error) {
	return s.NFLversePlayerWeeksForPlayersTypes(ctx, espnIDs, season, seasonType)
}

// NFLversePlayerWeeksForPlayersTypes returns weekly nflverse rows for multiple
// ESPN athlete IDs in a season across the given season types, ordered most
// recent season type and week first per player.
func (s *Store) NFLversePlayerWeeksForPlayersTypes(
	ctx context.Context,
	espnIDs []string,
	season int,
	seasonTypes ...int,
) (map[string][]NFLversePlayerWeek, error) {
	if len(espnIDs) == 0 || len(seasonTypes) == 0 {
		return map[string][]NFLversePlayerWeek{}, nil
	}
	idPlaceholders := strings.Repeat("?,", len(espnIDs))
	idPlaceholders = idPlaceholders[:len(idPlaceholders)-1]
	typePlaceholders := strings.Repeat("?,", len(seasonTypes))
	typePlaceholders = typePlaceholders[:len(typePlaceholders)-1]
	args := make([]any, 0, len(espnIDs)+1+len(seasonTypes))
	for _, id := range espnIDs {
		args = append(args, id)
	}
	args = append(args, season)
	for _, st := range seasonTypes {
		args = append(args, st)
	}

	rows, err := s.readConn().QueryContext(ctx, "SELECT"+nflversePlayerWeekColumns+`
		FROM nflverse_player_weeks
		WHERE espn_id IN (`+idPlaceholders+`) AND season = ? AND season_type IN (`+typePlaceholders+`)
		ORDER BY season_type DESC, week_num DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("nflverse player weeks batch %d/%v: %w", season, seasonTypes, err)
	}
	defer func() { _ = rows.Close() }()

	items, err := scanNFLversePlayerWeeks(rows)
	if err != nil {
		return nil, err
	}
	grouped := make(map[string][]NFLversePlayerWeek, len(espnIDs))
	for _, item := range items {
		grouped[item.ESPNID] = append(grouped[item.ESPNID], item)
	}
	return grouped, nil
}

// NFLversePlayerFormerTeams returns game counts per ESPN team abbreviation for
// each requested ESPN athlete ID across seasons in [minSeason, maxSeason].
func (s *Store) NFLversePlayerFormerTeams(
	ctx context.Context,
	espnIDs []string,
	minSeason, maxSeason int,
) (map[string]map[string]int, error) {
	if len(espnIDs) == 0 || minSeason > maxSeason {
		return map[string]map[string]int{}, nil
	}
	idPlaceholders := strings.Repeat("?,", len(espnIDs))
	idPlaceholders = idPlaceholders[:len(idPlaceholders)-1]
	args := make([]any, 0, len(espnIDs)+2)
	for _, id := range espnIDs {
		args = append(args, id)
	}
	args = append(args, minSeason, maxSeason)

	rows, err := s.readConn().QueryContext(ctx, `
		SELECT espn_id, team, COUNT(*)
		FROM nflverse_player_weeks
		WHERE espn_id IN (`+idPlaceholders+`) AND season >= ? AND season <= ? AND team != ''
		GROUP BY espn_id, team`, args...)
	if err != nil {
		return nil, fmt.Errorf("nflverse player former teams %d..%d: %w", minSeason, maxSeason, err)
	}
	defer func() { _ = rows.Close() }()

	out := make(map[string]map[string]int, len(espnIDs))
	for rows.Next() {
		var espnID, team string
		var games int
		if err := rows.Scan(&espnID, &team, &games); err != nil {
			return nil, fmt.Errorf("scan nflverse player former teams: %w", err)
		}
		if out[espnID] == nil {
			out[espnID] = make(map[string]int)
		}
		out[espnID][team] = games
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate nflverse player former teams: %w", err)
	}
	return out, nil
}

// NFLversePlayerWeeksForSeason returns all stored player-week rows for a
// season and season type, ordered most recent week first then ESPN ID.
func (s *Store) NFLversePlayerWeeksForSeason(
	ctx context.Context,
	season, seasonType int,
) ([]NFLversePlayerWeek, error) {
	return s.NFLversePlayerWeeksForSeasonTypes(ctx, season, seasonType)
}

// NFLversePlayerWeeksForSeasonTypes returns all stored player-week rows for a
// season across the given season types, ordered most recent season type and
// week first, then ESPN ID.
func (s *Store) NFLversePlayerWeeksForSeasonTypes(
	ctx context.Context,
	season int,
	seasonTypes ...int,
) ([]NFLversePlayerWeek, error) {
	if len(seasonTypes) == 0 {
		return nil, nil
	}
	placeholders, typeArgs := seasonTypePlaceholders(seasonTypes)
	args := make([]any, 0, 1+len(typeArgs))
	args = append(args, season)
	args = append(args, typeArgs...)

	rows, err := s.readConn().QueryContext(ctx, "SELECT"+nflversePlayerWeekColumns+`
		FROM nflverse_player_weeks
		WHERE season = ? AND season_type IN (`+placeholders+`)
		ORDER BY season_type DESC, week_num DESC, espn_id ASC`, args...)
	if err != nil {
		return nil, fmt.Errorf("nflverse player weeks %d/%v: %w", season, seasonTypes, err)
	}
	defer func() { _ = rows.Close() }()
	return scanNFLversePlayerWeeks(rows)
}

// NFLversePlayerWeeksForTeamsTypes returns stored player-week rows for the
// given teams in season across seasonTypes, ordered most recent season type
// and week first.
func (s *Store) NFLversePlayerWeeksForTeamsTypes(
	ctx context.Context,
	teams []string,
	season int,
	seasonTypes ...int,
) ([]NFLversePlayerWeek, error) {
	if len(teams) == 0 || len(seasonTypes) == 0 {
		return nil, nil
	}
	teamMarks := make([]string, len(teams))
	args := make([]any, 0, len(teams)+1+len(seasonTypes))
	for i, team := range teams {
		teamMarks[i] = "?"
		args = append(args, team)
	}
	typeMarks, typeArgs := seasonTypePlaceholders(seasonTypes)
	args = append(args, season)
	args = append(args, typeArgs...)

	rows, err := s.readConn().QueryContext(ctx, "SELECT"+nflversePlayerWeekColumns+`
		FROM nflverse_player_weeks
		WHERE team IN (`+strings.Join(teamMarks, ",")+`) AND season = ? AND season_type IN (`+typeMarks+`)
		ORDER BY season_type DESC, week_num DESC, espn_id ASC`, args...)
	if err != nil {
		return nil, fmt.Errorf("nflverse player weeks teams %v/%d: %w", teams, season, err)
	}
	defer func() { _ = rows.Close() }()
	return scanNFLversePlayerWeeks(rows)
}

// NFLverseVacatedRow holds the narrow 12-column slice of nflverse_player_weeks
// needed by analyzer vacated-usage and injury-recency enrichment, avoiding the
// 58-column scan, pointer allocations, and timestamp parsing of full rows.
type NFLverseVacatedRow struct {
	ESPNID       string
	WeekNum      int
	Team         string
	PlayerName   string
	Position     string
	OffenseSnaps int
	OffensePct   float64
	TargetShare  float64
	CarryShare   float64
	Targets      int
	Carries      int
	PassAtt      int
}

// NFLverseVacatedRowsForTeamsTypes returns compact vacated-usage rows for teams
// in season across seasonTypes, backed by idx_nflverse_player_weeks_team.
func (s *Store) NFLverseVacatedRowsForTeamsTypes(
	ctx context.Context,
	teams []string,
	season int,
	seasonTypes ...int,
) ([]NFLverseVacatedRow, error) {
	if len(teams) == 0 || len(seasonTypes) == 0 {
		return nil, nil
	}
	teamMarks := make([]string, len(teams))
	typeMarks, typeArgs := seasonTypePlaceholders(seasonTypes)
	args := make([]any, 0, 1+len(typeArgs)+len(teams))
	args = append(args, season)
	args = append(args, typeArgs...)
	for i, team := range teams {
		teamMarks[i] = "?"
		args = append(args, team)
	}

	rows, err := s.readConn().QueryContext(ctx, `
		SELECT espn_id, week_num, team, player_name, position,
		       offense_snaps, offense_pct, target_share, carry_share,
		       targets, carries, pass_att
		FROM nflverse_player_weeks
		WHERE season = ? AND season_type IN (`+typeMarks+`) AND team IN (`+strings.Join(teamMarks, ",")+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("nflverse vacated rows teams %v/%d: %w", teams, season, err)
	}
	defer func() { _ = rows.Close() }()

	var out []NFLverseVacatedRow
	for rows.Next() {
		var r NFLverseVacatedRow
		if err := rows.Scan(
			&r.ESPNID,
			&r.WeekNum,
			&r.Team,
			&r.PlayerName,
			&r.Position,
			&r.OffenseSnaps,
			&r.OffensePct,
			&r.TargetShare,
			&r.CarryShare,
			&r.Targets,
			&r.Carries,
			&r.PassAtt,
		); err != nil {
			return nil, fmt.Errorf("scan nflverse vacated row: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("nflverse vacated rows teams %v/%d: %w", teams, season, err)
	}
	return out, nil
}

// NFLversePlayerWeeksAgainstOpponent returns weekly nflverse rows for all
// players at position who faced opponent in season across seasonTypes, ordered
// most recent season type and week first.
func (s *Store) NFLversePlayerWeeksAgainstOpponent(
	ctx context.Context,
	opponent, position string,
	season int,
	seasonTypes ...int,
) ([]NFLversePlayerWeek, error) {
	opponent = strings.ToUpper(strings.TrimSpace(opponent))
	position = NormalizePosition(position)
	if opponent == "" || position == "" || len(seasonTypes) == 0 {
		return nil, nil
	}
	placeholders, typeArgs := seasonTypePlaceholders(seasonTypes)
	args := make([]any, 0, 3+len(typeArgs))
	args = append(args, season)
	args = append(args, typeArgs...)
	args = append(args, opponent, position)

	rows, err := s.readConn().QueryContext(ctx, "SELECT"+nflversePlayerWeekColumns+`
		FROM nflverse_player_weeks
		WHERE season = ? AND season_type IN (`+placeholders+`) AND opponent = ? AND position = ?
		ORDER BY season_type DESC, week_num DESC, espn_id ASC`, args...)
	if err != nil {
		return nil, fmt.Errorf(
			"nflverse player weeks against %s/%s/%d/%v: %w",
			opponent,
			position,
			season,
			seasonTypes,
			err,
		)
	}
	defer func() { _ = rows.Close() }()
	return scanNFLversePlayerWeeks(rows)
}

// NFLversePlayerWeeksForPositionTypes returns weekly nflverse rows for all
// players at position in season across seasonTypes, ordered most recent season
// type and week first.
func (s *Store) NFLversePlayerWeeksForPositionTypes(
	ctx context.Context,
	position string,
	season int,
	seasonTypes ...int,
) ([]NFLversePlayerWeek, error) {
	position = NormalizePosition(position)
	if position == "" || len(seasonTypes) == 0 {
		return nil, nil
	}
	placeholders, typeArgs := seasonTypePlaceholders(seasonTypes)
	args := make([]any, 0, 2+len(typeArgs))
	args = append(args, season)
	args = append(args, typeArgs...)
	args = append(args, position)

	rows, err := s.readConn().QueryContext(ctx, "SELECT"+nflversePlayerWeekColumns+`
		FROM nflverse_player_weeks
		WHERE season = ? AND season_type IN (`+placeholders+`) AND position = ?
		ORDER BY season_type DESC, week_num DESC, espn_id ASC`, args...)
	if err != nil {
		return nil, fmt.Errorf("nflverse player weeks for %s/%d/%v: %w", position, season, seasonTypes, err)
	}
	defer func() { _ = rows.Close() }()
	return scanNFLversePlayerWeeks(rows)
}

func seasonTypePlaceholders(seasonTypes []int) (string, []any) {
	placeholders := strings.Repeat("?,", len(seasonTypes))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]any, 0, len(seasonTypes))
	for _, st := range seasonTypes {
		args = append(args, st)
	}
	return placeholders, args
}

// NormalizePosition canonicalizes an NFL position code, mapping FB and HB to RB.
func NormalizePosition(pos string) string {
	pos = strings.ToUpper(strings.TrimSpace(pos))
	switch pos {
	case "FB", "HB":
		return "RB"
	default:
		return pos
	}
}

func scanNFLversePlayerWeeks(rows *sql.Rows) ([]NFLversePlayerWeek, error) {
	var out []NFLversePlayerWeek
	for rows.Next() {
		var (
			item      NFLversePlayerWeek
			updatedAt string
		)
		if err := rows.Scan(
			&item.ESPNID,
			&item.Season,
			&item.SeasonType,
			&item.WeekNum,
			&item.Team,
			&item.Opponent,
			&item.PlayerName,
			&item.Position,
			&item.OffenseSnaps,
			&item.OffensePct,
			&item.TargetShare,
			&item.AirYardsShare,
			&item.WOPR,
			&item.PassAtt,
			&item.PassYds,
			&item.PassTDs,
			&item.Carries,
			&item.RushYds,
			&item.RushTDs,
			&item.Targets,
			&item.Receptions,
			&item.RecYds,
			&item.RecTDs,
			&item.KickerPts,
			&item.TotalEPA,
			&item.RZOpps,
			&item.ExpPassYds,
			&item.ExpRushYds,
			&item.ExpRecYds,
			&item.ExpReceptions,
			&item.ExpPassTDs,
			&item.ExpRushTDs,
			&item.ExpRecTDs,
			&item.CarryShare,
			&item.CPOE,
			&item.DefenseSnaps,
			&item.DefensePct,
			&item.PassAirYards,
			&item.PassYAC,
			&item.PassInts,
			&item.ExpPassInts,
			&item.SacksSuffered,
			&item.RecAirYards,
			&item.RecYAC,
			&item.Pass20,
			&item.Rush20,
			&item.Rec20,
			&item.Rec40,
			&item.NGSTimeToThrow,
			&item.NGSAggressiveness,
			&item.NGSIntendedAirYards,
			&item.NGSStackedBoxPct,
			&item.NGSRYOEPerAtt,
			&item.NGSRushEfficiency,
			&item.NGSAvgSeparation,
			&item.NGSAvgCushion,
			&item.NGSYACAboveExp,
			&updatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan nflverse player week: %w", err)
		}
		parsed, err := scanTimestamp(updatedAt)
		if err != nil {
			return nil, fmt.Errorf("scan nflverse player week: %w", err)
		}
		item.UpdatedAt = parsed
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("nflverse player weeks: %w", err)
	}
	return out, nil
}
