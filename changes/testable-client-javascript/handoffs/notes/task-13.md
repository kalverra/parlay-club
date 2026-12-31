# Task 13: Add Phase 5 behavior tests

## Done

- Added six browser behavior tests to `scripts/client-behavior.test.mjs`: live status render, pause, resume, and survival across a `#live-panel` swap; alive filter apply, toggle off, and persistence across a swap; publish-driven panel refetch; `bye` teardown on a graded slip stream; changed live values flashing after a real swap; and a live-mode flip swapping `#slip-shell` in place.
- Added a shared `selectScenario` helper in the behavior test file so a test can switch sandbox state without navigating first.
- Deleted the seven Phase 5 source-string Go tests from `internal/web/static_test.go` and marked their rows retired in `changes/testable-client-javascript/source-test-map.md` with the unit and behavior tests that replace them.
- Verified the full behavior suite passes (19 tests) and the client unit, typecheck, lint, and format checks stay green.

## Deviations

- The graded-slip `bye` test starts on the morning slip page (which renders `data-live-url`), switches to the early-loss graded slip state, and swaps in the graded `#slip-panel`; rendered graded slip pages omit `data-live-url`, so this keeps the real stream URL while reconnecting to the real graded slip endpoint that answers `bye`.

## Open issues

None. Phase 5 client source tests are fully retired.

## Next-phase notes

- `openScenario` now delegates sandbox selection to `selectScenario`, which returns both the selected state and resolved scenario; use it when a test needs stage cookies without leaving the current page.
- The publish route refetch test sends `HX-Request: true` through the shared `CookieClient` and waits for `/live/panel` through `captureNetwork`; this is the pattern for future publish-driven swaps.
- The `bye` test changes the active sandbox stage to early-loss and leaves it there, so later tests should keep calling `openScenario` (or `selectScenario`) rather than assuming the morning baseline.

## Commit

test(client): cover live update behavior

The moved live modules need executable proof that status, filters, teardown, refetch, flashes, and shell swaps still behave in a real browser. These replacements let Phase 5 retire its Go source-string tests without losing coverage.
