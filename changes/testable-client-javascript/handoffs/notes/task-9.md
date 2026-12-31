# Task 9: Move term explainers, strips, and play popovers into feature modules

## Done

- Moved inline and standalone term explainers into `web/client/features/terms.ts`: typed term registry guard, registry fetch validation, context lookup, href `from` rewrite, drill stack and visited-cycle guard, Back/Dismiss focus handling, viewport clamp helper, toggle/click/scroll/resize/Escape listeners, and the `htmx:beforeSwap` floating-card cleanup.
- Moved strip overflow measurement and active-chip reveal into `web/client/features/strips.ts`, registering load, swap, out-of-band, settle, disclosure-toggle, and resize handlers through `initStrips(ctx)`.
- Moved play-marker popover state and delegated hover, focus, click, outside-pointer, Escape, swap, and resize handlers into `web/client/features/play-popovers.ts`, with a pure `playPopoverShift` clamp helper.
- Added `web/client/features/terms.test.ts`, `strips.test.ts`, and `play-popovers.test.ts` covering the registry guard, context lookup, term href rewrite, drill-stack cycle guard, visited-link guard, viewport clamp math and flip/bottom clamp, strip measurement and hook registration, popover clamp math, state transitions, triggers, Escape, and swap/resize cleanup.
- Updated `web/client/main.ts` to initialize strips before terms before play popovers and legacy, rebuilt `web/static/app.js`, and verified typecheck, lint, format, 58 client unit tests, the 7-test behavior suite, and `mise run phone-audit` (162 checks).

## Deviations

- Updated three Phase 4 Go source assertions for the new module layout so they stay green until Task 10 deletes them: `TestAppJSSyncsOverflowingStrips` now checks the lifecycle bus registrations, `TestAppJSDrillsInAndDismissesTermTips` checks the registry guard instead of the old raw JSON cast, and `TestAppJSStandaloneTermTipUsesContextAndExtraLink` slices through the legacy file marker and checks the bus `beforeSwap` hook.
- Extracted pure `clampTermTipPosition`, `playPopoverShift`, `stripIsScrollable`, `pushTermTipState`/`popTermTipState`, and `isTermRegistry` helpers so the clamp math, registry guard, and stack behavior can run directly under `node --test` without a DOM.
- Split the old combined strip/term toggle listener into two capture listeners; `main.ts` registers `initStrips` before `initTerms` so strip measurement still runs before term-tip positioning, matching the old handler order.

## Open issues

- Task 10 still owns the Phase 4 behavior tests for term drill/back/dismiss and viewport clamping, strip fade after a swap, and play-marker popover behavior, plus deleting the six Phase 4 Go source tests and marking their rows retired in `changes/testable-client-javascript/source-test-map.md`.
- `features/terms.ts` still keeps module-level stack/anchor WeakMaps and the cached registry promise, and `features/play-popovers.ts` keeps module-level active-popover state; both are initialized through `main.ts` and should stay there as later phases move legacy.
- Lazy registry fetch behavior, Back focus restore, and floating-card DOM cleanup are not yet directly unit-tested beyond the pure stack/guard/href helpers; Task 10's drill/back/dismiss behavior test can cover the browser paths.

## Next-phase notes

- Keep `initStrips(ctx)` before `initTerms(ctx)` in `main.ts` so the disclosure toggle listener measures strips before term-tip positioning.
- For behavior tests, term tips open from a real `[data-term-tip]` summary or `[data-term-drill]` link, play popovers from `[data-play-marker]`, and strip fade from overflowed `.ui-strip` content after a real swap.
- Keep the CSS assertions from `TestAppJSGuardsStandaloneTermTipsInsideActingControls` and `TestStaticCSSStacksOpenPlayPopovers` when deleting the Phase 4 client source tests.

## Commit

refactor(client): extract term and popover modules

Term explainers, strip overflow cues, and play-marker popovers lived in the legacy script with no direct unit coverage. Moving them into typed feature modules with pure clamp and guard helpers keeps the script shrinking and pins their math under Node before the browser suite takes over.
