---
slug: market-eval-page
run: 20261209-013447-market-eval-page
outcome: done
generated: 2026-12-09T01:58:41Z
---

# Run summary: market-eval-page

## Outcome

- Status: done
- Branch: market-eval-page
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 5 of 5
- Phases: 3
- Checkpoints: 6
- Duration: 22m52s
- Cost: $—
- Fresh input tokens: 1251447
- Cache read tokens: 18393713
- Cache write tokens: 0
- Output tokens: 151885

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 14232680 | $— |
| gemini-4-neon-medium | 5564365 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 17m12s | 75% |
| Gate checks | 5s | 0% |
| Review | 3m59s | 17% |
| Other | 1m37s | 7% |

## Phases

### Phase 1: Deterministic synthetic Parlay-grade evaluation

Tasks:

- [x] Add `ParlayGradeSummary` and `ParlayGradeRow` to `internal/eval/types.go`, implement deterministic seeded 2–6 leg cross-game and same-game parlay sampling and `A`–`F` `ReviewSlip` aggregation in `internal/eval/parlays.go`, wire it into `EvaluateSlateWithOptions` and `cmd/eval` text output, and add unit tests verifying determinism, opposing-side exclusion, and `A`–`F` hold/payout/ROI math.

Phase totals: 1 checkpoints, 2m46s, $—, 2198668 input / 22733 output / 2057888 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `ParlayGradeSummary` and `ParlayGradeRow` to `internal/eval/types.go`, implement…

- Added `ParlayGradeRow`, `ParlayGradeSummary`, and `Report.ParlayGrades` to `internal/eval/types.go`.
- Implemented deterministic per-week seeded 2–6 leg cross-game (up to 200/week/size) and same-game (up to 50/week/size) parlay sampling, opposing-side filtering, `analyzer.ReviewSlip` grading, and `A`–`F` hold/payout/ROI aggregation in `internal/eval/parlays.go`.
- Wired `buildParlayGradeSummary` into `EvaluateSlateWithOptions` in `internal/eval/eval.go` and added `PARLAY GRADES` text output to `cmd/eval/main.go`.
- Added unit tests in `internal/eval/eval_test.go` and `cmd/eval/main_test.go` covering determinism, opposing-side exclusion, and `A`–`F` payout/hold/ROI math.

### Phase 2: SQLite-and-memory eval snapshot cache and background refresh

Tasks:

- [x] Add migration `0030_eval_snapshots.sql`, `db.Store` watermark and snapshot methods (`EvalWatermark`, `EvalSnapshot`, `UpsertEvalSnapshot`), and `eval_snapshots` cleanup in `internal/sandbox` reset; build `eval.SnapshotCache` (`Get`, `RefreshIfStale`, `Invalidate`, `SnapshotVersion`, `singleflight`) with tests covering cold-start SQLite reload, watermark/version invalidation, and concurrent refresh deduplication; update `docs/reference/schema.md`.
- [x] Hook `eval.SnapshotCache.RefreshIfStale` into `refresh.Service.kick` (guarded by watermark and bounded timeout), wire `eval.SnapshotCache` in `cmd/server` (production and sandbox) and `web.Dependencies`, and add integration tests verifying a newly `FINAL` game or `nflverse` update refreshes the snapshot once in the background without blocking requests; update `docs/concepts/data-refresh.md`.

Phase totals: 2 checkpoints, 6m12s, $—, 5651983 input / 44793 output / 5340367 cache read / 0 cache write tokens

Checkpoints: task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Add migration `0030_eval_snapshots.sql`, `db.Store` watermark and snapshot methods…

- Added migration `0030_eval_snapshots.sql` creating `eval_snapshots` (`scope_key`, `watermark`, `version`, `payload_json`, `computed_at`) and updated migration tests to schema version 30.
- Implemented `db.Store.EvalWatermark`, `db.Store.EvalSnapshot`, and `db.Store.UpsertEvalSnapshot` in `internal/db/eval_snapshots.go` with unit tests in `internal/db/eval_snapshots_test.go`.
- Added `DELETE FROM eval_snapshots` to `sandbox.Clear` in `internal/sandbox/reset.go` with a test in `internal/sandbox/reset_test.go`.
- Built `eval.SnapshotCache` (`Get`, `RefreshIfStale`, `Invalidate`, `SnapshotVersion`, `MarketScopeKey`, `singleflight`) in `internal/eval/cache.go` and tests in `internal/eval/cache_test.go` covering cold-start SQLite reload, watermark/version/corrupt-JSON invalidation, and concurrent `singleflight` deduplication.
- Updated `docs/reference/schema.md` with migration `0030_eval_snapshots.sql` and the `eval_snapshots` table definition.

