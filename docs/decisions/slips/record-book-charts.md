---
id: adr-record-book-charts
title: Record Book season charts and visual breakdowns
type: decision
summary: Add server-rendered SVG season charts to the Record Book—a cumulative Units P/L curve, a Process vs. Outcome 2x2 scatter, and a Skill vs. Chalk member scatter—with touch-friendly inspection across phones and desktop.
area: slips
touched:
    - internal/record
    - internal/web
    - web/static
    - web/tailwind
    - web/templates
related:
    - record-book
closed: "2026-12-22"
builds_on:
    - adr-slip-modes-versus
---

# Record Book season charts and visual breakdowns

## Context

Today, the Record Book tells the story of a group's NFL season entirely through text cards and numeric tables—group
totals, member leaderboards, Process vs. Outcome rollups, and graded slip lists—with zero visual charts.

```mermaid
flowchart LR
  Data["Season Record Book service<br/>(Co-Op, Versus, Pick-Em)"] --> Tables["Text stat cards & tables only"]
  Tables --> Reader["Phone reader scans raw rows<br/>hard to spot arcs, variance, or chalk bias"]
```

On a phone screen, raw tables hide the shape of a season. A member cannot see in one glance whether the club rode one
hot stretch or bled slowly every Sunday, whether losing weeks were bad builds or tough variance, or which friends beat
sportsbook odds versus padding their Hit % with heavy favorites. Meanwhile, the app's live hit-chance curve and Research
last-5 bars already show that server-rendered inline SVG stays crisp, fast, and theme-aware at phone width.

## Goals and non-goals

**Why now:** Record Book aggregation already runs through a unified season service with cached pre-kickoff replay grades
across Co-Op, Versus, and Pick-Em, and the live chart established a proven server-rendered SVG and touch-inspection
pattern.

**Goals:**

- Add a **Season Units P/L rollercoaster** chart to the Co-Op Record Book plotting cumulative active-leg Units P/L
  chronologically across settled slips, with a zero baseline and points colored by Process vs. Outcome (`Clean Hit`,
  `Tough Beat`, `Total Bailout`, `Book Donation`).
- Add a **Process vs. Outcome 2×2 scatter** in the transparency section plotting settled slips by pre-kickoff Parlay
  grade (`A`–`B` vs. `C`–`F`) against settled result (`Won` vs. `Lost`) so build quality versus variance reads visually
  at a glance.
- Add a **Skill vs. Chalk member scatter** beside the Co-Op leaderboard plotting each qualified member's average implied
  leg chance (longshot hunters left, heavy chalk right) against actual Hit %, anchored by a diagonal break-even line so
  friends beating the odds stand out clearly.
- Add matching compact season trend visuals to the **Versus** tab (group-vs-House / cumulative Versus Units P/L) and
  **Pick-Em** tab (weekly group accuracy trend), plus a personal cumulative performance curve on member detail pages.
- Support tap/focus on phones and hover on desktop to inspect any plotted point (slip label, week, grade, and result, or
  member name and stats, with a direct link into that slip or member), and hide charts cleanly when a season has fewer
  than two settled data points.
- Keep every chart pure-Go server-rendered inline SVG styled with existing semantic theme tokens, with zero third-party
  JS charting libraries and zero extra paid API calls.

**Non-goals:**

- Adding a third-party JavaScript charting library.
- Changing any Record Book math, qualification thresholds, member tags, Process vs. Outcome definitions, or pre-kickoff
  replay grading rules.
- Adding interactive chart filters, custom date-range zoom controls, or data export downloads.
- Replacing the existing member leaderboard table or graded slip list (charts summarize them visually above or beside
  the existing sections).

## Decision

Build pure-Go server-rendered inline SVG charts directly from existing Record Book season and member reports, paired
with a small vanilla-JS touch-and-hover inspection layer matching the live hit-chance chart pattern.

### Before

```mermaid
flowchart TD
  Svc["Record Book service<br/>(Co-Op · Versus · Pick-Em)"] --> Templates["Record Book & Member pages"]
  Templates --> TextOnly["Stat strips · Tables · Graded slip lists<br/>(no season visuals)"]
```

### After

```mermaid
flowchart TD
  Svc["Record Book service<br/>(Co-Op · Versus · Pick-Em)"]
  Charts["Pure-Go SVG chart builders (NEW)<br/>Units curve · Process 2x2 · Skill vs Chalk"]
  Templates["Record Book & Member pages"]
  Inspect["Touch & hover point popover (NEW)<br/>tap to inspect or open slip/member"]
  Svc --> Charts
  Svc --> Templates
  Charts --> Templates
  Templates --> Inspect
```

**Why this beats the alternatives:**

- *Server-rendered inline SVG vs. a client-side JS charting library:* Pure-Go SVG adds zero bundle weight, renders on
  first paint and HTMX mode/season swaps without flicker, inherits every semantic theme token automatically, and lets Go
  unit tests verify exact geometry and edge cases.
- *Targeted charts tied to existing Record Book concepts vs. a generic analytics dashboard:* Plotting cumulative Units,
  Process vs. Outcome, and Skill vs. Chalk directly visualizes the questions friends already argue about while staying
  compact on 375 px phone screens.
- *Derived from existing Record Book reports vs. new SQLite rollup tables:* Computing chart points from the same service
  outputs guarantees charts never disagree with the tables right below them.
- **Complexity (`medium`):** Coordinates multiple pure-Go SVG chart geometry builders across Co-Op, Versus, Pick-Em, and
  member detail views with shared scaling, label-overlap handling, and touch-friendly inspection popovers.
- **Risk (`low`):** Purely read-only visual layer over existing Record Book service data with zero schema or mutation
  blast radius, and chart math, edge cases, and SVG template output are directly verified by Go unit and handler tests.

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
