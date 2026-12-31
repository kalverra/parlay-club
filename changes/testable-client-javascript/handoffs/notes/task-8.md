## Done

- Added behavior tests for the tray sheet opening from the dock request trigger, moving focus inside, restoring focus to the dock trigger on close, and clearing the closed tray body.
- Added a behavior test that a failed write tap inside an open sheet renders the danger toast inside that dialog.
- Added a behavior test that a Record Book tag chip opens the tag explain sheet with its label, tone, body, and rule, then restores focus to the chip on close.
- Made `openScenario(cdp, id)` select the scenario's stage, persona, and group and push fresh cookies before navigating, so tests stay independent across stages.
- Deleted `TestAppJSOpensAndClosesThePickDock` and `TestAppJSSharesModalSheetFocusLifecycle`; split the failed-tap test into the template-only `TestTemplatesPinErrorHandlingHooks` and the tag-explain test into `TestRecordBookRendersTagExplainDialogIDs`.
- Verified `mise run client-behavior` passes all 7 tests, including the tray sheet, failed-tap toast, and tag-explain behavior tests, against the rebuilt bundle.

## Deviations

- The behavior suite now calls `selectState` and `openPage` inside every `openScenario` call instead of selecting one fixed state in `before`, because the Record Book tag test needs the all-clear stage while the other tests use their own scenarios.
- The tag-explain focus restore is waited on with `waitFor` because the dialog's `close` event runs after `dialog.open` flips to false.

## Open issues

- Phase 9 still owns the toast unit tests that complete the failed-tap replacement; `changes/testable-client-javascript/source-test-map.md` now marks the four Phase 3 rows retired with their replacement tests named.

## Next-phase notes

- Later behavior tests can use `openScenario(cdp, id)` to select any scenario and stage; it reissues and pushes sandbox cookies.
- To exercise a real failed HTMX tap on an open sheet, append a probe element with `hx-post` and `hx-swap="none"`, call `htmx.process(probe)`, and click it.
- The template assertions from `TestAppJSHandlesFailedTapsAndToastsInSheets` now live in `TestTemplatesPinErrorHandlingHooks`; keep them there.

## Commit

test(client): cover sheet modals in browser

Sheet opening, closing, focus restore, request-trigger capture, failed-tap toasts, and tag explain rendering are now pinned in a real browser instead of script-source assertions, so the modal move can retire its old Go tests.
