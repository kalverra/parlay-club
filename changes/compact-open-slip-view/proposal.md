---
slug: compact-open-slip-view
status: implementing
created: "2026-12-21"
summary: Redesign the open slip into a picks-first ticket card by removing risk-vibe voting, folding the next-step banner into a slim action strip, and replacing the quadrant SVG with a horizontal hit-chance staircase.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-22T00:34:41Z"
area: slips
replaces:
    - slip-risk-tolerance-vote
    - slip-quadrant-visuals
complexity: medium
risk: low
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
