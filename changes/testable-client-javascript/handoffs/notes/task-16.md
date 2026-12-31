# Task 16: Move universal search, Record Book lazy sections, and the navigation trail

## Done

- Moved universal search into `web/client/features/search.ts`, including the live boost URL rewrite, keyboard navigation, dialog open/close guards, and search close hooks, with unit tests for the boost rewrite plus the editable-shortcut and open-dialog guards.
- Moved Record Book lazy section retry and `data-load-once` disclosure retry into `web/client/features/record.ts`.
- Moved the navigation trail into `web/client/features/trail.ts`, with unit tests for `trailURL` and parsed-entry guards, trail push/skip/limit/update behavior, and `htmx:pushedIntoHistory` plus `pagehide` wiring.
- Removed the moved code from `web/client/legacy.ts`, exposed `showToast` from the legacy hooks, initialized the three modules in `main.ts`, and rebuilt `web/static/app.js`.
- Verified client typecheck, lint, format, and 112 unit tests pass; `go test -short ./internal/web/ ./web/` passes; all 23 behavior tests and `mise run phone-audit` pass.

## Deviations

- `features/record.ts` keeps direct `document.body.addEventListener` lines for the three `resetFailedDisclosure` error listeners (the other retry and load-once hooks use the lifecycle bus) because the existing Phase 7 Go source-string test asserts those exact lines until Task 17 deletes it.
- Search receives the legacy `showToast` callback through `LegacyHooks` rather than moving the toast early; Phase 9 can replace it when the toast moves to core, matching the existing bankroll-sync hook pattern.
- The trail module uses the shared session storage helpers, so a blocked or missing storage read yields an empty trail instead of `null`; every caller behaves the same because no back link is rewritten in either case.

## Open issues

- The Phase 7 Go source-string tests remain in place and green; Task 17 must add the behavior tests and delete them per the task split.
- If Task 17 converts `record.ts` to the lifecycle bus, the three direct listeners can move then; otherwise they are behavior-preserving.

## Next-phase notes

- `initSearch`, `initRecord`, and `initTrail` run after the existing feature inits in `main.ts`; keep them there until `legacy.ts` is removed. `initSearch` gets `(message, tone) => legacy.showToast(message, tone)` until the toast moves in Phase 9.
- Legacy afterSwap still imports `closeUniversalSearch` and `modalTriggerOutsideSearch` from `features/search.ts`; the close-search click selectors moved from legacy's click handler into the search module.
- The behavior suite already covers opening the search dialog with `/` and filling/querying it; Task 17 should extend it with keyboard selection, the active option, adding a leg, and the failed `data-load-once` retry.

## Commit

feat(client): move search, record, and trail

Universal search, Record Book lazy retries, and the navigation trail now live in typed feature modules with unit coverage for the boost URL rewrite and trail path guard. Moving them out shrinks the legacy script and prepares Phase 7's behavior tests and Go source-test retirement.