### Task 3: Hook `eval.SnapshotCache.RefreshIfStale` into `refresh.Service.kick` (guarded by…

- Hooked `eval.SnapshotCache.RefreshIfStale` into `refresh.Service.kick` (after waiting for the pass's free sources or game-day prefill) and `refresh.Service.RunOnce` via `refreshEvalSnapshot` with a 45-second timeout (`evalSnapshotTimeout`) and `stopCtx` cancellation.
- Wired `eval.SnapshotCache` into `web.Dependencies` (`internal/web/routes.go`, defaulting to `&eval.SnapshotCache{}` when nil), production services in `cmd/server/main.go`, and `sandboxRuntime` in `cmd/server/sandbox.go` (invalidating the in-memory pointer on `sandbox.Clear`).
- Added integration test `TestKickRefreshesEvalSnapshotOnFinalGameAndNFLverseUpdate` in `internal/refresh/eval_snapshot_test.go` verifying `Kick()` returns immediately, rebuilds once when a game transitions to `FINAL` or `nflverse` syncs, and skips unchanged watermarks.
- Updated `docs/concepts/data-refresh.md` with the eval snapshot refresh step in `One pass` (`good-vibes docs lint` passes with 0 errors).

### Phase 3: Market-wide eval page, inline SVG charts, and cross-page links

Tasks:

- [x] Implement `GET /docs/market-eval` (`internal/web/market_eval.go` and `web/templates/market_eval.html`) with phone-first inline SVG charts (Hit-chance calibration curve, Price tag ROI/hold bars, synthetic `A`–`F` Parlay grade ROI/hold bars), policy backtest and linter lift tables, sample-size/variance notes, and empty/warming states, with handler and theme tests covering auth, zero-scan warm reads, empty state, and untouched `301` legacy redirects.
- [x] Add subtle `?from=` links to `/docs/market-eval` from the Record Book (**How the grades held up**, keeping it explicitly scoped to **This group**), Profile, and Grading guide (`web/templates/record.html`, `web/templates/profile.html`, `web/templates/docs_grading.html`) with handler tests verifying link rendering and `← Back` round-trips; update `docs/concepts/docs-hub.md`, `docs/concepts/record-book.md`, and `docs/reference/routes.md`.

Phase totals: 3 checkpoints, 13m21s, $—, 11621612 input / 80615 output / 10860820 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, final Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Implement `GET /docs/market-eval` (`internal/web/market_eval.go` and…

- Added `GET /docs/market-eval` in `internal/web/slips.go` and registered `market-eval` in `internal/web/render.go`.
- Implemented `internal/web/market_eval.go` to read from `eval.SnapshotCache.Get` without scanning the archive and build view models plus precomputed SVG coordinates for hit-chance calibration, Price tag ROI bars, and `A`–`F` Parlay grade ROI bars.
- Created `web/templates/market_eval.html` with phone-first inline SVGs using semantic theme tokens, calibration family breakdown, policy backtests, linter lift table, overlapping-leg variance note, and warming/empty states.
- Added `internal/web/market_eval_test.go` covering warming/empty states, zero-scan warm reads, `safeReturnPath` `← Back` round-trips, `RequireUser` auth redirect, untouched `301` legacy redirects, and semantic-token SVG checks across all three themes; updated `web/static/app.css` via `go generate ./...`.

### Task 5: Add subtle `?from=` links to `/docs/market-eval` from the Record Book (**How the grades…

- Added a "Scoped to This group" footer link to `/docs/market-eval?from=/record` inside the Record Book's "How the grades held up" section (`web/templates/record.html`).
- Added compact deep-dive cards linking to `/docs/market-eval?from=/me` on Profile (`web/templates/profile.html`) and `/docs/market-eval?from=/docs/grading` on Grading & Rules (`web/templates/analyzer_guide.html`), and regenerated `web/static/app.css`.
- Added handler tests in `internal/web/record_test.go` and `internal/web/market_eval_test.go` verifying link rendering and `← Back` round-trips for `/record`, `/me`, and `/docs/grading`.
- Updated `docs/concepts/docs-hub.md`, `docs/concepts/record-book.md`, and `docs/reference/routes.md` to document `GET /docs/market-eval` and the group-scoped cross-page links.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
