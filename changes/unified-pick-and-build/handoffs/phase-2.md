# Phase 2: Phase 2: Add signal filters (`+EV`, `Good Price`, `Stats Edge`) to `board.Query` and `pickState`

## Done

### Task 3: Add `SignalFilter` (`ev`, `good_price`, `stats`) to `internal/board` (`Query`, `Row`…

- Added `board.SignalFilter` (`SignalNone`, `SignalEV`, `SignalGoodPrice`, `SignalStats`), parsing/labels, `Query.Signal`, and `Row.MatchesSignal` in `internal/board`.
- Added `Row.HasEV` / `Row.HasStatsEdge` tagging during scoring (`ScoreRowsWithStats`), with loader paths passing cached stats so `+EV`, `Good Price`, and `Stats Edge` signals work without extra DB reads.
- Added per-game `.EVCount`, `.GoodPriceCount`, and `.StatsCount` on `GameCard`, slate-wide counts/map on `Slate`, and signal filtering in `BuildSlate` (games need at least one matching unpicked row) and `Detail` (visible rows, tabs, and sections filtered).
- Added `fieldSignal` (`sig` query/form param) to `pickState` so signal filters round-trip through URLs, hidden fields, and HTMX state; threaded `state.Signal` into the pick detail query.
- Added unit tests for parsing/labels, slate counts and filtering, detail filtering, row flag tagging, and `pickState` signal round-trips.

### Task 4: Render compact signal filter chips (`+EV`, `Good Price`, `Stats Edge` with counts) in…

- Added compact `+EV`, `Good Price`, and `Stats Edge` signal chips with pre-filter counts to `#pick-slate`; the active chip clears the filter, and every chip carries `sig`, HTMX target/indicator, and full-page push URLs.
- Added a clearable active-signal chip (`Show all lines`) to `#pick-detail` that swaps the full `#pick-body` via `/pick/results`, keeping the open game and updating hidden `sig` state together.
- Added signal-aware empty copy in `#pick-slate` and `#pick-detail`, and hid the legacy game highlights strip while a signal filter is active so non-matching legs cannot leak back into the open game.
- Added handler tests covering chip labels/counts, slate and detail filtering, signal preservation across HTMX searches/tabs/slate swaps, empty states, and zero extra sync calls.

### Phase review fix

- Signal counts now skip picked rows, so chip counts match what slate and detail filtering can show; `Slate` exposes only `SignalCounts` instead of duplicated scalar fields.
- Signal chips and detail signal state render only for editable scored boards (hidden on locked/graded and empty slates), with a locked-slip test, and stale `sig` params are dropped for non-editable slips.
- Shared deterministic stats-edge predicates (L5, opportunity, defense matchup, vacated usage, stats and out-status lookups) moved to a leaf `internal/signals` package used by both `internal/board` and `internal/research`.
- `Row.MatchesSignal` reads `Row.HasEV` as the single `+EV` authority, and the legacy game highlights strip now filters its source rows by the active signal instead of being hidden.
- Added branch tests for opportunity, defense rank boundaries, and vacated-usage guards; slate signal chips now use the same `min-h-12` tap target as window chips.

## Deviations

### Task 3

- `internal/board` cannot import `internal/research` because `research` imports `board`. Instead of reusing research's unexported proof helpers directly, `RowHasStatsEdge` mirrors the same deterministic L5/opportunity/EPA/vacated-usage checks over cached analyzer data with no additional queries.

## Open issues

### Task 3

- Signal filter chips/counts and the in-game "Show all lines" clear control are not rendered yet; they belong to the next Phase 2 task.
- Rows on locked/non-editable slips skip `WithSignals`, so `HasEV`/`HasStatsEdge` flags remain false there by design until a future read path opts in.

### Task 4

- The legacy game highlights strip is suppressed whenever `sig` is active; Phase 3's Featured Shelf should filter its source rows by `state.Signal` (or hide consistently) once it replaces this strip.
- The Phase 1 Quick Picks shelf still renders on a signal-filtered slate because its mount condition only checks `q` and `win`; Phase 3 can decide whether Quick Picks respect or ignore the active signal filter.

## Next-phase notes

### Task 3

- `pickState` includes `sig` in `HiddenFields`, `NonBoostHiddenFields`, and `values()` automatically, so all HTMX swaps, search submits, window chips, and game links should preserve it once rendered.
- `Slate` exposes both direct counts (`EVCount`, `GoodPriceCount`, `StatsCount`) and `SignalCounts[board.SignalFilter]`; `GameCard` carries per-game counts.
- `board.Detail` already filters rows by `Query.Signal` and sets `GameDetail.Signal`; `buildPickDetail` passes `state.Signal`. Use `state.With(fieldSignal, "")` for a clear-filter chip.
- `BuildSlate` applies signal filtering after computing pre-filter counts and keeps only games with an unpicked matching row, while still resolving the open game consistently.

### Task 4

- `PickSlateView.Signals` is built by `signalChips` from `board.Slate.SignalCounts`; inactive chips link to `/pick/results?sig=...`, active chips link to the cleared state, and counts render even at `0`.
- `PickDetailView` now carries `Signal`, `SignalLabel`, `SignalClearHref`, and `SignalClearPushURL`, filled by `applyDetailSignal`; the detail section emits `data-signal` and the clear chip wrapper emits `data-active-signal`.
- The clear chip targets `#pick-body` through the results endpoint on purpose so `#pick-state` stays in sync with the slate; keep that behavior when `pickState` gains build-mode URL helpers.
- Signal handler tests live in `internal/web/pick_test.go` with helpers `seedSignalBoard` and `anchorContaining` (`TestPickSignalChipsFilterSlateAndDetail`, `TestPickSignalFiltersMakeNoExtraSyncCalls`).

### Phase review fix

- `internal/signals` is now the shared home for stats-edge predicates and proof inputs; Phase 3 featured-shelf and highlights work should build from that package rather than re-adding local copies.
- Signal filters are cleared for non-editable slips in handler load paths (`pickEditableState`), matching the hidden signal chips on locked and graded boards.
- The legacy game highlights strip stays visible under a signal filter but narrows to matching rows; Phase 3 should keep that behavior when replacing it with the Featured Shelf.

## Files touched

- `internal/board/board.go`
- `internal/board/loader.go`
- `internal/board/signal_filter.go`
- `internal/board/signal_filter_test.go`
- `internal/research/builder.go`
- `internal/research/scripts.go`
- `internal/research/story.go`
- `internal/signals/signals.go`
- `internal/web/pick.go`
- `internal/web/pick_state.go`
- `internal/web/pick_state_internal_test.go`
- `internal/web/pick_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, phase-2-review-2
- Verify: verify passed: gv-fix 200ms, generate changed: web/static/app.css, mod 0s, lint reused, changed: internal/board/signal_filter_test.go, internal/signals/signals.go, test 9.5s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 1
