# Task 11: Move live updates into feature modules

## Done

- Added `web/client/features/live-stream.ts` with the typed `LiveFrame` guard, status rendering, idle timer, pause/resume and activity handling, kickoff wake scheduling, slip-shell live-mode swaps, #slip-panel mutation suppression, resume click handling, and `visibilitychange`/`focus`/`pagehide` refresh-on-visible behavior.
- Added `web/client/features/live-panel.ts` with injectable live panel state for the persisted `pc_live_filter_alive` filter, slip open overrides, open leg-research restoration, click handling, load-time apply, and swap lifecycle handlers.
- Added `web/client/features/live-flash.ts` with live value snapshot, remember/take TTL state, and animation-class flashing.
- Added unit tests in `live-stream.test.ts`, `live-panel.test.ts`, and `live-flash.test.ts` for the SSE frame guard, status labels, idle-timer condition, kickoff delay, filter state persistence/apply, panel snapshot/restore, and value snapshot/remember/take.
- Wired `initLivePanel`, `initLiveFlash`, and `initLiveStream` in `main.ts`, removed the moved code from `legacy.ts`, and rebuilt `web/static/app.js`.

## Deviations

- Registered the live feature inits below `initLegacy()` per the previous handoff, so their swap handlers run after legacy's swap work instead of inside the old central handlers. Behavior was verified through the browser behavior suite and phone audit.
- Updated four temporary Phase 5 Go source assertions (`TestAppJSHonorsTheLiveStateFrame`, `TestAppJSReappliesLiveStatusAfterSwaps`, `TestAppJSFlashesChangedLiveValues`, and `TestAppJSPreservesLivePanelStateAcrossSwaps`) to read the moved modules' bus registrations and state helpers; Task 13 deletes these tests.
- Split state into per-module objects/helpers rather than module-level mutable variables so the frame guard, filter state, and flash TTL logic can be unit-tested directly under Node.

## Open issues

- Task 12 still owns `POST /dev/sandbox/publish` and its Go test for sandbox and non-sandbox modes.
- Task 13 still owns the Phase 5 behavior tests (status render, alive filter apply/remove/persistence, `bye` teardown on a graded slip, publish-driven refetch) and deleting the seven Phase 5 Go source tests, with their rows marked retired in `changes/testable-client-javascript/source-test-map.md`.

## Next-phase notes

- Keep `initLivePanel`, `initLiveFlash`, and `initLiveStream` below `initLegacy()` until `legacy.ts` is removed.
- Live panel state persists `pc_live_filter_alive` through `core/storage.ts` `readSessionFlag`/`writeSessionFlag`.
- The live setup now runs its own `[data-live-resume]` click listener and its own `afterSwap`/`oobAfterSwap` status rendering; the legacy central handlers no longer touch live stream or panel state.
- `parseLiveFrame` treats malformed or missing `live-state` payloads as `{live: false}` to match the old fallback.

## Commit

refactor(client): extract live update modules

The SSE stream, live panel state, live value flashes, and refresh-on-visible behavior lived in the legacy script without direct coverage. Moving them into typed feature modules with pure frame, filter, and snapshot helpers keeps each concern isolated and testable before the browser behavior suite lands.
