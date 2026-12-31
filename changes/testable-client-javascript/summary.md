---
slug: testable-client-javascript
run: 20261231-205710-testable-client-javascript
outcome: done
generated: 2026-12-31T23:53:02Z
---

# Run summary: testable-client-javascript

## Outcome

- Status: done
- Branch: testable-client-javascript
- Close-out: written
- Close: pending
- Final verdict: no final review

## Totals

- Tasks: 24 of 24
- Phases: 10
- Checkpoints: 36
- Duration: 2h52m
- Cost: $10.29
- Fresh input tokens: 8160793
- Cache read tokens: 284880014
- Cache write tokens: 0
- Output tokens: 1704166

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 105584544 | $8.05 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 189160429 | $2.24 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 2h7m | 66% |
| Worker commands | 26m31s | 14% |
| Gate checks | 5m20s | 3% |
| Review | 33m1s | 17% |
| Overlap | 20m3s | 10% |

Buckets overlap by this much because lanes ran in parallel; the Duration counts each lane once.

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `mise run phone-audit` | other | 8 | 2m44s |
| `node --test scripts/client-behavior.test.mjs` | other | 9 | 2m17s |
| `mise run client-behavior` | other | 16 | 2m16s |
| `node scripts/phone-audit.ts` | other | 6 | 2m8s |
| `go test -short ./internal/web/ ./web/` | test | 17 | 1m38s |

Duplicate work:

- `go test -short ./...`: 8 runs, 1m23s; the gate ran `test` 27 times, 3m33s.
## Phases

### Phase 1: Extend the toolchain to the client source

Tasks:

- [x] Add esbuild as a dev dependency, `tsconfig.client.json` to the solution `tsconfig.json`, a `web/client` override block in `eslint.config.js`, and the `client-*` tasks to `mise.toml`.
- [x] Wire the client gates: the `client-deps`, `client-typecheck`, and `client-test` checks in `good-vibes.toml` before `generate`, the pre-commit format, lint, and build fixers, the pre-push typecheck, lint, and test jobs, a CI `client` job, and Node plus `npm ci` in the CI `lint` job.
- [x] Add one placeholder module with a unit test to prove the client project type-checks and runs under `node --test`, measure typecheck plus unit tests, and document the client commands in `CONTRIBUTING.md` and `docs/guides/local-dev.md`.

Phase totals: 5 checkpoints, 8m3s, $4.78, 75277189 input / 226672 output / 74181594 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3, phase-1-review-2, phase-1-review-3 Review fixes: 2 Integration checks: 0

#### Done

### Task 1: Add esbuild as a dev dependency, `tsconfig.client.json` to the solution…

- Pinned `esbuild@0.28.2` as an exact dev dependency and refreshed `package-lock.json`.
- Added `tsconfig.client.json` for `web/client/**/*.ts` under `strict`, `erasableSyntaxOnly`,
  `allowImportingTsExtensions`, and DOM/ES2020 libs, and referenced it from the solution `tsconfig.json`.
- Opened ESLint to `web/client/**/*.ts` with an override pointing at `tsconfig.client.json`, while ignoring the other
  `web/` trees (`static`, `templates`, `tailwind`, and `sw.js`).
- Added the `client-install`, `client-typecheck`, `client-lint`, `client-format`, `client-test`, `client-build`, and
  `client-behavior` tasks to `mise.toml`, backed by root npm scripts (`typecheck:client`, `lint:client`,
  `format:client`, `format:check:client`, `test:client`, `build:client`).
- Extended the root format/format-check lists to cover `tsconfig.client.json`; verified `tooling-deps`,
  `tooling-typecheck`, and `tooling-test` pass.

### Task 2: Wire the client gates: the `client-deps`, `client-typecheck`, and `client-test` checks…

- Added `client-deps`, `client-typecheck`, and `client-test` checks to `good-vibes.toml` before `generate`, with paths
  covering `web/client/**/*.ts` and the toolchain configs.
