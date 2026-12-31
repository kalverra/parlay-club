# Phase 9: Phase 9: Move the remaining features and telemetry

## Done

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

## Deviations

### Task 20

- Added `web/client/core/time.ts` to share the local-zone formatter between time elements and nudge messages instead of importing one feature from another.
- Moved failed-tap/form-feedback and reasoning controls into `features/forms.ts`, and the remaining outside-click/sheet-dispatch hooks into `features/sheets.ts`, even though Task 20's prose only named the larger feature groups. This was required to leave only telemetry in `legacy.ts`.
- Extended the test-only `core/fake-dom.ts` helper (ids, checked state, class-qualified and comma selectors, append/remove/click, document lookup) so the new unit tests reuse one fake DOM, and made `core/test-globals.ts` keep patched globals through awaited test callbacks.

### Task 21

- Kept `legacy.ts` as an empty `export {};` placeholder rather than deleting it; Phase 10 explicitly owns removing the file after the source-reading test helper is retired.
- Added `claimClientTimingRequest` as an exported pure boundary helper so the user-initiated GET guard and tap-claim order are unit-tested without booting a fake HTMX bus.
- Replaced `TestClientTimingRouteAllowlistMatchesTheBrowser` with the internal `TestClientTimingRouteAllowlistMatchesTheCanonicalLabels` map pin plus a browser behavior test that imports the TypeScript route labels and drives each through the real handler.

### Task 22

- The source-test map said the closed-details CSS rule was already pinned in `share_test.go`, `recap_test.go`, or `contrast_test.go`, but only the deleted share source test asserted it; added `TestStaticCSSHidesClosedDetails` to preserve that Go CSS check.
- Headless Chrome rejected clipboard access because the document was not focused, so `grantClipboard` now calls `Page.bringToFront` (added to `CDPMethodMap`) before granting permissions, and the share test calls it before clicking copy.
- `openScenario` now returns `{ selected, scenario }` so the theme test can reload the same profile path to verify the cookie persists through server rendering.

## Open issues

### Task 20

- Engagement and client timing still live in `legacy.ts`; Task 21 owns moving them to `features/telemetry/*.ts`, replacing their privacy source assertions with scoped ESLint rules, and adding the beacon behavior test.
- The Phase 9 Go source-reading tests for theme, push, share, html2canvas, toast, boost, slip modes, layout, and sandbox drawer IDs are still present and green; the remaining Phase 9 task owns the behavior tests (theme cookie and `data-theme`, share copy feedback, bankroll preview sync) and deleting those assertions per `source-test-map.md`.

### Task 21

- The Phase 9 Go source-reading tests for theme, push, share, html2canvas, toast, boost, slip modes, layout, and sandbox drawer IDs remain present and green; the next Phase 9 task owns their behavior tests and deletion per `source-test-map.md`.

### Task 22

- Phase 10 still owns removing the remaining Phase 9 source-reading tests (`TestAppJSRegistersTheServiceWorker`, `TestAppJSFormatsTimesOnSwappedRoot`, `TestAppJSToastsSupportSuccessAndErrorTones`, `TestBoostWagerPrefillWiredInAppJS`, `TestSlipPlayModeJSDrivesTilesWithAriaPressed`, `TestLayoutMatchesAppJSSandboxDrawerIDs`) and pointing `TestMinimumTextSizeFloor` directly at `web/client`; slip play mode and sandbox drawer behavior tests named in the map are still absent.

## Next-phase notes

### Task 20

- `main.ts` initializes the new modules in the former legacy order before `legacy.ts`, so telemetry click listeners still run after the app click handlers. Preserve that when moving telemetry.
- `initSheets(ctx, options)` now accepts `resolveSheetTrigger` and `closeUniversalSearch`; keep wiring `modalTriggerOutsideSearch` and `closeUniversalSearch` from `main.ts`.
- Push logout calls `flushEngagement` through a hook resolved from the `legacy.ts` init result; Task 21 can point it directly at the new telemetry module.
- All new modules expose pure helpers or state factories alongside `init*`, so behavior tests can drive DOM state without duplicating fake element fixtures.

