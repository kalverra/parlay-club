---
id: adr-compact-open-slip-view
title: Compact picks-first open slip screen
type: decision
summary: Redesign the open slip into a picks-first ticket card by removing risk-vibe voting, folding the next-step banner into a slim action strip, and replacing the quadrant SVG with a horizontal hit-chance staircase.
area: slips
touched:
    - internal/db
    - internal/slips
    - internal/web
    - web/static
    - web/templates
related:
    - analyzer
    - routes
    - schema
    - slips
replaces:
    - adr-slip-risk-tolerance-vote
    - adr-slip-quadrant-visuals
closed: "2026-12-22"
---

# Compact picks-first open slip screen

## Context

The open slip screen is where group members spend most of their time before kickoff: reviewing what everyone picked,
adding or editing their own legs, checking the parlay's combined odds and **Construction linter** findings, and
finalizing the slip once all picks are in.

Today, ~70% of the first mobile viewport is stacked chrome above the picks:

- A tall **Next** banner card (`Ready to finalize`, `Pick N more`, or `Waiting on ...`) sits at the top.
- A **Slip risk vibe** voting bar sits below it even though groups rarely click it.
- The slip header shows secondary or premature controls (`Log wager` on an unfinalized slip, an `OPEN` status badge, and
  `+ New slip` mixed into the metadata line).
- A ~340px **Hit chance × Price tag** quadrant scatter plot sits between the header and the picks, repeating the
  **Hit chance** and **Price tag** pills already shown on every leg row.
- Each open leg row repeats **Hit chance** a third time in a mini progress bar alongside a payout bar and a `PENDING`
  badge that is always `PENDING` before kickoff.

On a phone, members have to scroll past four separate cards just to see the first pick on the slip.

```mermaid
flowchart TD
  Next["Next banner (~165px)"] --> Vibe["Slip risk vibe (~55px)"]
  Vibe --> Header["Slip header + premature actions"]
  Header --> Quad["Quadrant scatter SVG (~340px)"]
  Quad --> Picks["Member picks (below the fold on phone)"]
```

## Goals and non-goals

**Why now:** The open slip is the app's primary pre-game screen, and every metric members need (**Hit chance**,
**Price tag**, **Parlay grade**, **Sweat pacing**, **Construction linter** findings, and leg-count compounding math) is
already computed. Tightening the layout puts picks above the fold on phones while making compounding parlay risk easier
to read at a glance.

**Goals:**

- Combine the open slip header, next-step action strip, member picks, and compounding hit-chance breakdown into one
  cohesive picks-first ticket card so picks appear above the fold at phone width.
- Remove the unused per-slip risk-vibe voting UI and its voting path, keeping the highlights selector's local
  **Safe / Balanced / Longshot** toggle intact with **Balanced** as the default.
- Fold the tall **Next** banner into a slim inline action strip inside the ticket card (showing the next step, next
  kickoff deadline, primary button, and nudge buttons when waiting on members).
- Move secondary and non-picking controls (`+ New slip`, `Manage slip`) into a compact `⋯` overflow menu matching the
  locked slip view, hide `Log wager` while a slip is still open, and drop the redundant `OPEN` pill.
- Replace the **Hit chance × Price tag** quadrant SVG and numbered leg badges with a compact horizontal stacked bar
  staircase ("Tight Staircase") showing how each added leg cuts down **Hit chance**, paired with the **Fair reference**
  vs. book-implied comparison and the one-line takeaway, shared across open slips, pre-kickoff locked slips, and the
  pick tray.
- Clean up open leg rows by hiding `PENDING` badges and removing the duplicate per-leg **Hit chance** and payout-share
  progress bars while keeping selection, odds, **Hit chance** pill, **Price tag** pill, votes, research control, and
  edit/delete actions.

**Non-goals:**

- Changing how **Hit chance**, **Price tag**, **Parlay grade**, **Sweat pacing**, or **Construction linter** scores are
  calculated.
- Changing live-mode or settled/graded slip layouts, the pick dock gauge, or board cell meters.
- Running a destructive database migration to drop the legacy risk-vote table (existing rows stay inert and unused).
- Adding client-side charting libraries or new paid API calls.

## Decision

### Before

```mermaid
flowchart TD
  Next["Standalone Next hero card (REMOVE)"] --> Vibe["Slip risk vibe vote card (REMOVE)"]
  Vibe --> Header["Slip header<br/>OPEN · Log wager · + New slip"]
  Header --> Quad["Quadrant scatter SVG + numbered dots (REMOVE)"]
  Quad --> Picks["Separate member cards<br/>① badge · PENDING · Hit/Payout bars"]
```

### After

```mermaid
flowchart TD
  subgraph Ticket["Unified Picks-First Ticket Card (NEW)"]
    Header["Compact header<br/>Name · Scope · Share · ⋯ menu<br/>Odds · Hit % · Parlay grade · Pacing · Lints"]
    Header --> Action["Slim inline Next action strip<br/>Deadline + Finalize / Pick / Nudge CTA"]
    Action --> Picks["Member sections & clean leg rows<br/>No PENDING · No Hit/Payout bars · No ① badges"]
    Picks --> Staircase["Compact Horizontal Hit-Chance Staircase (NEW)<br/>Stacked proportional bars + Fair/Book + Takeaway"]
  end
  Tray["Pick tray"] --> Staircase
  Locked["Pre-kickoff locked slip"] --> Staircase
```

Redesign the open slip into a single picks-first ticket card, remove the risk-vibe vote, fold the next-step prompt into
a slim inline action strip, clean up open leg rows, and replace the quadrant scatter plot with a compact horizontal
**Hit chance** staircase shared by open slips, pre-kickoff locked slips, and the pick tray.

