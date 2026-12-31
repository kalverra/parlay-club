# Task 10: Add Phase 4 behavior tests and retire the Go source tests

## Done

- Added browser behavior tests in `scripts/client-behavior.test.mjs` for play-marker open/Escape inside the viewport, term-tip drill in/back/close/outside dismiss, term-tip clamping at the viewport corner, strip fade after a real research-sheet swap, standalone term tip context/extra link/return path/before-swap cleanup, and a drill link inside an acting control leaving the tap to that control.
- Deleted the five Phase 4 source-reading Go tests (`TestAppJSControlsTimelinePlayPopovers`, `TestAppJSSyncsOverflowingStrips`, `TestAppJSClampsTermTipsInsideTheViewport`, `TestAppJSDrillsInAndDismissesTermTips`, and `TestAppJSStandaloneTermTipUsesContextAndExtraLink`) and replaced `TestAppJSGuardsStandaloneTermTipsInsideActingControls` with the CSS-only `TestStaticCSSStylesChanceExplainLinks`.
- Marked all six Phase 4 rows retired in `changes/testable-client-javascript/source-test-map.md`, naming the behavior and unit replacements.
- Verified the 13-test behavior suite, 58 client unit tests, client typecheck/lint/format/build, and `go test -short ./...`.

## Deviations

- The play-marker behavior test opens the containing live slip `<details>` first because the early-loss live cards render collapsed and the first marker has no laid-out box until opened.
- The strip swap behavior test uses the `research-wide-markets` scenario and its real L10 toggle swapping `#research-player`; the pick-card swap at 360px hides its Signals strip (`hidden lg:block`) and the visible Markets strip fits, while the research Markets strip really overflows after the swap.
- The standalone extra-link assertion expects `/docs/market-eval?from=%2Fslips%2F1` because `renderTermTipState` rewrites docs hrefs with the current screen as the return path; this matches the existing behavior.
- The acting-control test became the CSS-only `TestStaticCSSStylesChanceExplainLinks` as the source-test map directs for a split rather than a plain deletion.

## Open issues

None.

## Next-phase notes

- `openScenario(cdp, id)` selects the state before each test; navigations added after it (for example `grading-guide` then `/docs`) keep the selected sandbox cookies.
- `client.text("/docs/terms.json")` reads registry expectations through the current cookie jar, useful for tying behavior assertions to the served term registry.
- Real swaps work well with `waitForSwap` and a predicate on the newly swapped DOM; computed strip mask checks should read `style.maskImage || style.webkitMaskImage`.
- Keep future CSS-only split tests as named Go CSS tests like `TestStaticCSSStylesChanceExplainLinks` when deleting source-reading assertions.

## Commit

test(client): cover term, strip, and play behavior

Removing the script-text assertions left the explainers, strip overflow, and play popovers with only helper-level unit coverage. The browser tests now pin their open, drill, clamp, dismiss, and swap behavior against the shipped bundle before those Go checks are deleted.