- Added pre-commit `prettier-client`, `eslint-client`, and `client-build` fixers to the sequential group in
  `lefthook.yml`, plus pre-push `client-typecheck`, `client-lint`, and `client-test` jobs.
- Added a CI `client` job with Node, npm cache, install, typecheck, lint, format check, unit tests, build, and a
  `git diff --exit-code web/static/app.js` drift check; wired it into the `ci` aggregate job and change detection.
- Updated the CI `lint` job to install Node and run `mise run client-install` before `go generate ./...`.
- Extended the `generate` check paths with `web/client/**` and `web/static/app.js` so the future client build is
  triggered by its sources; verified `actionlint` and `lefthook validate` pass.

### Task 3: Add one placeholder module with a unit test to prove the client project type-checks and…

- Added `web/client/placeholder.ts` and `web/client/placeholder.test.ts` so the client TypeScript project has an input and
  `node --test` runs a `.ts` test directly through Node's type stripping.
- Verified `client-typecheck`, `client-lint`, `client-format`, and `client-test` pass; combined typecheck plus unit tests
  took about 0.73s wall. A `good-vibes verify` run executed `client-deps` (passed, 1.1s), `client-typecheck` (passed,
  700ms), and `client-test` (passed, 500ms).
- Documented the client commands in `CONTRIBUTING.md` and `docs/guides/local-dev.md`, and trimmed the local-dev guide to
  stay within its 390-line budget.

### Phase review fix

- Guarded the CI `client` job's build and drift steps with `test ! -f web/client/main.ts ||`, matching the pre-commit
  fixer, so the pipeline stays green until Phase 2 adds `main.ts`; the removal is tracked in this note's
  "Next-phase notes".
- Added a non-test `web/client/**/*.ts` ESLint override that bans the Node globals `process`, `Buffer`, and `require`
  plus `node:*` imports, so browser sources cannot rely on Node types that `@types/node` exposes.
- Exercised the new gates through `good-vibes verify`: `client-deps` passed in 1.1s, `client-typecheck` in 700ms, and
  `client-test` in 500ms; the remaining checks all passed as well.
- Verified `client-lint` and `client-format` pass, and that a probe using `process`, `Buffer`, `require`, and `node:fs`
  fails the new ESLint rules.

### Phase 2: Type the script and ship the first bundle

Tasks:

- [x] Add `core/dom.ts`, `core/htmx.ts`, `core/storage.ts`, `core/request-kind.ts`, `core/globals.d.ts`, and the typed boundary guards, each with unit tests.
- [x] Convert the script into `legacy.ts` under `strict` with no `any`, add `main.ts`, wire `build:client` into `web/embed.go`, and prove the bundle is behaviorally identical with the audit and a first behavior-test harness (`scripts/client-behavior.test.mjs` plus the harness helpers).
- [x] Retarget every Go test that read `static/app.js` to a helper that reads the TypeScript sources, and record which tests each later phase will delete with what replacement.

Phase totals: 4 checkpoints, 31m32s, $1.02, 55186513 input / 294286 output / 53545220 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, task-6, phase-2-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 4: Add `core/dom.ts`, `core/htmx.ts`, `core/storage.ts`, `core/request-kind.ts`…

- Added `web/client/core/dom.ts` with query helpers, `byId`, the shared `swappedRoot`, the one
  `escapeAttrValue` escaper, and typed dataset accessors (`datasetString`, `datasetIs`, `datasetFlag`,
  `datasetFloat`, `datasetInt`, `datasetKey`, writers, and deletes).
- Added `web/client/core/htmx.ts` with typed HTMX event details, `htmxEventDetail` and `formForEvent` guard
  helpers, the registration-order-preserving lifecycle bus `createLifecycleBus`, the typed `ClientEventMap`
  for the nine client custom events, and `emitClientEvent`.
- Added `web/client/core/storage.ts` with guarded session-storage string, flag, number, and JSON helpers,
  safe local-storage string helpers, JSON guards (`isRecord`, `parseJSON`, `parseJSONWithGuard`), and cookie
  formatting, write, clear, and read helpers.
