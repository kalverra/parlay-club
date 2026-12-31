# Phase 3: Phase 3: Move sheets and modals

## Done

### Task 7: Move the modal lifecycle into `core/modal.ts` and every sheet owner into…

- Moved the modal sheet lifecycle into `web/client/core/modal.ts`: open and close, focus target selection, direct and fallback focus restore, the trigger fallback-selector escaper, closed-body cleanup, and `xhr` request-trigger capture.
- Moved the leg, swap, tray, bet-add, wager, tag-explain, grade drawer, sandbox drawer, and pickem-to-slip sheet owners into `web/client/features/sheets.ts`, with their dialog captures assigned inside `initSheets` and their click, close, clear-body, and `wager-prompt` wiring registered there.
- Added `web/client/core/context.ts` for the shared lifecycle bus and updated `main.ts` to create the context, initialize sheets before legacy so the modal request-trigger capture stays ahead of the other body hooks, and then initialize legacy.
- Added `web/client/core/modal.test.ts` covering fallback-selector escaping for both selector shapes, focus target precedence, focus restore with direct and fallback openers and malformed selectors, closed-body cleanup timing, and request-trigger lookup.
- Updated `TestAppJSWiresUniversalSearchDialog` to slice the search block through `function resolveShareFeedback` now that the wager dialog capture moved out of `legacy.ts`, rebuilt `web/static/app.js`, and verified `go test -short ./...`, the client checks, and the existing behavior suite.

### Task 8: Add behavior tests for open, close, focus restore, request-trigger capture, and…

- Added behavior tests for the tray sheet opening from the dock request trigger, moving focus inside, restoring focus to the dock trigger on close, and clearing the closed tray body.
- Added a behavior test that a failed write tap inside an open sheet renders the danger toast inside that dialog.
- Added a behavior test that a Record Book tag chip opens the tag explain sheet with its label, tone, body, and rule, then restores focus to the chip on close.
- Made `openScenario(cdp, id)` select the scenario's stage, persona, and group and push fresh cookies before navigating, so tests stay independent across stages.
- Deleted `TestAppJSOpensAndClosesThePickDock` and `TestAppJSSharesModalSheetFocusLifecycle`; split the failed-tap test into the template-only `TestTemplatesPinErrorHandlingHooks` and the tag-explain test into `TestRecordBookRendersTagExplainDialogIDs`.
- Verified `mise run client-behavior` passes all 7 tests, including the tray sheet, failed-tap toast, and tag-explain behavior tests, against the rebuilt bundle.

### Phase review fix

- Kept sheet click handling in one ordered `handleSheetClick(target: Element): boolean` dispatcher called from
  `legacy.ts` at the original sheet position; it returns `true` only for branches that short-circuited the old handler
  and returns `false` for the `#tag-explain-dialog` and `#pickem-to-slip-dialog` backdrop branches after closing them,
  so the group-switcher and help-popover tail still runs.
- Added a function comment stating that `false` means "keep dispatching", not "nothing happened".
- Escaped the `data-focus-diag` value with `escapeAttrValue` before building the grade-drawer selector.
- Recorded the passing `mise run client-behavior` run (7 tests, 7 passed) in `task-8.md` and marked all four Phase 3
  rows retired in `source-test-map.md` with their replacement tests named.

## Deviations

### Task 7

- The universal search dialog and share sheet open/close remain with their search and share logic in `legacy.ts` until Phases 7 and 9. They are feature dialogs with in-flight search/share state; every sheet shell whose concern is the sheet itself moved here.
- Added `web/client/core/context.ts` for the typed `ClientContext` passed to `initSheets`, which the design's source layout did not name explicitly.
- Modal unit tests stub the minimal `Element` and `document` globals because Node has no DOM; production code still uses the real globals with the same signatures the Go source tests pin.

### Task 8

- The behavior suite now calls `selectState` and `openPage` inside every `openScenario` call instead of selecting one fixed state in `before`, because the Record Book tag test needs the all-clear stage while the other tests use their own scenarios.
- The tag-explain focus restore is waited on with `waitFor` because the dialog's `close` event runs after `dialog.open` flips to false.

## Open issues

### Task 7

- `legacy.ts` still owns the `htmx:afterSwap` dispatch that calls `openLegSheet`, `openSwapSheet`, `openDockSheet`, `openBetAddDialog`, and `openWagerDialog`, and still calls `modalRequestTrigger` for the sheet trigger. It imports those openers from `features/sheets.ts`; the dispatch should move out when the remaining reasoning/search pieces move or when legacy is removed.
- `features/sheets.ts` keeps module-level dialog references assigned in `initSheets`; no dialog lookup happens at module evaluation time. Future phases should preserve that init boundary.
- Task 8 still owns the Phase 3 behavior tests and the deletion of the Go source assertions mapped in `source-test-map.md`; none of those were removed here.

### Task 8

- Phase 9 still owns the toast unit tests that complete the failed-tap replacement; `changes/testable-client-javascript/source-test-map.md` now marks the four Phase 3 rows retired with their replacement tests named.

### Phase review fix

- Phase 9 still owns the toast unit tests that complete the failed-tap replacement.

## Next-phase notes

### Task 7

- Task 8: add behavior tests for tray open and close, sheet open and close with focus restore, request-trigger capture, failed-tap toast on an open sheet, and tag-explain open and close, then delete or split the Go tests listed in the Phase 3 map.
- When moving search in Phase 7 and share in Phase 9, open and close their dialogs through `core/modal.ts` directly rather than importing `features/sheets.ts`.
- Keep `initSheets(ctx)` before `initLegacy()` in `main.ts` until the legacy listeners move into features, so the modal request trigger keeps its earlier body-hook order and the sheet click branches keep running before the legacy close-out logic.
- `TestAppJSWiresUniversalSearchDialog` now uses `function resolveShareFeedback` as its search-block end marker; preserve that function until Phase 7 deletes the test.

### Task 8

- Later behavior tests can use `openScenario(cdp, id)` to select any scenario and stage; it reissues and pushes sandbox cookies.
- To exercise a real failed HTMX tap on an open sheet, append a probe element with `hx-post` and `hx-swap="none"`, call `htmx.process(probe)`, and click it.
- The template assertions from `TestAppJSHandlesFailedTapsAndToastsInSheets` now live in `TestTemplatesPinErrorHandlingHooks`; keep them there.

### Phase review fix

- Keep sheet click branches behind `handleSheetClick` and call it from the single ordered document click dispatcher;
  do not register a second sheet click listener.
- A `false` return from `handleSheetClick` means the click was handled but the legacy dispatcher tail must still run.
- Any new selector interpolation in `features/sheets.ts` must use `escapeAttrValue` from `core/dom.ts`.

## Files touched

- `internal/web/record_test.go`
- `internal/web/static_test.go`
- `scripts/client-behavior.test.mjs`
- `web/client/core/context.ts`
- `web/client/core/modal.test.ts`
- `web/client/core/modal.ts`
- `web/client/features/sheets.ts`
- `web/client/legacy.ts`
- `web/client/main.ts`
- `web/static/app.css`
- `web/static/app.js`

## Run log

- Mode: 
- Checkpoints: task-7, task-8, phase-3-review-2, phase-3-review-3
- Verify: verify passed: gv-fix reused, generate reused, changed: web/static/app.css, mod reused, lint reused, test 8s, betterleaks 0s; skipped: tooling-deps (no matching files), tooling-typecheck (no matching files), tooling-test (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 0
