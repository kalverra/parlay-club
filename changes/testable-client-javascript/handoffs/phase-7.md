# Phase 7: Phase 7: Move search, Record Book, and the trail

## Done

### Task 16: Move universal search, Record Book lazy sections and disclosure retry, and the…

- Moved universal search into `web/client/features/search.ts`, including the live boost URL rewrite, keyboard navigation, dialog open/close guards, and search close hooks, with unit tests for the boost rewrite plus the editable-shortcut and open-dialog guards.
- Moved Record Book lazy section retry and `data-load-once` disclosure retry into `web/client/features/record.ts`.
- Moved the navigation trail into `web/client/features/trail.ts`, with unit tests for `trailURL` and parsed-entry guards, trail push/skip/limit/update behavior, and `htmx:pushedIntoHistory` plus `pagehide` wiring.
- Removed the moved code from `web/client/legacy.ts`, exposed `showToast` from the legacy hooks, initialized the three modules in `main.ts`, and rebuilt `web/static/app.js`.
- Verified client typecheck, lint, format, and 112 unit tests pass; `go test -short ./internal/web/ ./web/` passes; all 23 behavior tests and `mise run phone-audit` pass.

### Task 17: Add behavior tests for keyboard selection, the active option, adding a leg from…

- Added behavior tests for search keyboard navigation and active-option focus, adding a leg from search with dialog close, success toast, and dock refresh, and a failed `data-load-once` disclosure retrying once before stopping future requests.
- Deleted `TestAppJSWiresUniversalSearchDialog` and `TestAppJSReadsNavigationTrailMarkup`, and renamed the load-once Go test to `TestTemplatesPinLazyDisclosures` with only its template assertions kept.
- Marked all three Phase 7 rows retired in `changes/testable-client-javascript/source-test-map.md`.
- Verified `npm run typecheck:client`, the 112 client unit tests, `go test -short ./internal/web/ ./web/`, and all 26 behavior tests pass.

### Phase review fix

- Moved `initRecord(ctx)` above `initFeedback(ctx)` in `web/client/main.ts` so the load-once `beforeRequest` cancel runs before feedback's pending-state handler and its `defaultPrevented` guard sees the cancellation.
- Converted the three `resetFailedDisclosure` error listeners in `web/client/features/record.ts` to `ctx.bus.on(..., { target: "body" })`, matching the rest of the module.
- Renamed the search local `liveURL` to `boostURL` in `web/client/features/search.ts`, keeping the SSE `liveURL` as the only name of its kind.
- Added a browser behavior test that loads a research toggle once, taps it again, and proves it closes without `ui-tap-pending`, `aria-busy`, or another preview request.
- Rebuilt `web/static/app.js` and verified client typecheck, lint, formatting, 112 unit tests, all 27 behavior tests, and `go test -short ./internal/web/ ./web/`.

## Deviations

### Task 16

- `features/record.ts` keeps direct `document.body.addEventListener` lines for the three `resetFailedDisclosure` error listeners (the other retry and load-once hooks use the lifecycle bus) because the existing Phase 7 Go source-string test asserts those exact lines until Task 17 deletes it.
- Search receives the legacy `showToast` callback through `LegacyHooks` rather than moving the toast early; Phase 9 can replace it when the toast moves to core, matching the existing bankroll-sync hook pattern.
- The trail module uses the shared session storage helpers, so a blocked or missing storage read yields an empty trail instead of `null`; every caller behaves the same because no back link is rewritten in either case.

### Task 17

- None.

## Open issues

### Task 16

- The Phase 7 Go source-string tests remain in place and green; Task 17 must add the behavior tests and delete them per the task split.
- If Task 17 converts `record.ts` to the lifecycle bus, the three direct listeners can move then; otherwise they are behavior-preserving.

### Task 17

- None.

## Next-phase notes

### Task 16

- `initSearch`, `initRecord`, and `initTrail` run after the existing feature inits in `main.ts`; keep them there until `legacy.ts` is removed. `initSearch` gets `(message, tone) => legacy.showToast(message, tone)` until the toast moves in Phase 9.
- Legacy afterSwap still imports `closeUniversalSearch` and `modalTriggerOutsideSearch` from `features/search.ts`; the close-search click selectors moved from legacy's click handler into the search module.
- The behavior suite already covers opening the search dialog with `/` and filling/querying it; Task 17 should extend it with keyboard selection, the active option, adding a leg, and the failed `data-load-once` retry.

### Task 17

- Phase 7 Go source-string tests are fully retired; no Phase 7 client source assertions remain.
- The new search-add behavior test adds one leg to the solo draft slip in the sandbox; later tests still open their own scenario first.
- The load-once behavior test uses `Network.setBlockedURLs` for the first failed preview request, then restores the default block list in its `finally` block.

### Phase review fix

- Keep `initRecord(ctx)` above `initFeedback(ctx)` while `legacy.ts` remains; record's load-once cancel must register before feedback's pending-state handler.
- `initTrail` now directly follows `initSearch` in `main.ts`; the other feature inits stay below `initLegacy()`.

## Files touched

- `internal/web/navigation_test.go`
- `internal/web/static_test.go`
- `scripts/client-behavior.test.mjs`
- `web/client/features/record.ts`
- `web/client/features/search.test.ts`
- `web/client/features/search.ts`
- `web/client/features/trail.test.ts`
- `web/client/features/trail.ts`
- `web/client/legacy.ts`
- `web/client/main.ts`
- `web/static/app.js`

## Run log

- Mode: 
- Checkpoints: task-16, task-17, phase-7-review-2
- Verify: verify passed: gv-fix 200ms, generate reused, mod reused, lint reused, test 5.9s, betterleaks 200ms; skipped: tooling-deps (no matching files), tooling-typecheck (no matching files), tooling-test (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
