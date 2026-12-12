# Design: Cold-start optimization and archive compaction

## Key decisions

- **Approach:** Stop archiving unread sources (`espn:scoreboard`, `espn:gamelog:*`, `weather:*`), retain only the single
  latest `espn:summary:{gameID}` row per game (with a monotonic `MAX(id)` eval watermark) and pre-kickoff
  `espn:roster:*` snapshots, prune prior-week `FINAL` `odds` rows and `games.injuries_json`, filter retired historical
  players from `nflverse` `players.csv`, drop leftover `lost_and_found`, flatten `deploy/litestream.yml` levels and
  tighten snapshot/retention cadence, and document Cloudflare WAF scanner-blocking rules. Ruled out `min-instances=1`
  (breaks free-tier budget), splitting `api_bodies` into a separate store (adds a second persistence path), dropping
  `-integrity-check quick` (only 76 ms), and GCS bucket lifecycle deletion rules on Litestream prefixes (risks breaking
  the LTX restore chain).
- **Touches:** `internal/ingest/archive/transport.go`, `internal/db/archive.go`, `internal/db/eval_snapshots.go`,
  `internal/db/migrations/0033_compact_archive_and_settled_data.sql`, `internal/ingest/nflverse/players.go`,
  `internal/refresh/nflverse.go`, `internal/refresh/sources.go`, `deploy/litestream.yml`, `deploy/entrypoint.sh`,
  `docs/concepts/archive.md`, `docs/concepts/persistence.md`, `docs/runbooks/custom-domain.md`, and
  `docs/runbooks/deploy.md`. Must not change paid odds API credit floors/schedules, Record Book grading math, analyzer
  rules, or sandbox replay fixture URLs.
- **Done when:** After migration `0033` and a one-time production `VACUUM`, `parlay.db` drops from 142 MB to under 20 MB
  while Record Book replay and Market-wide eval produce identical results; the Litestream GCS bucket drops from 2.49 GiB
  to under 200 MiB; cold starts stay under ~2–4s without a 24-hour sawtooth; and Cloudflare blocks scanner paths before
  they wake Cloud Run.

## Context

Inspection of production logs (54 cold starts, Dec 9–12), GCS (`gs://parlay-club-parlay-litestream-east1/parlay.db`),
and a restored copy of the live database (`142 MB`) shows three interlocking bottlenecks:

1. **Archive and historical table bloat (`142 MB` total):**
   - `api_bodies` (`113.7 MB`) + `api_responses` (`1.1 MB`) + indexes = **115.5 MB (81%)**. Every production reader in
     `internal/eval/loader.go` and `internal/replay/replay.go` reads only:
     - `odds:lines`, `odds:props:{gameID}`, `odds:theoddsapi` (`5.1 MB` total, kept in full),
     - `LatestAPIResponse(espn:summary:{gameID})` (one row per game; currently 1,950 bodies / `58.2 MB` from 20s live
       polling),
     - `LatestAPIResponseBefore(espn:roster:{teamID}, game.Kickoff)` (one pre-kickoff row per team per game; currently
       610 bodies / `14.3 MB`).
     - Zero callers read `espn:scoreboard` (`17.6 MB`), `espn:gamelog:*` (`0.37 MB`), or `weather:*` (`0.06 MB`).
   - `odds` + `sqlite_autoindex_odds_1` = **12.1 MB** (`74,856` rows; `69,662` / 93% are on `FINAL` games).
   - `nflverse_player_ids` (`18,319` rows) + `nflverse_player_aliases` (`21,945` rows) = **3.6 MB**, populated from all
     historical rows in `players.csv` (which carries a `last_season` column).
   - `lost_and_found` (`2.9 MB`, 290 leftover Nov 30 recovery rows) and `games.injuries_json` (`0.88 MB` across 72
     games).
2. **Litestream L1/L2/L3 amplification (`2.49 GiB` in GCS, 4.5s → 28.2s cold starts):**
   - `deploy/entrypoint.sh` runs `litestream restore` followed by `litestream replicate`. Without local LTX state,
     `litestream replicate` sees `db_txid=0` behind `replica_txid` and uploads a full ~125 MiB L0/L1 file on every cold
     start.
   - `deploy/litestream.yml` defines three intermediate levels (`15m`, `1h`, `24h`) plus `snapshot: 24h`, keeping
     **21 full-DB copies** (`1,465 MiB` in L1, `723 MiB` in L2, `232 MiB` in L3, `125 MiB` in L9) alive at once.
