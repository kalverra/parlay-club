---
slug: pick-conviction-and-reasoning
status: designed
created: "2026-12-29"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-29T15:04:30Z"
depends_on:
    - bankroll-management
area: slips
complexity: medium
risk: medium
---

# Pick conviction, reasoning, and calibration

## Context

Today picking a leg is one tap on the board, with no prompt to pause and think about why the pick makes sense or how
confident the picker actually is. Friends voting up or down on a Co-Op slip see the line, the market's Hit chance, and
the Price tag, but not what the picker saw in the matchup.

After games settle, the Record Book compares each member's hit rate against sportsbook odds, but players have no way to
see whether their own confidence was sharp or overblown over the course of a season. And while personal bankroll sizing
scales bets by market Hit chance, it cannot tell the difference between a high-conviction read and a pure-vibes flyer.

## Goals and non-goals

**Why now:** With personal bankroll management in place, capturing optional, low-friction pick conviction and reasoning
turns every pick into a quick pre-game check-in, feeds bounded conviction adjustments into stake suggestions, and builds
a real calibration feedback loop in the Record Book.

**Goals:**

- Players can optionally attach structured reasoning to any leg (and edit it before kickoff): an estimated Hit chance
  anchored to the book's Hit chance via quick-tap confidence chips (`Pure vibes / Homer`, slight lean, strong lean, or a
  custom `%`), one-tap reason tags (such as `Matchup`, `Volume`, `Injury`, `Weather`, `Script`, `Vibes`), a one-tap
  "Biggest risk" premortem tag (such as `Blowout`, `Wrong script`, `Tough defense`, `TD luck`), and an optional short
  one-line take.
- The slip screen displays each player's provided estimate, tags, and one-line take right on the leg (and alongside the
  existing Hit chance display when present), staying strictly hidden on unrevealed Versus slips and omitted when left
  blank.
- Personal bankroll stake suggestions optionally incorporate the player's conviction safely: shrinking their estimate
  toward the market Fair reference and capping any upward bump so overconfidence never blows up a bankroll, while
  nudging `Pure vibes / Homer` picks slightly lower.
- The Record Book tracks conviction over time in an inline SVG visual graph comparing a player's estimated Hit chance
  trajectory against Vegas's Hit chance visual and their actual hit rate across settled weeks, plus a calibration
  breakdown by confidence level and reason tag.
- Every input is 100% optional, fast at phone width, deterministic (no LLM calls), and never blocks a pick or wager.

**Non-goals:**

- Requiring reasoning or an estimate before adding a pick or finalizing a slip.
- Duplicating the slip screen's existing Hit chance by legs compounding calculator.
- Plugging raw, uncapped user probabilities directly into strict Kelly sizing.
- Long-form essays, rich text, or AI-generated pick analysis.
- Showing a player's private bankroll numbers alongside their public slip reasoning.

## Decision

Add optional, anchored per-leg conviction, reason/risk chips, and a one-line take that render on the slip screen, feed
bounded adjustments into personal bankroll sizing, and plot player conviction over time against Vegas and actual results
in the Record Book.

**Before:**

```mermaid
flowchart LR
  PICK["Pick a leg (one tap)"] --> SLIP["Slip screen: market Hit chance & Price tag"]
  SLIP --> SIZE["Bankroll sizing: market Hit chance only"]
  SLIP --> RB["Record Book: actual vs. Vegas odds"]
```

**After:**

```mermaid
flowchart LR
  PICK["Pick a leg + NEW optional conviction, chips & 1-line take"]
  PICK --> SLIP["Slip screen: market Hit chance + NEW player estimate & take"]
  SLIP --> SIZE["Bankroll sizing: NEW bounded conviction nudge (dampened toward market)"]
  SLIP --> RB["Record Book: NEW conviction-over-time graph vs. Vegas & actual hit rate"]
```

A blank numeric probability box plus free-text form was ruled out because typing raw numbers and paragraphs on a phone
feels like homework and gets skipped; anchoring quick-tap chips directly to the book's Hit chance keeps input to two
taps while still allowing a custom `%` and short take.

Feeding raw user probabilities straight into Kelly sizing was ruled out because even modest overconfidence on longshot
props produces reckless stake sizes; shrinking estimates toward the Fair reference and capping conviction lifts keeps
sizing helpful without hurting bankrolls.

Separating this from bankroll management (with `depends_on: [bankroll-management]`) keeps both changes focused: bankroll
ships clean ledger and sizing foundations first, and this change layers intentional pick reasoning and calibration
charts on top.

Complexity is medium because the change spans leg storage, Versus pre-reveal privacy boundaries, slip and leg-sheet UI
at phone width, bounded bankroll sizing integration, and new deterministic Record Book SVG chart geometry. Risk is
medium because player reasoning touches shared slip cards (where Versus privacy must hold before reveal) and bankroll
math (where uncapped conviction could skew suggestions), both of which require dedicated handler, privacy, and math
tests beyond compilation.
