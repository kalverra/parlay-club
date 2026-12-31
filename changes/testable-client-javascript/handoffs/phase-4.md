# Phase 4: Phase 4: Move term explainers, strips, and play popovers

## Done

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

## Deviations

### Task 9

- Updated three Phase 4 Go source assertions for the new module layout so they stay green until Task 10 deletes them: `TestAppJSSyncsOverflowingStrips` now checks the lifecycle bus registrations, `TestAppJSDrillsInAndDismissesTermTips` checks the registry guard instead of the old raw JSON cast, and `TestAppJSStandaloneTermTipUsesContextAndExtraLink` slices through the legacy file marker and checks the bus `beforeSwap` hook.
- Extracted pure `clampTermTipPosition`, `playPopoverShift`, `stripIsScrollable`, `pushTermTipState`/`popTermTipState`, and `isTermRegistry` helpers so the clamp math, registry guard, and stack behavior can run directly under `node --test` without a DOM.
- Split the old combined strip/term toggle listener into two capture listeners; `main.ts` registers `initStrips` before `initTerms` so strip measurement still runs before term-tip positioning, matching the old handler order.

### Task 10

- The play-marker behavior test opens the containing live slip `<details>` first because the early-loss live cards render collapsed and the first marker has no laid-out box until opened.
- The strip swap behavior test uses the `research-wide-markets` scenario and its real L10 toggle swapping `#research-player`; the pick-card swap at 360px hides its Signals strip (`hidden lg:block`) and the visible Markets strip fits, while the research Markets strip really overflows after the swap.
- The standalone extra-link assertion expects `/docs/market-eval?from=%2Fslips%2F1` because `renderTermTipState` rewrites docs hrefs with the current screen as the return path; this matches the existing behavior.
- The acting-control test became the CSS-only `TestStaticCSSStylesChanceExplainLinks` as the source-test map directs for a split rather than a plain deletion.

## Open issues

### Task 9

- Task 10 still owns the Phase 4 behavior tests for term drill/back/dismiss and viewport clamping, strip fade after a swap, and play-marker popover behavior, plus deleting the six Phase 4 Go source tests and marking their rows retired in `changes/testable-client-javascript/source-test-map.md`.
- `features/terms.ts` still keeps module-level stack/anchor WeakMaps and the cached registry promise, and `features/play-popovers.ts` keeps module-level active-popover state; both are initialized through `main.ts` and should stay there as later phases move legacy.
- Lazy registry fetch behavior, Back focus restore, and floating-card DOM cleanup are not yet directly unit-tested beyond the pure stack/guard/href helpers; Task 10's drill/back/dismiss behavior test can cover the browser paths.

### Phase review fix

- Phase 9 still owns the toast unit tests that complete the failed-tap replacement.

## Next-phase notes

### Task 9

- Keep `initStrips(ctx)` before `initTerms(ctx)` in `main.ts` so the disclosure toggle listener measures strips before term-tip positioning.
- For behavior tests, term tips open from a real `[data-term-tip]` summary or `[data-term-drill]` link, play popovers from `[data-play-marker]`, and strip fade from overflowed `.ui-strip` content after a real swap.
- Keep the CSS assertions from `TestAppJSGuardsStandaloneTermTipsInsideActingControls` and `TestStaticCSSStacksOpenPlayPopovers` when deleting the Phase 4 client source tests.

### Task 10

- `openScenario(cdp, id)` selects the state before each test; navigations added after it (for example `grading-guide` then `/docs`) keep the selected sandbox cookies.
- `client.text("/docs/terms.json")` reads registry expectations through the current cookie jar, useful for tying behavior assertions to the served term registry.
- Real swaps work well with `waitForSwap` and a predicate on the newly swapped DOM; computed strip mask checks should read `style.maskImage || style.webkitMaskImage`.
- Keep future CSS-only split tests as named Go CSS tests like `TestStaticCSSStylesChanceExplainLinks` when deleting source-reading assertions.

### Phase review fix

- Feature `init` calls that register HTMX swap handlers should stay below `initLegacy()` until `legacy.ts` is removed,
  so legacy's first-load and `afterSwap` work still runs ahead of them.
- Later behavior tests that replace source-string assertions should name the scenario they actually swap.

## Files touched

- `internal/web/static_test.go`
- `scripts/client-behavior.test.mjs`
- `web/client/features/play-popovers.test.ts`
- `web/client/features/play-popovers.ts`
- `web/client/features/strips.test.ts`
- `web/client/features/strips.ts`
- `web/client/features/terms.test.ts`
- `web/client/features/terms.ts`
- `web/client/legacy.ts`
- `web/client/main.ts`
- `web/static/app.js`

## Run log

- Mode: 
- Checkpoints: task-9, task-10, phase-4-review-2
- Verify: verify passed: gv-fix 100ms, generate reused, mod reused, lint reused, test 8.2s, betterleaks 0s; skipped: tooling-deps (no matching files), tooling-typecheck (no matching files), tooling-test (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