3. **Watermark coupling:** `internal/db/eval_snapshots.go` (`EvalWatermark`) uses
   `COUNT(*) FROM api_responses WHERE key >= 'espn:summary:' AND key < 'espn:summary;'`. Replacing
   `espn:summary:{gameID}` in place would keep `COUNT(*)` unchanged unless switched to `MAX(id)`.

```mermaid
flowchart LR
  subgraph CurrentDB["Current parlay.db (142 MB)"]
    AB["api_bodies: 113.7 MB<br/>(58 MB live summaries, 18 MB scoreboards,<br/>14 MB rosters, 5 MB odds)"]
    OD["odds + index: 12.1 MB<br/>(93% FINAL games)"]
    NV["nflverse_* + indexes: 7.7 MB<br/>(18.3k historical players)"]
    LF["lost_and_found: 2.9 MB"]
    REST["games, slips, users, etc.: ~5.6 MB"]
  end
```

## Approach

### 1. Scoped archiving, replace-latest summaries, and monotonic watermark

- **Filter at `archive.Transport` (`internal/ingest/archive/transport.go`):**
  - Keep request timing/status logging for every call, but skip `SaveAPIResponse` for keys that replay and eval never
    read: `espn:scoreboard`, prefix `espn:gamelog:`, and prefix `weather:`.
  - Continue archiving `odds:*`, `espn:summary:*`, and `espn:roster:*`.
- **Replace-latest for `espn:summary:*` (`internal/db/archive.go`):**
  - Inside `SaveAPIResponse`'s transaction, when `strings.HasPrefix(record.Key, "espn:summary:")`, after inserting the
    new `api_bodies` + `api_responses` row (getting a strictly larger `INTEGER PRIMARY KEY` `id`), delete older
    `api_responses` rows for the same `key` (`WHERE key = ? AND id < ?`) and delete any now-unreferenced `api_bodies`
    rows for the deleted hashes.
  - Because `INTEGER PRIMARY KEY` grows monotonically on each insert, every new summary write advances `MAX(id)`.
- **Monotonic eval watermark (`internal/db/eval_snapshots.go`):**
  - Change the fourth subquery in `EvalWatermark` from `COUNT(*)` to `COALESCE(MAX(id), 0)` for
    `key >= 'espn:summary:' AND key < 'espn:summary;'`. Updating a game's summary in place still invalidates
    `eval_snapshots` reliably.

```mermaid
flowchart LR
  RESP["2xx HTTP response"] --> LOG["archive.Transport<br/>logs timing + status"]
  LOG -->|"espn:scoreboard / gamelog / weather"| SKIP["Skip DB write"]
  LOG -->|"odds:* / espn:roster:*"| APPEND["SaveAPIResponse<br/>(append row)"]
  LOG -->|"espn:summary:{id}"| REPLACE["SaveAPIResponse<br/>(insert new id, delete older rows + orphan body)"]
  REPLACE --> WM["EvalWatermark<br/>uses MAX(id)"]
```

### 2. Live-line write guard, active-player `nflverse` filter, and settled-game pruning

- **Skip started games in `rowsForLines` (`internal/refresh/sources.go`):**
  - In `rowsForLines`, skip any matched game where `game.Status != db.GameScheduled || !now.Before(game.Kickoff)`.
    Flat-rate `/odds` API calls still cost the same, and `odds` stops churning live lines for in-progress games while
    later games in the week remain open.
- **Filter retired players on `nflverse` ingest (`internal/ingest/nflverse/players.go`,
  `internal/refresh/nflverse.go`):**
  - Add `"last_season"` to `optionalPlayerColumns` and `LastSeason int` to `nflverse.Player` (using `parseOptionalInt`,
    defaulting to `0` when absent so synthetic fixtures stay valid).
  - In `syncNFLverse`, filter `players` to `p.LastSeason == 0 || p.LastSeason >= week.Season-1` before building
    `nflverse_player_ids` and `nflverse_player_aliases`, and prune stale rows not in the active set (or replace inside
    the existing `syncNFLverse` transaction).
- **Ongoing settled-week cleanup (`internal/refresh`):**
  - When a pass sees a current week `week.ID` and prior weeks exist with `FINAL` games, run a lightweight cleanup query
    (bounded to prior weeks where every game is `FINAL`) that deletes `odds` rows and clears `injuries_json = NULL` on
    those settled prior-week games. Current-week games and `boxscore_json` stay untouched.

### 3. One-time compaction migration (`0033_compact_archive_and_settled_data.sql`)

Add `internal/db/migrations/0033_compact_archive_and_settled_data.sql` (idempotent SQL, runs once on deploy):