- Added `web/client/core/request-kind.ts` with `userRequestTriggers`, `isUserGetRequest`, and
  `isUserTapOrWrite`, matching the existing tap-classification behavior.
- Added `web/client/core/globals.d.ts` with ambient `window.htmx`, global `htmx`, `window.html2canvas`, and
  Safari `navigator.standalone` types, plus unit tests for every runtime core module.

### Task 5: Convert the script into `legacy.ts` under `strict` with no `any`, add `main.ts`, wire…

- Converted `web/static/app.js` into `web/client/legacy.ts` under `strict` with no `any`, exported as
  `initLegacy()` from `web/client/main.ts`; the script now imports the core DOM, HTMX, request-kind, and storage
  guards and the duplicate swapped-root, escaper, form lookup, and tap-classification copies were removed.
- Wired `npm --prefix .. run build:client` into `web/embed.go` through `go generate ./...`, rebuilt the committed
  `web/static/app.js` with esbuild, and removed the temporary `web/client/main.ts` guards from `lefthook.yml` and CI.
- Added the behavior harness helpers to `scripts/phone-harness.ts` (`evaluate`, `fill`, `press`, `waitFor`,
  `waitForGone`, `waitForSwap`, `captureNetwork`, `grantClipboard`) and the first `scripts/client-behavior.test.mjs`
  suite covering time formatting on load and after a shell swap, search open/fill/close, and beacon capture.
- Retargeted every Go source-string test to a `clientSource(t)` helper that reads the sorted non-test TypeScript sources
  under `web/client`, updating assertions for the typed signatures and generic query calls.
- Verified `mise run client-behavior` passes its four tests, `mise run phone-audit` passes 162 checks across 27
  scenarios, `go test -short ./...` passes, `go generate ./...` leaves `web/static/app.js` unchanged, and typecheck,
  lint, format, client unit tests, and golangci-lint pass; updated the generated-bundle notes in
  `docs/guides/local-dev.md` and `CONTRIBUTING.md`.

### Task 6: Retarget every Go test that read `static/app.js` to a helper that reads the TypeScript…

- Recorded the full retirement map in `changes/testable-client-javascript/source-test-map.md`: all 51 Go tests that
  read client source, the phase that retires each source assertion, the named unit/behavior/template/ESLint replacement,
  and the four tests that split to keep their template or CSS assertions.
- Confirmed no Go test still reads `web/static/app.js` for script text; remaining references are the asset URL check in
  `layout_test.go` and the embedded-asset presence check in `web/embed_test.go`. Both `clientSource(t)` helper copies
  already read the sorted non-test TypeScript sources and stay until Phase 10 removes them.
- Listed the Phase 10 retarget of `TestMinimumTextSizeFloor` and the removal of the source helper copies, plus the
  template/CSS tests that stay untouched.

### Phase review fix

- `web/client/legacy.ts` now imports `setCookie` and `clearCookie` from `core/storage.ts`; the duplicate local cookie
  helpers are deleted, leaving one authoritative cookie contract in the bundle.
- Each behavior test opens the `slip-open` scenario fresh, so the suite is independent of test order and earlier page
  state.
- The beacon behavior test now clicks the slip header's real back link, waits for the bundle's own navigation-timing
  beacon, and asserts its allowlisted fields, canonical `/groups/{id}/week` route, navigation basis, and measured
  duration; the fake `sendBeacon` call and unused `grantClipboard` import are gone.
- `waitForGone` in `scripts/phone-harness.ts` only treats destroyed or missing execution contexts as gone and rethrows
  every other evaluation error.
- Rebuilt `web/static/app.js` and confirmed typecheck, lint, format, unit tests, behavior tests, and short Go web tests
  pass.

### Phase 3: Move sheets and modals

Tasks:

