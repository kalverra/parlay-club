# Design: Eliminate redundant odds and season-wide queries on slip and pick pages

## Key decisions

- **Approach:** Switch `analyzer.loadSignals` (`internal/analyzer/signals.go`) from `NFLversePlayerWeeksForSeasonTypes`
  to the existing `NFLversePlayerWeeksForPlayersTypes` and from uncached `OddsForGames` to the in-memory cached
  `OddsForWeek` (filtering to `games` in memory, falling back to `OddsForGames` only when `weekID <= 0`); replace
  per-game `OddsForGame` loops in `slipSplitLinesForLegs`, `prefillWagerOdds`, and `exportView` with cached
  `OddsForWeek(ctx, slip.WeekID)` filtered by leg game IDs; and wrap slip/panel/share-card/export DB reads with
  `AddDBTiming` so `db_ms` is logged alongside `render_ms`.
- **Touches:** `internal/analyzer/signals.go` (+ tests), `internal/web/slips.go`, `internal/web/export.go` (+ tests).
  Analyzer grading math, split-line/export output, SQLite schema, and single-instance architecture stay unchanged.
- **Done when:** Warm slip, panel, share-card, export, and pick requests perform zero full-season player-week scans and
  zero uncached SQLite odds scans, produce identical grades/split-lines/export views, and record non-zero `db_ms`
  alongside `render_ms` on slip routes.

## Context

`db.Store.OddsForWeek(ctx, weekID)` (`internal/db/odds.go:570`) already maintains an in-memory per-week cache
invalidated on committed `UpsertOdds` writes. However, four hot request paths bypass it or scan far more rows than
needed:

1. `analyzer.loadSignals` (`internal/analyzer/signals.go:692`), called by both `LoadSlipSignals` and `LoadBoardSignals`:
   - Calls `store.NFLversePlayerWeeksForSeasonTypes(ctx, week.Season, seasonTypes...)` (full season, all players)
     instead of `store.NFLversePlayerWeeksForPlayersTypes(ctx, athleteIDs, week.Season, seasonTypes...)` which already
     exists in `internal/db/nflverse.go:791`.
   - Calls `store.OddsForGames(ctx, gameIDs)` (uncached SQLite scan of ~15k–17.5k rows on a Sunday slate) instead of
     `store.OddsForWeek(ctx, weekID)`.
2. `slipSplitLinesForLegs` (`internal/web/slips.go:2861`) loops over each leg's game and calls `store.OddsForGame`.
3. `exportView` (`internal/web/export.go:154`) and `prefillWagerOdds` (`internal/web/slips.go:3649`) each loop over leg
   games and call `store.OddsForGame`.
4. `renderSlip`, `renderPanel`, `shareCardData`, and `exportView` record `render_ms` (via `renderPage`/`renderPartial`)
   and `board_ms` (via `slipBoardRows`), but never call `AddDBTiming`, so `db_ms` logs as `0` on slip routes.

## Approach

### 1. Targeted player-week lookup and cached weekly odds in `internal/analyzer/signals.go`

```mermaid
flowchart LR
  CALL["LoadSlipSignals / LoadBoardSignals"] --> PWE["store.NFLversePlayerWeeksForPlayersTypes<br/>(active athleteIDs only)"]
  CALL --> ODDS["store.OddsForWeek(ctx, weekID)<br/>(in-memory oddsCache hit)"]
  ODDS --> FILTER["filter to requested gameIDs in memory"]
  FILTER --> SHARP["BuildSharpBenchmarks + BuildSharpLineBenchmarks + BuildMarketQuotes"]
```

In `loadSignals`:

- Replace `store.NFLversePlayerWeeksForSeasonTypes` + `groupNFLverseRowsByPlayer` with
  `store.NFLversePlayerWeeksForPlayersTypes(ctx, athleteIDs, week.Season, seasonTypes...)`, which already returns
  `map[string][]db.NFLversePlayerWeek` keyed by `espn_id`.
- For sharp/market benchmarks when `len(games) > 0`:
  - Build a `wantGame` set from `games`.
  - When `weekID > 0`, call `store.OddsForWeek(ctx, weekID)` and filter rows to `wantGame` in memory. (If `weekID <= 0`,
    fall back to `store.OddsForGames(ctx, gameIDs)`.)
  - Feed the filtered slice into `BuildSharpBenchmarks`, `BuildSharpLineBenchmarks`, and `BuildMarketQuotes` unchanged.

### 2. Reuse cached weekly odds in `internal/web/slips.go` and `internal/web/export.go`

Add a small package-private helper `weekOddsByGame(ctx, store, weekID, wantGame)` (or `filterOddsForGames(rows, want)`)
in `internal/web/` that reads `store.OddsForWeek(ctx, weekID)` once and returns only rows for `wantGame`:

- `slipSplitLinesForLegs`: pass `slip.WeekID` (or read `weekOddsForGames(ctx, slip.WeekID, wantGame)`) instead of the
  per-game `OddsForGame` loop.
- `exportView` (`internal/web/export.go`): read `store.OddsForWeek(ctx, slip.WeekID)` once and group by leg `GameID`
  instead of calling `OddsForGame` in the leg loop.
