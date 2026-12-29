# Design: Fix pick board prop-tab lag and Cloud Run memory spikes

## Key decisions

**Approach:** Fix all four root causes together: (1) prune superseded odds rows per `(game_id, is_prop)` bucket on
upsert plus a one-time cleanup migration, stop cloning `[]db.Odds` on `oddsCache.get`, and set `GOMEMLIMIT=700MiB`; (2)
add an `OddsVersion`-keyed per-game board and analyzer signal cache in `internal/board` and reuse loaded signals inside
`pickDetailData` so prop-tab switches do zero SQLite odds scans and zero benchmark recomputation; (3) bound `eval`
snapshot memory by releasing per-game sharp maps after evaluation and pacing `EvaluateSlate` under a single total
deadline, while deferring eval refreshes away from cold-start `sync_nflverse` passes. Ruled out: upgrading Cloud Run to
2 GiB / 2 vCPU (hides algorithmic bloat and raises cost) and client-side JS tab filtering (breaks the HTMX partial
contract and large-payload phone budgets).

**Touches:** `Dockerfile`, `internal/db` (migration, `odds.go`, `store.go`), `internal/analyzer/signals.go`,
`internal/board/loader.go`, `internal/web/pick.go`, `internal/eval` (`cache.go`, `game_cache.go`, `eval.go`), and
`internal/refresh/refresh.go`. Public routes, grading formulas, API credit floors, and single-instance SQLite invariants
do not change.

**Done when:** Warm `GET /slips/{id}/pick/detail` category switches do zero odds SQL queries and zero sharp-benchmark
rebuilds (verified by benchmark and cache-hit tests), `UpsertOdds` leaves zero superseded `fetched_at` rows for the
updated `(game_id, is_prop)` bucket, `oddsCache.get` does not allocate a slice clone, `GOMEMLIMIT` is configured in the
container image, and `eval` snapshot rebuilds respect a single total timeout covering replay plus aggregation without
retaining decoded sharp maps across all games.

## Context

- Cloud Run deploys one `1 vCPU / 1 GiB` gen2 instance (`deploy/deploy.sh`). `/data/parlay.db` (currently ~108 MB), its
  WAL, and Litestream run inside the same container and share the 1 GiB memory ceiling. `Dockerfile` sets no
  `GOMEMLIMIT`.
- `internal/db/migrations/0038_alt_lines.sql` added `line_key` to `odds`'s primary key
  `(game_id, book, market_type, team, player_name, side, line_key)`. When lines move or alt rungs change, `UpsertOdds`
  never deletes older rows from the same `(game_id, is_prop)` sync group; `CurrentOdds` filters them in Go after
  scanning all rows (~65,879 rows in Week 16).
- `internal/db/store.go`'s `oddsCache.get` calls `slices.Clone(entry.rows)` on every hit. Every `OddsForWeek` caller
  allocates a fresh copy of the full week slice.
- `internal/web/pick.go`'s `pickDetailData` calls `Board.LoadGame` on every category, team, group, or sort click.
  `Board.LoadGame` bypasses the week cache, reads `OddsForGame`, runs `BuildDualBookWithAlts`, and calls
  `analyzer.LoadBoardSignals`. Inside `analyzer.LoadBoardSignals`, `loadGamesOdds` calls `store.OddsForWeek` whenever
  all `signalGames` belong to the same week—pulling all 65k rows—then recomputes `BuildSharpBenchmarks`,
  `BuildSharpLineBenchmarks`, `BuildMarketQuotes`, and `ScoreRows` across every primary and alt row. `buildPickDetail`
  then queries `RosterForTeams` and `analyzer.LoadGameSignals` a second time, and recomputes `gameHighlightsView` even
  when only `cat` changed.
- `internal/eval/cache.go`'s `RefreshIfStale` cancels `replayCtx` after `LoadMarketSlateCached` (90 s timeout) and then
  calls `EvaluateSlate(slate)` with no context or pacing while holding all decoded `EvaluatedGame` payloads (including
  per-game `Sharp`, `SharpByLine`, and `Quotes` maps) for the entire season in memory. `internal/refresh/refresh.go`
  runs `refreshEvalSnapshotSync` on every `RunKick`, including cold starts that also run `sync_nflverse`.

