---
slug: tap-and-endpoint-latency
run: 20261219-192804-tap-and-endpoint-latency
outcome: done
generated: 2026-12-19T19:49:16Z
---

# Run summary: tap-and-endpoint-latency

## Outcome

- Status: done
- Branch: tap-and-endpoint-latency
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 4
- Checkpoints: 8
- Duration: 19m39s
- Cost: $—
- Fresh input tokens: 1257501
- Cache read tokens: 15167189
- Cache write tokens: 0
- Output tokens: 141595

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 10505065 | $— |
| gemini-4-neon-medium | 6061220 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 12m48s | 65% |
| Gate checks | 1m30s | 8% |
| Review | 3m10s | 16% |
| Other | 2m10s | 11% |

## Phases

### Phase 1: SQLite transaction attribution, write contention relief, and week-scoped odds cache

Tasks:

- [x] Add `Store.TxNamed` in `internal/db/store.go` splitting `wait_ms` (`BeginTx`) and `exec_ms` (`fn` + `Commit`) in `slow sqlite tx` logs, label `internal/db` and `internal/refresh` transaction callers, and chunk standalone `Store.UpsertOdds` calls into 250-row batches with unit tests covering batching, outer-tx atomicity, and slow-tx log fields.
- [x] Add a context-aware write gate (`writeSem` of capacity 1) in `internal/refresh` around background DB write transactions so concurrent ESPN/odds workers fetch HTTP in parallel but serialize SQLite writes, with a `-race` stress test verifying concurrent refreshes and foreground reads succeed without `SQLITE_BUSY` or deadline errors.
- [x] Replace global `txOddsDirty` invalidation with week-scoped `oddsCache` invalidation (`invalidateWeeks` for `UpsertOdds` via `game_id -> week_id` lookup, `invalidateAll` fallback for `SaveManualPlayerMatch` and game deletion) while preserving `Store.OddsVersion()`, with unit tests proving week A writes leave week B cached.

Phase totals: 3 checkpoints, 5m50s, $—, 3793213 input / 47075 output / 3486079 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `Store.TxNamed` in `internal/db/store.go` splitting `wait_ms` (`BeginTx`) and…

- Added `Store.TxNamed(ctx, op, fn)` in `internal/db/store.go` and routed `Store.Tx` through `TxNamed(ctx, "tx", fn)`. Slow transactions now log `op`, `duration_ms`, `wait_ms` (`BeginTx`), and `exec_ms` (`fn` + `Commit`).
- Labeled all production `Tx` callers in `internal/db` (`odds.go`, `slips.go`, `players.go`, `nflverse.go`, `games.go`, `groups.go`, `users.go`, `push.go`, `archive.go`, `live_prob_snapshots.go`, `canonical_backfill.go`) and `internal/refresh` (`sources.go`, `research.go`, `nflverse.go`) with snake_case `op` names.
- Chunked standalone `Store.UpsertOdds` calls into 250-row `TxNamed(ctx, "upsert_odds", ...)` batches while keeping in-tx calls atomic inside the caller's transaction, returning `changed=true` when any batch modifies rows.
- Added `TestTxNamedLogsSlowWaitAndExec` in `internal/db/db_test.go` and `TestUpsertOddsChunkingAndOuterTxAtomicity` in `internal/db/odds_test.go`; both passed under `go test -race`.

### Task 2: Add a context-aware write gate (`writeSem` of capacity 1) in `internal/refresh` around…

- Added a 1-capacity semaphore channel (`writeSem`) and context-aware `Service.withWriteLock(ctx, fn)` helper in `internal/refresh/refresh.go` that checks `ctx.Err()` before acquiring the gate and waits with `select` on `ctx.Done()`.
- Wrapped the background DB write transactions in `internal/refresh/sources.go` (`sync_scoreboard`, `set_game_weather`, `write_odds_lines_enrich`, `write_odds`), `internal/refresh/nflverse.go` (`sync_nflverse`, `BackfillCanonicalPlayers`), and `internal/refresh/research.go` (`upsert_roster`, `set_game_summary`, `upsert_game_log`, `write_odds_props`) in `s.withWriteLock`.
- Kept upstream HTTP fetches outside `withWriteLock` so concurrent workers still fetch in parallel while SQLite write transactions serialize.
- Added `internal/refresh/write_gate_test.go` covering context cancellation/deadlines, parallel fetch + serialized write behavior, and a `-race` stress test with concurrent refresh writers and foreground readers.

