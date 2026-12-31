# Go source-string test retirement map

Every Go test that once read `web/static/app.js` now reads the sorted non-test TypeScript sources through
`clientSource(t)`. This map records the phase that retires each source-reading assertion and the test that replaces it.
A phase must land the replacement in the same phase that removes the assertion.

The helper lives in `internal/web/client_source_test.go` (package `web_test`). Its internal
`client_source_internal_test.go` copy was retired in Phase 9 with `TestThemeCatalogMatchesTheBrowser`, the last caller
in package `web`; the external copy stays until Phase 10 removes it once the last caller is gone.

There are 51 source-reading test functions. Four also carry template or CSS assertions that stay as ordinary Go tests;
those are split or renamed in place rather than deleted outright.

## Phase 3: Sheets and modals

| Test | File | Replacement before deleting the source assertions |
| --- | --- | --- |
| `TestAppJSOpensAndClosesThePickDock` | `internal/web/static_test.go` | **Retired in Phase 3.** Replaced by the behavior test `"tray sheet opens from the dock request trigger and restores focus on close"` in `scripts/client-behavior.test.mjs`. Template hooks `pick-tray-sheet`, `pick-tray-body`, and `data-close-dock` are already pinned by `build_unified_test.go`, `pick_test.go`, and the pick templates. |
| `TestAppJSSharesModalSheetFocusLifecycle` | `internal/web/static_test.go` | **Retired in Phase 3.** Replaced by unit tests in `web/client/core/modal.test.ts` for the fallback-selector escaper, focus target selection, focus restore, and sheet cleanup, plus the behavior test `"tray sheet opens from the dock request trigger and restores focus on close"` in `scripts/client-behavior.test.mjs`. The source count of `.showModal()` is gone; that behavior test proves the sheet opens in the dialog. |
| `TestAppJSHandlesFailedTapsAndToastsInSheets` | `internal/web/static_test.go` | **Retired in Phase 3 (split).** Client assertions replaced by the behavior test `"a failed tap inside an open sheet puts the error toast inside that sheet"` in `scripts/client-behavior.test.mjs`, with Phase 9 toast unit tests still to land; `isUserTapOrWrite` is already covered by `web/client/core/request-kind.test.ts`. Template assertions (HTMX timeout config, no bug-report modal, `header-bankroll-link`, `record-lazy` error hooks) stayed in the renamed Go test `TestTemplatesPinErrorHandlingHooks`. |
| `TestRecordBookMatchesAppJSTagExplainIDs` | `internal/web/record_test.go` | **Retired in Phase 3 (split).** Rendered `/record` checks for `tag-explain-dialog` and its child IDs stayed in the renamed Go test `TestRecordBookRendersTagExplainDialogIDs`; the client assertions were replaced by the behavior test `"tag explain sheet opens with the chip details and restores focus on close"` in `scripts/client-behavior.test.mjs`. |

## Phase 4: Term explainers, strips, and play popovers

