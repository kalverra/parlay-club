# Phase 3: Phase 3: Point the chips at it and retire the filter

## Done

### Task 6: Turn the chips into links to the Signals screen and remove the `sig` filter, the 8-leg…

- Turned the pick board and Build signal chips (`+EV`, `Good Price`, `Promising Picks`) into plain links to the Signals screen carrying the board's kept state (window, risk, Build, boost) without the open game.
- Removed `fieldSignal`, `board.Query.Signal`, `GameDetail.Signal`, `filterCardsBySignal`, `gameHasUnpickedSignal`, `filterRowsBySignal`, `applyDetailSignal`, `signalFilterExplainer`, `buildPickSignalLegs`, the 8-leg preview, the slate/detail signal status fields and template blocks, and the now-empty `pickEditableState` helper.
- Replaced the filter tests in `pick_test.go`, `build_unified_test.go`, `featured_shelf_test.go`, `pick_state_internal_test.go`, and `signal_filter_test.go` with chip-link, count parity, and ignored-`sig` coverage; lowered `TestPickTemplatesUseSharedInclude`'s expected write-form floor from 7 to 6 for the removed preview form.
- Updated `docs/concepts/slips.md`, `docs/reference/routes.md`, `docs/concepts/phone-ui.md`, and `GLOSSARY.md` (new **Signal** term, replacing stale `Stats Edge` wording).

### Phase review fix

- Dropped the retired `?sig=` parameter from the `GET /slips/{id}/pick/shelf` row in `docs/reference/routes.md`.
- Changed the board signal strip's `aria-label` from "Signal filters" to "Signals" in `web/templates/partials.html` and updated the template assertion in `internal/web/static_test.go`.
- Reworded the `SignalFilter` const comment in `internal/board/board.go` to describe the signals the Signals screen tabs and board chips name, not a removed pick-board filter.

## Deviations

### Task 6

- None.

## Open issues

### Task 6

- None.

## Next-phase notes

### Task 6

- The pick board, Build, shelf, and detail partials now ignore any `sig` parameter and drop it from URLs and `#pick-state`; the Signals screen is the only signal filter.
- Signal chips carry `sig` plus any kept board state (`win`, `risk`, `build`, boost params) to `/slips/{id}/pick/signals`, with `gm` absent for the open game.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/phone-ui.md`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/board/board.go`
- `internal/board/signal_filter.go`
- `internal/board/signal_filter_test.go`
- `internal/web/build_unified_test.go`
- `internal/web/featured_shelf.go`
- `internal/web/featured_shelf_test.go`
- `internal/web/pick.go`
- `internal/web/pick_state.go`
- `internal/web/pick_state_internal_test.go`
- `internal/web/pick_state_test.go`
- `internal/web/pick_test.go`
- `internal/web/signals.go`
- `internal/web/static_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-6, phase-3-review-2
- Verify: verify passed: gv-fix 100ms, generate 400ms, mod 0s, lint 11s, test 7.6s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
