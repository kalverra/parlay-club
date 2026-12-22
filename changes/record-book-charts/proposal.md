---
slug: record-book-charts
status: implementing
created: "2026-12-22"
summary: Add server-rendered SVG season charts to the Record Book—a cumulative Units P/L curve, a Process vs. Outcome 2x2 scatter, and a Skill vs. Chalk member scatter—with touch-friendly inspection across phones and desktop.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-22T17:52:05Z"
depends_on:
    - slip-modes-versus
area: slips
complexity: medium
risk: low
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
