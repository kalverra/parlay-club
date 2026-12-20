# Design: Cache evaluated games incrementally for market eval snapshots

## Key decisions

- **Approach:** Add SQLite table `eval_game_cache` (migration `0039_eval_game_cache.sql`) storing one gzipped JSON row
  per `FINAL` game—including final games with zero pre-kickoff odds or zero settled legs—containing that game's
  `PerGameCoverage` counts and full `EvaluatedGame` with explicit serializable slices for `analyzer.Game`'s `json:"-"`
  maps (`Sharp`, `SharpByLine`, `Quotes`). Introduce `LoadMarketSlateCached` in `internal/eval` for `SnapshotCache`
  while keeping `LoadMarketSlate` pure read-only for `cmd/eval` and parity tests. Key invalidation per game on
  `SnapshotVersion` plus a deterministic fingerprint of final scores/teams/kickoff, latest `espn:summary:{gameID}` row
  id, and the `nflverse_player_aliases` fingerprint. Persist each rebuilt game row as it completes so an interrupted
  cold rebuild resumes without repeating finished games. Assemble `MarketSlate` in deterministic week/game order and
  reassign sequential `Leg.ID` / `Report.LegID` (`1..N`) across the assembled slate so incremental assembly matches full
  replay bit-for-bit.
- **Touches:** `internal/db/migrations/0039_eval_game_cache.sql`, `internal/db/eval_game_cache.go`,
  `internal/db/migrate_test.go`, `internal/sandbox/reset.go`, `internal/eval/game_cache.go`, `internal/eval/loader.go`,
  `internal/eval/cache.go` (and tests), `docs/reference/schema.md`, and `docs/concepts/data-refresh.md`. Leaves
  `LoadMarketSlate` read-only, `cmd/eval` unchanged, grading semantics unchanged, and `/docs/market-eval` UI unchanged.
- **Done when:** Finalizing one new game after a warm pass replays only that game (1 miss, N-1 hits); interrupting a
  cold rebuild mid-way preserves already-computed games for the next run; score, summary, alias, or `SnapshotVersion`
  changes invalidate the affected cached rows; sandbox reset clears `eval_game_cache`; and
  `EvaluateSlate(LoadMarketSlateCached(...))` equals `EvaluateSlate(LoadMarketSlate(...))` identically across coverage,
  calibration, Price tag efficiency, linter correlations, pair discovery, policy backtests, and seeded `ParlayGrades`.

## Context

### Before

```mermaid
flowchart LR
  WM["EvalWatermark changed<br/>(1 new final game)"] --> SC["SnapshotCache.RefreshIfStale"]
  SC --> LOAD["LoadMarketSlate<br/>(loops all weeks & all ~200+ final games)"]
  LOAD --> ROSTER["LoadArchivedGameRoster"]
  LOAD --> ODDS["LoadPreKickoffGameOdds"]
  LOAD --> BOX["loadArchivedBoxScore"]
  LOAD --> GRADE["buildCanonicalLegs + GradeLeg"]
  GRADE --> EVAL["EvaluateSlate(slate)"]
  EVAL --> SNAP["UpsertEvalSnapshot"]
```

Key constraints in the current codebase:

- `internal/eval/loader.go`: `LoadMarketSlate` iterates `store.Weeks(ctx)` -> `store.GamesForWeek(ctx, week.ID)` and
  processes every `g.Status == db.GameFinal` game, accumulating both `slate.Games` (only when `len(evalGame.Legs) > 0`)
  and `slate.Coverage` (for every game, including non-final `TotalGames` and zero-odds/zero-leg final games).
- `internal/analyzer/analyzer.go`: `analyzer.Game` tags `Sharp`, `SharpByLine`, and `Quotes` with `json:"-"` because
  Go's `encoding/json` cannot marshal struct-keyed maps directly. However, `EvaluateSlate` **requires** all three maps:
  `buildParlayGradeSummary` calls `analyzer.ReviewSlip(rawLegs, week.gamesMap)` (which reads `Sharp`, `SharpByLine`,
  `Quotes`) and both `parlays.go` and `policies.go` call `analyzer.TicketHoldPct` (which reads `Quotes`).
- `internal/eval/loader.go` & `eval.go` & `parlays.go`: `LoadMarketSlate` assigns `nextLegID` sequentially (`1..N`)
  across the entire slate. `primaryMarketLegs` sorts by `Leg.ID`, `analyzer.Lint` emits `Leg.ID` in findings, and
  cross-game synthetic parlays pass legs from multiple games into `analyzer.ReviewSlip`, so `Leg.ID` must be globally
  unique across games in a week and deterministically ordered to match the seeded PRNG in `buildParlayGradeSummary`.