### Before

```mermaid
flowchart TD
  Detail["GET /slips/{id}/pick/detail?cat=..."] --> LoadGame["board.Loader.LoadGame (uncached)"]
  LoadGame --> OddsGame["SQL: OddsForGame"]
  LoadGame --> LoadSig["analyzer.LoadBoardSignals"]
  LoadSig --> OddsWeek["store.OddsForWeek -> slices.Clone(65k rows)"]
  LoadSig --> Sharp["BuildSharp* + BuildMarketQuotes"]
  LoadGame --> Score["ScoreRows (primary + all alts)"]
  Detail --> Sig2["boardSignalsForGame (2nd roster + nflverse query)"]
  Detail --> Hi["gameHighlightsView (recomputed every tab)"]
```

## Approach

### After

```mermaid
flowchart TD
  Detail["GET /slips/{id}/pick/detail"] --> GameCache["board.Loader.LoadGame<br/>OddsVersion game + signal cache"]
  GameCache -->|"cache miss"| Scoped["SQL: OddsForGame + 2-team roster<br/>BuildSharp* on that game's odds only"]
  GameCache -->|"cache hit"| Overlay["Shallow copy rows + OverlayMine"]
  Detail --> Reuse["Reuse cached TeamEPA + PlayerUsage + Roster"]
  Detail --> Filter["board.Detail filters active cat/team/sort"]
```

### 1. Memory ceiling, zero-copy `oddsCache`, and superseded-odds pruning

- **Container memory limit:** Set `GOMEMLIMIT=700MiB` in `Dockerfile` (`ENV` block alongside `APP_ENV`, `DB_PATH`,
  `PORT`). This leaves ~324 MiB of container headroom for tmpfs `/data/parlay.db`, WAL spikes, and Litestream before
  hitting the 1 GiB cgroup ceiling.
- **Zero-copy `oddsCache`:** In `internal/db/store.go`, change `oddsCache.get` to return `entry.rows` directly without
  `slices.Clone` (keep `slices.Clone` only on `set` so callers cannot mutate the cached backing array after storing).
  Document on `Store.OddsForWeek` that the returned slice is read-only and must not be modified in place; audit callers
  to ensure none sort or mutate the slice in place.
- **Prune superseded odds rows on upsert:** Inside `internal/db/odds.go`, track the newest `FetchedAt` per
  `(gameID, isProp)` bucket written by `UpsertOdds`. After all upsert chunks for a top-level `UpsertOdds` call succeed
  (or at the end of a transactional `UpsertOdds`), delete older rows for each touched `(gameID, isProp)` bucket where
  `fetched_at < newestBucketFetchedAt`—preserving the exact same `game_lines` vs. `props` boundary as `CurrentOdds`
  (using `market.IsProp` / `player_name != ''` predicates in SQL, matching `IsPropRow`).
  - Be careful with partial-market enrichments (`EnrichWeekLines` / `EnrichGameProps`): enrichment updates only the
    markets it fetched and must NOT wipe other markets in the same game! Check whether enrichment writes the same
    `FetchedAt` or passes a flag—wait: in `CurrentOdds`, `fetched_at` is already bucketed by `(game_id, is_prop)`, so if
    enrichment writes a newer `fetched_at` for only 1 prop market today, `CurrentOdds` would already hide the other prop
    markets unless enrichment reuses the bucket's timestamp or updates all markets. Let's check `oddsync` before pruning
    in SQL: keep a `pruneSupersededOdds` helper that only prunes rows older than the minimum `fetched_at` of current
    rows that `CurrentOdds` would drop, OR prune rows per `(game_id, is_prop)` only when the caller is a full bucket
    sync (`UpsertOdds` vs. `UpsertOddsBucket` / `PruneSupersededOdds` called from `oddsync` after full lines or full
    props sync). Using an explicit `Store.PruneSupersededOdds(ctx, gameID, isProp, keepFetchedAt)` called by `oddsync`
    after a full lines or full game-props sync guarantees partial lock-time enrichment (`EnrichGameProps` for one
    market) can never delete sibling markets!
