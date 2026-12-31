# Phase 8 fix: Scope chart state and share the fake DOM

## Done

- Replaced the module-level research bar globals in `web/client/features/charts/research.ts` with `ResearchChartState`, `createResearchChartState()`, and init-local state, exporting `openResearchBar`, `closeResearchBar`, and `cancelResearchBarLeave` for unit tests.
- Added a unit test that drives `openResearchBar` and `closeResearchBar` through explicit state and the detail strip.
- Passed the injected document through `applySlipChartOverlay` to its toggle-button query and threaded it from `restoreSlipChartOverlays` and `toggleSlipChartOverlay`, so the `doc` seam is honored end to end.
- Extracted `selectorMatches`, `FakeElement`, and `FakeDocument` into `web/client/core/fake-dom.ts` and rebuilt the three chart test files on the shared fixtures.
- Rebuilt `web/static/app.js` and verified client typecheck, lint, formatting, and 132 unit tests.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Chart modules keep their mutable state in a `create*State()` object created inside `init*`; new chart code should follow the same pattern rather than module singletons.
- New client unit tests should import the shared fake DOM from `web/client/core/fake-dom.ts` instead of defining local element fixtures.

## Commit

fix(client): scope chart state and share fake DOM

Module-level research bar state shared listeners across inits and the slip overlay ignored its injected document, so chart behavior stayed hard to isolate. The chart modules now own explicit state, honor the document seam, and share one test DOM fixture.