- `internal/db/archive.go`: `api_bodies` already uses `compress/gzip` (`gzip.BestSpeed`) for compact SQLite storage.
- `internal/sandbox/reset.go`: `resetStatements` deletes every disposable table in one transaction; any new cache table
  must be included.

## Approach

### After

```mermaid
flowchart LR
  WM["EvalWatermark changed"] --> SC["SnapshotCache.RefreshIfStale"]
  SC --> LOAD["LoadMarketSlateCached"]
  LOAD --> META["Load cached fingerprints +<br/>final game summary IDs + alias fingerprint"]
  META --> LOOP{"Per final game:<br/>version & fingerprint match?"}
  LOOP -->|"hit"| DECODE["Decode gzipped cachedGamePayload"]
  LOOP -->|"miss"| REPLAY["evaluateFinalGame(g)<br/>(roster + odds + boxscore + grade)"]
  REPLAY --> UPSERT["UpsertEvalGameCache(game_id)<br/>(incremental progress persisted)"]
  UPSERT --> PACE["sleepGamePace (miss only)"]
  DECODE --> ASSEMBLE["Assemble MarketSlate in week/game order<br/>+ reassign sequential Leg.ID (1..N)"]
  PACE --> ASSEMBLE
  ASSEMBLE --> EVAL["EvaluateSlate(slate)"]
  EVAL --> SNAP["UpsertEvalSnapshot"]
```

### 1. Schema and DB layer (`0039_eval_game_cache.sql`, `internal/db/eval_game_cache.go`)

```sql
CREATE TABLE eval_game_cache (
    game_id      TEXT PRIMARY KEY,
    version      TEXT NOT NULL,
    fingerprint  TEXT NOT NULL,
    payload_gzip BLOB NOT NULL,
    updated_at   TEXT NOT NULL
);
```

Store methods in `internal/db/eval_game_cache.go`:

- `EvalGameCacheRow{GameID, Version, Fingerprint string; PayloadGzip []byte; UpdatedAt time.Time}`.
- `EvalGameCacheEntries(ctx) (map[string]EvalGameCacheRow, error)` — loads cached rows from `readConn()` in one query
  (small: ~200–300 rows, ~2–3 MB compressed total) so the loader can diff all final games in memory without N+1 queries.
- `UpsertEvalGameCache(ctx, row EvalGameCacheRow) error` — single-row `INSERT ... ON CONFLICT (game_id) DO UPDATE` on
  `conn()`, called immediately after each cache-miss game is evaluated so progress survives a timeout or shutdown.
- `PruneEvalGameCacheVersion(ctx, keepVersion string) error` — optional cleanup of rows with `version != keepVersion`
  once a full rebuild finishes (or simply overwrite on miss since `game_id` is the PK; overwriting per `game_id` keeps
  the table bounded to the number of final games automatically).
- `EvalGameInputs(ctx) (EvalGameInputState, error)` — one `readConn()` query returning:
  - `AliasFingerprint string`: `fmt.Sprintf("%d:%s", aliasCount, maxAliasKey)` matching `EvalWatermark`.
  - `SummaryIDByGame map[string]int64`: `MAX(r.id)` per final game for `r.key = 'espn:summary:' || g.id`.
- Add `"DELETE FROM eval_game_cache"` to `resetStatements` in `internal/sandbox/reset.go` and add `"eval_game_cache"`
  (and bump `latestSchemaVersion = 39`) in `internal/db/migrate_test.go`.

### 2. Per-game invalidation fingerprint

For each `FINAL` game `g`, compute a compact deterministic fingerprint:

```text
fmt.Sprintf(
    "v=%s|s=%d-%d|t=%s:%s|k=%d|sum=%d|a=%s",
    SnapshotVersion,
    g.HomeScore, g.AwayScore,
    g.HomeTeam, g.AwayTeam,
    g.Kickoff.UTC().Unix(),
    summaryIDByGame[g.ID],
    aliasFingerprint,
)
```

- **Final game score correction:** `g.HomeScore` / `g.AwayScore` changes -> fingerprint changes -> only that game
  replays.
- **Archived boxscore replacement:** `espn:summary:{g.ID}` takes a larger `api_responses.id` -> fingerprint changes ->
  only that game replays.
- **Player alias change:** `aliasFingerprint` changes -> all games miss and rebuild incrementally (persisting each game
  as it finishes).