- **One-time cleanup migration (`0044_prune_stale_odds.sql`):** Delete existing superseded rows from `odds` per
  `(game_id, is_prop)` where `fetched_at` is older than the bucket's `MAX(fetched_at)` (the exact rows `CurrentOdds`
  already discards) so production's 65k-row table shrinks immediately on deploy.

### 2. Versioned per-game board & signal cache in `internal/board`

- Add a `gameBoardCache` to `board.Loader` (`internal/board/loader.go`) keyed by:

```go
type gameCacheKey struct {
    gameID      string
    homeBook    string
    includeAlts bool
    withSignals bool
}

type gameCacheEntry struct {
    version uint64
    game    db.Game
    roster  []db.RosterPlayer
    rows    []Row // scored viewer-independent rows (Picked == 0)
    games   map[string]analyzer.Game
    stats   map[string]analyzer.PlayerStats
    teamEPA map[string]*analyzer.TeamDefenseProfile
    usage   map[string]*analyzer.PlayerUsage
}
```

- **Invalidation and memory bound:** When `Store.OddsVersion()` advances, clear the entire `gameBoardCache` map on the
  next `set` (a week has at most 16 games, and capping entries or clearing on version bump bounds cache size to at most
  a few MB). Also key or check `nflverse` freshness (`NFLverseSource(season)` or `now` truncated to 5-minute buckets /
  clear on `OddsVersion` + 5m TTL) so injury/nflverse updates appear promptly.
- **Avoid `OddsForWeek` in single-game signal loading:** In `internal/analyzer/signals.go`, add a variant or parameter
  so when `LoadBoardSignals` is called for a single game (or when `LoadGame` already fetched `odds` for `game.ID` and
  `len(signalGames) == 1`), `LoadBoardSignals` reuses those already-loaded `[]db.Odds` rows instead of calling
  `store.OddsForWeek(ctx, weekID)`. When `signalGames` spans multiple games (cross-game slip legs), call
  `store.OddsForGames(ctx, otherGameIDs)` rather than cloning/filtering the full week when fewer than 4 games are
  needed.
- **Reuse cached signals in `pickDetailData` / `buildPickDetail`:**
  - Expose `TeamEPA` and `PlayerUsage` on `board.GameBoard` (populated from the same `LoadBoardSignals` pass) so
    `buildPickDetail` does not call `boardSignalsForGame` (which previously ran a second `RosterForTeams`, `WeekByID`,
    `SyncState`, `NFLverseTeamWeeksForSeasonTypes`, and `NFLversePlayerWeeksForPlayersTypes` query on every click).
  - Return a shallow copy of cached `rows` from `LoadGame`, then run `OverlayMine(rows, req.Mine)` for viewer isolation.
  - Only compute `gameHighlightsView` on `pickDetail` when `state.Category == ""` (the `All` overview) or when
    explicitly requested via `/slips/{id}/highlights`; narrowed category views (`Passing`, `Rushing`, `Receiving`, etc.)
    already focus on that market table, or reuse a lightweight cached highlight set when `slipLegs` is empty. Keep
    existing behavior when `cat == ""` so no highlight tests regress.

### 3. Bounded `eval` snapshot memory and CPU

```mermaid
flowchart LR
  Game["Each FINAL game"] --> Decode["Decode or replay 1 game"]
  Decode --> Grade["Grade legs + accumulate stats"]
  Grade --> Drop["Drop Sharp / SharpByLine / Quotes maps"]
  Drop --> Yield["Check ctx + short pace yield"]
  Yield --> Next["Next FINAL game"]
```