| Test | File | Replacement before deleting the source assertions |
| --- | --- | --- |
| `TestAppJSControlsTimelinePlayPopovers` | `internal/web/static_test.go` | **Retired in Phase 4.** Replaced by unit tests in `web/client/features/play-popovers.test.ts` for popover state, pointer/focus triggers, Escape, and viewport clamp math, plus the behavior test `"play-marker popovers open inside the viewport and close on Escape"` in `scripts/client-behavior.test.mjs`. Template `data-play-marker` rendering is already pinned in `slips_test.go`; the z-index CSS check stays in `TestStaticCSSStacksOpenPlayPopovers`. |
| `TestAppJSSyncsOverflowingStrips` | `internal/web/static_test.go` | **Retired in Phase 4.** Replaced by unit tests in `web/client/features/strips.test.ts` for strip measurement setting and removing `data-strip-scrollable` and for the load/swap/out-of-band/toggle registrations, plus the behavior test `"strip overflow fades after a real research window swap"` in `scripts/client-behavior.test.mjs`. Shared strip and disclosure CSS/template checks already live in `TestTemplatesUseSharedStripsAndDisclosureChevrons` and `TestStaticCSSStagesSheetMotionAndStrips`. |
| `TestAppJSClampsTermTipsInsideTheViewport` | `internal/web/static_test.go` | **Retired in Phase 4.** Replaced by unit tests in `web/client/features/terms.test.ts` for term-tip clamp math and by the behavior test `"term tips clamp inside the viewport"` in `scripts/client-behavior.test.mjs`; popover show/hide and placement reset are asserted by `"term tips drill in, go back, dismiss, and close on an outside tap"`. The strip-before-clamp order is covered by the registration order in `main.ts`. |
| `TestAppJSDrillsInAndDismissesTermTips` | `internal/web/static_test.go` | **Retired in Phase 4.** Replaced by unit tests in `web/client/features/terms.test.ts` for the registry guard, drill stack, and visited-cycle guard, plus the behavior tests `"term tips drill in, go back, dismiss, and close on an outside tap"` and `"standalone term tip uses its context and extra link and closes before a swap"` in `scripts/client-behavior.test.mjs` for lazy registry load, Back focus restore, outside dismissal, floating-card cleanup, and `htmx:beforeSwap` close-out. |
| `TestAppJSStandaloneTermTipUsesContextAndExtraLink` | `internal/web/static_test.go` | **Retired in Phase 4.** Replaced by unit tests in `web/client/features/terms.test.ts` for the registry guard, context lookup fallback, extra-link state, and href rewrite, plus the behavior test `"standalone term tip uses its context and extra link and closes before a swap"` in `scripts/client-behavior.test.mjs`. |
| `TestAppJSGuardsStandaloneTermTipsInsideActingControls` | `internal/web/static_test.go` | **Retired in Phase 4 (split).** Replaced by the behavior test `"a term drill link inside an acting control leaves the tap to the control"` in `scripts/client-behavior.test.mjs`; the `[data-chance-explain]` CSS check stayed in the renamed Go test `TestStaticCSSStylesChanceExplainLinks`. |

## Phase 5: Live updates

| Test | File | Replacement before deleting the source assertions |
| --- | --- | --- |
| `TestAppJSPausesAndResumesLiveEventSource` | `internal/web/static_test.go` | **Retired in Phase 5.** Replaced by unit tests in `web/client/features/live-stream.test.ts` for the idle-timer decision, reconnect label, and frame guard, plus the behavior test `"live status renders, survives a panel swap, and pauses and resumes with the stream"` in `scripts/client-behavior.test.mjs` for pause on `pagehide` and resume over a reconnected stream. |
| `TestAppJSHonorsTheLiveStateFrame` | `internal/web/static_test.go` | **Retired in Phase 5.** Replaced by unit tests in `web/client/features/live-stream.test.ts` for the SSE frame guard, server-live fallback, status labels, and kickoff delay, plus the behavior test `"live status renders, survives a panel swap, and pauses and resumes with the stream"` in `scripts/client-behavior.test.mjs` and `"alive filter applies, toggles off, and persists across a live panel swap"`. |
| `TestAppJSReappliesLiveStatusAfterSwaps` | `internal/web/static_test.go` | **Retired in Phase 5.** Replaced by the behavior test `"live status renders, survives a panel swap, and pauses and resumes with the stream"` in `scripts/client-behavior.test.mjs`, which swaps `#live-panel` and asserts the new status gets its live state back. |
| `TestAppJSSwapsSlipShellWhenLiveModeFlips` | `internal/web/static_test.go` | **Retired in Phase 5.** Replaced by the behavior test `"a live mode flip swaps the slip shell in place without reloading"` in `scripts/client-behavior.test.mjs`. `data-live-mode` rendering is already pinned in `share_test.go` and `slips_test.go`; `data-next-kickoff` is pinned with the live state markup. |
| `TestAppJSWakesTheStreamAtKickoff` | `internal/web/static_test.go` | **Retired in Phase 5.** Replaced by `web/client/features/live-stream.test.ts` unit tests for the kickoff wake window and delay calculation, with init scheduling still covered by the live stream behavior tests in `scripts/client-behavior.test.mjs`. |
| `TestAppJSFlashesChangedLiveValues` | `internal/web/static_test.go` | **Retired in Phase 5.** Replaced by `web/client/features/live-flash.test.ts` unit tests for live-value snapshot, remember, and take, plus the behavior test `"changed live values flash after a real slip panel swap"` in `scripts/client-behavior.test.mjs`. CSS keyframes stay pinned in `TestStaticCSSFlashesChangedLiveValues`. |
| `TestAppJSPreservesLivePanelStateAcrossSwaps` | `internal/web/static_test.go` | **Retired in Phase 5.** Replaced by unit tests in `web/client/features/live-panel.test.ts` for filter state, open-detail overrides, and snapshot/restore, plus the behavior test `"alive filter applies, toggles off, and persists across a live panel swap"` in `scripts/client-behavior.test.mjs`. |

