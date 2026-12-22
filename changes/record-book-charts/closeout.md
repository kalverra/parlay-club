# Close-out

## Overview

### Before

```mermaid
flowchart TD
  Svc["record.Service<br/>(Co-Op · Versus · Pick-Em)"] --> Web["internal/web/record.go"]
  Web --> Tpl["Record Book & Member pages<br/>(stat strips · tables · slip lists only)"]
```

### After

```mermaid
flowchart TD
  Svc["record.Service<br/>(exposes ParlayScore & UnitsPL on SlipEntry)"]
  Charts["internal/record/charts.go<br/>pure-Go SVG geometry & point metadata"]
  Web["internal/web/record.go<br/>RecordCurveChartView (ZeroLabel, AriaLabel)"]
  Tpl["record.html & record_member.html<br/>shared record-curve-svg partial"]
  Inspect["web/static/app.js<br/>delegated [data-record-chart] popover"]
  Svc --> Charts
  Svc --> Web
  Charts --> Web
  Web --> Tpl
  Tpl --> Inspect
```

## Consequences

- **Easier:** Spotting season arcs, build quality vs. variance, and chalk bias at a glance on 375 px phones across Co-Op, Versus, Pick-Em, and member detail pages.
- **Easier:** Keeping chart numbers guaranteed in sync with the tables below them because every point comes from existing `record.Service` reports with zero extra SQLite queries and zero paid API calls.
- **Easier:** Updating curve markup in one place through the shared `record-curve-svg` partial and keeping inspection working across HTMX swaps via one event-delegated `[data-record-chart]` handler.
- **Easier:** Testing exact SVG geometry, reference lines, and edge cases in Go unit tests without a browser harness.
- **Harder:** Scoping newest-first list ordering tests to their list containers because chronological chart SVGs render above them.
- **Harder:** Keeping SVG labels readable as clubs grow larger, which relies on deterministic offsets and hiding per-dot text on slip scatters.
- **Revisit:** Revisit clustering and label spacing if a season produces dozens of settled slips or 10+ qualified members in one view.
- **Revisit:** Revisit Y-axis scaling if rare extreme longshot hits routinely flatten earlier weeks on cumulative unit curves.

## Alternatives considered

- **Third-party JavaScript charting library:** Rejected to avoid bundle weight, theme token drift, flicker on HTMX mode/season swaps, and losing direct Go unit tests over SVG geometry.
- **Separate SQLite chart-rollup tables:** Rejected to avoid schema migrations and the risk of chart values drifting from the tables rendered directly below them.
- **Generic analytics dashboard with filters, zoom, or exports:** Rejected in favor of focused charts tied to existing Record Book questions that stay compact on phone screens.
- **Duplicated inline curve SVG blocks across templates:** Replaced in the final review fix with one `record-curve-svg` partial in `web/templates/partials.html` to remove duplicate markup and eliminate hardcoded `0u` baseline label drift.

## Implementation notes

- **Reference-line and accessibility labels live in the web layer:** `ZeroLabel` and `AriaLabel` sit on `RecordCurveChartView` instead of `internal/record/charts.go` so one curve builder handles `0u` (Units P/L), `0` (Club-vs-House score), and `50%` (Pick-Em accuracy).
- **Final review fixes:** Extracted `record-curve-svg` into `web/templates/partials.html`, replaced `slipChartTitle` with `formatWeekAndName`, reused `compareChartWeeksAsc` in `filterAndSortSlipEntries`, and removed an extra `dy="-7"` SVG offset on Skill vs. Chalk initials so labels match the bounds-checked baseline computed in Go.
- **Inspector placement in `web/static/app.js`:** The delegated `[data-record-chart]` inspector sits before the client-timing block rather than at EOF so `TestAppJSKeepsClientTimingsFreeOfUserData` stays isolated. Popovers build DOM nodes with `textContent` and allow only same-origin (`/...`) drill-down links, clamped within the chart card.
- **Independent low-sample suppression:** Each chart checks its own `2+` qualifying-point threshold, so missing replay grades hide the Process vs. Outcome matrix while leaving the Units P/L curve visible with neutral dots.

## Follow-ups

- Investigate the intermittent 404 in `TestResearchBetAndPreviewExactLineAltsAndMultiTDs` (`internal/web/research_test.go:3758`), which failed once during a verify gate run and passed on reruns (`-count=3`, `-race -count=20`). Unrelated to Record Book charts.
- Run a manual 375 px phone check in offline sandbox mode across light and dark themes to confirm SVG scaling, label placement, and clamped popover tapping with working drill-down links on a populated season.