### Task 3: Replace global `txOddsDirty` invalidation with week-scoped `oddsCache` invalidation…

- Replaced `txOddsDirty *atomic.Bool` on `Store` with per-transaction `txOddsInvalidation` (`markOddsWeeksDirty`, `markOddsAllDirty`, and `apply`) in `internal/db/store.go`.
- Updated `oddsCache` in `internal/db/store.go` to track `globalEpoch` and per-week `weekVer` tokens (`oddsCacheToken`), adding `invalidateWeeks` and `invalidateAll` while preserving `Store.OddsVersion()`.
- Updated `upsertOddsBatch` in `internal/db/odds.go` to resolve distinct `game_id`s to `week_id`s via `weekIDsForGames` inside the transaction and call `markOddsWeeksDirty`, falling back to `markOddsAllDirty` when no game rows match.
- Updated `SaveManualPlayerMatch` (`internal/db/players.go`) and `PruneSettledWeeks` (`internal/db/games.go`) to call `markOddsAllDirty`.
- Added `TestOddsCacheWeekScopedInvalidation` in `internal/db/odds_test.go` proving week A `UpsertOdds` leaves week B cached while `SaveManualPlayerMatch` and `PruneSettledWeeks` invalidate all weeks.

### Phase 2: Non-blocking on-demand game props

Tasks:

- [x] Add `KickGameProps(ctx, gameID)` on `refresh.Service` (and the web `Refresher` interface) using `kickAsync` + singleflight so on-demand prop syncs run in the background, drain cleanly on shutdown, and publish SSE `board-updated` for the game's week upon completion, with unit tests covering deduplication and SSE publication.
- [x] Update `GET /games/{id}/props` in `internal/web/games.go` and the "Load them" triggers in `web/templates/partials.html` to call `KickGameProps` without blocking: return an immediate "Loading props…" status fragment (`hx-swap="outerHTML"`, `hx-disabled-elt="this"`) when `?slip=` is set, and return cached props immediately when standalone; update `docs/reference/routes.md`, `docs/concepts/slips.md`, and `docs/concepts/data-refresh.md` to reflect the async flow, with handler and template tests.

Phase totals: 2 checkpoints, 2m35s, $—, 1601789 input / 21811 output / 1420034 cache read / 0 cache write tokens