## Phase 6: Pick state, dock, and stake preview

| Test | File | Replacement before deleting the source assertions |
| --- | --- | --- |
| `TestAppJSKeepsThePickSlateScroll` | `internal/web/static_test.go` | **Retired in Phase 6.** Replaced by unit tests in `web/client/features/scroll-state.test.ts` for scroll snapshot and restore across swapped roots and matching detail open-state restore, plus the behavior test `"scroll and open-state survive pick swaps"` in `scripts/client-behavior.test.mjs`. `data-keep-scroll` is already pinned in `pick_test.go`. |
| `TestAppJSPreviewStakeSyncsTheDockAndSheet` | `internal/web/static_test.go` | **Retired in Phase 6.** Replaced by unit tests in `web/client/features/stake-preview.test.ts` for the shared dollar formatter, stake apply, chip state, and tray restore, plus the behavior test `"stake chips sync the dock and tray payout"` in `scripts/client-behavior.test.mjs`. Template payout hooks are already pinned in `pick_test.go`. |
| `TestAppJSReservesThePickDockHeight` | `internal/web/static_test.go` | **Retired in Phase 6.** Replaced by unit tests in `web/client/features/dock.test.ts` for dock reserve measurement and `ResizeObserver` wiring, with the dock pulse covered by `"adding a pick pulses the dock"` in `scripts/client-behavior.test.mjs`. Dock/tab-bar CSS is already pinned in `layout_test.go`. |
| `TestAppJSOptimisticLegSelection` | `internal/web/static_test.go` | **Retired in Phase 6.** Replaced by unit tests in `web/client/features/optimistic-picks.test.ts` for optimistic pick state, form action and signature matching, sibling-cell lookup, and revert, plus the behavior test `"optimistic pick applies immediately and reverts on rejection"` in `scripts/client-behavior.test.mjs`. |
| `TestAppJSPulsesConfirmationsAndMarksPendingTaps` | `internal/web/static_test.go` | **Retired in Phase 6.** Replaced by unit tests in `web/client/features/feedback.test.ts` and `web/client/features/dock.test.ts` for confirmation pulses, dock pulse sync, pending-tap targeting, and the user-tap/write gate, plus the behavior test `"adding a pick pulses the dock"` in `scripts/client-behavior.test.mjs`. Template pulse targets stay pinned in `TestTemplatesMarkConfirmPulseTargets`; CSS stays in `TestStaticCSSPulsesMutationConfirmations`. |

## Phase 7: Search, Record Book, and the trail

