## Done

- Added `board.SignalFilter` (`SignalNone`, `SignalEV`, `SignalGoodPrice`, `SignalStats`), parsing/labels, `Query.Signal`, and `Row.MatchesSignal` in `internal/board`.
- Added `Row.HasEV` / `Row.HasStatsEdge` tagging during scoring (`ScoreRowsWithStats`), with loader paths passing cached stats so `+EV`, `Good Price`, and `Stats Edge` signals work without extra DB reads.
- Added per-game `.EVCount`, `.GoodPriceCount`, and `.StatsCount` on `GameCard`, slate-wide counts/map on `Slate`, and signal filtering in `BuildSlate` (games need at least one matching unpicked row) and `Detail` (visible rows, tabs, and sections filtered).
- Added `fieldSignal` (`sig` query/form param) to `pickState` so signal filters round-trip through URLs, hidden fields, and HTMX state; threaded `state.Signal` into the pick detail query.
- Added unit tests for parsing/labels, slate counts and filtering, detail filtering, row flag tagging, and `pickState` signal round-trips.

## Deviations

- `internal/board` cannot import `internal/research` because `research` imports `board`. Instead of reusing research's unexported proof helpers directly, `RowHasStatsEdge` mirrors the same deterministic L5/opportunity/EPA/vacated-usage checks over cached analyzer data with no additional queries.

## Open issues

- Signal filter chips/counts and the in-game "Show all lines" clear control are not rendered yet; they belong to the next Phase 2 task.
- Rows on locked/non-editable slips skip `WithSignals`, so `HasEV`/`HasStatsEdge` flags remain false there by design until a future read path opts in.

## Next-phase notes

- `pickState` includes `sig` in `HiddenFields`, `NonBoostHiddenFields`, and `values()` automatically, so all HTMX swaps, search submits, window chips, and game links should preserve it once rendered.
- `Slate` exposes both direct counts (`EVCount`, `GoodPriceCount`, `StatsCount`) and `SignalCounts[board.SignalFilter]`; `GameCard` carries per-game counts.
- `board.Detail` already filters rows by `Query.Signal` and sets `GameDetail.Signal`; `buildPickDetail` passes `state.Signal`. Use `state.With(fieldSignal, "")` for a clear-filter chip.
- `BuildSlate` applies signal filtering after computing pre-filter counts and keeps only games with an unpicked matching row, while still resolving the open game consistently.

## Commit

feat(board): add pick board signal filters

Layer +EV, Good Price, and Stats Edge signal counts and filtering onto cached board rows, slate cards, and game detail so the pick board can filter consistently without adding provider reads.