- [x] Move the modal lifecycle into `core/modal.ts` and every sheet owner into `features/sheets.ts`, with the load-time dialog captures moved into `init`, plus unit tests for the fallback-selector escaper and focus restore.
- [x] Add behavior tests for open, close, focus restore, request-trigger capture, and failed-tap toast on a sheet, then delete the Go tests those replace.

Phase totals: 4 checkpoints, 16m2s, $0.51, 14380185 input / 136589 output / 13680314 cache read / 0 cache write tokens

Checkpoints: task-7, task-8, phase-3-review-2, phase-3-review-3 Review fixes: 2 Integration checks: 0

#### Done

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

### Phase 4: Move term explainers, strips, and play popovers

Tasks:

- [x] Move the term registry guard, drill stack, popover positioning, strip overflow, and play-marker popovers into `features/terms.ts`, `features/strips.ts`, and `features/play-popovers.ts`, with unit tests for the registry guard and clamp math.
- [x] Add behavior tests for drill in, back, dismiss, clamp inside the viewport, and strip fade after a swap, then delete the Go tests those replace.

Phase totals: 3 checkpoints, 19m3s, $0.57, 19008126 input / 145872 output / 18318984 cache read / 0 cache write tokens

Checkpoints: task-9, task-10, phase-4-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 9: Move the term registry guard, drill stack, popover positioning, strip overflow, and…

- Moved inline and standalone term explainers into `web/client/features/terms.ts`: typed term registry guard, registry fetch validation, context lookup, href `from` rewrite, drill stack and visited-cycle guard, Back/Dismiss focus handling, viewport clamp helper, toggle/click/scroll/resize/Escape listeners, and the `htmx:beforeSwap` floating-card cleanup.
- Moved strip overflow measurement and active-chip reveal into `web/client/features/strips.ts`, registering load, swap, out-of-band, settle, disclosure-toggle, and resize handlers through `initStrips(ctx)`.
- Moved play-marker popover state and delegated hover, focus, click, outside-pointer, Escape, swap, and resize handlers into `web/client/features/play-popovers.ts`, with a pure `playPopoverShift` clamp helper.
- Added `web/client/features/terms.test.ts`, `strips.test.ts`, and `play-popovers.test.ts` covering the registry guard, context lookup, term href rewrite, drill-stack cycle guard, visited-link guard, viewport clamp math and flip/bottom clamp, strip measurement and hook registration, popover clamp math, state transitions, triggers, Escape, and swap/resize cleanup.
- Updated `web/client/main.ts` to initialize strips before terms before play popovers and legacy, rebuilt `web/static/app.js`, and verified typecheck, lint, format, 58 client unit tests, the 7-test behavior suite, and `mise run phone-audit` (162 checks).

### Task 10: Add behavior tests for drill in, back, dismiss, clamp inside the viewport, and strip…

- Added browser behavior tests in `scripts/client-behavior.test.mjs` for play-marker open/Escape inside the viewport, term-tip drill in/back/close/outside dismiss, term-tip clamping at the viewport corner, strip fade after a real research-sheet swap, standalone term tip context/extra link/return path/before-swap cleanup, and a drill link inside an acting control leaving the tap to that control.
- Deleted the five Phase 4 source-reading Go tests (`TestAppJSControlsTimelinePlayPopovers`, `TestAppJSSyncsOverflowingStrips`, `TestAppJSClampsTermTipsInsideTheViewport`, `TestAppJSDrillsInAndDismissesTermTips`, and `TestAppJSStandaloneTermTipUsesContextAndExtraLink`) and replaced `TestAppJSGuardsStandaloneTermTipsInsideActingControls` with the CSS-only `TestStaticCSSStylesChanceExplainLinks`.
- Marked all six Phase 4 rows retired in `changes/testable-client-javascript/source-test-map.md`, naming the behavior and unit replacements.
- Verified the 13-test behavior suite, 58 client unit tests, client typecheck/lint/format/build, and `go test -short ./...`.

### Phase review fix

