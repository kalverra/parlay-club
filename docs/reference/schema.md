---
id: schema
title: Database schema
type: reference
summary: SQLite schema, migrations, connection pools, and table conventions for groups, users, games, odds, historical lines, slips, legs, rosters, game logs, bankroll, push, reminders, results checks, and the API archive.
tags: [database, sqlite, migrations, groups, archive, api, raw-responses, odds, historical-lines, links, nflverse, roster, gamelog, player-matching, injuries, votes, bankroll, push, web-push, subscriptions, alert-types, reminders, results-checks, cloud-tasks]
budget:
  max_lines: 850
  reason: Single reference covering every SQLite migration, table DDL, and column convention in one place, now including historical closing lines, odds history, and placement snapshots.
---

# Database schema

## Summary

One SQLite file, opened by `db.Open` in `internal/db`, holds every table the app uses across groups, users, games, odds,
nflverse signals, slips, legs, rosters, game logs, private bankroll ledgers, push subscriptions, notification settings,
reminder tasks, results checks, and the raw response archive ([Archive](../concepts/archive.md)). Schema changes run
sequentially from `internal/db/migrations/` (versions `0001` through `0054`; see [Migrations](#migrations)).

## Connection settings

`db.Open` opens the writer handle capped at one connection (`SetMaxOpenConns(1)`) with `_txlock=immediate` and sets
these pragmas on every connection:

| Pragma        | Value    | Why                                               |
| ------------- | -------- | ------------------------------------------------- |
| `journal_mode` | `WAL`   | Reads continue while a write is in flight.        |
| `busy_timeout` | `30000` | Wait for a lock instead of failing at once.       |
| `foreign_keys` | `1`     | SQLite enforces foreign keys only when asked.     |
| `synchronous`  | `NORMAL`| The safe pairing with WAL.                        |

For file-backed databases, `db.NewStore` opens a separate read-only pool (`SetMaxOpenConns(4)`, `SetMaxIdleConns(4)`)
with `busy_timeout(30000)`, `foreign_keys(1)`, and `query_only(ON)`. Non-transactional read queries use this read pool,
while writes and `Store.Tx` transactions use the single-writer handle. `db.Store` serializes all transactions and
single-statement writes through one context-cancellable write gate (re-entrant inside an active transaction). Splitting
the pools and gating writes inside `db.Store` lets page reads proceed concurrently under WAL and lets interactive writes
interleave between chunked 250-row `UpsertOdds` batches, while keeping a single serialized writer across `refresh`,
`web`, and `eval`.

`:memory:` databases share the single writer handle for both reads and writes because a second pool would open a
separate empty database. `Store.Close` closes the read pool when one was opened; the caller keeps ownership of the
writer handle.

`Open` creates the database directory when missing and fails if the first connection cannot be made.

## Migrations

- Files live in `internal/db/migrations/` (named `NNNN_name.sql`) and are embedded in the binary.
- `db.Migrate` applies every file whose number is greater than `PRAGMA user_version`, in number order.
- Each file runs in its own transaction. The migration's statements and its `user_version` bump commit together, so a
  failed migration leaves neither behind.
- A fresh database ends at version 52 with every table below.
- `0001_init.sql` creates `groups`, `group_members`, and `slips.group_id`. A database created before groups existed has
  the old `slips` shape, so delete it and let the migrations rebuild.
- `0002_google_identity.sql` rebuilds `users` in its transaction with the SQLite 12-step method and
  `PRAGMA defer_foreign_keys = ON`, so the drop and rename keep every child row valid. Existing rows keep their `id`,
  name, color, home book, active flag, and creation time, and come back with no Google identity.
- `0003_api_archive.sql` creates the two archive tables and their two indexes. It changes no existing table.
- `0004_odds_links.sql` adds nullable `link` and `sid` columns to `odds`. On an existing database every stored price
  keeps its row and gets NULL links until the next sync fills them.
- `0005_odds_event_sid.sql` adds a nullable `event_sid` column to `odds`. It holds the bookmaker block's `sid`, the
  book's own ID for the event. Existing rows get NULL until the next sync.
- `0007_props_research.sql` creates `roster_players` and `player_gamelogs` for ESPN NFL team rosters and athlete game
  logs.
- `0008_leg_votes.sql` creates `leg_votes`, one row per member per leg they voted on, cascading from `legs`. It changes
  no existing table.
- `0011_logos_portraits.sql` adds nullable `home_logo` and `away_logo` columns to `games` and a
  `headshot_url TEXT NOT NULL DEFAULT ''` column to `roster_players`.
- `0012_nflverse_signals.sql` creates `nflverse_player_ids`, `nflverse_team_weeks`, and `nflverse_player_weeks`.
- `0013_canonical_players.sql` runs `backfillCanonicalPlayersTx` inside the migration transaction: refreshes
  `roster_players.norm_name` (including `(TEAM)` tag stripping and accent folding), deduplicates colliding `odds` rows
  (preferring linked rows and richer `link`/`sid`/`event_sid` metadata, deleting losers before updating winners to
  canonical `player_name` and `team`), unifies unmatched casing per game, backfills `legs.player_id`, `legs.team`, and
  `legs.player_name`, and upserts auto-discovered `player_matches`.
- `0014_roster_injuries.sql` adds `injury_status TEXT NOT NULL DEFAULT ''` and `injury_date TEXT NOT NULL DEFAULT ''` to
  `roster_players`.
- `0015_research_context.sql` adds `games_json TEXT NOT NULL DEFAULT '[]'` to `player_gamelogs`, adds `opponent`,
  `player_name`, `position`, `pass_att`, `pass_yds`, `pass_tds`, `rush_yds`, `rush_tds`, `receptions`, `rec_yds`,
  `rec_tds`, and `kicker_pts` to `nflverse_player_weeks`, and creates `idx_nflverse_player_weeks_opp_pos`.
- `0017_slip_games.sql` creates `slip_games` (`slip_id`, `game_id`) with `idx_slip_games_slip_id` to store explicit
  eligible games for slips with `slate_scope = 'custom'`.
- `0018_live_game_state.sql` adds nullable `period`, `clock`, and `boxscore_json` columns to `games`.
- `0019_v2_opportunity_signals.sql` adds `exp_pass_yds`, `exp_rush_yds`, `exp_rec_yds`, `exp_receptions`,
  `exp_pass_tds`, `exp_rush_tds`, `exp_rec_tds`, `carry_share`, and `cpoe` to `nflverse_player_weeks`.
- `0020_push.sql` creates `push_subscriptions` (one browser endpoint per device, cascading from `users`, with a
  per-person lookup index) and `push_log` (dedupe reservations keyed by kind, slip, user, and key). It changes no
  existing table.
- `0021_reminder_tasks.sql` creates `reminder_tasks`, one row per slip whose kickoff reminder was enqueued. It changes
  no existing table.
- `0022_prune_bulk_archive.sql` deletes historical bulk-dataset rows from `api_responses` and deletes orphaned
  `api_bodies` rows (`sha256 NOT IN (SELECT body_sha256 FROM api_responses)`).
- `0023_reminder_checkpoints.sql` recreates `reminder_tasks` with `PRIMARY KEY (slip_id, lead_minutes)`, dropping
  pre-migration 20-minute rows so the next `Sync` schedules the `15m`, `5m`, `2m`, and `1m` checkpoints cleanly.
- `0024_wager_protection_fee.sql` adds `protection_fee_pct REAL NOT NULL DEFAULT 0` to `wagers` so saved wagers can
  record a non-refundable injury-protection surcharge percentage.
- `0026_slip_placed.sql` adds nullable `placed_at TEXT` to `slip_members` to track per-member bet placement
  independently of slip finalization, leaving `locked_at` as an unused legacy column.
- `0027_slip_share_token.sql` adds nullable `share_token TEXT` to `slips` with unique partial index
  `idx_slips_share_token ON slips(share_token) WHERE share_token IS NOT NULL` for public read-only slip sharing.
- `0028_player_name_aliases.sql` creates `nflverse_player_aliases` (`espn_id`, `norm_name`, `updated_at`) and
  `idx_nflverse_player_aliases_norm` for normalized nflverse player name alias lookups.
- `0030_eval_snapshots.sql` creates `eval_snapshots` (`scope_key`, `watermark`, `version`, `payload_json`,
  `computed_at`) to persist cached market-wide evaluation reports across cold starts.
- `0031_slip_risk_votes.sql` creates `slip_risk_votes`, one row per member per slip for their risk-tolerance vote
  (`safe`, `balanced`, `longshot`), cascading from `slips` (now an unused legacy table).
- `0032_schedule_skips.sql` creates `group_slip_schedule_skips` (`schedule_id`, `week_id`, `created_at`) with
  `PRIMARY KEY (schedule_id, week_id)`, `ON DELETE CASCADE` on both foreign keys, and `idx_schedule_skips_week_id` so
  deleted recurring slips stay skipped for that week.
- `0033_compact_archive_and_settled_data.sql` deletes unread archive rows (`espn:scoreboard`, `espn:gamelog:*`,
  `weather:*`), retains only `MAX(id)` per `espn:summary:*` key and the newest plus strictly pre-kickoff
  (`fetched_at < kickoff_utc`) `espn:roster:*` snapshots, prunes orphaned `api_bodies`, deletes `odds` and clears
  `games.injuries_json` for `FINAL` games before `MAX(weeks.id)`, and drops `lost_and_found`.
- `0034_live_prob_snapshots.sql` creates `live_prob_snapshots` (`slip_id`, nullable `leg_id`, `recorded_at`, `prob_bps`,
  `state`, `clock_label`) with `ON DELETE CASCADE` on both foreign keys and `idx_live_prob_snapshots_slip_time` on
  `(slip_id, recorded_at, id)`.
- `0035_leg_original_line.sql` adds nullable `original_line REAL` to `legs` so unplaced open or locked slips can record
  the prior line before a consensus or single-book move.
- `0036_live_prob_event_note.sql` adds nullable `event_note TEXT` to `live_prob_snapshots` to record a short play or
  settlement cause for a probability change.
- `0037_game_timeouts.sql` adds nullable `home_timeouts INTEGER` and `away_timeouts INTEGER` to `games` for live
  remaining timeouts.
- `0038_alt_lines.sql` rebuilds `odds` with `line_key` in the primary key and `is_alt` (backfilling canonical `line_key`
  and `is_alt = 0`), and adds `is_alt INTEGER NOT NULL DEFAULT 0` to `legs`.
- `0039_eval_game_cache.sql` creates `eval_game_cache` (`game_id`, `version`, `fingerprint`, `payload_gzip`,
  `updated_at`) to cache gzipped per-game evaluation payloads for incremental snapshot rebuilds.
- `0040_pickem.sql` creates `pickem_picks` (one straight-up winner pick per group, game, and user, cascading from
  `groups`) with `(group_id, week_id)` and `(group_id, result)` indexes.
- `0041_slip_modes_versus.sql` adds `mode`, `chance_rule`, `chance_min_pct`, and `chance_max_pct` to `slips` and
  `group_slip_schedules`, `ready_at` to `slip_members`, and `pick_hit_pct` to `legs`.
- `0042_notification_prefs.sql` creates `notification_prefs` (one row per person and alert type when the choice differs
  from the type's default), cascading from `users`. It changes no existing table.
- `0043_result_checks.sql` creates `result_checks`, one row per distinct kickoff time a timed results check was accepted
  for. It changes no existing table.
- `0044_prune_stale_odds.sql` deletes superseded `odds` rows whose `fetched_at` is older than the newest `fetched_at`
  for their `(game_id, is_prop)` sync bucket. It changes no table schema.
- `0045_draft_slips.sql` rebuilds `slips` on a single connection with `PRAGMA foreign_keys = OFF` (verified with
  `PRAGMA foreign_key_check` before commit) to widen `legs_per_member` from `1..5` to `1..20` for Single-Player drafts
  while preserving all child rows and recreating `idx_slips_schedule_id` and `idx_slips_share_token`.
- `0046_bankroll.sql` creates `bankroll_settings` and `bankroll_entries`, adds `created_at`/`updated_at` to `wagers`
  (empty on pre-0046 rows), and indexes `bankroll_entries` by user and `wagers.user_id`.
- `0047_roster_jersey.sql` adds `jersey TEXT NOT NULL DEFAULT ''` to `roster_players`.
- `0048_historical_lines.sql` creates `historical_lines` and `idx_historical_lines_game_market` to keep one compact
  primary closing line per settled game, market, team, and player after raw odds are pruned.
- `0049_leg_reasoning.sql` adds `conviction_tier`, `est_hit_pct`, `vegas_hit_pct`, `reason_tags`, `risk_tag`, and `take`
  to `legs` for optional pre-kickoff pick reasoning.
- `0050_drop_eval_cache_tables.sql` drops `eval_game_cache` and `eval_snapshots`. Market-wide eval reports now live in
  versioned GCS objects read by `eval.ReportCache`, so the SQLite caches and their tables are retired.
- `0051_research_advanced_stats.sql` adds defensive snaps, air yards, YAC, interceptions, expected interceptions, sacks,
  and explosive-play counts to `nflverse_player_weeks`, nullable `REAL` Next Gen Stats columns (`ngs_time_to_throw`
  through `ngs_yac_above_exp`), and sack/pass-rush totals to `nflverse_team_weeks`.
- `0052_line_movement.sql` creates `odds_history` and `leg_placement_snapshots` with lookup indexes for line-movement
  comparison and per-member placement history.
- `0053_rename_default_group_me.sql` renames existing default solo groups named "Just me" to "Me".
- `0054_team_colors.sql` adds nullable `home_color`, `home_alt_color`, `away_color`, and `away_alt_color` columns to
  `games`, holding the ESPN scoreboard's team colors as `#rrggbb` for leg-row portraits and jersey badges.
- `0055_wager_price_source.sql` adds `price_source` (`'legacy'`, `'book'`, or `'unknown'`, default `'legacy'`), nullable
  `straight_decimal`, and `straight_key` (default `''`) to `wagers` so every wager records where its odds came from and
  freezes its straight-math baseline at save time.
- Never edit an applied file. Add `0056_name.sql` and up.
- `PRAGMA user_version` on the database file is the only record of what ran.

## Tables

| Table             | Holds                                                        |
| ----------------- | ------------------------------------------------------------ |
| `groups`          | One club: its name, invite token, and creation time.          |
| `group_members`   | Which people belong to which group and when they joined.      |
| `users`           | People, their Google identity, avatar color, home book, and active flag. |
| `weeks`           | NFL weeks, keyed `season*1000 + season_type*100 + week_num`.  |
| `games`           | One row per ESPN event: teams, kickoff, venue, weather, scores, live clock, injuries, and box score. |
| `odds`            | Odds API prices and sportsbook deep links per game, book, market, and selection. |
| `odds_history`    | Deduplicated pre-kickoff primary odds snapshots for line movement. |
| `historical_lines` | One compact primary closing line per settled game, market, team, and player. |
| `nflverse_player_aliases` | Normalized nflverse player name variants keyed by ESPN athlete ID. |
| `nflverse_player_ids`   | Crosswalk mapping ESPN athlete IDs to nflverse GSIS and PFR IDs. |
| `nflverse_team_weeks`   | Weekly team offensive and defensive-allowed EPA, play volume, pass rate, sacks allowed, and defensive sacks/QB hits. |
| `nflverse_player_weeks` | Weekly player snaps (offense and defense), target/air-yards/carry share, WOPR, volume, total EPA, CPOE, expected opportunity, air yards, YAC, explosive plays, sacks, interceptions, opponent, position, box stats, and nullable Next Gen Stats. |
| `slips`           | One shared parlay per group per week, with status, `slate_scope` (`thursday`, `sunday_main`, `weekend`, `full_week`, `custom`), and result. |
| `group_slip_schedule_skips` | Per-week skip markers for recurring group slip schedules whose generated slip was deleted. |
| `slip_games`      | Explicit eligible games for `custom` one-off slips.          |
| `slip_members`    | Who is on a slip and when they marked it placed.             |
| `legs`            | Picks on a slip, with market, selection, line, odds, result, and optional reasoning. |
| `live_prob_snapshots` | Deduplicated live hit-chance snapshots per slip and leg (`prob_bps` 0–10000, state, clock label). |
| `leg_placement_snapshots` | Per-member book, line, price, and Hit chance for each leg when placed. |
| `leg_votes`       | Up and down votes members cast on each other's legs.          |
| `slip_risk_votes` | Legacy unused table (previously per-member risk-tolerance votes on a slip). |
| `bankroll_settings` | One private bankroll sizing and soft-limit config per user, with its `tracked_since` cutoff. |
| `bankroll_entries` | Private manual bankroll ledger: deposits, withdrawals, and balance adjustments. |
| `wagers`          | Optional stake, odds, boost, protection fee percentage, and timestamps per member per slip. |
| `player_matches`  | Odds player name to ESPN athlete ID, per team.                |
| `roster_players`  | ESPN NFL team rosters by athlete ID with normalized names and injury status. |
| `player_gamelogs` | ESPN athlete game logs, market stats, and per-game opponent metadata by athlete ID. |
| `activity`        | Human-readable slip history; `user_id` is NULL for system entries. |
| `push_subscriptions` | One browser push endpoint per device, its keys, and the person who owns it. |
| `push_log`        | Reservation rows that dedupe new slips, picks complete, slip grades, leg grades, and staged reminder notifications. |
| `notification_prefs` | Per-person alert-type overrides that differ from the defaults. |
| `reminder_tasks`  | Staged kickoff reminder checkpoints (`15m`, `5m`, `2m`, `1m`) enqueued per open slip. |
| `result_checks`   | Distinct kickoff times a timed results check was accepted for. |
| `sync_state`      | Last fetch time per outside data source, plus remaining odds credits. |
| `api_bodies`      | Raw external response bodies, gzipped and keyed by the SHA-256 of the uncompressed bytes. |
| `api_responses`   | One row per archived external call: source, key, redacted URL, status, time, and body hash. |
| `pickem_picks`    | Straight-up weekly Pick-Em winner picks scoped to `(group_id, game_id, user_id)`. |

## Users and identity

`users.name` is no longer unique. Google display names collide, so two people can share one, and `users_name` is a plain
case-insensitive index for lookups. A user's display name changes only by hand; sign-in never renames a linked row.

Three nullable columns hold the Google identity:

- `google_sub` is Google's stable subject and is unique. It is `NULL` for a history-import user who has not signed in.
- `email` is the verified Google address, unique and compared without case.
- `picture_url` is the Google profile picture. It refreshes on every sign-in.

`auth.SignIn` is the only writer of these columns. It links by `google_sub`, then by `email`, and otherwise creates a
user and their "Me" group. An unlinked row keeps its history when it gains an identity. See
[Access](../concepts/access.md) for the full resolution order.

`active` still turns a person off without deleting their slips and legs. `avatar_color` still comes from the fixed
palette, and a linked user keeps the color they already have.

## Groups and membership

A group is one club. `groups.name` is not unique; `invite_token` is unique and holds 32 lowercase hex characters, or 128
random bits. Resetting an invite replaces the token, which kills the old link.

`group_members` pairs a group with a user, with `joined_at` recording the order. Leaving deletes only that row, so the
person's legs stay on the group's slips. Every signed-in person belongs to at least one group: `auth.SignIn` creates the
"Me" group in the same transaction as a new user.

`slips.group_id` is `NOT NULL` and points at `groups`, so a slip always has a home. The unique key is
`(group_id, week_id, name)`, so two groups can both have "Week 9" in the same week. Weeks, games, odds, player matches,
and `sync_state` are global: every group reads the same slate and the same cached prices.

## DDL

The definitions below match `internal/db/migrations/`, which is the source of truth.

```sql
CREATE TABLE users (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL COLLATE NOCASE,
  avatar_color TEXT NOT NULL,                  -- Tailwind color name, e.g. 'sky'
  home_book    TEXT,                           -- Odds API bookmaker key; NULL = median
  active       INTEGER NOT NULL DEFAULT 1,
  created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  google_sub   TEXT UNIQUE,                    -- stable OpenID Connect subject
  email        TEXT UNIQUE COLLATE NOCASE,     -- verified Google email
  picture_url  TEXT                            -- Google profile picture
);
CREATE INDEX users_name ON users(name COLLATE NOCASE);

CREATE TABLE groups (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL,                  -- not unique
  invite_token TEXT NOT NULL UNIQUE,           -- 128-bit random, hex
  created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);

CREATE TABLE group_members (
  group_id  INTEGER NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
  user_id   INTEGER NOT NULL REFERENCES users(id),
  joined_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  PRIMARY KEY (group_id, user_id)
);

CREATE TABLE weeks (
  id          INTEGER PRIMARY KEY,             -- season*1000 + season_type*100 + week_num, e.g. 2026209
  season      INTEGER NOT NULL,
  season_type INTEGER NOT NULL,                -- 2 regular, 3 postseason
  week_num    INTEGER NOT NULL,
  UNIQUE (season, season_type, week_num)
);

CREATE TABLE games (
  id             TEXT PRIMARY KEY,             -- ESPN event ID
  week_id        INTEGER NOT NULL REFERENCES weeks(id),
  odds_event_id  TEXT UNIQUE,                  -- matched odds provider event ID (primary wins)
  home_team      TEXT NOT NULL,                -- ESPN abbreviation, e.g. 'BUF'
  away_team      TEXT NOT NULL,
  home_name      TEXT NOT NULL,                -- ESPN displayName, e.g. 'Buffalo Bills' (used for odds matching)
  away_name      TEXT NOT NULL,
  home_espn_id   TEXT NOT NULL,                -- ESPN team IDs (rosters)
  away_espn_id   TEXT NOT NULL,
  kickoff_utc    TEXT NOT NULL,                -- RFC 3339 UTC
  status         TEXT NOT NULL,                -- SCHEDULED, LIVE, FINAL
  venue_id       TEXT,
  venue_name     TEXT,
  is_indoor      INTEGER NOT NULL,
  temp_f         REAL,
  wind_mph       REAL,
  wind_gust_mph  REAL,
  precip_in      REAL,
  home_score     INTEGER,
  away_score     INTEGER,
  injuries_json  TEXT,                         -- raw ESPN injuries block
  updated_at     TEXT NOT NULL,
  home_logo      TEXT,                         -- ESPN team logo URL (https:// only)
  away_logo      TEXT,                         -- ESPN team logo URL (https:// only)
  home_color     TEXT,                         -- ESPN primary team color as #rrggbb; NULL when absent
  home_alt_color TEXT,                         -- ESPN alternate team color as #rrggbb; NULL when absent
  away_color     TEXT,                         -- ESPN primary team color as #rrggbb; NULL when absent
  away_alt_color TEXT,                         -- ESPN alternate team color as #rrggbb; NULL when absent
  period         INTEGER,                      -- live quarter/OT period; NULL unless LIVE
  clock          TEXT,                         -- live display clock or break label; NULL unless LIVE
  situation      TEXT,                         -- live possession/down/distance/spot; NULL unless LIVE
  home_timeouts  INTEGER,                      -- live remaining home timeouts (0..3); NULL unless LIVE
  away_timeouts  INTEGER,                      -- live remaining away timeouts (0..3); NULL unless LIVE
  boxscore_json  TEXT                          -- marshaled espn.BoxScore JSON while LIVE
);
CREATE INDEX games_week ON games(week_id, kickoff_utc);

CREATE TABLE nflverse_player_ids (
  espn_id    TEXT PRIMARY KEY,
  gsis_id    TEXT NOT NULL,
  pfr_id     TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL                     -- RFC 3339 UTC
);
CREATE INDEX idx_nflverse_player_ids_gsis ON nflverse_player_ids(gsis_id);

CREATE TABLE nflverse_player_aliases (
  espn_id    TEXT NOT NULL,
  norm_name  TEXT NOT NULL,
  updated_at TEXT NOT NULL,                    -- RFC 3339 UTC
  PRIMARY KEY (espn_id, norm_name)
);
CREATE INDEX idx_nflverse_player_aliases_norm ON nflverse_player_aliases(norm_name);

CREATE TABLE nflverse_team_weeks (
  season               INTEGER NOT NULL,
  season_type          INTEGER NOT NULL,       -- 2 = regular, 3 = postseason
  week_num             INTEGER NOT NULL,
  team                 TEXT    NOT NULL,       -- ESPN abbreviation
  off_pass_epa         REAL    NOT NULL,
  off_rush_epa         REAL    NOT NULL,
  def_pass_epa_allowed REAL    NOT NULL,
  def_rush_epa_allowed REAL    NOT NULL,
  plays_per_game       REAL    NOT NULL,
  pass_rate            REAL    NOT NULL,
  sacks_suffered       INTEGER NOT NULL DEFAULT 0,
  def_sacks            REAL    NOT NULL DEFAULT 0,
  def_qb_hits          INTEGER NOT NULL DEFAULT 0,
  updated_at           TEXT    NOT NULL,       -- RFC 3339 UTC
  PRIMARY KEY (season, season_type, week_num, team)
);

CREATE TABLE nflverse_player_weeks (
  espn_id         TEXT    NOT NULL,
  season          INTEGER NOT NULL,
  season_type     INTEGER NOT NULL,            -- 2 = regular, 3 = postseason
  week_num        INTEGER NOT NULL,
  team            TEXT    NOT NULL,            -- ESPN abbreviation
  offense_snaps   INTEGER NOT NULL,
  offense_pct     REAL    NOT NULL,
  target_share    REAL    NOT NULL,
  air_yards_share REAL    NOT NULL,
  wopr            REAL    NOT NULL,
  carries         INTEGER NOT NULL,
  targets         INTEGER NOT NULL,
  total_epa       REAL    NOT NULL,
  rz_opps         INTEGER NOT NULL DEFAULT 0,
  updated_at      TEXT    NOT NULL,            -- RFC 3339 UTC
  opponent        TEXT    NOT NULL DEFAULT '', -- ESPN abbreviation
  player_name     TEXT    NOT NULL DEFAULT '',
  position        TEXT    NOT NULL DEFAULT '', -- QB, RB (FB/HB normalized), WR, TE, K
  pass_att        INTEGER NOT NULL DEFAULT 0,
  pass_yds        INTEGER NOT NULL DEFAULT 0,
  pass_tds        INTEGER NOT NULL DEFAULT 0,
  rush_yds        INTEGER NOT NULL DEFAULT 0,
  rush_tds        INTEGER NOT NULL DEFAULT 0,
  receptions      INTEGER NOT NULL DEFAULT 0,
  rec_yds         INTEGER NOT NULL DEFAULT 0,
  rec_tds         INTEGER NOT NULL DEFAULT 0,
  kicker_pts      INTEGER NOT NULL DEFAULT 0,  -- 3*fg_made + pat_made
  exp_pass_yds    REAL    NOT NULL DEFAULT 0,
  exp_rush_yds    REAL    NOT NULL DEFAULT 0,
  exp_rec_yds     REAL    NOT NULL DEFAULT 0,
  exp_receptions  REAL    NOT NULL DEFAULT 0,
  exp_pass_tds    REAL    NOT NULL DEFAULT 0,
  exp_rush_tds    REAL    NOT NULL DEFAULT 0,
  exp_rec_tds     REAL    NOT NULL DEFAULT 0,
  carry_share     REAL    NOT NULL DEFAULT 0,  -- player carries / team carries
  cpoe            REAL    NOT NULL DEFAULT 0,  -- passing_cpoe when present in nflverse
  defense_snaps   INTEGER NOT NULL DEFAULT 0,
  defense_pct     REAL    NOT NULL DEFAULT 0,
  pass_air_yards  INTEGER NOT NULL DEFAULT 0,
  pass_yac        INTEGER NOT NULL DEFAULT 0,
  pass_ints       INTEGER NOT NULL DEFAULT 0,
  exp_pass_ints   REAL    NOT NULL DEFAULT 0,
  sacks_suffered  INTEGER NOT NULL DEFAULT 0,
  rec_air_yards   INTEGER NOT NULL DEFAULT 0,
  rec_yac         INTEGER NOT NULL DEFAULT 0,
  pass_20         INTEGER NOT NULL DEFAULT 0,
  rush_20         INTEGER NOT NULL DEFAULT 0,
  rec_20          INTEGER NOT NULL DEFAULT 0,
  rec_40          INTEGER NOT NULL DEFAULT 0,
  ngs_time_to_throw REAL, ngs_aggressiveness REAL, ngs_intended_air_yards REAL, -- nullable Next Gen Stats
  ngs_stacked_box_pct REAL, ngs_ryoe_per_att REAL, ngs_rush_efficiency REAL,
  ngs_avg_separation REAL, ngs_avg_cushion REAL, ngs_yac_above_exp REAL,
  PRIMARY KEY (espn_id, season, season_type, week_num)
);
CREATE INDEX idx_nflverse_player_weeks_opp_pos
  ON nflverse_player_weeks (season, season_type, opponent, position, week_num DESC);

CREATE TABLE odds (
  game_id     TEXT NOT NULL REFERENCES games(id),
  book        TEXT NOT NULL,                   -- Odds API bookmaker key
  market_type TEXT NOT NULL,                   -- product.md market names
  team        TEXT NOT NULL DEFAULT '',        -- ESPN abbreviation; '' for TOTAL
  player_name TEXT NOT NULL DEFAULT '',        -- '' for game markets
  side        TEXT NOT NULL,                   -- TEAM, OVER, UNDER, YES
  line        REAL,                            -- NULL for ML and primary ANYTIME_TD; 1.5/2.5 for 2+/3+ TDs
  line_key    TEXT NOT NULL DEFAULT '',        -- canonical line text ('' for NULL, '0' for 0/-0)
  is_alt      INTEGER NOT NULL DEFAULT 0,      -- 1 for alternate prop lines and 2+/3+ TDs
  price       INTEGER NOT NULL,                -- American odds
  fetched_at  TEXT NOT NULL,
  link        TEXT,                            -- book's deep link for this outcome; NULL when none
  sid         TEXT,                            -- book's selection ID for this outcome; NULL when none
  event_sid   TEXT,                            -- book's own event ID; NULL when none
  PRIMARY KEY (game_id, book, market_type, team, player_name, side, line_key)
);

CREATE TABLE odds_history (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  game_id     TEXT NOT NULL REFERENCES games(id) ON DELETE CASCADE,
  book        TEXT NOT NULL,
  market_type TEXT NOT NULL,
  team        TEXT NOT NULL DEFAULT '',
  player_name TEXT NOT NULL DEFAULT '',
  side        TEXT NOT NULL,
  line_key    TEXT NOT NULL DEFAULT '',
  line        REAL,
  price       INTEGER NOT NULL,
  recorded_at TEXT NOT NULL
);
CREATE INDEX idx_odds_history_lookup
  ON odds_history (game_id, book, market_type, team, player_name, side, id);
CREATE INDEX idx_odds_history_game_time ON odds_history (game_id, recorded_at);

CREATE TABLE historical_lines (
  game_id     TEXT NOT NULL REFERENCES games(id) ON DELETE CASCADE,
  market_type TEXT NOT NULL,
  team        TEXT NOT NULL DEFAULT '',          -- ESPN abbreviation; '' for TOTAL
  player_id   TEXT NOT NULL DEFAULT '',          -- ESPN athlete ID when matched
  player_name TEXT NOT NULL DEFAULT '',
  line        REAL NOT NULL,                     -- consensus: DK/FD average, else book median
  dk_line     REAL,                              -- DraftKings closing line when present
  fd_line     REAL,                              -- FanDuel closing line when present
  captured_at TEXT NOT NULL,                     -- newest quoted fetched_at, RFC 3339 UTC
  PRIMARY KEY (game_id, market_type, team, player_name)
);
CREATE INDEX idx_historical_lines_game_market ON historical_lines (game_id, market_type);

CREATE TABLE slips (
  id              INTEGER PRIMARY KEY,
  group_id        INTEGER NOT NULL REFERENCES groups(id),
  week_id         INTEGER NOT NULL REFERENCES weeks(id),
  name            TEXT NOT NULL,
  legs_per_member INTEGER NOT NULL DEFAULT 2 CHECK (legs_per_member BETWEEN 1 AND 20),
  mode            TEXT NOT NULL DEFAULT 'coop' CHECK (mode IN ('coop', 'versus')),
  chance_rule     TEXT NOT NULL DEFAULT 'none' CHECK (chance_rule IN ('none', 'per_leg', 'ticket')),
  chance_min_pct  INTEGER CHECK (chance_min_pct IS NULL OR (chance_min_pct BETWEEN 1 AND 99)),
  chance_max_pct  INTEGER CHECK (chance_max_pct IS NULL OR (chance_max_pct BETWEEN 1 AND 99)),
  status          TEXT NOT NULL DEFAULT 'OPEN',     -- DRAFT, OPEN, LOCKED, GRADED
  result          TEXT NOT NULL DEFAULT 'PENDING',  -- PENDING, WON, LOST, PUSH
  created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  share_token     TEXT,                             -- lazy 128-bit hex capability token for GET /s/{token}
  UNIQUE (group_id, week_id, name)
);
CREATE UNIQUE INDEX idx_slips_share_token ON slips(share_token) WHERE share_token IS NOT NULL;

CREATE TABLE slip_games (
  slip_id INTEGER NOT NULL REFERENCES slips(id) ON DELETE CASCADE,
  game_id TEXT NOT NULL REFERENCES games(id),
  PRIMARY KEY (slip_id, game_id)
);

CREATE TABLE group_slip_schedule_skips (
  schedule_id INTEGER NOT NULL REFERENCES group_slip_schedules(id) ON DELETE CASCADE,
  week_id     INTEGER NOT NULL REFERENCES weeks(id) ON DELETE CASCADE,
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  PRIMARY KEY (schedule_id, week_id)
);
CREATE INDEX idx_schedule_skips_week_id ON group_slip_schedule_skips(week_id);

CREATE TABLE slip_members (
  slip_id   INTEGER NOT NULL REFERENCES slips(id) ON DELETE CASCADE,
  user_id   INTEGER NOT NULL REFERENCES users(id),
  locked_at TEXT,                              -- legacy unused column
  placed_at TEXT,                              -- RFC 3339 UTC; set when placed or wager saved
  ready_at  TEXT,                              -- RFC 3339 UTC; Versus pre-kickoff readiness
  PRIMARY KEY (slip_id, user_id)
);

CREATE TABLE legs (
  id          INTEGER PRIMARY KEY,
  slip_id     INTEGER NOT NULL REFERENCES slips(id) ON DELETE CASCADE,
  user_id     INTEGER NOT NULL REFERENCES users(id),
  game_id     TEXT REFERENCES games(id),       -- NULL only on past-week slips
  market_type TEXT NOT NULL,
  selection   TEXT NOT NULL,                   -- generated display text (free text for OTHER)
  team        TEXT,                            -- ESPN abbreviation
  player_name TEXT,
  player_id   TEXT,                            -- ESPN athlete ID when matched
  side          TEXT,                            -- TEAM, OVER, UNDER, YES
  line          REAL,
  original_line REAL,                            -- prior line before an unplaced consensus or single-book move
  is_alt        INTEGER NOT NULL DEFAULT 0,      -- 1 for alternate prop lines and 2+/3+ TDs
  odds          INTEGER NOT NULL DEFAULT -110,
  pick_hit_pct  INTEGER CHECK (pick_hit_pct IS NULL OR (pick_hit_pct BETWEEN 1 AND 99)),
  conviction_tier TEXT NOT NULL DEFAULT ''
    CHECK (conviction_tier IN ('', 'vibes', 'less', 'same', 'slight', 'strong', 'custom')),
  est_hit_pct   INTEGER CHECK (est_hit_pct IS NULL OR (est_hit_pct BETWEEN 1 AND 99)),
  vegas_hit_pct INTEGER CHECK (vegas_hit_pct IS NULL OR (vegas_hit_pct BETWEEN 1 AND 99)),
  reason_tags   TEXT NOT NULL DEFAULT '',      -- comma-separated allowlisted codes, up to 3
  risk_tag      TEXT NOT NULL DEFAULT ''
    CHECK (risk_tag IN ('', 'blowout', 'script', 'defense', 'injury_snap', 'td_variance')),
  take          TEXT NOT NULL DEFAULT '' CHECK (length(take) <= 140),
  result        TEXT NOT NULL DEFAULT 'PENDING', -- PENDING, NEEDS_GRADING, WON, LOST, PUSH, VOID
  graded_by   TEXT,                            -- 'auto' or a user name
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE INDEX legs_slip ON legs(slip_id);

CREATE TABLE leg_votes (
  leg_id     INTEGER NOT NULL REFERENCES legs(id) ON DELETE CASCADE,
  user_id    INTEGER NOT NULL REFERENCES users(id),
  value      INTEGER NOT NULL CHECK (value IN (-1, 1)), -- 1 up, -1 down; clearing deletes the row
  updated_at TEXT NOT NULL,
  PRIMARY KEY (leg_id, user_id)
);

-- legacy unused table; existing rows only cascade on slip deletion
CREATE TABLE slip_risk_votes (
  slip_id    INTEGER NOT NULL REFERENCES slips(id) ON DELETE CASCADE,
  user_id    INTEGER NOT NULL REFERENCES users(id),
  risk_mode  TEXT NOT NULL CHECK (risk_mode IN ('safe', 'balanced', 'longshot')),
  updated_at TEXT NOT NULL,
  PRIMARY KEY (slip_id, user_id)
);

CREATE TABLE bankroll_settings (
  user_id        INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  sizing_mode    TEXT NOT NULL DEFAULT 'kelly' CHECK (sizing_mode IN ('kelly', 'horizon')),
  base_unit_pct  REAL NOT NULL DEFAULT 5.0 CHECK (base_unit_pct BETWEEN 1 AND 25),
  horizon_period TEXT NOT NULL DEFAULT 'week' CHECK (horizon_period IN ('week', 'month', 'season')),
  bets_per_week  INTEGER NOT NULL DEFAULT 2 CHECK (bets_per_week BETWEEN 1 AND 20),
  limit_period   TEXT NOT NULL DEFAULT 'none' CHECK (limit_period IN ('none', 'week', 'month', 'season')),
  limit_kind     TEXT NOT NULL DEFAULT 'spend' CHECK (limit_kind IN ('spend', 'loss')),
  limit_amount   REAL CHECK (limit_amount IS NULL OR limit_amount > 0),
  tracked_since  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  updated_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);

CREATE TABLE bankroll_entries (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind       TEXT NOT NULL CHECK (kind IN ('deposit', 'withdrawal', 'adjustment')),
  amount     REAL NOT NULL CHECK (
    (kind = 'deposit' AND amount > 0) OR
    (kind = 'withdrawal' AND amount < 0) OR
    (kind = 'adjustment' AND amount != 0)
  ),
  note       TEXT NOT NULL DEFAULT '' CHECK (length(note) <= 120),
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE INDEX idx_bankroll_entries_user ON bankroll_entries(user_id, created_at DESC, id DESC);

CREATE TABLE wagers (
  slip_id            INTEGER NOT NULL REFERENCES slips(id) ON DELETE CASCADE,
  user_id            INTEGER NOT NULL REFERENCES users(id),
  book               TEXT,
  stake              REAL NOT NULL CHECK (stake > 0),
  odds               INTEGER NOT NULL,
  boost_pct          REAL NOT NULL DEFAULT 0,
  protection_fee_pct REAL NOT NULL DEFAULT 0,
  price_source       TEXT NOT NULL DEFAULT 'legacy' CHECK (price_source IN ('legacy', 'book', 'unknown')),
  straight_decimal   REAL,
  straight_key       TEXT NOT NULL DEFAULT '',
  created_at         TEXT NOT NULL DEFAULT '',   -- empty on pre-0046 rows
  updated_at         TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (slip_id, user_id)
);
CREATE INDEX idx_wagers_user ON wagers(user_id);

CREATE TABLE player_matches (
  odds_name       TEXT NOT NULL,               -- normalized name, see data-sources.md
  team            TEXT NOT NULL,               -- ESPN abbreviation
  espn_athlete_id TEXT NOT NULL,
  manual          INTEGER NOT NULL DEFAULT 0,  -- 1 = fixed by hand; never overwritten by matching
  PRIMARY KEY (odds_name, team)
);

CREATE TABLE roster_players (
  athlete_id    TEXT PRIMARY KEY,
  team          TEXT NOT NULL,
  espn_team_id  TEXT NOT NULL,
  full_name     TEXT NOT NULL,
  norm_name     TEXT NOT NULL,
  position      TEXT NOT NULL DEFAULT '',
  jersey        TEXT NOT NULL DEFAULT '',       -- ESPN uniform number (digits only, up to 4 chars)
  updated_at    TEXT NOT NULL,
  headshot_url  TEXT NOT NULL DEFAULT '',       -- ESPN athlete headshot URL (https:// only)
  injury_status TEXT NOT NULL DEFAULT '',       -- ESPN roster injury status (e.g. 'Out', 'Questionable')
  injury_date   TEXT NOT NULL DEFAULT ''        -- ESPN roster injury report timestamp
);
CREATE INDEX roster_players_team_norm ON roster_players(team, norm_name);

CREATE TABLE player_gamelogs (
  athlete_id   TEXT PRIMARY KEY,
  games_played INTEGER NOT NULL DEFAULT 0,
  stats_json   TEXT NOT NULL DEFAULT '{}',
  updated_at   TEXT NOT NULL,
  games_json   TEXT NOT NULL DEFAULT '[]'      -- JSON array of GameLogEntry, most recent first
);

CREATE TABLE activity (
  id         INTEGER PRIMARY KEY,
  slip_id    INTEGER NOT NULL REFERENCES slips(id) ON DELETE CASCADE,
  user_id    INTEGER REFERENCES users(id),     -- NULL for system entries (e.g. auto-grading)
  message    TEXT NOT NULL,
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE INDEX activity_slip ON activity(slip_id, id DESC);

CREATE TABLE push_subscriptions (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  endpoint   TEXT NOT NULL UNIQUE,           -- browser push endpoint; one per device
  p256dh     TEXT NOT NULL,                  -- browser public key, base64url
  auth       TEXT NOT NULL,                  -- browser auth secret, base64url
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
CREATE INDEX push_subscriptions_user ON push_subscriptions(user_id, created_at);

CREATE TABLE push_log (
  kind    TEXT NOT NULL,                     -- graded | leg_graded | new_slip | all_picks_in | reminder
  slip_id INTEGER NOT NULL,
  user_id INTEGER NOT NULL DEFAULT 0,        -- 0 for a slip-wide row
  "key"   TEXT NOT NULL DEFAULT '',          -- per-kind discriminator, e.g. legID:RESULT or 15m
  sent_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  PRIMARY KEY (kind, slip_id, user_id, "key")
);

CREATE TABLE notification_prefs (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind    TEXT NOT NULL,                     -- alert kind, e.g. ready or friend_pick
  enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
  PRIMARY KEY (user_id, kind)
);

CREATE TABLE reminder_tasks (
  slip_id       INTEGER NOT NULL REFERENCES slips(id) ON DELETE CASCADE,
  lead_minutes  INTEGER NOT NULL,
  start_utc     TEXT NOT NULL,               -- RFC 3339 UTC; the slip's first kickoff
  scheduled_at  TEXT NOT NULL,               -- RFC 3339 UTC; start minus the reminder lead
  updated_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  PRIMARY KEY (slip_id, lead_minutes)
);

CREATE TABLE result_checks (
  kickoff_utc  TEXT PRIMARY KEY,             -- RFC 3339 UTC
  scheduled_at TEXT NOT NULL,                -- RFC 3339 UTC; kickoff + first delay
  updated_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);

CREATE TABLE sync_state (
  source                 TEXT PRIMARY KEY,     -- see data-sources.md "Sources"
  fetched_at             TEXT NOT NULL,
  odds_credits_remaining INTEGER               -- set by Odds API sources only
);

CREATE TABLE api_bodies (
  sha256   TEXT PRIMARY KEY,     -- hex of the uncompressed body
  encoding TEXT NOT NULL,        -- 'gzip'
  size     INTEGER NOT NULL,     -- uncompressed bytes
  body     BLOB NOT NULL
);

CREATE TABLE api_responses (
  id                INTEGER PRIMARY KEY,
  source            TEXT NOT NULL,       -- espn | weather | odds
  key               TEXT NOT NULL,       -- sync_state source key, or host+path
  method            TEXT NOT NULL,
  url               TEXT NOT NULL,       -- apiKey redacted
  status            INTEGER NOT NULL,
  fetched_at        TEXT NOT NULL,
  duration_ms       INTEGER NOT NULL,
  body_sha256       TEXT NOT NULL REFERENCES api_bodies(sha256),
  credits_remaining INTEGER,             -- x-requests-remaining, odds only
  credits_used      INTEGER,             -- x-requests-last, odds only
  CHECK (status BETWEEN 200 AND 299)
);
CREATE INDEX api_responses_key ON api_responses(key, fetched_at);
CREATE INDEX api_responses_source ON api_responses(source, fetched_at);

CREATE TABLE live_prob_snapshots (
  id          INTEGER PRIMARY KEY,
  slip_id     INTEGER NOT NULL REFERENCES slips(id) ON DELETE CASCADE,
  leg_id      INTEGER REFERENCES legs(id) ON DELETE CASCADE, -- NULL for combined slip
  recorded_at TEXT NOT NULL,                                 -- RFC 3339 UTC
  prob_bps    INTEGER NOT NULL CHECK (prob_bps BETWEEN 0 AND 10000),
  state       TEXT NOT NULL,
  clock_label TEXT NOT NULL DEFAULT '',
  event_note  TEXT
);
CREATE INDEX idx_live_prob_snapshots_slip_time ON live_prob_snapshots (slip_id, recorded_at, id);

CREATE TABLE leg_placement_snapshots (
  slip_id     INTEGER NOT NULL REFERENCES slips(id) ON DELETE CASCADE,
  user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  leg_id      INTEGER NOT NULL REFERENCES legs(id) ON DELETE CASCADE,
  book        TEXT NOT NULL DEFAULT '',
  line        REAL,
  price       INTEGER NOT NULL,
  hit_pct     INTEGER CHECK (hit_pct IS NULL OR (hit_pct BETWEEN 1 AND 99)),
  placed_at   TEXT NOT NULL,
  PRIMARY KEY (slip_id, user_id, leg_id)
);
CREATE INDEX idx_leg_placement_snapshots_user_slip ON leg_placement_snapshots (slip_id, user_id);

CREATE TABLE pickem_picks (
  id          INTEGER PRIMARY KEY,
  group_id    INTEGER NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
  week_id     INTEGER NOT NULL REFERENCES weeks(id),
  game_id     TEXT NOT NULL REFERENCES games(id),
  user_id     INTEGER NOT NULL REFERENCES users(id),
  picked_team TEXT NOT NULL,
  result      TEXT NOT NULL DEFAULT 'PENDING' CHECK (result IN ('PENDING', 'WON', 'LOST', 'PUSH')),
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  UNIQUE (group_id, game_id, user_id)
);
CREATE INDEX idx_pickem_picks_group_week ON pickem_picks(group_id, week_id);
CREATE INDEX idx_pickem_picks_group_result ON pickem_picks(group_id, result);
```

## API archive

`api_responses` holds one row per archived external call. `body_sha256` points at `api_bodies`, where the body is
gzipped and stored once per distinct uncompressed payload. A source that polls on a schedule and returns the same JSON
adds a response row but no second body. `odds:*` and `espn:roster:*` rows are append-only; `espn:summary:*` writes
insert a new row with a larger `id`, delete older rows for the same key, and delete any now-unreferenced `api_bodies`
row in the same transaction. Unread keys (`espn:scoreboard`, `espn:gamelog:*`, `weather:*`) are not archived.

Both writes happen in one transaction, so a response row never points at a missing body. `status` only ever holds a 2xx
code, and `url` has The Odds API's `apiKey` value replaced by `REDACTED`. `credits_remaining` and `credits_used` are set
for `source = 'odds'` and stay `NULL` for the other sources. See [Archive](../concepts/archive.md) for what is kept and
how to read it.

## Conventions

- Timestamps are RFC 3339 UTC text. Parse them with `time.RFC3339`.
- Booleans are `INTEGER` 0/1.
- `api_bodies.body` is gzipped unless `encoding` says otherwise. Decompress it before treating it as JSON.
- A leg's kickoff lock comes from `games.kickoff_utc`; it is not stored.
- `odds.link`, `odds.sid`, and `odds.event_sid` belong to the outcome row, so they refresh in the same upsert as
  `price`. All stay NULL when the book returned no deep link or event ID; a missing link is normal. `event_sid` is the
  bookmaker block's own ID for the event, used by DraftKings' combined event-page link.
- `nflverse_player_ids`, `nflverse_player_aliases`, `nflverse_team_weeks`, and `nflverse_player_weeks` hold global
  season rows keyed by ESPN IDs and team abbreviations. Syncs upsert them idempotently and move `updated_at` only when a
  stored value changes (or when a new `(espn_id, norm_name)` alias is inserted), filtering retired players
  (`last_season` before `season - 1`) and pruning stale rows from `nflverse_player_ids` and `nflverse_player_aliases` in
  the same transaction. `nflverse_player_weeks` also stores derived `carry_share`, optional `cpoe`, air yards, YAC,
  explosive plays, sacks, interceptions, defensive snaps, and fail-soft `ff_opportunity` expected volume/TD/interception
  metrics (all `0` when absent), plus fail-soft Next Gen Stats columns that stay `NULL` only when a week has no NGS row
  or no prior stored value; a later feed outage carries stored values forward. `nflverse_team_weeks` stores sack,
  defensive-sack, and QB-hit totals alongside EPA, pace, and pass rate.
- A slip's reference odds are not stored; any view that shows them computes them.
- `leg_votes` holds only cast votes. Clearing one deletes its row, and deleting a leg cascades. A vote changes no slip
  or leg field and writes no activity entry.
- `legs.conviction_tier`, `est_hit_pct`, `vegas_hit_pct`, `reason_tags`, `risk_tag`, and `take` hold optional
  pre-kickoff reasoning. Saving an estimate stores the server-resolved Vegas chance in `vegas_hit_pct`; tier chips are
  recomputed from that chance, `vibes` and cleared reasoning leave both percentages NULL, and changing the canonical
  pick clears all six fields. Reasoning edits keep votes, `placed_at`, and activity untouched.
- `slip_risk_votes` remains in SQLite as an inert legacy table (matching `slip_members.locked_at`). The risk-vote routes
  and handlers are removed; existing rows only cascade on slip deletion.
- `push_subscriptions.endpoint` is unique. Saving an endpoint that exists reassigns it to the caller and refreshes its
  keys and `created_at`; each person keeps at most 10, and older rows are dropped past the cap. Rows cascade with their
  user, and a push service's `404` or `410` deletes one.
- `push_log` exists for dedupe: a sender writes a row with `INSERT OR IGNORE` before it sends and sends only when the
  insert was new. `user_id` is `0` for a slip-wide event. Slip grades write `kind=graded` with an empty `key`; leg
  grades write `kind=leg_graded` with `key={legID}:{result}`; new-slip alerts write `kind=new_slip` per slip;
  all-picks-in alerts write `kind=all_picks_in` per slip; reminders write `kind=reminder` with the person's `user_id`
  and `key={lead}m`, so each person gets at most one send per checkpoint per slip.
- `notification_prefs` keeps a row only when a person's choice differs from the alert type's default; saving the default
  again deletes the row, so a later default change reaches anyone who never chose. `kind` is one of `new_slip`,
  `reminder`, `ready`, `my_result`, `friend_pick`, or `friend_leg`, and rows cascade with their user.
- `reminder_tasks` holds up to four rows per open slip (`lead_minutes` in `15`, `5`, `2`, `1`), keyed by
  `(slip_id, lead_minutes)` and cascading with `slips`. `start_utc` is the slip's fixed first kickoff and `scheduled_at`
  is `start_utc` minus `lead_minutes`. A row is written only after the scheduler accepts the task or reports that it
  already exists, so a failed enqueue leaves no row and the next sync retries. `updated_at` moves when the start
  changes.
- `result_checks` holds one row per distinct kickoff time a first results check was accepted for, keyed by
  `kickoff_utc`; `scheduled_at` is `kickoff_utc` plus 3 hours 15 minutes. A moved kickoff adds a row instead of deleting
  the old one, so the old task finds nothing pending and stops. A row is written only after the scheduler accepts the
  task or reports that it already exists.
- `push_subscriptions` accepts only `https` endpoints on a known browser push host. `internal/push` checks that before
  the store sees a row.
- `slips.status` and `slips.result` stay in step with finalize/reopen and leg-result changes. Uncommitted Single-Player
  drafts use `status = 'DRAFT'` and reserved name `__draft__:<user_id>`. Listing, reminder, results check, live-game
  polling, Record Book, and share-token queries exclude `DRAFT` rows, and `PruneSettledWeeks` deletes abandoned drafts
  from prior all-`FINAL` weeks.
- `slips.legs_per_member` allows `1..20` in SQLite for committed Single-Player drafts; Co-Op and Versus creation and
  settings forms cap at `1..5`.
- `slip_members.placed_at` records when a member marked a non-`OPEN` slip placed (or saved a wager on one); leg
  mutations on a reopened slip clear `placed_at` across all members. `locked_at` remains in SQLite as an unused legacy
  column.
- `bankroll_settings` and `bankroll_entries` are private to one user and never tied to a group. `tracked_since` is set
  when a user first saves settings or logs an entry and never moves; only wagers whose non-empty `created_at` is at or
  after it count toward the balance and limits. `UpsertWager` preserves `created_at` on edits and moves `updated_at`.
- `groups`, `group_members`, `slips`, and the rows that hang off a slip are scoped to one group. Weeks, games, odds,
  nflverse signals, player matches, rosters, player game logs, and `sync_state` are global.
- `roster_players` stores team roster athletes with `norm_name` (`NormalizePlayerName(full_name)`, accent-folded and
  stripped of punctuation, trailing suffixes, and parenthetical tags) for fast matching, `jersey` (digits-only uniform
  number, `''` when missing), `headshot_url` (`''` when missing), and `injury_status` / `injury_date` (`''` when
  healthy; cleared automatically on roster sync when ESPN returns no injuries).
- `odds.player_name` stores the canonical `roster_players.full_name` when matched (with trailing `(TEAM)` tags stripped)
  or a batch-unified spelling when unmatched; `odds.team` stores the matched team or valid `(TEAM)` tag hint.
- `games.home_logo` / `away_logo` store validated `https://` ESPN logo URLs (`NULL` when missing). `games.period`,
  `clock`, `situation`, `home_timeouts`, and `away_timeouts` are populated only while `LIVE` (`NULL` otherwise).
- `player_gamelogs.stats_json` stores parsed season market values as a JSON map of float arrays, ordered most recent
  first; `games_json` stores the aligned `espn.GameLogEntry` array (`eventId`, `week`, `opponent`, `atVs`, `result`,
  `score`).
- `player_matches` maps normalized sportsbook player names and teams to ESPN athlete IDs (`manual = 1` is never
  overwritten).
- `games.injuries_json` stores raw ESPN injuries JSON; `games.boxscore_json` stores marshaled `espn.BoxScore` JSON while
  `LIVE` (preserved when `SetGameSummary` is called with `nil`). `PruneSettledWeeks` first snapshots primary
  (`is_alt = 0`) closing lines with a non-null `line` into `historical_lines`, then deletes `odds`, clears
  `injuries_json`, and deletes `DRAFT` slips for prior all-`FINAL` weeks, leaving `boxscore_json` and the current week
  intact.
- `historical_lines` keeps the newest quote per book and side for each `(game_id, market_type, team, player_name)`,
  stores `dk_line`/`fd_line` when present, and uses their average or the median across books for `line`.
  `oddsync.BackfillHistoricalLinesFromArchive` is a best-effort idempotent backfill from archived `odds:*` responses,
  run once per database behind the persisted `historical_lines:backfill` `sync_state` marker and skipping settled games
  that already have rows.
- An invite token or `slips.share_token` is a bearer secret; do not log or echo it in errors. `EnsureSlipShareToken`
  lazily generates a 32-char lowercase hex token via an atomic `WHERE share_token IS NULL` update.
- `live_prob_snapshots` stores hit-chance history in basis points (`0..10000`) with `leg_id IS NULL` for the combined
  slip and cascading deletes. The first write seeds a `SCHEDULED` pre-game anchor; later writes deduplicate unless
  probability moves `>= 100` bps or `state` changes. Nullable `event_note` records a short movement cause.
- `odds_history` records deduplicated pre-kickoff `is_alt = 0` snapshots during `Store.UpsertOdds` for `SCHEDULED` games
  whose incoming `fetched_at` is before `kickoff_utc` and whose price is nonzero, inserting only the first-seen quote or
  a changed line/price for a selection. It adds no paid API calls, and `PruneSettledWeeks` deletes it alongside `odds`.
- `leg_placement_snapshots` holds each member's placed leg quote keyed by `(slip_id, user_id, leg_id)`, cascading from
  slips, users, and legs. `sandbox.Clear` and prodclone rewind clean it alongside `odds_history`.
