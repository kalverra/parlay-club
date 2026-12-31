# Task 2: Signal list and stats cues

## Done

- Added `board.StatsCue`, `StatsCueKind`, and `RowStatsCues` in `internal/board/signal_filter.go`. Cues come back in fixed order (last five, usage, defense, teammate out), and `RowHasStatsEdge` now keeps its `OTHER` and `Rip Off` guards and checks `len(RowStatsCues(...)) >= 2`.
- Added `SignalSort` (with `ParseSignalSort`), `SignalReason`, `SignalLeg`, `SignalQuery`, `SignalList`, and `BuildSignalList` in `internal/board/signal_list.go`. It filters by signal, window, folded category, and in-scope game; counts the three signals over the window with `countSignals`; returns category and game counts before the market/game filters; sorts by strength, chance, or kickoff with deterministic ties; and builds reasons only for the kept legs.
- Added tests in `internal/board/signal_list_test.go` for cue order and under-bet cues, count parity with `BuildSlate` with and without a window, filters, folding, picked-row exclusion, the limit, exact order for each sort, reason payloads, and shuffled-input stability across every signal and sort.

## Deviations

- `BuildSignalList` treats a missing or unknown signal as `+EV` and a `Limit` of zero or less as no limit. The design only specified the URL fallback; this keeps the board builder safe for a screen that always shows one signal.
- `SignalReason.KeyNumber` reuses the board's existing `isStarterKeyNumber` check, which uses the same good-side key lines as the analyzer's key-number row. The analyzer helper stays unexported, as the design kept analyzer changes to `ReadMarket`.
- Added `ParseSignalSort` for URL parsing in the next phase. `BuildSignalList` also accepts an unknown sort and falls back to strength.

## Open issues

- None.

## Next-phase notes

- `SignalLeg` has named fields `Row` and `Reason`. `Reason` carries the active signal's data only: `EV` for `+EV`, `Market` plus `KeyNumber` for `Good Price`, and `Cues` for `Promising Picks`.
- `SignalList.Counts` is a map for all three signals over the window; `Categories` folds `CategoryTeamTotals` into `CategoryLines`; `Games` and `Categories` are scoped to the signal and window before market and game filters.
- A known category with no matches returns an empty list; an unknown category is ignored. A game ID with no matches in the signal/window scope is ignored and all games show.
- `ReadMarket.PointsBetter` is used as the `Good Price` tiebreaker after `Report.Value.Score`, and cue count is the `Promising Picks` strength.

## Commit

feat(board): add typed signal list

Add a reusable signal list builder with reasons, sorts, and counts so the Signals screen can draw one signal without re-filtering the board.