- **Trim memory retained per game in `internal/eval`:**
  - `EvaluateSlate` needs `g.Game.Sharp` / `SharpByLine` / `Quotes` only inside `evaluateFinalGame` (already done before
    caching!) and `lookupQuoteHold` (already stored on `EvaluatedLeg.HoldPct`!). Verify whether
    `buildLinterCorrelations`, `buildPairDiscovery`, `buildPolicyBacktests`, or `buildParlayGradeSummary` ever read
    `g.Game.Sharp`, `g.Game.SharpByLine`, or `g.Game.Quotes`. Drop those large maps from `cachedAnalyzerGame` (or clear
    them after `evaluateFinalGame`) if unused during `EvaluateSlate`, slashing both `eval_game_cache` SQLite size and
    RAM during `LoadMarketSlateCached` by an order of magnitude!
- **Single total timeout + cooperative yielding:**
  - Pass `ctx` into `EvaluateSlateWithContext(ctx, slate, opts)` so a cancelled or timed-out refresh stops immediately
    instead of running unbounded for 20+ seconds after `replayCancel()`.
  - Inside `EvaluateSlate`'s per-game loops (`buildLinterCorrelations`, `buildPairDiscovery`, `buildPolicyBacktests`,
    `buildParlayGradeSummary`), check `ctx.Err()` and yield (`runtime.Gosched()` or `sleepGamePace` when configured)
    between games so HTTP requests on the single 1 vCPU never wait behind a long compute loop.
- **Avoid running `eval_snapshot` during cold-start `sync_nflverse`:**
  - In `internal/refresh/refresh.go`, track whether `sync_nflverse` ran in the current `RunKick` pass; when it did, skip
    `refreshEvalSnapshotSync` on that same pass so peak nflverse memory and eval memory never overlap in the same
    request. The next background refresh pass (once `nflverse` is fresh and GC has reclaimed its temporary slices) picks
    up any stale eval watermark cleanly.

## Verification

- **Odds pruning & zero-copy cache:**
  - Unit tests in `internal/db` proving `PruneSupersededOdds` removes older `fetched_at` rows for the targeted
    `(game_id, is_prop)` bucket while leaving the other bucket (`lines` vs. `props`) and sibling games intact.
  - Unit test proving partial-market enrichment (`EnrichGameProps` for one market) does not prune other markets.
  - Migration test for `0044_prune_stale_odds.sql` confirming stale rows drop and current rows survive.
  - Concurrency / race test proving concurrent `OddsForWeek` reads and `UpsertOdds` invalidations stay race-free without
    `slices.Clone` on cache hits.
- **Per-game board cache & `pickDetail`:**
  - Unit tests in `internal/board/loader_test.go` verifying `LoadGame` hits cache on repeated category switches,
    invalidates on `OddsVersion` bump, preserves viewer isolation (`Mine` legs never leak across users), and reuses
    single-game odds without scanning `OddsForWeek`.
  - Handler tests and benchmarks in `internal/web/pick_test.go` / `internal/web/phase_timings_test.go` confirming warm
    category switches perform zero odds SQL queries and drop `board_ms` to single-digit milliseconds.
- **Eval memory & CPU bounds:**
  - Unit tests in `internal/eval` verifying `EvaluateSlateWithContext` returns promptly on context cancellation,
    produces identical reports after stripping unused sharp maps from `EvaluatedGame`, and respects a single total
    budget in `SnapshotCache.RefreshIfStale`.
  - Unit test in `internal/refresh` verifying `RunKick` skips `eval_snapshot` in the same pass that executed
    `sync_nflverse`, and runs it on the following pass.
- Run `go test -race ./...`, `golangci-lint run ./...`, and `hadolint Dockerfile`.

## Risks

- **Accidental mutation of shared `oddsCache` slice.** Returning a read-only `[]db.Odds` from `oddsCache.get` would
  cause a data race if any caller sorted or modified it in place. Audit all `OddsForWeek` callers and run
  `go test -race ./...` across the full suite; keep `CurrentOdds` creating a fresh slice before `oddsCache.set`.
- **Over-pruning partial odds updates.** Calling `PruneSupersededOdds` on a partial-market enrichment would drop
  untouched markets in the same game. Only call `PruneSupersededOdds` from full-bucket syncs (`SyncWeekLines`,
  `SyncGameProps`), never from per-market enrichment (`EnrichWeekLines`, `EnrichGameProps`), and cover this in
  `internal/oddsync` tests.