- **Analyzer/eval logic change (`SnapshotVersion` bump):** `version` / fingerprint changes -> all games miss and rebuild
  incrementally.
- **Pre-kickoff odds & rosters:** Once `g.Status == GameFinal`, `g.Kickoff` is in the past, so pre-kickoff archive
  snapshots (`fetched_at < kickoff`) do not change.

### 3. Serializable per-game payload (`internal/eval/game_cache.go`)

Define a compact DTO serialized as JSON and gzipped (`gzip.BestSpeed`, matching `api_bodies`):

```go
type cachedGamePayload struct {
    Coverage    gameCoverage         `json:"coverage"`
    HasEvalGame bool                 `json:"has_eval_game"`
    Game        cachedAnalyzerGame   `json:"game,omitempty"`
    Legs        []EvaluatedLeg       `json:"legs,omitempty"`
}
```

- `gameCoverage` holds the single-game deltas for `DataCoverage`: `GamesWithPreKickoffOdds` (0/1), `GamesWithBoxscore`
  (0/1), `RawOddsRows`, `CanonicalLegs`, `SettledLegs`, `WonLegs`, `LostLegs`, `PushLegs`, `VoidLegs`, `PendingLegs`,
  `NeedsGradingLegs`, and `SettledByMarket`.
- `cachedAnalyzerGame` embeds `analyzer.Game` plus explicit slice fields:
  - `Sharp []sharpEntry` (`Key analyzer.SharpKey`, `Quote analyzer.SharpQuote`)
  - `SharpByLine []sharpLineEntry` (`Key analyzer.SharpLineKey`, `Quote analyzer.SharpQuote`)
  - `Quotes []marketQuoteEntry` (`Key analyzer.SharpLineKey`, `Quote analyzer.MarketQuote`) Converting maps to/from
    slices preserves every sharp benchmark and market quote that `analyzer.ReviewSlip` and `analyzer.TicketHoldPct`
    read.
- Final games with zero pre-kickoff odds or zero settled legs still write a `cachedGamePayload` with
  `HasEvalGame: false` and their `gameCoverage` counts, so they never miss on subsequent runs and `DataCoverage` stays
  exact.

### 4. Factoring `loader.go` and `LoadMarketSlateCached`

- Extract a pure helper
  `evaluateFinalGame(ctx, store, week, g, matchGames, archiveCache) (gameCoverage, *EvaluatedGame)` shared by both
  `LoadMarketSlate` and `LoadMarketSlateCached`, so there is a single source of truth for per-game reconstruction,
  canonical leg building, and grading.
- `LoadMarketSlate(ctx, store, filter)` remains read-only (no writes to `eval_game_cache`), used by `cmd/eval` and as
  the parity oracle in tests.
- `LoadMarketSlateCached(ctx, store, filter)` loads `EvalGameInputs` and `EvalGameCacheEntries`, iterates weeks and
  games in the exact same order as `LoadMarketSlate`:
  - Accumulates `TotalGames` for every game and `FinalGames` for every `FINAL` game.
  - On cache hit (matching `Version == SnapshotVersion`, matching `Fingerprint`, valid gzip/JSON decode): merges
    `Coverage` and appends the decoded `EvaluatedGame` (if `HasEvalGame`). No `sleepGamePace` on cache hits—decoding
    takes sub-millisecond CPU!
  - On cache miss (or corrupt/undecodable row): runs `evaluateFinalGame`, encodes and gzips `cachedGamePayload`, calls
    `store.UpsertEvalGameCache` immediately (with a short shutdown-aware write context or the active ctx, logging and
    continuing on non-fatal write error if desired—or returning error on ctx cancel), merges `Coverage`, appends
    `EvaluatedGame`, and calls `sleepGamePace(ctx, filter.GamePace)` only for replayed misses.
  - Before returning `MarketSlate`, assigns sequential `Leg.ID` and `Report.LegID` (`1, 2, 3, ...`) across all
    `slate.Games` in order so leg IDs are globally unique and match `LoadMarketSlate` identically.
- `SnapshotCache.RefreshIfStale` defaults `loader` to `LoadMarketSlateCached` (tests can still override `c.loadSlate`).

## Verification

- `go test -short ./...`,
  `go test -race ./internal/db/... ./internal/eval/... ./internal/sandbox/... ./internal/refresh/...`, and
  `golangci-lint run ./...`.
