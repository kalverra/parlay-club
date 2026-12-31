## Done

- Turned the pick board and Build signal chips (`+EV`, `Good Price`, `Promising Picks`) into plain links to the Signals screen carrying the board's kept state (window, risk, Build, boost) without the open game.
- Removed `fieldSignal`, `board.Query.Signal`, `GameDetail.Signal`, `filterCardsBySignal`, `gameHasUnpickedSignal`, `filterRowsBySignal`, `applyDetailSignal`, `signalFilterExplainer`, `buildPickSignalLegs`, the 8-leg preview, the slate/detail signal status fields and template blocks, and the now-empty `pickEditableState` helper.
- Replaced the filter tests in `pick_test.go`, `build_unified_test.go`, `featured_shelf_test.go`, `pick_state_internal_test.go`, and `signal_filter_test.go` with chip-link, count parity, and ignored-`sig` coverage; lowered `TestPickTemplatesUseSharedInclude`'s expected write-form floor from 7 to 6 for the removed preview form.
- Updated `docs/concepts/slips.md`, `docs/reference/routes.md`, `docs/concepts/phone-ui.md`, and `GLOSSARY.md` (new **Signal** term, replacing stale `Stats Edge` wording).

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- The pick board, Build, shelf, and detail partials now ignore any `sig` parameter and drop it from URLs and `#pick-state`; the Signals screen is the only signal filter.
- Signal chips carry `sig` plus any kept board state (`win`, `risk`, `build`, boost params) to `/slips/{id}/pick/signals`, with `gm` absent for the open game.

## Commit

feat(signals): link chips to Signals screen

Point the board's signal chips at the dedicated Signals list and retire the old in-place filter so counts, reasons, and the full leg list live in one place. Update pick-board, route, phone UI, and glossary docs to match.