1. Delete `api_responses` where `key = 'espn:scoreboard' OR key LIKE 'espn:gamelog:%' OR key LIKE 'weather:%'`.
2. Delete superseded `espn:summary:*` rows, keeping only `MAX(id)` per `key`.
3. Delete superseded `espn:roster:*` rows, keeping:
   - for each `games` row and each of its teams, the latest `api_responses.id` with `fetched_at <= games.kickoff` under
     both key shapes replay tries (`espn:roster:{home_espn_id}` / `{away_espn_id}`, then the team abbreviation), AND
   - the single latest `api_responses.id` per `espn:roster:*` key overall.
4. Delete orphaned `api_bodies` (`WHERE sha256 NOT IN (SELECT body_sha256 FROM api_responses)`).
5. Delete `odds` rows and set `injuries_json = NULL` for `FINAL` games whose `week_id < (SELECT MAX(id) FROM weeks)`.
6. `DROP TABLE IF EXISTS lost_and_found;`

*(SQLite `VACUUM` cannot run inside a migration transaction; the deploy runbook documents the one-time post-deploy
`VACUUM` + Litestream snapshot cutover so freed pages are reclaimed on disk and in GCS.)*

### 4. Litestream compaction flattening, restore handoff, and Cloudflare WAF

- **`deploy/litestream.yml`:**
  - Remove the redundant `24h` L3 compaction level (`levels: [15m, 1h]`).
  - Set `snapshot.interval: 2h` and `snapshot.retention: 12h` so restore chains stay short (at most a few small L1/L2
    deltas over a recent L9 snapshot) and GCS never stacks days of old tiers.
- **`deploy/entrypoint.sh`:**
  - Keep the explicit `litestream restore -integrity-check quick` before `replicate`. Tested with Litestream 0.5.20 and
    a `file://` replica over two cold starts: `replicate -restore-if-db-not-exists` also writes a full-database L0,
    because a restored file has no local WAL, Litestream cannot prove WAL continuity ("wal salt reset"), and it
    snapshots regardless of the restored TXID. The flag also skips the integrity check, so it buys nothing. A comment in
    `entrypoint.sh` records this so nobody re-tries it as an optimization.
- **Cloudflare WAF (`docs/runbooks/custom-domain.md`):**
  - Add a concrete free-tier Cloudflare WAF Custom Rule expression blocking scanner paths (`wp-includes`,
    `wp-login.php`, `wp-json`, `xmlrpc.php`, `.env`, `.git`, `service-account.json`, `.php`) at the edge before traffic
    reaches Cloud Run.

```mermaid
flowchart LR
  SCAN["Bot / Scanner<br/>(/wp-*, /.env, /.git*)"] -->|"Blocked (403)"| CF["Cloudflare WAF"]
  USER["Club Member"] --> CF --> CR["Cloud Run cold start"]
  CR --> LS["Litestream restore<br/>(~15–20 MB L9 + small L1/L2)"]
  LS --> APP["Go server (<0.1s boot)"]
```

## Verification

- **Unit & race tests:** `go test -race ./...` and `golangci-lint run ./...`.
- **Archive & watermark verification:**
  - `archive.Transport` skips saving `espn:scoreboard`, `espn:gamelog:*`, and `weather:*` while still logging timing and
    saving `odds:*`, `espn:summary:*`, and `espn:roster:*`.
  - Writing three `espn:summary:401` responses leaves exactly 1 `api_responses` row and 1 `api_bodies` row, and
    `EvalWatermark` changes on every write.
- **Migration `0033` verification (`internal/db/migrate_test.go`):**
  - Seed a test DB with `odds:*`, multiple `espn:summary:*`, multiple pre/post-kickoff `espn:roster:*`,
    `espn:scoreboard`, `weather:*`, `espn:gamelog:*`, `FINAL`-game `odds`, `games.injuries_json`, and a `lost_and_found`
    table. Assert migration `0033` preserves every `odds:*` row, the newest `espn:summary:*` per game, every pre-kickoff
    `espn:roster:*` needed by `replay.LoadArchivedGameRoster`, and active-week `odds`, while removing all
    unread/superseded rows, orphan `api_bodies`, prior-week `FINAL` `odds`, and `lost_and_found`.
- **Replay & eval regression check:** Run migration `0033` + `VACUUM` on a local copy of the production replica
  (`parlay-inspect.db`), verify DB size drops below 20 MB, and verify `eval` and `replay` produce matching grades.
- **Litestream local smoke test:** Run `litestream` 0.5.20 against a local `file://` replica with the updated
  `deploy/litestream.yml` and `entrypoint.sh` across two simulated cold starts to confirm clean restore and bounded LTX
  file growth.

## Risks

