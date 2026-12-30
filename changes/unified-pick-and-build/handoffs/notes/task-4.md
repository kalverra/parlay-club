## Done

- Added compact `+EV`, `Good Price`, and `Stats Edge` signal chips with pre-filter counts to `#pick-slate`; the active chip clears the filter, and every chip carries `sig`, HTMX target/indicator, and full-page push URLs.
- Added a clearable active-signal chip (`Show all lines`) to `#pick-detail` that swaps the full `#pick-body` via `/pick/results`, keeping the open game and updating hidden `sig` state together.
- Added signal-aware empty copy in `#pick-slate` and `#pick-detail`, and hid the legacy game highlights strip while a signal filter is active so non-matching legs cannot leak back into the open game.
- Added handler tests covering chip labels/counts, slate and detail filtering, signal preservation across HTMX searches/tabs/slate swaps, empty states, and zero extra sync calls.

## Deviations

None.

## Open issues

- The legacy game highlights strip is suppressed whenever `sig` is active; Phase 3's Featured Shelf should filter its source rows by `state.Signal` (or hide consistently) once it replaces this strip.
- The Phase 1 Quick Picks shelf still renders on a signal-filtered slate because its mount condition only checks `q` and `win`; Phase 3 can decide whether Quick Picks respect or ignore the active signal filter.

## Next-phase notes

- `PickSlateView.Signals` is built by `signalChips` from `board.Slate.SignalCounts`; inactive chips link to `/pick/results?sig=...`, active chips link to the cleared state, and counts render even at `0`.
- `PickDetailView` now carries `Signal`, `SignalLabel`, `SignalClearHref`, and `SignalClearPushURL`, filled by `applyDetailSignal`; the detail section emits `data-signal` and the clear chip wrapper emits `data-active-signal`.
- The clear chip targets `#pick-body` through the results endpoint on purpose so `#pick-state` stays in sync with the slate; keep that behavior when `pickState` gains build-mode URL helpers.
- Signal handler tests live in `internal/web/pick_test.go` with helpers `seedSignalBoard` and `anchorContaining` (`TestPickSignalChipsFilterSlateAndDetail`, `TestPickSignalFiltersMakeNoExtraSyncCalls`).

## Commit

feat(pick): add signal filter chips to board

Let people narrow the slate and an open game to +EV, Good Price, or Stats Edge lines, with counts on the slate and one-tap return to all lines.
