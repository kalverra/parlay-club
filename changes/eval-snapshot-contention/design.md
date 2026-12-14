# Design: Bound eval snapshot refresh so background replay does not stall page loads

## Key decisions

- **Approach:** Replace the `sync_state` nflverse timestamp in `Store.EvalWatermark` with a fingerprint of
  `nflverse_player_aliases` (`COUNT(*)` and max key) so no-op nflverse syncs never trigger a rebuild; add context
  cancellation checks and an optional per-game pace delay in `eval.LoadMarketSlate` so background replay yields CPU and
  SQLite read-pool slots; and launch `refreshEvalSnapshot` asynchronously off `refresh.Service.kick` (tracked by `s.wg`,
  bounded by `s.stopCtx` and `evalSnapshotTimeout`, deduplicated so concurrent kicks do not stack goroutines).
- **Touches:** `internal/db/eval_snapshots.go` (+ tests), `internal/eval/types.go`, `internal/eval/loader.go`,
  `internal/eval/cache.go` (+ tests), and `internal/refresh/refresh.go` (+ tests). `eval_snapshots` schema, Market Eval
  and Process vs. Outcome grading rules, and page templates stay unchanged.
- **Done when:** An unchanged nflverse sync leaves `EvalWatermark` unchanged and does not trigger an eval rebuild; a
  real rebuild (after a new final game, final boxscore update, or new player alias) runs off the synchronous `kick()`
  path, stops promptly on `Shutdown` or context cancel, and yields between games so concurrent HTTP reads do not stall.

## Context

`refresh.Service.kick` (`internal/refresh/refresh.go`) runs on authenticated full-page loads. At the end of each pass,
it calls `s.refreshEvalSnapshot(ctx, now)` synchronously before `defer s.notifyAfterPass(ctx)` runs.

`SnapshotCache.RefreshIfStale` (`internal/eval/cache.go`) checks `store.EvalWatermark(ctx)`. Today `Store.EvalWatermark`
(`internal/db/eval_snapshots.go`) builds a string from:

1. `COUNT(*)` and `MAX(id)` of `games WHERE status = 'FINAL'`
2. `MAX(fetched_at)` from `sync_state WHERE source LIKE 'nflverse:season:%'`
3. `MAX(r.id)` of `api_responses` for final games' `espn:summary:<id>` rows

When the watermark changes, `RefreshIfStale` calls `eval.LoadMarketSlate` (`internal/eval/loader.go`), which loops over
every week and every final game in SQLite, reading archived rosters, pre-kickoff odds, and boxscores from
`api_responses`/`api_bodies` through the 4-connection read pool, grading every canonical leg in memory, and writing one
row via `store.UpsertEvalSnapshot`.

```mermaid
flowchart LR
  KICK["refresh.Service.kick"] -->|"sync call"| CACHE["SnapshotCache.RefreshIfStale"]
  CACHE -->|"checks"| WM["Store.EvalWatermark<br/>(includes sync_state nflverse fetched_at)"]
  CACHE -->|"on mismatch"| LOAD["eval.LoadMarketSlate<br/>(unyielding loop over all final games)"]
  LOAD -->|"1 row"| UPSERT["store.UpsertEvalSnapshot"]
  KICK -->|"blocked until eval finishes"| AFTER["defer notifyAfterPass"]
```

`LoadMarketSlate` only touches one nflverse table indirectly (`NFLversePlayerAliasesForESPNIDs` via
`replay.LoadPreKickoffGameOdds`). It never reads `nflverse_player_weeks` or `nflverse_team_stats`. Because
`EvalWatermark` watches `sync_state.fetched_at`, every Sunday morning nflverse refresh invalidates the snapshot even
when no aliases or final games changed.

## Approach

### 1. Scope `EvalWatermark` to `nflverse_player_aliases`

Replace the `sync_state` subquery in `Store.EvalWatermark` (`internal/db/eval_snapshots.go`) with a content fingerprint
of `nflverse_player_aliases`:

```sql
(SELECT COUNT(*) FROM nflverse_player_aliases),
COALESCE((SELECT MAX(espn_id || ':' || norm_name) FROM nflverse_player_aliases), '')
```

Format the watermark as `final=%d:%s|aliases=%d:%s|espn=%d`. Because `nflverse_player_aliases` has primary key
`(espn_id, norm_name)`, this fingerprint ignores `updated_at` bumps from unchanged syncs and only advances when an alias
row is actually added or removed. The change alters the watermark format once, causing one clean rebuild on first boot
after deploy.

### 2. Cancel-aware, paced archive replay in `internal/eval`

Add an optional `GamePace time.Duration` field to `eval.Filter` (default `0`, so offline CLI runs and unit tests run at
full speed). Inside `eval.LoadMarketSlate`:

- Check `if err := ctx.Err(); err != nil { return MarketSlate{}, err }` at the start of each week and each final game.
- After processing a final game (when `filter.GamePace > 0`), sleep for `filter.GamePace` using a `select` on
  `ctx.Done()` and `time.NewTimer(filter.GamePace)` (stopping the timer on cancel).

Add a `GamePace time.Duration` option/field on `SnapshotCache` (or `RefreshWithPace` / `WithGamePace(d time.Duration)`
constructor option, defaulting to `0` for tests and set to a small value such as `15 * time.Millisecond` in production
wiring). Across ~200 final games, 15 ms per game adds only ~3 seconds of wall time while giving the Go scheduler and the
4-connection SQLite read pool regular breathing room for concurrent user requests.