- Moved `initStrips`, `initTerms`, and `initPlayPopovers` below `initLegacy()` in `web/client/main.ts`, keeping
  `initStrips(ctx)` before `initTerms(ctx)` so strip measurement runs after the legacy bootstrap and swap handlers as
  before and the toggle capture order stays the same.
- Replaced the self-referential `beforePath` assertion in `"a term drill link inside an acting control leaves the tap
  to the control"` with direct assertions on `afterPath === beforePath`, `buttonClicks`, `prevented`, and `floating`.
- Renamed the strip behavior test to `"strip overflow fades after a real research window swap"` and updated its row in
  `changes/testable-client-javascript/source-test-map.md`.
- Rebuilt `web/static/app.js` from the updated entry point.

### Phase 5: Move live updates

Tasks:

- [x] Move the SSE stream, live panel state, live flashes, and refresh-on-visible into `features/live-stream.ts`, `features/live-panel.ts`, and `features/live-flash.ts`, with unit tests for the frame guard and filter state.
- [x] Add `POST /dev/sandbox/publish` with a Go test for both sandbox and non-sandbox modes.
- [x] Add behavior tests for status render, alive filter apply, remove, and persistence, `bye` teardown on a graded slip, and a publish-driven refetch, then delete the Go tests those replace.

Phase totals: 3 checkpoints, 21m55s, $0.52, 19565279 input / 156224 output / 18615968 cache read / 0 cache write tokens

Checkpoints: task-11, task-12, task-13 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 6: Move pick state, the dock, and stake preview

Tasks:

- [x] Move scroll and open-state preservation, optimistic picks, interaction feedback, dock reserve and pulse, and stake preview into `features/scroll-state.ts`, `features/optimistic-picks.ts`, `features/feedback.ts`, `features/dock.ts`, and `features/stake-preview.ts`, with unit tests for snapshot, restore, and dollar formatting.
- [x] Add behavior tests for scroll and open-state restore across a pick swap, optimistic pick and revert, dock pulse, and stake sync between dock and sheet, then delete the Go tests those replace.

Phase totals: 3 checkpoints, 15m13s, $0.53, 24772083 input / 145624 output / 24267132 cache read / 0 cache write tokens

Checkpoints: task-14, task-15, phase-6-review-2 Review fixes: 1 Integration checks: 0

#### Done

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

### Phase 7: Move search, Record Book, and the trail

Tasks:

- [x] Move universal search, Record Book lazy sections and disclosure retry, and the navigation trail into `features/search.ts`, `features/record.ts`, and `features/trail.ts`, with unit tests for the boost URL rewrite and the trail guard.
- [x] Add behavior tests for keyboard selection, the active option, adding a leg from search, and a failed `data-load-once` disclosure retrying, then delete the Go tests those replace.

Phase totals: 3 checkpoints, 13m13s, $0.44, 14521577 input / 110731 output / 13943944 cache read / 0 cache write tokens

Checkpoints: task-16, task-17, phase-7-review-2 Review fixes: 1 Integration checks: 0

#### Done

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

### Phase 8: Move the charts

Tasks:

- [x] Move slip chart overlays and scrub, the Record Book point inspector, and research chart initialization into `features/charts/*.ts`, with unit tests for overlay state and popover positioning.
- [x] Add behavior tests for overlay restore after a swap, scrub readout, and research chart init, then delete the Go tests those replace.

Phase totals: 4 checkpoints, 15m0s, $0.55, 23800362 input / 147721 output / 23184898 cache read / 0 cache write tokens

Checkpoints: task-18, task-19, phase-8-review-2, phase-8-review-3 Review fixes: 2 Integration checks: 0

#### Done

### Task 18: Move slip chart overlays and scrub, the Record Book point inspector, and research…