- **`GOMEMLIMIT=700MiB` GC thrashing if live heap approaches 700 MiB.** Cutting `oddsCache` copies, stale odds rows, and
  `eval` sharp maps brings steady-state heap well under 250 MiB, leaving plenty of margin below 700 MiB. Monitor
  `Memory & CPU Utilization (p95)` and `Endpoint Latency` on the GCP dashboard after deploy.
- **Stale per-game board cache when nflverse updates without an odds change.** Tie `gameBoardCache` invalidation to both
  `Store.OddsVersion()` and a short TTL (or `nflverse` sync timestamp) so fresh injury/EPA data is never stuck.

## TODO

### Phase 1: Bound container memory and prune stale odds

Complexity: medium (touches storage caching, SQLite migration, and odds sync bucket boundaries)

Risk: medium (mutating cached slices or over-pruning partial syncs could corrupt board reads; race and sync tests catch
both)

- [x] Set `GOMEMLIMIT=700MiB` in `Dockerfile`, remove the `slices.Clone` allocation in `oddsCache.get`
      (`internal/db/store.go`) after auditing `OddsForWeek` callers for read-only use, and add race tests covering
      concurrent `OddsForWeek` reads and invalidations.
- [x] Add `Store.PruneSupersededOdds` (`internal/db/odds.go`), wire full-bucket lines and game-props syncs in
      `internal/oddsync` to prune older `fetched_at` rows per touched `(game_id, is_prop)` bucket while keeping
      partial-market enrichments untouched, and add migration `0044_prune_stale_odds.sql` with migration and sync tests.

### Phase 2: Cache per-game board and signals across prop-tab switches

Complexity: high (coordinates `board.Loader`, `analyzer.LoadBoardSignals`, and `web.pickDetailData` while preserving
viewer isolation, Versus privacy, and cross-game slip-leg signals)

Risk: medium (cache key omissions could leak viewer picks or show stale injury/EPA signals; unit and Versus route-walk
tests cover isolation)

- [x] Add an `OddsVersion`-keyed (and TTL-bounded) per-game cache to `board.Loader.LoadGame`
      (`internal/board/loader.go`) that stores viewer-independent scored rows, `analyzer.Game`, `TeamEPA`, and
      `PlayerUsage`, overlays `req.Mine` on a shallow copy per request, and avoids `store.OddsForWeek` inside
      `analyzer.LoadBoardSignals` (`internal/analyzer/signals.go`) when only one game's odds are needed; include
      cache-hit, invalidation, and viewer-isolation tests.
- [x] Update `pickDetailData` and `buildPickDetail` (`internal/web/pick.go`) to reuse `loaded.Games`, `TeamEPA`,
      `PlayerUsage`, and `loaded.Roster` instead of calling `boardSignalsForGame` a second time, skip redundant
      highlight recomputation on narrowed category taps (while preserving `All` and `/highlights`), and add benchmarks
      plus tests verifying fast category switches.

### Phase 3: Bound market eval memory and CPU during background refresh

Complexity: medium (requires checking which `analyzer.Game` fields `EvaluateSlate` reads and threading context/pacing
through replay and aggregation)

Risk: low (eval snapshot only feeds `/docs/market-eval` and is covered by deterministic replay parity tests)

- [x] Audit `EvaluateSlate` (`internal/eval`) to drop unused sharp/quote maps from `cachedAnalyzerGame` /
      `EvaluatedGame` once a game is evaluated, add `EvaluateSlateWithContext` with per-game context checks and
      cooperative yields, and enforce one combined deadline across replay and aggregation in
      `SnapshotCache.RefreshIfStale` (`internal/eval/cache.go`) with parity and cancellation tests.
- [x] Update `refresh.Service.RunKick` (`internal/refresh/refresh.go`) so a pass that ran `sync_nflverse` defers
      `refreshEvalSnapshotSync` to the next pass instead of stacking both memory peaks in one cold-start request, with
      unit tests and updated operational notes in `docs/concepts/data-refresh.md`.

## Reviews

- [x] Phase 1 review: agy@gemini-4-neon-medium
- [x] Final review: agy@gemini-4-neon-medium
