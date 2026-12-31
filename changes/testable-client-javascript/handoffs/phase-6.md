# Phase 6: Phase 6: Move pick state, the dock, and stake preview

## Done

### Task 14: Move scroll and open-state preservation, optimistic picks, interaction feedback, dock…

- Moved scroll and pick-detail open-state preservation into `web/client/features/scroll-state.ts`, optimistic picks into `web/client/features/optimistic-picks.ts`, interaction feedback into `web/client/features/feedback.ts`, dock reserve/pulse into `web/client/features/dock.ts`, and stake preview into `web/client/features/stake-preview.ts`, with `core/pulse.ts` holding the shared confirmation pulse.
- Removed the moved code and initialization hooks from `web/client/legacy.ts`; `main.ts` now initializes the five new modules after `initLegacy()` and passes `legacy.syncTrayBankroll` into `initStakePreview` until bankroll previews move in Phase 9.
- Added unit tests for scroll snapshot/restore and detail open-state restore, optimistic pick state and revert, dock reserve and `ResizeObserver` wiring, dock pulse, confirmation/pending feedback, and stake dollar formatting and restoration. Typecheck plus unit tests run in about 1.2 seconds.
- Added four browser behavior tests: scroll and open-state across pick swaps, optimistic pick and rejection revert, dock pulse on add, and stake chip sync between dock and tray, then deleted the five Phase 6 source-string Go tests and marked their rows retired in `changes/testable-client-javascript/source-test-map.md`.
- Verified the full behavior suite (23 tests) and `mise run phone-audit` pass, along with client typecheck, lint, format, build, and `go test -short ./internal/web/ ./web/`.

### Task 15: Add behavior tests for scroll and open-state restore across a pick swap, optimistic…

- Added four browser behavior tests in `scripts/client-behavior.test.mjs`: scroll and disclosure open-state preservation across pick swaps, optimistic pick state and revert on rejection, dock pulse on add, and stake-chip sync between the tray sheet and dock.
- Deleted the five Phase 6 source-string Go tests from `internal/web/static_test.go` (`TestAppJSKeepsThePickSlateScroll`, `TestAppJSPreviewStakeSyncsTheDockAndSheet`, `TestAppJSReservesThePickDockHeight`, `TestAppJSOptimisticLegSelection`, and `TestAppJSPulsesConfirmationsAndMarksPendingTaps`).
- Marked all five rows retired in `changes/testable-client-javascript/source-test-map.md`, naming the unit and behavior replacements.
- Verified `mise run client-typecheck`, `client-lint`, `client-format`, and `client-test` pass, along with `go test -short ./internal/web/ ./web/` and the full 23-test `mise run client-behavior` suite.

### Phase review fix

- Extracted `restoreDescriptor` and `withGlobals` into `web/client/core/test-globals.ts` and imported them from every
  client test file, deleting the local copies; `terms.test.ts` now uses the shared `withGlobals`.
- Reworked "scroll and open-state survive pick swaps" to run on a `lg`-wide viewport and assert that a freshly swapped
  `[data-keep-scroll]` pane (`#pick-slate`) keeps its `scrollTop` alongside the open disclosure restore.
- Verified the client unit suite, typecheck, lint, formatting, the full browser behavior suite, and `go test -short
  ./internal/web/ ./web/`; the client bundle checksum stays unchanged.

## Deviations

### Task 14

- `core/pulse.ts` holds `triggerConfirmPulse` and `confirmPulseElements` because both `feedback.ts` and `dock.ts` need the shared pulse behavior.
- `initStakePreview` takes the legacy `syncTrayBankroll` callback as an optional hook instead of importing `legacy.ts`; Phase 9 replaces that hook when bankroll previews move to `features/bankroll.ts` and `initLegacy` can return to `void`.
- The shared morning slip already has its full two legs, so the optimistic and dock-pulse behavior tests use the solo draft slip's pick board with an explicit `?game=` query (`openDraftPick`) to get pickable cells; the scroll test uses the tall draft slate page for window scroll and the draft pick detail for disclosure open-state.

### Task 15

- The behavior tests and Go test deletions landed with the Task 14 module move in this working tree, so this task required verification and note completion rather than new code changes.

## Open issues

### Task 14

None. Phase 6 client source tests are fully retired.

### Task 15

None. Phase 6 client source tests are fully retired.

## Next-phase notes

### Task 14

- The five new feature inits sit after `initLegacy()` in `main.ts`, matching the existing live modules; keep that ordering until `legacy.ts` is removed.
- `openDraftPick(cdp, { game })` in `scripts/client-behavior.test.mjs` opens the solo draft pick board; use it for pick-cell flows because the shared current slip sits at its leg limit.
- `restoreTrayPayoutStake` and `applyPreviewStake` take an optional bankroll sync callback; Phase 9 should move `syncTrayBankroll` into the bankroll module and drop the `LegacyHooks` return from `initLegacy`.

### Task 15

- The behavior suite leaves the sandbox on the draft or pick-slate state after these tests; later tests should keep opening a scenario first.
- Use `openDraftPick(cdp, { game })` for pick-cell behavior because the shared current slip is already at its leg limit.

### Phase review fix

- New client test files should import `withGlobals` and `restoreDescriptor` from `web/client/core/test-globals.ts`
  rather than defining local copies.
- `openScenario` takes an optional viewport third argument and `openDraftPick` accepts `{ viewport }`; use the desktop
  viewport when a behavior test needs a constrained scrolling `[data-keep-scroll]` pane. `#pick-slate` scrolls at `lg`
  in the draft pick scenario, while `#pick-detail` fits without overflow there.

## Files touched

- `internal/web/static_test.go`
- `scripts/client-behavior.test.mjs`
- `web/client/core/modal.test.ts`
- `web/client/core/pulse.ts`
- `web/client/core/test-globals.ts`
- `web/client/features/dock.test.ts`
- `web/client/features/dock.ts`
- `web/client/features/feedback.test.ts`
- `web/client/features/feedback.ts`
- `web/client/features/live-flash.test.ts`
- `web/client/features/live-panel.test.ts`
- `web/client/features/optimistic-picks.test.ts`
- `web/client/features/optimistic-picks.ts`
- `web/client/features/play-popovers.test.ts`
- `web/client/features/scroll-state.test.ts`
- `web/client/features/scroll-state.ts`
- `web/client/features/stake-preview.test.ts`
- `web/client/features/stake-preview.ts`
- `web/client/features/strips.test.ts`
- `web/client/features/terms.test.ts`
- `web/client/legacy.ts`
- `web/client/main.ts`
- `web/static/app.js`

## Run log

- Mode: 
- Checkpoints: task-14, task-15, phase-6-review-2
- Verify: verify passed: gv-fix 200ms, generate reused, mod reused, lint reused, test 5.2s, betterleaks 100ms; skipped: tooling-deps (no matching files), tooling-typecheck (no matching files), tooling-test (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