Checkpoints: task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add `KickGameProps(ctx, gameID)` on `refresh.Service` (and the web `Refresher`…

- Added `Service.KickGameProps(ctx, gameID)` and internal `syncGameProps` helper in `internal/refresh/refresh.go` using `kickAsync` and singleflight key `"kick:props:" + gameID` so on-demand prop syncs run in the background, drain cleanly on `Shutdown`, coalesce rapid double-taps, and publish SSE topics for the game's week once on success (whether props changed or were already fresh).
- Added `KickGameProps(ctx context.Context, gameID string)` to `Refresher` in `internal/web/routes.go` and updated the test stubs in `internal/web/research_test.go`, `internal/web/pick_test.go`, `internal/web/games_test.go`, and `internal/web/share_test.go`.
- Added `TestKickGamePropsAsyncSingleFlightAndPublish` in `internal/refresh/pick_test.go` covering empty game ID no-op, cancelled caller context detachment, singleflight deduplication across 4 concurrent callers, SSE publication on changed and fresh props, and shutdown gating.

### Task 5: Update `GET /games/{id}/props` in `internal/web/games.go` and the "Load them" triggers…

- Updated `gameHandlers.props` in `internal/web/games.go` to call `h.deps.Refresh.KickGameProps(r.Context(), gameID)` asynchronously instead of blocking on `SyncGameProps`, returning an immediate inline "Loading props…" status fragment (no synchronous `Hx-Trigger: board-updated`) when `?slip=` is set and rendering cached props immediately when standalone (with `Loading: kicked` on `GamePropsView`).
- Updated `web/templates/partials.html` to switch both "Load them" triggers to `hx-swap="outerHTML"` and `hx-disabled-elt="this"`, and added an inline "Loading props…" status notice inside `game-props` when no props are cached and a background refresh was kicked.
- Updated `docs/reference/routes.md`, `docs/concepts/slips.md`, and `docs/concepts/data-refresh.md` to document the async `KickGameProps` kickoff, inline loading fragment, and SSE `board-updated` refresh.
- Updated `internal/web/games_test.go` and `internal/web/pick_test.go` to assert `KickGameProps` is invoked without blocking, no synchronous `Hx-Trigger: board-updated` is sent, and both "Load them" buttons carry `hx-swap="outerHTML"` and `hx-disabled-elt="this"`.

### Phase 3: Complete server phase timing on hot partials

Tasks:

- [x] Instrument `highlights` (`internal/web/slips.go`), `pickDock` / `pickDockData` (`internal/web/pick.go`, removing any duplicate outer timing in `pickPageData`), and `games.props` (`internal/web/games.go`) with `AddDBTiming`, `AddBoardTiming`, and context-aware `AddRenderTiming`, and add handler tests verifying non-zero `DB()` and `Render()` phase timings.

Phase totals: 1 checkpoints, 2m29s, $—, 2264894 input / 19636 output / 2117116 cache read / 0 cache write tokens

Checkpoints: task-6 Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Instrument `highlights` (`internal/web/slips.go`), `pickDock` / `pickDockData`…

- Instrumented `gameHandlers.props` (`internal/web/games.go`) with `AddDBTiming` around `GameByID`, `OddsForGame`, `SlipsForWeek`, and `RosterForTeams`, `AddBoardTiming` around `board.BuildDualBook` and `groupProps`, and `renderPartialCtx` for `AddRenderTiming` (removing the now-unused `gameHandlers.renderPartial`).
- Fixed an in-flight deduplication race in `Service.KickGameProps` (`internal/refresh/refresh.go`) using `inFlightProps` (`sync.Map`) and a `bool` return from `kickAsync` so rapid concurrent calls coalesce into one goroutine and one `publishWeek`.
- Instrumented `pickDock`, `pickDockData`, and `dockFrom` (`internal/web/pick.go`) with `AddDBTiming` (around `LegsForSlip`, `GamesForWeek`, `SlipMembers`, `WeekPast`, and `analyzer.LoadSlipSignals`), `AddBoardTiming` (around analyzer review and chance breakdown), and `renderPartialCtx`, and removed the duplicate outer `dockStart` timing wrapper in `pickPageData`.
- Instrumented `slipHandlers.highlights`, `slipBoardRows`, and `slipHighlights` (`internal/web/slips.go`) with `AddDBTiming`, `AddBoardTiming`, and `renderPartialCtx`.
- Extended `TestSlipRoutesRecordDBTiming` (`internal/web/slips_unit_test.go`) to cover `GET /slips/{id}/highlights` and `GET /slips/{id}/pick/dock`, and added `TestGamePropsRecordsPhaseTimings` (`internal/web/games_test.go`) to cover standalone `GET /games/{id}/props`.

### Phase 4: Immediate HTMX tap feedback and stable-height loading states

Tasks:

- [x] Add `.htmx-request` loading-state styles (subtle shimmer/opacity preserving container height and active tap press feedback) in `web/tailwind/input.css`, regenerate `web/static/app.css` via `go generate ./...`, wire `hx-indicator="#pick-body"` on `/pick/results` controls and `hx-indicator="#pick-detail"` on `/pick/detail` tabs/search in `web/templates/partials.html`, and add template assertions in `internal/web/pick_test.go`.

Phase totals: 2 checkpoints, 8m14s, $—, 8522714 input / 48481 output / 7947685 cache read / 0 cache write tokens

Checkpoints: task-7, final Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Add `.htmx-request` loading-state styles (subtle shimmer/opacity preserving container…

- Added immediate tap press feedback (`transform: scale(0.98)`, opacity fade on `:active`) for HTMX links and buttons in `web/tailwind/input.css`, plus stable-height `.htmx-request` / `.ui-tap-pending` opacity and shimmer overlay styles for `#pick-body`, `#pick-detail`, and `#pick-slate` using `--accent-soft` with `prefers-reduced-motion` support.
- Regenerated `web/static/app.css` via `good-vibes verify generate` (`go generate ./...`).
- Wired `hx-indicator="#pick-body"` on `/pick/results` controls (search form, window filters, game cards, refresh button, and back-to-games link) and `hx-indicator="#pick-detail"` on `/pick/detail` controls (mobile detail search form, market tabs, team filters, group-by links, and sort links) in `web/templates/partials.html`.
- Added `TestPickBoardWiresHTMXIndicators` in `internal/web/pick_test.go` verifying `/pick/results` and `/pick/detail` controls carry their matching `hx-indicator` attributes; test passed via `go test -short ./internal/web -run TestPickBoardWiresHTMXIndicators`.

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
