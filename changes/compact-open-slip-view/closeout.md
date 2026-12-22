# Close-out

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
