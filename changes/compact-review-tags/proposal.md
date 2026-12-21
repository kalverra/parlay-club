---
slug: compact-review-tags
status: implementing
created: "2026-12-21"
summary: Replace the full-width Parlay grade, pacing, and construction-banner block with one wrapping row of clickable colored tags that expand details inline, placed in the slip summary on open slips and shared across every review surface.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-21T19:23:02Z"
area: analyzer
complexity: low
risk: medium
---

# Compact clickable tags for Parlay grade and construction flags

## Context

Every leg already displays compact, clickable colored pills for **Hit chance** and **Price tag**, and the Record Book
uses compact clickable chips for member tags. By contrast, the whole-ticket review still renders as a tall wall of text
at the bottom of open, live, settled, tray, and shared slips:

- **Buried at the bottom on open slips:** Members have to scroll past every leg to see the ticket's **Parlay grade**,
  **Sweat pacing**, and **Construction review** warnings while actively building the slip.
- **Heavy vertical footprint on phones:** Each Red, Yellow, or Green construction finding renders as a full-width card
  with severity heading, title, multi-line explanation, and wrapped leg chips. Three or four flags add more than a full
  phone screen of prose.
- **Split implementations across slip states:** Pre-kickoff locked slips already moved **Parlay grade** and
  **Sweat pacing** into compact header pills, yet still stack full-width construction banners underneath, while open,
  live, settled, tray, and shared slips keep the older bottom card.

```mermaid
flowchart LR
  Open["Open / Live / Settled / Tray / Share"] --> BigCard["Bottom review card<br/>grade + pacing + flag banners"]
  Locked["Pre-kickoff locked slip"] --> Split["Compact grade & pacing pills<br/>+ stacked full-width flag banners"]
```

## Goals and non-goals

**Why now:** As construction checks grow (including same-game parlay heads-ups, weather, injuries, and stacks), the
current stacked banner block crowds phone screens and hides critical Red/Yellow heads-ups below the fold on open slips.

**Goals:**

- Replace the stacked Parlay grade, pacing, and construction-banner block with one wrapping row of compact, color-coded
  clickable tags:
  - A **Parlay grade** tag tinted by letter (for example, `Parlay B · 81`).
  - A **Sweat pacing** tag showing the kickoff windows (for example, `3 Early · 2 Late`), expandable when a pacing note
    or guide link is present.
  - One colored tag per **Construction review** finding tinted by Red, Yellow, or Green severity and labeled with the
    finding's short title (ordered Red, Yellow, Green).
- Expand each tag's full details inline directly beneath the tag row when clicked—using native zero-JavaScript
  disclosures matching the leg **Hit chance** and **Price tag** pills:
  - **Parlay grade** receipt: verdict, signed score rows, and grading-guide help link.
  - **Sweat pacing** receipt: pacing note and grading-guide help link.
  - **Construction flag** receipt: severity badge, full detail sentence, clickable leg chips that scroll straight to the
    named legs on the slip, and the matching grading-guide help link.
- Move the compact tag strip up into the slip header/summary area on open slips (matching pre-kickoff locked slips), so
  members see the ticket grade and any flags at a glance while picking.
- Reuse the same compact tag strip across open, pre-kickoff locked, live, settled, pick tray, and read-only shared slip
  surfaces so there is one consistent review display everywhere.
- Keep every screen clean at 375 px phone width with no horizontal overflow and no loss of existing test hooks or
  help-bubble links.

**Non-goals:**

- Changing **Parlay grade**, **Price tag**, **Sweat pacing**, or **Construction linter** scoring rules, thresholds, or
  analyzer copy.
- Adding a JavaScript modal or dialog controller for review tags.
- Changing leg-level **Hit chance** or **Price tag** pills, or the pre-game quadrant chart.
- Changing Record Book replay or offline evaluation.

## Decision

Unify all slip review surfaces onto a single compact strip of native inline-expanding colored tags for **Parlay grade**,
**Sweat pacing**, and every Red, Yellow, or Green construction finding, and mount that strip in the slip summary area on
open slips as well as pre-kickoff locked slips.

```mermaid
flowchart LR
  subgraph Before
    B1["Open slip"] --> B2["Legs first, then tall review block at bottom"]
    B3["Locked slip"] --> B4["Compact grade/pacing pills + tall flag banners"]
    B5["Live / Settled / Tray / Share"] --> B6["Tall review block at bottom"]
  end
  subgraph After
    A1["Open & Locked slips"] --> A2["Summary tag strip above legs [new]<br/>Parlay · Pacing · Flag pills"]
    A3["Live / Settled / Tray / Share"] --> A4["Same compact tag strip [unified]"]
    A2 --> A5["Tap any tag -> expands receipt inline below row (0 JS)"]
    A4 --> A5
  end
```

Using native inline disclosure tags beats a JavaScript bottom-sheet dialog because it matches how leg **Hit chance** and
**Price tag** pills already work, requires zero new client script, works identically on the read-only shared slip view,
and lets leg chips inside an open flag receipt scroll directly to the target leg without dismissing a modal first.
Moving the strip into the open-slip summary beats keeping it compacted at the bottom because members see Red conflicts
and Yellow heads-ups immediately when reviewing the ticket, matching the pre-kickoff locked slip layout. Unifying open
and locked surfaces onto one shared review strip eliminates the duplicate markup that currently drifts between the two
states.

`complexity: low` fits because the analyzer outputs and view data already supply every label, severity, detail, and leg
link; the work is a clean presentation consolidation following the existing inline disclosure pattern. `risk: medium`
fits because the change touches six phone-first templates (open, locked, live, settled, tray, and share) where flex
wrapping, expanded-panel width, anchor scrolling, and light/dark theme contrast are only partly caught by
server-rendered HTML tests and need a careful mobile visual check.