- Moved slip chart leg overlays, SVG scrubbing, overlay persistence, and scrub readout into `web/client/features/charts/slip.ts`, with exported state and pure helpers and unit tests for overlay state, nearest-point selection, readout formatting, and scrub rendering.
- Moved the Record Book point inspector into `web/client/features/charts/record.ts`, extracting the popover placement math and covering state open/close, safe-link rendering, placement clamping, and fine-pointer detection with unit tests.
- Moved research chart interactions and initialization into `web/client/features/charts/research.ts`, with unit tests for bar chips, overlay state, team-form and EPA switches, player-chart scroll initialization, and swapped-root chart initialization.
- Removed the moved chart code from `web/client/legacy.ts`, wired the three modules through the lifecycle bus and `main.ts`, and rebuilt `web/static/app.js`.
- Verified client format, typecheck, lint, 130 unit tests, and build; `go test -short ./internal/web/ ./web/` and the 27-test `mise run client-behavior` suite pass.

### Task 19: Add behavior tests for overlay restore after a swap, scrub readout, and research chart…

- Added behavior tests for slip chart scrub readout tracking and release cleanup, slip leg overlay restore after a real `#slip-panel` swap, the Record Book point inspector with content, safe link, placement, Escape focus restore, and focus-change close, and research player chart initialization across a real window swap.
- Added a unit test for the Record Book init focus/Escape handlers and retired `TestAppJSControlsSlipChartScrubbing` and the client half of `TestAppJSAndCSSSupportRecordChartInspection`; its CSS assertions remain in `TestStaticCSSSupportsRecordChartInspection`.
- Updated `source-test-map.md` to record the Phase 8 retirements and named replacements.
- Stabilized the pre-existing search-add behavior test by waiting for `htmx-settling` to clear before clicking its direct add action, fixing a race that could submit the form natively instead of through HTMX.
- Verified client typecheck, lint, format, 131 unit tests, the full 31-test behavior suite, `go test -short ./...`, and `mise run phone-audit`.

### Phase review fix

- Replaced the module-level research bar globals in `web/client/features/charts/research.ts` with `ResearchChartState`, `createResearchChartState()`, and init-local state, exporting only the open and close helpers that unit tests drive.
- Added a unit test that drives `openResearchBar` and `closeResearchBar` through explicit state and the detail strip.
- Passed the injected document through `applySlipChartOverlay` to its toggle-button query and threaded it from `restoreSlipChartOverlays` and `toggleSlipChartOverlay`, so the `doc` seam is honored end to end.
- Extracted `selectorMatches`, `FakeElement`, and `FakeDocument` into `web/client/core/fake-dom.ts` and rebuilt the three chart test files on the shared fixtures.
- Rebuilt `web/static/app.js` and verified client typecheck, lint, formatting, and 132 unit tests.

### Phase 9: Move the remaining features and telemetry

Tasks:

- [x] Move theme, push, clipboard and share with the html2canvas loader, toast, bankroll previews, boost prefill, slack creation, image fallback, service-worker registration, sandbox phone toggles, and time formatting into their modules, with unit tests.
- [x] Move engagement and client timing into `features/telemetry/*.ts`, replace their privacy tests with scoped ESLint rules, and add a behavior test that captures both beacons and asserts the allowlisted fields and canonical route labels.
- [x] Add behavior tests for theme cookie and `data-theme`, share copy feedback, and bankroll preview sync, then delete the Go tests those replace.

Phase totals: 4 checkpoints, 24m33s, $0.88, 36785184 input / 276514 output / 35801724 cache read / 0 cache write tokens

Checkpoints: task-20, task-21, task-22, phase-9-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 20: Move theme, push, clipboard and share with the html2canvas loader, toast, bankroll…