- `prefillWagerOdds` (`internal/web/slips.go`): pass `slip.WeekID` and read `store.OddsForWeek(ctx, weekID)` once
  instead of calling `OddsForGame` per leg game.

### 3. Record `db_ms` on slip routes (`internal/web/slips.go`, `internal/web/export.go`)

Wrap database-loading blocks with `dbStart := time.Now()` / `AddDBTiming(ctx, time.Since(dbStart))` (matching the
existing pattern in `internal/web/pick.go`) in:

- `renderSlip` / `slipPageData` (initial slip, members, legs, games, signals, split-lines, snapshots, export preview)
- `renderPanel` (panel data load)
- `shareCardData` (share-card data load)
- `exportView` (when called directly from `GET /slips/{id}/export`)

Be careful not to double-count when `renderSlip` calls `exportView` or `slipBoardRows`: measure around the DB calls
themselves (and exclude `board.BuildDualBook`, which already records `board_ms`, and `renderPage`/`renderPartial`, which
already record `render_ms`).

### 4. Rejected alternatives

- **Caching `OddsForGame` separately in `db.Store`:** Unnecessary duplication—`OddsForWeek` already holds the exact same
  current rows in memory for the whole week, and filtering ~15k structs in memory takes <1 ms vs. ~100–500 ms for SQLite
  I/O + row scanning.
- **Raising SQLite read pool `MaxOpenConns`:** Only hides redundant work; eliminating the redundant scans keeps the
  existing 4-connection pool lightly loaded.

## Verification

- `go test ./internal/analyzer/... ./internal/web/... ./internal/db/...` and `golangci-lint run`.
- Cache reuse proof in `internal/analyzer/signals_test.go`: warm `store.OddsForWeek(ctx, week.ID)`, drop the `odds`
  table (matching `TestOddsForWeekCacheHitInvalidationAndRollback`), call `LoadSlipSignals` and `LoadBoardSignals`, and
  verify sharp benchmarks and market quotes still populate with zero SQLite errors.
- Targeted player-week proof: populate player-week rows for both active and unrelated players, call `LoadSlipSignals`,
  and verify usage and position match prior behavior.
- Slip route tests in `internal/web/slips_test.go` and `internal/web/export_test.go`: verify split-lines, export
  preview, and wager odds prefill work from the warm `OddsForWeek` cache, and verify `WithPhaseTimings` records
  `timings.DB() > 0` on `/slips/{id}`, `/slips/{id}/panel`, `/slips/{id}/share-card`, and `/slips/{id}/export`.

## Risks

- **Cross-week games in `loadSignals`:** If a caller ever passes games from a different week than `weekID`, filtering
  `OddsForWeek(ctx, weekID)` would omit those games' odds. In practice every slip and pick board belongs to one
  `slip.WeekID`; checking whether any requested game has `g.WeekID != weekID` and falling back to `OddsForGames` only in
  that edge case eliminates the risk cleanly.
- **Double-counted `db_ms`:** Nested helpers (`renderSlip` -> `exportView`) could double-count if both wrap overlapping
  scopes. Measure tight DB-read blocks (or record in `slipPageData` and `export` handler separately) so `db_ms` never
  exceeds total request time.

## TODO

### Phase 1: Target player-week lookup and reuse weekly odds cache in analyzer signals

Complexity: medium (touches shared signal loader used by slip, pick, and research paths while preserving identical
analyzer output)

Risk: medium (shared signal path affects grades across multiple surfaces, mitigated by analyzer unit tests and a
dropped-table cache-hit test)

- [x] Update `loadSignals` in `internal/analyzer/signals.go` to call `store.NFLversePlayerWeeksForPlayersTypes` instead
      of `NFLversePlayerWeeksForSeasonTypes`, and to read `store.OddsForWeek(ctx, weekID)` (filtered to `games` in
      memory, falling back to `OddsForGames` only when `weekID <= 0` or a game's `WeekID != weekID`). Add tests in
      `internal/analyzer/signals_test.go` proving cache reuse and identical player usage/sharp benchmark output.

### Phase 2: Reuse cached weekly odds in slip/export handlers and record `db_ms`

Complexity: medium (coordinates split-line, export, wager-prefill, and timing instrumentation across `slips.go` and
`export.go` without double-counting)

Risk: medium (touches core slip, panel, share-card, and export rendering, verified by existing web integration tests and
new phase-timing assertions)

- [x] Replace per-game `OddsForGame` loops in `slipSplitLinesForLegs` and `prefillWagerOdds` (`internal/web/slips.go`)
      and `exportView` (`internal/web/export.go`) with cached `store.OddsForWeek(ctx, slip.WeekID)` filtered by leg game
      IDs, and verify identical output with warm-cache tests.
- [x] Instrument database load blocks with `AddDBTiming` in `slipPageData`/`renderSlip`, `renderPanel`, `shareCardData`,
      and `export` (`internal/web/slips.go`, `internal/web/export.go`) without double-counting `board_ms` or
      `render_ms`, and add tests verifying `db_ms > 0` on `/slips/{id}`, `/slips/{id}/panel`, `/slips/{id}/share-card`,
      and `/slips/{id}/export`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