### Task 21

- Phase 10 still needs to delete `legacy.ts`, the `clientSource` test helpers, and the remaining source-reading tests, and point `TestMinimumTextSizeFloor` directly at `web/client`.
- `scripts/client-behavior.test.mjs` imports `clientTimingRouteLabels` from `web/client/features/telemetry/client-timing.ts`; keep that export when the module is later edited.
- `initEngagement` and `initClientTiming` run where `initLegacy` ran in `main.ts`, after `initBoost` and before `initScrollState`, preserving listener order.

### Task 22

- `scripts/client-behavior.test.mjs` now has 37 tests; the bankroll test deposits $100 for Ada as the last test, so any later test depending on Ada's bankroll should account for that balance or reset it.
- `grantClipboard(cdp, origin)` brings the tab to front before granting clipboard permissions; `openScenario` returns `{ selected, scenario }`.
- No client source modules or the bundled script changed in this task, so the bundle drift check is unaffected.

### Phase review fix

- The ordered document click chain lives in `main.ts`; feature modules export `handle*Click(target, event): boolean`-style handlers instead of registering their own document click listeners when their order matters.
- `FakeElement.matches` handles descendant selector chains, so new unit tests can query nested fixtures like `#pick-tray-sheet #pick-boost-bar details[open]`.
- Phase 10 still owns retiring the remaining Phase 9 source-reading tests, including `TestAppJSRegistersTheServiceWorker`, and removing the `clientSource` helpers.

## Files touched

- `eslint.config.js`
- `internal/web/client_source_internal_test.go`
- `internal/web/client_timing_unit_test.go`
- `internal/web/engagement_static_test.go`
- `internal/web/layout_test.go`
- `internal/web/static_test.go`
- `internal/web/theme_unit_test.go`
- `scripts/client-behavior.test.mjs`
- `scripts/phone-harness.ts`
- `web/client/core/fake-dom.ts`
- `web/client/core/test-globals.ts`
- `web/client/core/time.ts`
- `web/client/core/toast.test.ts`
- `web/client/core/toast.ts`
- `web/client/features/bankroll.test.ts`
- `web/client/features/bankroll.ts`
- `web/client/features/boost.test.ts`
- `web/client/features/boost.ts`
- `web/client/features/clipboard.test.ts`
- `web/client/features/clipboard.ts`
- `web/client/features/forms.test.ts`
- `web/client/features/forms.ts`
- `web/client/features/html2canvas.test.ts`
- `web/client/features/html2canvas.ts`
- `web/client/features/images.test.ts`
- `web/client/features/images.ts`
- `web/client/features/push.test.ts`
- `web/client/features/push.ts`
- `web/client/features/sandbox-phone.test.ts`
- `web/client/features/sandbox-phone.ts`
- `web/client/features/service-worker.test.ts`
- `web/client/features/service-worker.ts`
- `web/client/features/share.test.ts`
- `web/client/features/share.ts`
- `web/client/features/sheets.ts`
- `web/client/features/slip-create.test.ts`
- `web/client/features/slip-create.ts`
- `web/client/features/telemetry/client-timing.test.ts`
- `web/client/features/telemetry/client-timing.ts`
- `web/client/features/telemetry/engagement.test.ts`
- `web/client/features/telemetry/engagement.ts`
- `web/client/features/theme.test.ts`
- `web/client/features/theme.ts`
- `web/client/features/time.test.ts`
- `web/client/features/time.ts`
- `web/client/legacy.ts`
- `web/client/main.ts`
- `web/static/app.js`

## Run log

- Mode: 
- Checkpoints: task-20, task-21, task-22, phase-9-review-2
- Verify: verify passed: gv-fix reused, tooling-deps reused, tooling-typecheck reused, tooling-test reused, generate 900ms, mod 0s, lint 5s, test reused, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 2