- *Versus collapsing the quadrant into an expandable drawer:* Keeping the scatter plot hidden behind a toggle still
  maintains custom SVG dot-collision geometry for a visual that duplicates per-leg pills; replacing it with a
  pure-HTML/CSS horizontal staircase gives immediate compounding insight in ~75px without extra taps.
- *Versus a sticky bottom action bar:* A sticky footer adds mobile Safari safe-area and keyboard-overlap edge cases and
  feels detached on desktop, whereas a slim inline action strip directly under the header keeps the primary button
  visible above the fold on both phones and desktops.
- *Versus vertical compounding bars:* Vertical columns crowd leg-count labels on narrow phones and crush tiny
  percentages on 5–6 leg slips; left-aligned horizontal stacked bars give every leg count a clean label, readable tip
  percentage, and unmistakable visual cliff.
- **Complexity (`medium`):** Coordinates template restructuring across open slips, pre-kickoff locked slips, and the
  pick tray, removes the risk-vote flow and SVG quadrant geometry, and preserves HTMX swaps, live-mode handoff, and
  highlights defaults across multiple packages.
- **Risk (`low`):** Changes are presentational and remove an unused voting surface without touching database schema,
  odds refresh, or grading math; rendered markup, routes, and analyzer compounding data are directly verified by Go unit
  and HTTP handler tests.

## Overview

### Before

```mermaid
flowchart TD
  Next["Next banner card"] --> Vibe["Slip risk vibe vote card"]
  Vibe --> Header["Slip header<br/>OPEN · Log wager · + New slip"]
  Header --> Quad["Quadrant scatter SVG + numbered dots"]
  Quad --> Picks["Separate member cards<br/>① badge · PENDING · Hit/Payout bars"]
  RV["slip_risk_votes (SQLite)"] --> Vote["POST /slips/{id}/risk-vote"]
  RV --> Posture["Risk-vote posture default"]
```

### After

```mermaid
flowchart TD
  subgraph Ticket["Unified Open Slip Ticket Card"]
    Header["Compact header<br/>Scope · Share · ⋯ menu<br/>Odds · Hit % · Review tags"]
    Header --> Action["Inline Next action strip<br/>Deadline · CTA · Nudges"]
    Action --> Picks["Clean member leg rows<br/>No PENDING · No ① · No Hit/Payout bars"]
    Picks --> Staircase["Horizontal Hit-Chance Staircase<br/>Proportional bars · Fair/Book · Takeaway"]
  end
  Live["Open slip with started game"] -. "live hero & leg blocks" .-> Picks
  Locked["Pre-kickoff locked slip"] --> Staircase
  Tray["Pick tray"] --> Staircase
  Default["Balanced default (?risk= override)"] --> Highlights["Slip highlights & game detail"]
```

## Consequences

- **Easier:** Open slips put member picks above the fold on phone viewports with one ticket card, a slim inline action strip, and a pure-HTML/CSS compounding staircase that requires no SVG dot-collision geometry.
- **Easier:** Removing per-slip risk-vibe voting deletes an unused write route, service logic, and store queries while leaving highlights predictable at Balanced with `?risk=` overrides intact.
- **Harder:** The compounding staircase helper (`slip-compounding-card`) relies on each caller (`OPEN`, `LOCKED`, and `pick-tray`) to supply the matching edge border (`border-t` or `border-b`) to avoid double hairlines.
- **Revisit:** If groups ask for shared risk guidance again, revisit whether a lightweight slip-level note or preset fits better than a per-member voting table.

## Alternatives considered

- **Collapsing the quadrant SVG into an expandable drawer:** Rejected because it still maintains custom 320×148 SVG dot-collision logic to repeat per-leg Hit chance and Price tag pills.
- **Using a sticky bottom action bar on open slips:** Rejected because it adds mobile Safari safe-area and keyboard-overlap issues and feels detached on desktop; an inline action strip under the header keeps the primary button visible above the fold on both.
- **Vertical compounding bars:** Rejected because column labels crowd narrow phone screens and crush small percentages on 5–6 leg slips; left-aligned horizontal stacked bars stay readable down to 1% with a 4% minimum width clamp.
- **Dropping the `slip_risk_votes` table with a migration:** Rejected to avoid a destructive migration and preserve schema history; the table stays inert and unused.

## Implementation notes

- The design referenced `analyzer.RiskModeBalanced`, which does not exist; the codebase uses `board.RiskBalanced` in `internal/board`.
- An `OPEN` slip can still have started games in live-progress states, so the unified `OPEN` ticket card retains conditional live hero and per-leg live progress blocks (omitted on normal pre-kickoff open slips).
- Staircase bars originally used `shrink-0`, which pushed wide bars (`75%+`) and the `← now` label past the right edge on narrow phone viewports; replaced with `min-w-[4px]` so bars flex cleanly while keeping tiny tail odds visible.
- Splitting `GRADED` out of the `OPEN` branch initially left a dead `#slip-highlights` block in `GRADED` and stale risk-vote or sibling-switcher statements in living docs; both were removed during the final fix pass.
- Legacy rows in `slip_risk_votes` remain inert in SQLite and are ignored by all routes and queries.

## Follow-ups

- Perform a visual check on a 390px phone viewport in sandbox mode for open slips with 5–6 legs, confirming the `← now` label and wide staircase bars do not wrap or overflow.
- Optionally rename legacy test functions (`TestPickTrayRendersQuadrantCompoundingChanceBarsAndLintBadges`, `TestSlipPanelQuadrantAndLegBars`) to match the staircase terminology when next touching `internal/web/pick_test.go` or `internal/web/slips_test.go`.
