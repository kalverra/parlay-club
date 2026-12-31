# Task 22: Add theme, share, and bankroll behavior tests

## Done

- Added behavior tests in `scripts/client-behavior.test.mjs` for cycling the profile theme picker (asserting `pc_theme`, `data-theme`, theme-color/color-scheme metas, and reload persistence), share-sheet link copying with clipboard and feedback assertions, and bankroll settings previews after a deposit swap (sizing presets/mode, horizon pacing, and near/over soft-limit states).
- Retired `TestThemeCatalogMatchesTheBrowser`, `TestAppJSSharesSlipCardAndLink`, and `TestAppJSLoadsShareCaptureFromBodyAndDropsBugModal`, and trimmed the script assertions from `TestLayoutMatchesAppJSBodyHTML2CanvasSource`, renamed `TestLayoutShipsBodyHTML2CanvasSource`.
- Replaced the Go regex catalog comparison with `TestAllowedThemesHoldThePermanentAndHolidayCatalogs`, kept the closed-details CSS rule pinned in `TestStaticCSSHidesClosedDetails`, removed the now-unused package-`web` copy of the `clientSource` helper, and updated `source-test-map.md`.
- Extended the phone harness's `grantClipboard` to bring the tab to front and made `openScenario` return the selected state and scenario.
- Verified 37 behavior tests, 215 client unit tests, client and script typecheck/lint/format checks, and `go test -short ./...`.

## Deviations

- The source-test map said the closed-details CSS rule was already pinned in `share_test.go`, `recap_test.go`, or `contrast_test.go`, but only the deleted share source test asserted it; added `TestStaticCSSHidesClosedDetails` to preserve that Go CSS check.
- Headless Chrome rejected clipboard access because the document was not focused, so `grantClipboard` now calls `Page.bringToFront` (added to `CDPMethodMap`) before granting permissions, and the share test calls it before clicking copy.
- `openScenario` now returns `{ selected, scenario }` so the theme test can reload the same profile path to verify the cookie persists through server rendering.

## Open issues

- Phase 10 still owns removing the remaining Phase 9 source-reading tests (`TestAppJSRegistersTheServiceWorker`, `TestAppJSFormatsTimesOnSwappedRoot`, `TestAppJSToastsSupportSuccessAndErrorTones`, `TestBoostWagerPrefillWiredInAppJS`, `TestSlipPlayModeJSDrivesTilesWithAriaPressed`, `TestLayoutMatchesAppJSSandboxDrawerIDs`) and pointing `TestMinimumTextSizeFloor` directly at `web/client`; slip play mode and sandbox drawer behavior tests named in the map are still absent.

## Next-phase notes

- `scripts/client-behavior.test.mjs` now has 37 tests; the bankroll test deposits $100 for Ada as the last test, so any later test depending on Ada's bankroll should account for that balance or reset it.
- `grantClipboard(cdp, origin)` brings the tab to front before granting clipboard permissions; `openScenario` returns `{ selected, scenario }`.
- No client source modules or the bundled script changed in this task, so the bundle drift check is unaffected.

## Commit

test(client): cover theme, share, and bankroll flows

Retire the last Go source-string tests for theme and share and prove those flows in a real browser. The new behavior tests pin theme cookie persistence, share copy feedback, and bankroll preview sync before Phase 10 removes the source-reading helper.