| Test | File | Replacement before deleting the source assertions |
| --- | --- | --- |
| `TestAppJSWiresUniversalSearchDialog` | `internal/web/static_test.go` | **Retired in Phase 7.** Replaced by unit tests in `web/client/features/search.test.ts` for the boost URL rewrite, editable-shortcut guard, and open-dialog guard, plus the behavior tests `"search keyboard navigation moves the active option and focuses it"` and `"adding a leg from search closes the dialog and refreshes the dock"` in `scripts/client-behavior.test.mjs`. Search dialog IDs are already pinned in `layout_test.go`. |
| `TestAppJSRetriesFailedLoadOnceDisclosures` | `internal/web/static_test.go` | **Retired in Phase 7 (split).** Client assertions replaced by the behavior test `"a failed data-load-once disclosure retries, then stops requesting"` in `scripts/client-behavior.test.mjs`. Template assertions stayed in the renamed Go test `TestTemplatesPinLazyDisclosures`. |
| `TestAppJSReadsNavigationTrailMarkup` | `internal/web/navigation_test.go` | **Retired in Phase 7.** Replaced by unit tests in `web/client/features/trail.test.ts` for the trail guard reading `data-app-header`, `data-back`, and `data-trail-skip` and for handling `htmx:pushedIntoHistory` and `pagehide`; `TestLayoutMarksTheAppHeaderForTheTrail` stays as the template test and `data-trail-skip` stays pinned in `slips_test.go`. |

## Phase 8: Charts

| Test | File | Replacement before deleting the source assertions |
| --- | --- | --- |
| `TestAppJSControlsSlipChartScrubbing` | `internal/web/static_test.go` | **Retired in Phase 8.** Replaced by unit tests in `web/client/features/charts/slip.test.ts` for chart overlay state, nearest scrub point, and scrub readout formatting, plus the behavior tests `"slip chart scrub readout tracks the pointer and clears on release"` and `"slip chart leg overlay survives a slip panel swap"` in `scripts/client-behavior.test.mjs`. The slip-chart CSS pulse check stays in `TestStaticCSSPulsesLiveChartDot` and the chart markup checks in `live_test.go`. |
| `TestAppJSAndCSSSupportRecordChartInspection` | `internal/web/static_test.go` | **Retired in Phase 8 (split).** Replaced by unit tests in `web/client/features/charts/record.test.ts` for Record Book point popover state, positioning, safe links, and close-on-Escape/focus change, plus the behavior test `"Record Book chart points inspect and close on focus change and Escape"` in `scripts/client-behavior.test.mjs`. The CSS assertions stayed in the renamed Go test `TestStaticCSSSupportsRecordChartInspection`. |

## Phase 9: Remaining features and telemetry