### 3. Asynchronous, non-stacking eval refresh in `internal/refresh`

Decouple `refreshEvalSnapshot` from the synchronous `kick()` path:

```mermaid
sequenceDiagram
  participant K as refresh.Service.kick
  participant S as Service (evalRunning atomic)
  participant G as Eval goroutine (tracked by s.wg)
  participant C as SnapshotCache.RefreshIfStale

  K->>S: triggerEvalSnapshot(now)
  alt evalRunning.CompareAndSwap(false, true)
    S->>G: go func() (s.wg.Add(1))
    K-->>K: returns immediately, runs notifyAfterPass
    G->>C: RefreshIfStale(evalCtx, store, now)
    C-->>G: rebuilt / nil / err
    G->>S: evalRunning.Store(false), s.wg.Done()
  else already running
    S-->>K: skip (no duplicate goroutine)
  end
```

- `Service` holds `evalRunning atomic.Bool`. `triggerEvalSnapshot(now)` checks
  `s.evalCache == nil || s.store == nil || s.stopping()` and uses `s.evalRunning.CompareAndSwap(false, true)`.
- The spawned goroutine is tracked by `s.wg` (incremented before spawning, decremented on exit) and uses `s.stopCtx`
  wrapped with `evalSnapshotTimeout` (`45 * time.Second`), so `Service.Shutdown` cancels it immediately and waits for
  clean exit before the database closes.
- Rejected alternative: caching per-game evaluated legs in a new SQLite table. That adds schema migration, cache
  invalidation complexity, and Litestream write volume for a rebuild that only runs when games actually go final.

## Verification

- `go test ./internal/db/... ./internal/eval/... ./internal/refresh/...` and `golangci-lint run`.
- Watermark invariance: upsert `sync_state` for `nflverse:season:2026` without changing `nflverse_player_aliases` and
  verify `EvalWatermark` is identical; insert a new alias row and verify `EvalWatermark` changes; update a final game's
  summary and verify `EvalWatermark` changes.
- Cancellation & pacing: run `LoadMarketSlate` with `GamePace: 5 * time.Millisecond` and a canceled context midway
  through the slate; verify it returns `context.Canceled` promptly without scanning remaining games.
- Async lifecycle: stub `SnapshotCache.loadSlate` to block on a channel, call `Service.kick`, verify `kick` and
  `notifyAfterPass` complete immediately, verify a second `kick` does not spawn a second eval goroutine, and verify
  `Service.Shutdown` cancels the in-flight eval and returns cleanly.

## Risks

- **Alias key collision on same-count swap:** If one alias row is deleted and a lexicographically smaller one is
  inserted in the same sync, `COUNT(*)` and `MAX(espn_id || ':' || norm_name)` could theoretically stay equal. In
  practice nflverse aliases are additive across a season, so this is negligible.
- **First-boot rebuild:** Changing the watermark format from `nflverse=...` to `aliases=...` triggers one rebuild on the
  first page load after deploy; because it now runs asynchronously and paced, it will not block that request.
- **Background work after HTTP response on Cloud Run:** Cloud Run throttles CPU once all requests finish. If a user
  closes the tab immediately after a game goes final, the async eval may pause until the next request or SSE ping wakes
  the instance, at which point it completes or retries cleanly on the next kick.

## TODO

### Phase 1: Scope eval watermark to player-alias changes

Complexity: low (local SQL query and unit test update in one package)

Risk: medium (watermark bugs can leave the Market Eval cache stale, though unit tests verify each invalidation trigger)

- [x] Update `Store.EvalWatermark` in `internal/db/eval_snapshots.go` to fingerprint `nflverse_player_aliases`
      (`COUNT(*)` and `COALESCE(MAX(espn_id || ':' || norm_name), '')`) instead of `sync_state` nflverse `fetched_at`,
      and update `internal/db/eval_snapshots_test.go` to verify unchanged nflverse syncs do not advance the watermark
      while alias additions, new final games, and replaced final summaries do.

### Phase 2: Pace archive replay and run eval refresh asynchronously

Complexity: medium (coordinates cancellation, pacing, and goroutine lifecycle across `internal/eval`,
`internal/refresh`, and `cmd/server`)

Risk: medium (async goroutines must respect `Service.Shutdown` and `s.wg` to avoid races on database close, covered by
targeted concurrency and shutdown tests)

- [x] Add `GamePace time.Duration` to `eval.Filter` and `SnapshotCache` (`WithGamePace` option), check `ctx.Err()` at
  week and game boundaries, and sleep with context-aware timer between final games in `internal/eval/loader.go` and
  `internal/eval/cache.go`; wire a small default pace (e.g. `15 * time.Millisecond`) in `cmd/server/main.go` and add
  cancellation/pacing tests in `internal/eval/`.
- [x] Switch `refresh.Service` (`internal/refresh/refresh.go`) to trigger `refreshEvalSnapshot` asynchronously using
      `evalRunning atomic.Bool`, `s.wg`, and `s.stopCtx` with `evalSnapshotTimeout`, and add tests in
      `internal/refresh/` proving `kick()` and `notifyAfterPass` do not wait for eval replay, concurrent kicks coalesce,
      and `Shutdown()` cancels and drains an in-flight eval cleanly.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