- **Bit-for-bit parity test:** Populate multi-week archived games (including a final game with no odds, a final game
  with props and game lines, and a non-final game), run `EvaluateSlate(LoadMarketSlate(...))` and
  `EvaluateSlate(LoadMarketSlateCached(...))` on both cold and warm caches, and assert `reflect.DeepEqual` /
  `assert.Equal` across the entire `Report` (`Coverage`, `OverallCalibration`, `FamilyCalibrations`,
  `PriceTagEfficiency`, `LinterCorrelations`, `PairDiscovery`, `PolicyBacktests`, `ParlayGrades`).
- **Incremental miss-only replay:** Warm cache for N final games, add 1 new final game, run `LoadMarketSlateCached`,
  verify only the 1 new game is replayed (cache hits = N, misses = 1).
- **Invalidation matrix:** Verify targeted single-game invalidation on final score change and `espn:summary:{gameID}`
  replacement, full invalidation on `nflverse_player_aliases` change and `SnapshotVersion` mismatch, and graceful
  self-healing on corrupt `payload_gzip`.
- **Interrupted cold-rebuild resume:** Cancel context mid-way through a multi-game cold rebuild (e.g., after 1 of 3
  games), verify the completed game's row is already in `eval_game_cache`, then rerun with a fresh context and verify
  only the remaining 2 games replay.
- **Sandbox reset:** Verify `sandbox.Clear` empties `eval_game_cache`.

## Risks

- **Hidden field omitted during DTO serialization:** If a new field is added to `analyzer.Game` with `json:"-"` later,
  `cachedAnalyzerGame` would drop it. Mitigated by keeping the parity test comparing `LoadMarketSlateCached` directly
  against `LoadMarketSlate` on a rich fixture covering sharp benchmarks, market quotes, injuries, weather, and synthetic
  parlays.
- **SQLite write lock contention during a cold rebuild:** Writing ~200 rows one-by-one on the first deploy after this
  change takes ~200 short single-row transactions (each < 2ms, spaced by the 15ms `GamePace` between replayed games),
  leaving plenty of breathing room for concurrent HTTP writes and Litestream replication.
- **Alias change triggers a full cache miss:** Because `nflverse_player_aliases` is fingerprinted globally, an alias
  update invalidates all cached games. Incremental persistence ensures even an interrupted rebuild finishes across
  passes, and alias changes are infrequent (~once per week or less).

## TODO

### Phase 1: Add `eval_game_cache` table, DB helpers, and sandbox reset

Complexity: low (standard SQLite migration, straightforward read/upsert helpers, and one-line sandbox reset update)

Risk: low (additive table with no runtime callers yet, covered by migration, DB, and sandbox reset tests)

- [x] Add migration `internal/db/migrations/0039_eval_game_cache.sql` creating `eval_game_cache`, add
      `EvalGameCacheEntries`, `UpsertEvalGameCache`, and `EvalGameInputs` in `internal/db/eval_game_cache.go` with unit
      tests in `internal/db/eval_game_cache_test.go`, update `internal/db/migrate_test.go` (`latestSchemaVersion = 39`
      and table list), add `"DELETE FROM eval_game_cache"` to `internal/sandbox/reset.go` (with test coverage in
      `internal/sandbox/reset_test.go`), and document `eval_game_cache` in `docs/reference/schema.md`.

### Phase 2: Implement per-game cached loader and wire `SnapshotCache`

Complexity: medium (coordinates DTO serialization of `json:"-"` quote/sharp maps, per-game invalidation fingerprints,
incremental persistence on miss, deterministic `Leg.ID` reassignment, and `SnapshotCache` integration)

Risk: medium (subtle drift in quote serialization, coverage deltas, or leg IDs would alter `Report` output, mitigated by
direct full-replay parity, invalidation, and interrupted-resume tests)

- [x] Factor `evaluateFinalGame` in `internal/eval/loader.go`, add gzipped `cachedGamePayload` encoding/decoding
      (including `Sharp`, `SharpByLine`, `Quotes`, and `gameCoverage`) and `LoadMarketSlateCached` in
      `internal/eval/game_cache.go` with sequential `Leg.ID` / `Report.LegID` reassignment and per-game incremental
      persistence, and add parity, single-game invalidation, zero-odds game, corrupt-row, and interrupted-resume tests
      in `internal/eval/game_cache_test.go`.
- [x] Switch `eval.SnapshotCache` in `internal/eval/cache.go` to default to `LoadMarketSlateCached` (keeping
  `LoadMarketSlate` read-only for `cmd/eval`), verify `internal/eval/cache_test.go` passes, and update
  `docs/concepts/data-refresh.md` to describe incremental per-game eval caching.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
