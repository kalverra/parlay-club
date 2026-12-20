---
slug: eval-per-game-cache
run: 20261220-131701-eval-per-game-cache
outcome: done
generated: 2026-12-20T13:28:39Z
---

# Run summary: eval-per-game-cache

## Outcome

- Status: done
- Branch: eval-per-game-cache
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 2
- Checkpoints: 4
- Duration: 10m48s
- Cost: $—
- Fresh input tokens: 567946
- Cache read tokens: 5627155
- Cache write tokens: 0
- Output tokens: 63084

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 3753833 | $— |
| gemini-4-neon-medium | 2504352 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 6m24s | 59% |
| Gate checks | 36s | 6% |
| Review | 2m26s | 23% |
| Other | 1m22s | 13% |

## Phases

### Phase 1: Add `eval_game_cache` table, DB helpers, and sandbox reset

Tasks:

- [x] Add migration `internal/db/migrations/0039_eval_game_cache.sql` creating `eval_game_cache`, add `EvalGameCacheEntries`, `UpsertEvalGameCache`, and `EvalGameInputs` in `internal/db/eval_game_cache.go` with unit tests in `internal/db/eval_game_cache_test.go`, update `internal/db/migrate_test.go` (`latestSchemaVersion = 39` and table list), add `"DELETE FROM eval_game_cache"` to `internal/sandbox/reset.go` (with test coverage in `internal/sandbox/reset_test.go`), and document `eval_game_cache` in `docs/reference/schema.md`.

Phase totals: 1 checkpoints, 1m56s, $—, 876734 input / 11296 output / 790077 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add migration `internal/db/migrations/0039_eval_game_cache.sql` creating…

- Added migration `internal/db/migrations/0039_eval_game_cache.sql` creating `eval_game_cache`.
- Added `EvalGameCacheRow`, `EvalGameInputState`, `EvalGameCacheEntries`, `UpsertEvalGameCache`, and `EvalGameInputs` in `internal/db/eval_game_cache.go` with unit tests in `internal/db/eval_game_cache_test.go`.
- Updated `internal/db/migrate_test.go` (`latestSchemaVersion = 39` and `"eval_game_cache"` table) and `internal/db/migrate_internal_test.go` (expected version `39` in `TestMigration0002PreservesData`).
- Added `"DELETE FROM eval_game_cache"` to `internal/sandbox/reset.go` and verified deletion in `internal/sandbox/reset_test.go`.
- Documented migration `0039_eval_game_cache.sql`, the `eval_game_cache` table row, and DDL in `docs/reference/schema.md` (`good-vibes docs lint` passed with 0 errors).

### Phase 2: Implement per-game cached loader and wire `SnapshotCache`

Tasks:

- [x] Factor `evaluateFinalGame` in `internal/eval/loader.go`, add gzipped `cachedGamePayload` encoding/decoding (including `Sharp`, `SharpByLine`, `Quotes`, and `gameCoverage`) and `LoadMarketSlateCached` in `internal/eval/game_cache.go` with sequential `Leg.ID` / `Report.LegID` reassignment and per-game incremental persistence, and add parity, single-game invalidation, zero-odds game, corrupt-row, and interrupted-resume tests in `internal/eval/game_cache_test.go`.
- [x] Switch `eval.SnapshotCache` in `internal/eval/cache.go` to default to `LoadMarketSlateCached` (keeping `LoadMarketSlate` read-only for `cmd/eval`), verify `internal/eval/cache_test.go` passes, and update `docs/concepts/data-refresh.md` to describe incremental per-game eval caching.

Phase totals: 3 checkpoints, 8m25s, $—, 5169314 input / 48005 output / 4723434 cache read / 0 cache write tokens

Checkpoints: task-2, task-3, final Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Factor `evaluateFinalGame` in `internal/eval/loader.go`, add gzipped…

- Factored `evaluateFinalGame` and `assignSlateLegIDs` in `internal/eval/loader.go` so `LoadMarketSlate` and `LoadMarketSlateCached` share the same per-game reconstruction, grading, and dense sequential `Leg.ID`/`Report.LegID` assignment (`1..N`), while keeping `LoadMarketSlate` read-only.
- Added `internal/eval/game_cache.go` with `gameCoverage`, `cachedAnalyzerGame` (serializing `analyzer.Game`'s `json:"-"` `Sharp`, `SharpByLine`, and `Quotes` maps as sorted slices), gzipped `cachedGamePayload` encode/decode (`gzip.BestSpeed`), `evalGameFingerprint` (formatting `*int` scores safely as `"nil"` or integer text), and `LoadMarketSlateCached` with immediate per-game upsert persistence and `GamePace` sleeps on cache misses only.
- Added `internal/eval/game_cache_test.go` covering cold/warm bit-for-bit parity (including zero-odds final game, Push/Void legs, sharp/quote maps, and dense sequential IDs), incremental single-new-final-game replay, score/summary/alias/version invalidation matrix, corrupt row self-healing, and interrupted cold-rebuild resume.

### Task 3: Switch `eval.SnapshotCache` in `internal/eval/cache.go` to default to…

- Switched `eval.SnapshotCache.RefreshIfStale` in `internal/eval/cache.go` to default `loader` to `LoadMarketSlateCached` and updated the `loadSlate` doc comment, keeping `LoadMarketSlate` read-only for `cmd/eval`.
- Updated `docs/concepts/data-refresh.md` (step 6 under "One pass") to describe incremental per-game eval caching via `LoadMarketSlateCached` and `eval_game_cache`, staying within the concept doc's line and code-span budgets (`good-vibes docs lint`: 0 errors).
- Verified `go test -race ./internal/eval/...` passes, including `internal/eval/cache_test.go`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