- Moved time formatting into `features/time.ts`, service-worker registration into `features/service-worker.ts`, image fallback into `features/images.ts`, theme into `features/theme.ts`, clipboard/nudge helpers into `features/clipboard.ts`, share plus the html2canvas loader into `features/share.ts` and `features/html2canvas.ts`, push into `features/push.ts`, and the shared toast into `core/toast.ts`.
- Moved bankroll previews into `features/bankroll.ts`, boost prefill into `features/boost.ts`, slip creation/management forms into `features/slip-create.ts`, form errors/failed taps/reasoning controls into `features/forms.ts`, and sandbox phone toggles into `features/sandbox-phone.ts`.
- Moved the remaining sheet swap dispatch, tray 422 rewrite, outside-popover close, and request-click dispatch into `features/sheets.ts`, leaving `legacy.ts` with only engagement and client-timing telemetry and a `flushEngagement` hook.
- Added 67 unit tests across the new modules and kept all existing Go source-reading assertions green by preserving the strings and hook shapes they pin; rebuilt `web/static/app.js` with no drift after `go generate ./...`.
- Verified client format, typecheck, lint, 198 unit tests, the 31-test behavior suite, `go test -short ./...`, and `mise run phone-audit` (162 checks).

### Task 21: Move engagement and client timing into `features/telemetry/*.ts`, replace their…

- Moved engagement tracking into `web/client/features/telemetry/engagement.ts` and client timing into `web/client/features/telemetry/client-timing.ts`, each exposing typed payload builders, bounded guards, state factories, and `init*`/tracker entry points with no top-level side effects.
- Pointed `main.ts` at the new telemetry modules in the former `legacy.ts` order, wired `initPushFeature`'s sign-out hook directly to the engagement tracker, and left `legacy.ts` as a comment-only placeholder for Phase 10.
- Added 17 telemetry unit tests covering activity/idle/flush behavior, tap and payload caps, select-vs-click counting, route canonicalization, payload caps, tap pairing, user-request gating, settled liveness, paint delay, navigation sampling, and stale-start guards.
- Replaced the telemetry privacy/source-string assertions with scoped ESLint rules on `web/client/features/telemetry/*.ts` (no `fetch`, `setInterval`, user agent, cookies, localStorage, query strings, page text, or identifier literals), and retired the two Go telemetry source-test files/assertions with replacements recorded in `source-test-map.md`.
- Added behavior tests for both real beacons in one run, every browser route label accepted by the handler, and sign-out flushing before form submission; verified 215 client unit tests, 34 behavior tests, `go test -short ./...`, client format/typecheck/lint, `go generate`-equivalent bundle rebuild, and `mise run phone-audit` (162 checks).

### Task 22: Add behavior tests for theme cookie and `data-theme`, share copy feedback, and…

- Added behavior tests in `scripts/client-behavior.test.mjs` for cycling the profile theme picker (asserting `pc_theme`, `data-theme`, theme-color/color-scheme metas, and reload persistence), share-sheet link copying with clipboard and feedback assertions, and bankroll settings previews after a deposit swap (sizing presets/mode, horizon pacing, and near/over soft-limit states).
- Retired `TestThemeCatalogMatchesTheBrowser`, `TestAppJSSharesSlipCardAndLink`, and `TestAppJSLoadsShareCaptureFromBodyAndDropsBugModal`, and trimmed the script assertions from `TestLayoutMatchesAppJSBodyHTML2CanvasSource`, renamed `TestLayoutShipsBodyHTML2CanvasSource`.
- Replaced the Go regex catalog comparison with `TestAllowedThemesHoldThePermanentAndHolidayCatalogs`, kept the closed-details CSS rule pinned in `TestStaticCSSHidesClosedDetails`, removed the now-unused package-`web` copy of the `clientSource` helper, and updated `source-test-map.md`.
- Extended the phone harness's `grantClipboard` to bring the tab to front and made `openScenario` return the selected state and scenario.
- Verified 37 behavior tests, 215 client unit tests, client and script typecheck/lint/format checks, and `go test -short ./...`.

### Phase review fix

