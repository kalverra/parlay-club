# Phase 1: Phase 1: Signal lists that know why

## Done

### Task 1: Add `analyzer.ReadMarket` in `internal/analyzer/value.go`, sharing one comparison…

- Added `analyzer.MarketRead` and `analyzer.ReadMarket` in `internal/analyzer/value.go`, reporting books, whether a comparison exists, signed points versus the median, and hold in percentage points.
- Routed `priceVsMarketRows` and `priceThinRow` through `ReadMarket`, so the `Price vs. market` row and the exported read share one comparison.
- Added table tests in `internal/analyzer/value_test.go` for better, even, and worse prices, too few books, unknown hold (confirming it never uses the baseline estimate), no quote, and missing odds, each checked against the `Price vs. market` row.

### Task 2: Add `RowStatsCues` and rebuild `RowHasStatsEdge` on it in…

- Added `board.StatsCue`, `StatsCueKind`, and `RowStatsCues` in `internal/board/signal_filter.go`. Cues come back in fixed order (last five, usage, defense, teammate out), and `RowHasStatsEdge` now keeps its `OTHER` and `Rip Off` guards and checks `len(RowStatsCues(...)) >= 2`.
- Added `SignalSort` (with `ParseSignalSort`), `SignalReason`, `SignalLeg`, `SignalQuery`, `SignalList`, and `BuildSignalList` in `internal/board/signal_list.go`. It filters by signal, window, folded category, and in-scope game; counts the three signals over the window with `countSignals`; returns category and game counts before the market/game filters; sorts by strength, chance, or kickoff with deterministic ties; and builds reasons only for the kept legs.
- Added tests in `internal/board/signal_list_test.go` for cue order and under-bet cues, count parity with `BuildSlate` with and without a window, filters, folding, picked-row exclusion, the limit, exact order for each sort, reason payloads, and shuffled-input stability across every signal and sort.

## Deviations

### Task 1

- `Compared` is also false when odds are missing or invalid even with three or more books. That preserves the old nil-row behavior, while `Books` still reports the quote's count. The design only called out the under-`valueMinBooks` case.
- `HoldPct` is in percentage points (`4.5` for 4.5%), per the design's comment, and is converted from `MarketQuote.HoldPct` inside `ReadMarket`.

### Task 2

- `BuildSignalList` treats a missing or unknown signal as `+EV` and a `Limit` of zero or less as no limit. The design only specified the URL fallback; this keeps the board builder safe for a screen that always shows one signal.
- `SignalReason.KeyNumber` reuses the board's existing `isStarterKeyNumber` check, which uses the same good-side key lines as the analyzer's key-number row. The analyzer helper stays unexported, as the design kept analyzer changes to `ReadMarket`.
- Added `ParseSignalSort` for URL parsing in the next phase. `BuildSignalList` also accepts an unknown sort and falls back to strength.

## Open issues

### Task 2

- None.

## Next-phase notes

### Task 1

- `MarketRead.HoldPct` is already in percentage points, so the Signals wording can format it directly with `%.1f%%`.
- `priceThinRow` now takes just the book count; its copy is unchanged.

### Task 2

- `SignalLeg` has named fields `Row` and `Reason`. `Reason` carries the active signal's data only: `EV` for `+EV`, `Market` plus `KeyNumber` for `Good Price`, and `Cues` for `Promising Picks`.
- `SignalList.Counts` is a map for all three signals over the window; `Categories` folds `CategoryTeamTotals` into `CategoryLines`; `Games` and `Categories` are scoped to the signal and window before market and game filters.
- A known category with no matches returns an empty list; an unknown category is ignored. A game ID with no matches in the signal/window scope is ignored and all games show.
- `ReadMarket.PointsBetter` is used as the `Good Price` tiebreaker after `Report.Value.Score`, and cue count is the `Promising Picks` strength.

## Files touched

- `internal/analyzer/value.go`
- `internal/analyzer/value_test.go`
- `internal/board/signal_filter.go`
- `internal/board/signal_list.go`
- `internal/board/signal_list_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 500ms, mod 0s, lint reused, test reused, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
