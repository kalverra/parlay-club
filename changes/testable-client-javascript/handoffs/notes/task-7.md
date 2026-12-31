# Task 7: Move the modal lifecycle and sheet owners out of the legacy script

## Done

- Moved the modal sheet lifecycle into `web/client/core/modal.ts`: open and close, focus target selection, direct and fallback focus restore, the trigger fallback-selector escaper, closed-body cleanup, and `xhr` request-trigger capture.
- Moved the leg, swap, tray, bet-add, wager, tag-explain, grade drawer, sandbox drawer, and pickem-to-slip sheet owners into `web/client/features/sheets.ts`, with their dialog captures assigned inside `initSheets` and their click, close, clear-body, and `wager-prompt` wiring registered there.
- Added `web/client/core/context.ts` for the shared lifecycle bus and updated `main.ts` to create the context, initialize sheets before legacy so the modal request-trigger capture stays ahead of the other body hooks, and then initialize legacy.
- Added `web/client/core/modal.test.ts` covering fallback-selector escaping for both selector shapes, focus target precedence, focus restore with direct and fallback openers and malformed selectors, closed-body cleanup timing, and request-trigger lookup.
- Updated `TestAppJSWiresUniversalSearchDialog` to slice the search block through `function resolveShareFeedback` now that the wager dialog capture moved out of `legacy.ts`, rebuilt `web/static/app.js`, and verified `go test -short ./...`, the client checks, and the existing behavior suite.

## Deviations

- The universal search dialog and share sheet open/close remain with their search and share logic in `legacy.ts` until Phases 7 and 9. They are feature dialogs with in-flight search/share state; every sheet shell whose concern is the sheet itself moved here.
- Added `web/client/core/context.ts` for the typed `ClientContext` passed to `initSheets`, which the design's source layout did not name explicitly.
- Modal unit tests stub the minimal `Element` and `document` globals because Node has no DOM; production code still uses the real globals with the same signatures the Go source tests pin.

## Open issues

- `legacy.ts` still owns the `htmx:afterSwap` dispatch that calls `openLegSheet`, `openSwapSheet`, `openDockSheet`, `openBetAddDialog`, and `openWagerDialog`, and still calls `modalRequestTrigger` for the sheet trigger. It imports those openers from `features/sheets.ts`; the dispatch should move out when the remaining reasoning/search pieces move or when legacy is removed.
- `features/sheets.ts` keeps module-level dialog references assigned in `initSheets`; no dialog lookup happens at module evaluation time. Future phases should preserve that init boundary.
- Task 8 still owns the Phase 3 behavior tests and the deletion of the Go source assertions mapped in `source-test-map.md`; none of those were removed here.

## Next-phase notes

- Task 8: add behavior tests for tray open and close, sheet open and close with focus restore, request-trigger capture, failed-tap toast on an open sheet, and tag-explain open and close, then delete or split the Go tests listed in the Phase 3 map.
- When moving search in Phase 7 and share in Phase 9, open and close their dialogs through `core/modal.ts` directly rather than importing `features/sheets.ts`.
- Keep `initSheets(ctx)` before `initLegacy()` in `main.ts` until the legacy listeners move into features, so the modal request trigger keeps its earlier body-hook order and the sheet click branches keep running before the legacy close-out logic.
- `TestAppJSWiresUniversalSearchDialog` now uses `function resolveShareFeedback` as its search-block end marker; preserve that function until Phase 7 deletes the test.

## Commit

refactor(client): extract sheets and modal core

Modal focus, fallback selectors, and sheet ownership lived inside the 7,000-line legacy script, where every later phase would have to edit the same file. Extracting them behind a typed core and one sheet module gives the next phases a stable boundary and lets the modal rules be unit-tested without a browser.
