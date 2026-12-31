# Phase 2: Phase 2: Type the script and ship the first bundle

## Done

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

## Deviations

### Task 5

- The Go source-reading tests were retargeted in this task rather than left until Task 6 because `go generate ./...`
  replaces `web/static/app.js` with the esbuild bundle and the per-turn `go test` check reads the retargeted sources.
  Task 6 still owns recording which tests each later phase will delete and what replaces them; the helper and updated
  assertions already landed here.

## Open issues

### Task 4

- `core/globals.d.ts` is type-only; its runtime guard branches are covered by the `emitClientEvent` tests and
  the rest is enforced by `client-typecheck`.
- The feature-specific storage blob guards, SSE frame guard, and term-registry guard remain in their later
  phase tasks as planned.

### Task 5

- Task 6 remains to record the per-test deletion/replacement map; `clientSource(t)` currently lives in both
  `internal/web/client_source_test.go` (package `web_test`) and `internal/web/client_source_internal_test.go`
  (package `web`).
- `.air.toml` still watches only Go, template, and JS/CSS extensions and its pre-command only rebuilds Tailwind, so a
  client edit needs `mise run client-build` or `go generate ./...` while `mise run dev` is running; Phase 10 docs or a
  follow-up should decide whether to watch `web/client/**/*.ts` and exclude the generated `web/static/app.js`.
- `web/client/legacy.ts` is still the transitional home for every concern and the bundle is still unminified; phases
  3 through 10 move the remaining concerns out and minify the output.
- The first behavior suite only covers the initial harness smoke flows; the remaining behavior tests named in the
  design land with their feature phases.

### Task 6

- `clientSource(t)` is still duplicated as `internal/web/client_source_test.go` (package `web_test`) and
  `internal/web/client_source_internal_test.go` (package `web`); both copies are removed in Phase 10 after the last
  caller from the map is deleted.

### Phase review fix

- None for Phase 2. The Phase 3 source-test retirements remain tracked in `changes/testable-client-javascript/source-test-map.md`.

## Next-phase notes

### Task 4

- `legacy.ts` should import `swappedRoot`, `escapeAttrValue`, query helpers, and dataset helpers from
  `core/dom.ts`; dataset accessors take `HTMLElement`.
- `createLifecycleBus` handlers receive `(event: Event, detail: HtmxEventDetail)`, with details normalized so
  missing malformed details become `{}`. Keep registering handlers in today's order to preserve swap timing.
- `emitClientEvent` returns false and does nothing when `window.htmx` is absent, matching current guards.
- Storage helpers accept an optional `StorageLike` argument for tests; cookie options accept `secure` and
  `document` overrides. Do not export a second escaper for the modal fallback selector.

### Task 5

- Harness API for later behavior tests: `evaluate(cdp, expression, awaitPromise?)` is exported; `waitFor` and
  `waitForGone` take JavaScript predicate strings and poll until truthy/falsy; `waitForSwap(cdp, action, predicate?,
  options?)` records `htmx:afterSwap`/`afterSettle`/`oobAfterSwap` counts on the page and waits for `.htmx-request` to
  clear before running an optional predicate; `fill(cdp, selector, value)` dispatches input/change; `press(cdp, key,
  modifiers?)` dispatches keydown/press/keyup on the active element; `captureNetwork(cdp)` records
  `Network.requestWillBeSent` with `waitForRequest` and fetches missing bodies through `Network.getRequestPostData`;
  `grantClipboard(cdp, origin)` grants clipboard read/write.
- Modal work in Phase 3 should replace the local `HtmlFocusable` type and the `HTMLElement` to `HTMLDialogElement`
  casts in `legacy.ts` when moving the lifecycle to `core/modal.ts`; the Go test still pins a single `.showModal()`
  call and the current typed modal signatures.
- Go tests keep slicing the comment markers `// Header search.`, `// Inline term explainers`, `// Edge-fade cues`,
  `// Engagement tracking.`, and `// Client timing telemetry.` in `legacy.ts`; preserve or replace the corresponding
  tests as concerns move.
- `legacy.ts` imports `swappedRoot`, `escapeAttrValue`, `formForEvent`, `isUserGetRequest`, `isUserTapOrWrite`,
  `isRecord`, and `parseJSON` from `web/client/core/**`; keep new shared helpers in `core` rather than adding a second
  copy to a feature module.

### Task 6

- Start each phase from the map's phase section: land every named replacement first, then delete that test's
  source-reading assertions. For split tests, keep the template assertion under the renamed Go test rather than
  deleting the whole function.
- Delete `clientTimingSection` with its last caller in Phase 9 and `engagementSection` with its last caller in Phase 9.
- Phase 10 must fail if any Go test still reads `web/client` or `web/static/app.js` for script text, and must point
  `TestMinimumTextSizeFloor` at `web/client/**/*.ts` without `clientSource`.

### Phase review fix

- Keep behavior tests independent by opening their scenario before acting; they no longer rely on state left by an
  earlier test.
- `waitForGone` now fails loudly on malformed predicates and unexpected page errors, so later tests get real failures
  instead of silent passes.
- Cookie writes and clears in moved feature modules should come from `core/storage.ts`; the local helpers are gone from
  `legacy.ts`.
- The Phase 2 behavior suite covers time formatting, search keyboard/fill/swap, shell-swap time formatting, and a real
  navigation-timing beacon; swap-paint client-timing coverage remains on the Phase 9 replacement list.

## Files touched

- `.github/workflows/ci.yml`
- `CONTRIBUTING.md`
- `docs/guides/local-dev.md`
- `internal/web/client_source_internal_test.go`
- `internal/web/client_source_test.go`
- `internal/web/client_timing_unit_test.go`
- `internal/web/engagement_static_test.go`
- `internal/web/layout_test.go`
- `internal/web/navigation_test.go`
- `internal/web/pick_boost_test.go`
- `internal/web/record_test.go`
- `internal/web/slip_modes_test.go`
- `internal/web/static_test.go`
- `internal/web/theme_unit_test.go`
- `lefthook.yml`
- `scripts/client-behavior.test.mjs`
- `scripts/phone-harness.ts`
- `web/client/core/dom.test.ts`
- `web/client/core/dom.ts`
- `web/client/core/globals.d.ts`
- `web/client/core/htmx.test.ts`
- `web/client/core/htmx.ts`
- `web/client/core/request-kind.test.ts`
- `web/client/core/request-kind.ts`
- `web/client/core/storage.test.ts`
- `web/client/core/storage.ts`
- `web/client/legacy.ts`
- `web/client/main.ts`
- `web/client/placeholder.test.ts`
- `web/client/placeholder.ts`
- `web/embed.go`
- `web/static/app.js`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6, phase-2-review-2
- Verify: verify passed: gv-fix 200ms, tooling-deps 1.3s, tooling-typecheck 800ms, tooling-test 400ms, generate reused, mod reused, lint reused, test 6s, betterleaks 100ms, actionlint reused; skipped: shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
