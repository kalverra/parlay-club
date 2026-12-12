---
slug: compact-locked-slip-view
status: implementing
created: "2026-12-12"
area: slips
complexity: medium
risk: medium
---

# Compact locked slip and wager modal

## Context

Every week after a group finalizes a slip, members open the slip hub on their phones to place the bet at their
sportsbook and mark it placed. Today that pre-kickoff locked screen stacks seven separate bordered cards: an Export
card, a green "Next: Ready to place" banner, a slip header card, per-member leg cards, a full-width yellow "Reopen to
edit" button, a Parlay grade card, a Payout calculator card, and a permanent "My wager" form below the fold.

Several pieces repeat or compete with each other. `Placed N of M` appears twice, the "Next" banner repeats the Export
card directly above it, "Reopen to edit" uses the same primary accent treatment as the sportsbook launch buttons, and
each leg row displays six pills—including `PENDING` before kickoff and cross-slip `+ Add`—creating a tall, cluttered
phone view for a two-tap task.

## Goals and non-goals

**Why now:** Placing a finalized slip is the highest-frequency Sunday morning interaction, and the extra cards and forms
push the legs, sportsbook buttons, and placed controls across multiple phone screens.

**Goals:**

- Consolidate the pre-kickoff locked slip view into one unified ticket card with hairline dividers, keeping the sibling
  slip switcher as a compact pill strip above it.
- Remove the Payout calculator from the slip page while surfacing the slip's combined odds inline beside the Parlay
  grade and sweat pacing.
- Remove the permanent "My wager" card from the slip page and open an optional wager popup right after a member taps "I
  placed it", with a quiet inline trigger to log or edit a saved wager later.
- Drop redundant chrome on the pre-kickoff locked screen: omit the "Next: Ready to place" banner, deduplicate the placed
  counter, move "Reopen to edit" and "Manage slip" into a compact overflow menu (`⋯`), and hide pre-kickoff `PENDING`
  and cross-slip `+ Add` pills on locked legs.
- Preserve every existing capability: FanDuel/DraftKings deep links, line-drift notes, manual leg notes, injury
  protection advice, copy-as-text, member placed tracking, Parlay grade and Construction linter banners, Share, Reopen,
  Activity, and full wager persistence for the Record Book.

**Non-goals:**

- Changing the open-slip picking flow, Cleanest builds highlights, risk-tolerance voting, or the dedicated Live in-game
  layout (aside from removing the retired Payout card and permanent wager card from the Live secondary drawer).
- Changing how Hit chance, Price tag, Parlay grade, Construction linter, Sweat pacing, or Record Book wager P/L are
  calculated.
- Removing the ability to log or edit a wager on a live or graded slip (members can still open the wager modal from
  their placed/wager control).

## Decision

Consolidate the pre-kickoff locked slip into a single unified ticket card, retire the slip Payout calculator, and move
"My wager" into an optional dialog triggered when a member marks the slip placed.

### Before

```mermaid
flowchart TD
  SIB["Header card + Sibling switcher + Placed N/M"]
  EXP["Export card: Placed N/M + FD/DK + Copy"] --> NEXT["Green NEXT: Ready to place banner"]
  NEXT --> SIB
  SIB --> LEGS["Member leg cards (6 pills/leg)"]
  LEGS --> REOPEN["Full-width yellow Reopen button"]
  REOPEN --> GRADE["Parlay grade + Pacing + Linter card"]
  GRADE --> PAYOUT["Payout calculator card"]
  PAYOUT --> WAGER["Permanent My wager form card"]
  WAGER --> ACT["Activity + Manage slip"]
```

### After

```mermaid
flowchart TD
  TABS["Sibling slip tabs (+ New slip)"] --> CARD
  subgraph CARD["Single Unified Ticket Card"]
    direction TB
    HDR["Header: Title, LOCKED, Share, ⋯ (Reopen, Manage)"] --> SUM["Summary strip: Combined odds | Parlay grade · Pacing"]
    SUM --> LINT["Construction linter findings (when present)"]
    LINT --> LEGS["Member legs (clean rows: pick, odds, Hit chance, Price tag, Research)"]
    LEGS --> PLACE["Place footer: FD / DK / Copy + Placed N/M + I placed it"]
  end
  PLACE -->|"tap I placed it"| MODAL["Optional Wager Modal (Stake, Odds, Book, Boost, Protection)"]
  MODAL -->|"Save or Skip"| STATUS["Placed ✓ + compact wager summary / Log wager link"]
  CARD --> ACT["Collapsible Activity"]
```

A single unified ticket card beats a two-card split ("Place" card over "Ticket" card) because it removes stacked box
borders on narrow phone screens while keeping the slip's title, combined odds, Parlay grade, legs, and sportsbook
actions scannable in one flow. Triggering the wager modal from "I placed it" beats keeping a collapsed wager drawer on
the page because wager logging happens right after placing a bet, and members who skip it never see a form taking up
space.

Complexity is `medium` because the change coordinates slip-page templates, HTMX partial swaps, SSE `slip-updated`
refreshes, and dialog lifecycle behavior across locked, live, and graded states without losing wager edits. Risk is
`medium` because it alters the primary slip hub and wager-entry flow, where server HTML tests verify markup and
persistence but dialog open/close and phone-width layout rely on targeted behavioral checks.