- Restored one ordered document click dispatcher in `web/client/main.ts` that chains clipboard, sheets, share, then the group-switcher and help-popover tail with early returns, removing the independent click listeners from `clipboard.ts`, `sheets.ts`, and `share.ts`.
- Replaced the boost placeholder test with a real `initBoost` test driving a fake document with the open boost checklist and asserting the dock trigger click, and extended the shared fake DOM to match descendant selector chains.
- Fixed the theme behavior test to compare only permanent options without `data-holiday-option`, threaded the injected document into `resolveShareFeedback` inside `shareSlipCardImage`, reused `toastToneClasses` in `showToast`, and made `initServiceWorker` read `win.navigator` for its guard and registration.
- Updated `TestAppJSRegistersTheServiceWorker` to pin the new `win.navigator` service-worker source strings while that Phase 10 retirement target remains in place.
- Rebuilt `web/static/app.js` and verified client typecheck, lint, formatting, 215 unit tests, targeted theme/share behavior tests, and `good-vibes verify test`.

### Phase 10: Finish the swap

Tasks:

- [x] Delete `legacy.ts`, minify the bundle with no sourcemap, remove the source-reading test helper and any Go test that still reads client source, and point the text-size floor scan at `web/client` and the templates.
- [x] Update `docs/guides/local-dev.md` and `CONTRIBUTING.md` to describe the client build, the tasks, and the gates, and record the final typecheck, unit-test, lint, audit, and behavior-suite timings in the handoff.

Phase totals: 3 checkpoints, 7m12s, $0.40, 9182430 input / 56287 output / 8831564 cache read / 0 cache write tokens

Checkpoints: task-23, task-24, phase-10-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 23: Delete `legacy.ts`, minify the bundle with no sourcemap, remove the source-reading…

- Deleted `web/client/legacy.ts` and `internal/web/client_source_test.go`, along with the remaining Go source-reading tests in `static_test.go`, `layout_test.go`, `slip_modes_test.go`, and `pick_boost_test.go`.
- Added replacements for the last deleted assertions: push success-toast tests in `web/client/features/push.test.ts` and behavior tests for slip play-mode tiles and the sandbox control drawer in `scripts/client-behavior.test.mjs`.
- Pointed `TestMinimumTextSizeFloor` directly at `web/client/**/*.ts` alongside templates and Go source.
- Added `--minify` to `build:client` with no sourcemap; the committed `web/static/app.js` is now one minified line (119,086 bytes).
- Verified client typecheck plus unit tests run in about 1.5 seconds, the 39-test behavior suite passes in 13.4 seconds, and `mise run phone-audit` passes all 162 checks across 27 scenarios.

### Task 24: Update `docs/guides/local-dev.md` and `CONTRIBUTING.md` to describe the client build…

- Updated `CONTRIBUTING.md` with the client source and build workflow and a `Client and gates` section covering pre-commit, pre-push, CI, and `mise run setup`.
- Updated `docs/guides/local-dev.md` to describe the esbuild bundle and committed generated assets, what hot reload does and does not watch under `web/client/`, the client tasks and gates, and the `Check your work` commands. Raised the guide's line budget from 390 to 410 for the added coverage.
- Recorded final timings on this machine:
  - `mise run client-typecheck`: 1.06s
  - `mise run client-test`: 0.65s, 216 tests passing (typecheck plus tests together about 1.7s)
  - `mise run client-lint`: 2.28s
  - `mise run client-behavior`: 12.98s, 39 tests passing
  - `mise run phone-audit`: 19.98s, 162 checks passing across 27 scenarios
  - `mise run tooling-typecheck`: 0.67s; `mise run tooling-test`: 0.42s, 66 tests passing; `mise run tooling-lint`: 1.41s
- Verified `good-vibes docs lint` has 0 errors and `rumdl check` passes on both edited files.

### Phase review fix

- Corrected the pre-push gate description in `CONTRIBUTING.md` and `docs/guides/local-dev.md` to name the real jobs: `go test -short ./...`, the tooling typecheck and unit tests, and the client typecheck, lint, and unit tests.
- Removed the inaccurate claim that Task 24 added the full client task table from `changes/testable-client-javascript/handoffs/notes/task-24.md`.
- Dropped the brittle `body?.textContent?.includes("Stage")` assertion from the sandbox drawer behavior test in `scripts/client-behavior.test.mjs`; the `[data-sandbox-phone-toggle]` hook already proves the fetched controls rendered.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