| Test | File | Replacement before deleting the source assertions |
| --- | --- | --- |
| `TestAppJSLoadsShareCaptureFromBodyAndDropsBugModal` | `internal/web/static_test.go` | **Retired in Phase 9 (split).** Replaced by unit tests in `web/client/features/html2canvas.test.ts` and `web/client/features/share.test.ts`, the behavior test `"share sheet copies the link and reports feedback"` in `scripts/client-behavior.test.mjs`, and the renamed template test `TestLayoutShipsBodyHTML2CanvasSource`; bug-modal absence stays pinned in `TestTemplatesPinErrorHandlingHooks`. |
| `TestAppJSRegistersTheServiceWorker` | `internal/web/static_test.go` | Unit test for service-worker registration: skipped without `navigator.serviceWorker`, registers `/sw.js` when present. |
| `TestAppJSSharesSlipCardAndLink` | `internal/web/static_test.go` | **Retired in Phase 9.** Replaced by unit tests in `web/client/features/share.test.ts` for feedback resolution, URL/target/filename/title lookup, clipboard/download helpers, native share guard, and closed-detail cloning, plus the behavior test `"share sheet copies the link and reports feedback"` in `scripts/client-behavior.test.mjs`. The details CSS rule stays pinned in `TestStaticCSSHidesClosedDetails`. |
| `TestAppJSFormatsTimesOnSwappedRoot` | `internal/web/static_test.go` | Unit tests in `web/client/features/time.test.ts` and the existing behavior test `time formatting on load and after a shell swap` in `scripts/client-behavior.test.mjs` (landed in Task 5). `swappedRoot` unit tests already live in `web/client/core/dom.test.ts`. |
| `TestAppJSToastsSupportSuccessAndErrorTones` | `internal/web/static_test.go` | Unit tests in `web/client/core/toast.test.ts` for tone, role, and classes, plus unit tests for the success call sites; the behavior tests for failed-tap and success toasts assert the rendered toast. |
| `TestAppJSPairsHTMXTapsWithTheirSwap` | `internal/web/static_test.go` | **Retired in Phase 9.** Replaced by unit tests in `web/client/features/telemetry/client-timing.test.ts` for tap pairing, settled-element liveness, and the two-frame paint wait, plus the behavior tests `"engagement and client timing beacons carry only allowlisted fields and canonical routes"` and `"captureNetwork records the bundle's client-timing beacon for a real navigation tap"` in `scripts/client-behavior.test.mjs`. |
| `TestAppJSReportsFullPageNavigationPhases` | `internal/web/static_test.go` | **Retired in Phase 9.** Replaced by unit tests for navigation phase timing (FCP/DCL/load fallback, tap age, same-path ignore) in `web/client/features/telemetry/client-timing.test.ts` and the behavior navigation beacon test in `scripts/client-behavior.test.mjs`. |
| `TestAppJSOnlySamplesUserInitiatedRequests` | `internal/web/static_test.go` | **Retired in Phase 9.** Replaced by `web/client/core/request-kind.test.ts` plus client-timing unit tests that consume `isUserGetRequest` and refuse background or write requests before claiming a tap. |
| `TestAppJSKeepsClientTimingLabelsCanonical` | `internal/web/static_test.go` | **Retired in Phase 9.** Replaced by unit tests asserting every route pattern and canonical label in `web/client/features/telemetry/client-timing.test.ts`, plus the behavior beacon tests asserting canonical route labels only. |
| `TestAppJSSendsOneBoundedClientTimingBeacon` | `internal/web/static_test.go` | **Retired in Phase 9.** Replaced by scoped ESLint rules forbidding `fetch` and `setInterval` in `web/client/features/telemetry/*.ts`, unit tests for the endpoint and payload cap in `client-timing.test.ts`, and the behavior beacon payload assertion. |
| `TestAppJSDropsStaleClientTimings` | `internal/web/static_test.go` | **Retired in Phase 9.** Replaced by unit tests for stale tap and navigation timing guards in `web/client/features/telemetry/client-timing.test.ts`. |
| `TestAppJSKeepsClientTimingsFreeOfUserData` | `internal/web/static_test.go` | **Retired in Phase 9.** Replaced by scoped ESLint rules on `web/client/features/telemetry/*.ts` forbidding `navigator.userAgent`, `document.cookie`, `localStorage`, `location.search`, `textContent`, and user identifiers, plus the behavior beacon test asserting only allowlisted fields. |
| `TestAppJSTracksActiveEngagementTime` | `internal/web/engagement_static_test.go` | **Retired in Phase 9.** Replaced by unit tests for active-time tracking, idle timeout, visibility/pagehide flush, activity listeners, and payload fields in `web/client/features/telemetry/engagement.test.ts`, plus the behavior test `"engagement and client timing beacons carry only allowlisted fields and canonical routes"`. |
| `TestAppJSCapsEngagementPayloadAndTaps` | `internal/web/engagement_static_test.go` | **Retired in Phase 9.** Replaced by unit tests for payload cap, distinct-tap cap, tap-count cap, and `data-track` collection in `web/client/features/telemetry/engagement.test.ts`, plus the behavior beacon assertions. |
| `TestAppJSKeepsEngagementFreeOfUserData` | `internal/web/engagement_static_test.go` | **Retired in Phase 9.** Replaced by scoped ESLint rules on `web/client/features/telemetry/*.ts` plus the behavior beacon test asserting only allowlisted fields. |
| `TestAppJSCountsSelectsOnChangeOnly` | `internal/web/engagement_static_test.go` | **Retired in Phase 9.** Replaced by the unit test `"engagement counts selects on change only and other controls on click only"` in `web/client/features/telemetry/engagement.test.ts`. |
| `TestAppJSFlushesEngagementBeforeSignOut` | `internal/web/engagement_static_test.go` | **Retired in Phase 9.** Replaced by the behavior test `"signing out flushes the engagement beacon before the plain form posts"` in `scripts/client-behavior.test.mjs`. |
| `TestClientTimingRouteAllowlistMatchesTheBrowser` | `internal/web/client_timing_unit_test.go` | **Retired in Phase 9.** Replaced by `TestClientTimingRouteAllowlistMatchesTheCanonicalLabels` in the same file plus the behavior test `"every browser client timing route label is accepted by the beacon handler"` in `scripts/client-behavior.test.mjs`. |
| `TestThemeCatalogMatchesTheBrowser` | `internal/web/theme_unit_test.go` | **Retired in Phase 9.** Replaced by unit tests in `web/client/features/theme.test.ts` for the TypeScript catalogs, `TestAllowedThemesHoldThePermanentAndHolidayCatalogs` over the Go allowlist, and the behavior test `"theme picker updates data-theme, theme color, and the cookie"` in `scripts/client-behavior.test.mjs`. |
| `TestSlipPlayModeJSDrivesTilesWithAriaPressed` | `internal/web/slip_modes_test.go` | Behavior test that clicking a play-mode tile updates the hidden input, `aria-pressed`, and Versus panel without toggling Tailwind classes. |
| `TestBoostWagerPrefillWiredInAppJS` | `internal/web/pick_boost_test.go` | Unit tests for the boost prefill storage key, data attributes, non-GET guard, and wager URL rewrite; existing template tests already pin `data-boost-book` and `data-draft-commit-form`. |
| `TestLayoutMatchesAppJSBodyHTML2CanvasSource` | `internal/web/layout_test.go` | **Split; retired in Phase 9.** The rendered layout check for `data-html2canvas-src` stayed in the renamed Go test `TestLayoutShipsBodyHTML2CanvasSource`; the html2canvas loader unit tests replace the script assertions. |
| `TestLayoutMatchesAppJSSandboxDrawerIDs` | `internal/web/layout_test.go` | Existing `TestLayoutSandboxDrawerTriggerAndDialog` already pins the rendered sandbox drawer IDs; add a behavior test opening and closing the sandbox drawer sheet and unit tests for the sandbox phone toggles when `features/sandbox-phone.ts` lands. |

## Phase 10: Finish the swap

- `TestMinimumTextSizeFloor` in `internal/web/static_test.go` stays, but its `clientSource(t)` call is replaced by a
  direct scan of `web/client/**/*.ts` (plus templates and Go source as today).
- Remove both copies of `clientSource` after the last caller above is gone, and fail the phase if any Go test still
  reads `web/client` or `web/static/app.js` for script text.
- `web/embed_test.go` only checks that the embedded `static/app.js` is non-empty; it stays as a static asset test.

## Tests that stay untouched

These tests read templates, CSS, static assets, or the rendered HTML rather than client script source:

- `internal/web/static_test.go`: asset URL, static handler/cache/path checks, CSS-only tests, install icons, shared
  strip/disclosure template checks, font size/hosting checks, template Google Fonts check, CSS pulse/flash checks.
- `internal/web/layout_test.go`: layout, tabs, header search, push banner, sandbox drawer rendering, theme SSR.
- `internal/web/static_test.go` helpers `clientTimingSection` and `engagement_static_test.go` helper `engagementSection`
  are deleted with their last caller in Phases 3 to 9.