- **Migration `0033` accidentally pruning a roster snapshot needed by Record Book replay:** Mitigated by keeping the
  latest `fetched_at <= games.kickoff` roster per team per game (under both the ESPN-ID and abbreviation key shapes)
  plus the latest roster per team overall, verified by both migration tests and a dry-run on a restored production DB
  copy before deploying.
- **Eval cache missing an updated final box score after summary replacement:** Mitigated by switching `EvalWatermark`
  from `COUNT(*)` to `MAX(id)` in the same phase as replace-latest `SaveAPIResponse`, covered by unit tests.
- **Live production `VACUUM` and Litestream snapshot cutover:** SQLite `VACUUM` rewrites the whole file (~15–20 MB
  post-prune) and requires a clean single-writer window; mitigated by a step-by-step checklist in
  `docs/runbooks/deploy.md` using a fresh GCS backup before cutting over.
- **Cloudflare WAF false positives:** Scoping the custom rule strictly to known scanner paths (`/wp-`, `xmlrpc.php`,
  `/.env`, `/.git`, `.php`, `service-account.json`) avoids ever matching a real app route.

## TODO

### Phase 1: Scoped archiving, monotonic eval watermark, and live-line write guard

Complexity: medium (Coordinates archive filtering, transactional replace-latest cleanup with orphan body removal,
monotonic `EvalWatermark`, and `rowsForLines` kickoff filtering across four packages.)

Risk: medium (Changes which HTTP responses are archived and how eval detects new box scores; a filter bug could break
replay or leave eval stale, though archive, db, eval, and refresh tests cover every kept key.)

- [x] Filter `internal/ingest/archive/transport.go` to skip persisting `espn:scoreboard`, `espn:gamelog:*`, and
      `weather:*` (while preserving timing logs), update `Store.SaveAPIResponse` in `internal/db/archive.go` to replace
      older `espn:summary:*` rows and delete orphaned `api_bodies` in one transaction, and switch `Store.EvalWatermark`
      in `internal/db/eval_snapshots.go` from `COUNT(*)` to `COALESCE(MAX(id), 0)` for `espn:summary:`, with unit tests
      in `internal/ingest/archive`, `internal/db`, and `internal/eval`.
- [x] Guard `rowsForLines` in `internal/refresh/sources.go` to skip games where
      `game.Status != db.GameScheduled || !now.Before(game.Kickoff)` so flat-rate slate line fetches never write
      live-line churn for started games, with unit tests in `internal/refresh/sources_test.go`.

### Phase 2: Active-player nflverse filtering, settled-game pruning, and migration 0033

Complexity: medium (Spans `nflverse` CSV parsing, `refresh` player filtering and prior-week cleanup, and a multi-table
compaction SQL migration preserving exact replay/eval invariants.)

Risk: high (Migration `0033` deletes historical rows from `api_responses`, `api_bodies`, `odds`, and
`games.injuries_json` and drops `lost_and_found`; an over-broad predicate could lose pre-kickoff replay data, so
migration and replay tests must verify every retained row.)

- [x] Parse optional `last_season` in `internal/ingest/nflverse/players.go`, filter `syncNFLverse` in
      `internal/refresh/nflverse.go` to keep players with `LastSeason == 0 || LastSeason >= week.Season-1` (replacing
      stale historical player/alias rows), and prune `odds` rows and `games.injuries_json` for settled prior-week
      `FINAL` games during refresh, with unit tests.
- [x] Add `internal/db/migrations/0033_compact_archive_and_settled_data.sql` to prune unread archive sources, superseded
      `espn:summary:*` and `espn:roster:*` rows, orphan `api_bodies`, prior-week `FINAL` `odds` and
      `games.injuries_json`, and `DROP TABLE IF EXISTS lost_and_found`, with comprehensive retention tests in
      `internal/db/migrate_test.go`.

### Phase 3: Litestream tuning, docs, and Cloudflare WAF runbook

Complexity: low (Local config, entrypoint, and living documentation updates with a local Litestream smoke test.)

Risk: high (Changes production Litestream compaction/restore settings and documents the one-time production `VACUUM` +
snapshot cutover, where a live execution mistake could disrupt replication.)

- [x] Flatten `deploy/litestream.yml` (`levels: [15m, 1h]`, `snapshot.interval: 2h`, `snapshot.retention: 12h`) and
      test/update `deploy/entrypoint.sh` restore/replicate handoff against a local `file://` replica to verify clean
      restore and bounded LTX growth.
- [x] Update `docs/concepts/archive.md`, `docs/concepts/persistence.md`, `docs/runbooks/custom-domain.md` (Cloudflare
      WAF scanner-blocking rule), and `docs/runbooks/deploy.md` (post-deploy `VACUUM` + Litestream snapshot cutover
      checklist).

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
