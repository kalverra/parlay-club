# Phase 5: Phase 5: Move live updates

## Done

### Task 11: Move the SSE stream, live panel state, live flashes, and refresh-on-visible into…

- Added `web/client/features/live-stream.ts` with the typed `LiveFrame` guard, status rendering, idle timer, pause/resume and activity handling, kickoff wake scheduling, slip-shell live-mode swaps, #slip-panel mutation suppression, resume click handling, and `visibilitychange`/`focus`/`pagehide` refresh-on-visible behavior.
- Added `web/client/features/live-panel.ts` with injectable live panel state for the persisted `pc_live_filter_alive` filter, slip open overrides, open leg-research restoration, click handling, load-time apply, and swap lifecycle handlers.
- Added `web/client/features/live-flash.ts` with live value snapshot, remember/take TTL state, and animation-class flashing.
- Added unit tests in `live-stream.test.ts`, `live-panel.test.ts`, and `live-flash.test.ts` for the SSE frame guard, status labels, idle-timer condition, kickoff delay, filter state persistence/apply, panel snapshot/restore, and value snapshot/remember/take.
- Wired `initLivePanel`, `initLiveFlash`, and `initLiveStream` in `main.ts`, removed the moved code from `legacy.ts`, and rebuilt `web/static/app.js`.

### Task 12: Add `POST /dev/sandbox/publish` with a Go test for both sandbox and non-sandbox modes.

- Added the sandbox-only `POST /dev/sandbox/publish` route in `cmd/server/sandbox.go`. It re-publishes the current seed's `week:{id}` and `slip:{id}` topics through the live hub and returns `204 No Content` without writing or rebuilding anything.
- Added `TestSandboxPublishSignalsCurrentTopicsWithoutWriting`, which verifies the route requires a signed-in HTMX request, emits both topics, and leaves the seed and row counts untouched.
- Added the publish route to `TestSandboxControlRoutesStayOffOutsideSandbox`, proving it answers `404` outside sandbox mode.

### Task 13: Add behavior tests for status render, alive filter apply, remove, and persistence…

- Added six browser behavior tests to `scripts/client-behavior.test.mjs`: live status render, pause, resume, and survival across a `#live-panel` swap; alive filter apply, toggle off, and persistence across a swap; publish-driven panel refetch; `bye` teardown on a graded slip stream; changed live values flashing after a real swap; and a live-mode flip swapping `#slip-shell` in place.
- Added a shared `selectScenario` helper in the behavior test file so a test can switch sandbox state without navigating first.
- Deleted the seven Phase 5 source-string Go tests from `internal/web/static_test.go` and marked their rows retired in `changes/testable-client-javascript/source-test-map.md` with the unit and behavior tests that replace them.
- Verified the full behavior suite passes (19 tests) and the client unit, typecheck, lint, and format checks stay green.

## Deviations

### Task 11

- Registered the live feature inits below `initLegacy()` per the previous handoff, so their swap handlers run after legacy's swap work instead of inside the old central handlers. Behavior was verified through the browser behavior suite and phone audit.
- Updated four temporary Phase 5 Go source assertions (`TestAppJSHonorsTheLiveStateFrame`, `TestAppJSReappliesLiveStatusAfterSwaps`, `TestAppJSFlashesChangedLiveValues`, and `TestAppJSPreservesLivePanelStateAcrossSwaps`) to read the moved modules' bus registrations and state helpers; Task 13 deletes these tests.
- Split state into per-module objects/helpers rather than module-level mutable variables so the frame guard, filter state, and flash TTL logic can be unit-tested directly under Node.

### Task 13

- The graded-slip `bye` test starts on the morning slip page (which renders `data-live-url`), switches to the early-loss graded slip state, and swaps in the graded `#slip-panel`; rendered graded slip pages omit `data-live-url`, so this keeps the real stream URL while reconnecting to the real graded slip endpoint that answers `bye`.

## Open issues

### Task 11

- Task 12 still owns `POST /dev/sandbox/publish` and its Go test for sandbox and non-sandbox modes.
- Task 13 still owns the Phase 5 behavior tests (status render, alive filter apply/remove/persistence, `bye` teardown on a graded slip, publish-driven refetch) and deleting the seven Phase 5 Go source tests, with their rows marked retired in `changes/testable-client-javascript/source-test-map.md`.

### Task 12

- Task 13 still owns the Phase 5 behavior tests (status render, alive filter apply/remove/persistence, `bye` teardown on a graded slip, publish-driven refetch) and deleting the seven Phase 5 Go source tests, with their rows marked retired in `changes/testable-client-javascript/source-test-map.md`.

### Task 13

None. Phase 5 client source tests are fully retired.

## Next-phase notes

### Task 11

- Keep `initLivePanel`, `initLiveFlash`, and `initLiveStream` below `initLegacy()` until `legacy.ts` is removed.
- Live panel state persists `pc_live_filter_alive` through `core/storage.ts` `readSessionFlag`/`writeSessionFlag`.
- The live setup now runs its own `[data-live-resume]` click listener and its own `afterSwap`/`oobAfterSwap` status rendering; the legacy central handlers no longer touch live stream or panel state.
- `parseLiveFrame` treats malformed or missing `live-state` payloads as `{live: false}` to match the old fallback.

### Task 12

- `POST /dev/sandbox/publish` sits behind the normal `RequireUser`, group-scope, and CSRF middleware: send the signed-in sandbox cookies and `HX-Request: true`, and expect `204` with no `HX-Refresh`.
- The route publishes the in-memory seed's current week and slip IDs, which stage switches update along with the rebuilt seed. A behavior test should trigger it after a fresh sandbox boot where the seed is populated.

### Task 13

- `openScenario` now delegates sandbox selection to `selectScenario`, which returns both the selected state and resolved scenario; use it when a test needs stage cookies without leaving the current page.
- The publish route refetch test sends `HX-Request: true` through the shared `CookieClient` and waits for `/live/panel` through `captureNetwork`; this is the pattern for future publish-driven swaps.
- The `bye` test changes the active sandbox stage to early-loss and leaves it there, so later tests should keep calling `openScenario` (or `selectScenario`) rather than assuming the morning baseline.

## Files touched

- `cmd/server/sandbox.go`
- `cmd/server/sandbox_test.go`
- `internal/web/static_test.go`
- `scripts/client-behavior.test.mjs`
- `web/client/features/live-flash.test.ts`
- `web/client/features/live-flash.ts`
- `web/client/features/live-panel.test.ts`
- `web/client/features/live-panel.ts`
- `web/client/features/live-stream.test.ts`
- `web/client/features/live-stream.ts`
- `web/client/legacy.ts`
- `web/client/main.ts`
- `web/static/app.js`

## Run log

- Mode: 
- Checkpoints: task-11, task-12, task-13
- Verify: verify passed: gv-fix 200ms, generate 900ms, mod 0s, lint changed: internal/web/static_test.go, test 7.2s, betterleaks 0s; skipped: tooling-deps (no matching files), tooling-typecheck (no matching files), tooling-test (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
