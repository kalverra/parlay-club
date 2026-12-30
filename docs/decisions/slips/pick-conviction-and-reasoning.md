---
id: adr-pick-conviction-and-reasoning
title: Pick conviction, reasoning, and calibration
type: decision
summary: Add optional, anchored per-leg conviction, reason/risk chips, and a one-line take that render on the slip screen, feed bounded adjustments into personal bankroll sizing, and measure each player's estimates against Vegas in the Record Book.
area: slips
touched:
    - GLOSSARY.md
    - cmd/server
    - internal/bankroll
    - internal/db
    - internal/db/migrations
    - internal/record
    - internal/slips
    - internal/web
    - web/static
    - web/templates
related:
    - bankroll
    - glossary
    - odds-math
    - record-book
    - routes
    - schema
    - slips
closed: "2026-12-30"
builds_on:
    - adr-bankroll-management
    - adr-chances-beside-odds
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
  anchored to the book's Hit chance via quick-tap confidence chips (`Pure vibes / Homer`, less likely, same as Vegas,
  slight lean, strong lean, or a custom `%`), one-tap reason tags (such as `Matchup`, `Volume`, `Injury`, `Weather`,
  `Script`, `Vibes`), a one-tap "Biggest risk" premortem tag (such as `Blowout`, `Wrong script`, `Tough defense`,
  `TD luck`), and an optional short one-line take.
- The slip screen displays each player's provided estimate, tags, and one-line take right on the leg (and alongside the
  existing Hit chance display when present), staying strictly hidden on unrevealed Versus slips and omitted when left
  blank.
- A player whose estimate is below Vegas's gets a friendly warning that they are betting against their own opinion, with
  a one-tap way to drop the leg. They can always keep it.
- Personal bankroll stake suggestions optionally incorporate the player's conviction safely: shrinking their estimate
  toward the market Fair reference and capping any upward bump so overconfidence never blows up a bankroll, while
  nudging `Pure vibes / Homer` picks slightly lower.
- Every saved estimate also saves Vegas's Hit chance at that moment, so the two can be compared fairly all season.
- The Record Book answers three questions, always on the same picks for the player and Vegas:
  - *Am I right about my chances?* A calibration plot with one line for the player and one for Vegas.
  - *Which weeks was I too confident?* A weekly bar for the gap between the chance given and what hit.
  - *Am I getting better?* A line comparing the player's accuracy with Vegas's over their last 20 rated picks.
- Small samples look small: thin bands and short weeks are faded, the last-20 line waits for 20 rated picks, and no
  caption says a player is beating Vegas.
- A breakdown by confidence level and reason tag sits under the charts.
- Every input is 100% optional, fast at phone width, deterministic (no LLM calls), and never blocks a pick or wager.

**Non-goals:**

- Requiring reasoning or an estimate before adding a pick or finalizing a slip.
- Duplicating the slip screen's existing Hit chance by legs compounding calculator.
- Plugging raw, uncapped user probabilities directly into strict Kelly sizing.
- Long-form essays, rich text, or AI-generated pick analysis.
- Hiding or delaying Vegas's chance to get an untouched guess.
- Showing a player's private bankroll numbers alongside their public slip reasoning.

## Decision

Add optional, anchored per-leg conviction, reason/risk chips, and a one-line take that render on the slip screen, feed
bounded adjustments into personal bankroll sizing, and measure each player's estimates against Vegas in the Record Book.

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
  SLIP --> RB["Record Book: NEW calibration plot, weekly confidence & last-20 accuracy vs. Vegas"]
```

A blank numeric probability box plus free-text form was ruled out because typing raw numbers and paragraphs on a phone
feels like homework and gets skipped; anchoring quick-tap chips directly to the book's Hit chance keeps input to two
taps while still allowing a custom `%` and short take.

Feeding raw user probabilities straight into Kelly sizing was ruled out because even modest overconfidence on longshot
props produces reckless stake sizes; shrinking estimates toward the Fair reference and capping conviction lifts keeps
sizing helpful without hurting bankrolls.

A chart of running averages was ruled out because misses cancel: 20 points too high on one pick and 20 too low on the
next looks perfect. Judging improvement by hit rate was ruled out because a lucky month looks like skill. Scoring the
player and Vegas on the same picks removes much of that luck.

Separating this from bankroll management (with `depends_on: [bankroll-management]`) keeps both changes focused: bankroll
ships clean ledger and sizing foundations first, and this change layers intentional pick reasoning and calibration
charts on top.

Complexity is medium because the change spans leg storage, Versus pre-reveal privacy boundaries, slip and leg-sheet UI
at phone width, bounded bankroll sizing integration, and new deterministic Record Book SVG chart geometry. Risk is
medium because player reasoning touches shared slip cards (where Versus privacy must hold before reveal) and bankroll
math (where uncapped conviction could skew suggestions), both of which require dedicated handler, privacy, and math
tests beyond compilation.

## Overview

### Before

```mermaid
flowchart LR
  PICK["Pick a leg (one tap)"] --> SLIP["Slip: market Hit chance & Price tag"]
  SLIP --> SIZE["Bankroll sizing: market Hit chance only"]
  SLIP --> RB["Record Book: actual vs. Vegas odds"]
  SLIP --> TRAY["Pick tray & wager"]
```

### After

```mermaid
flowchart LR
  PICK["Pick a leg (one tap)"] --> RSN["Optional pre-kickoff reasoning<br/>anchored % chips, reason & risk tags, 1-line take"]
  RSN --> SLIP["Slip & tray: player estimate, tags, take<br/>1-line Your estimates comparison"]
  RSN --> SIZE["Bankroll sizing: viewer-only dampened nudge<br/>market shrinkage + 0.75x Pure vibes trim"]
  RSN --> RB["Record Book: calibration, weekly confidence,<br/>last-20 accuracy vs. Vegas, group scatter"]
  SLIP --> SHARE["Public share: reasoning stripped"]
```

## Consequences

- Easier: a picker can explain a read in two taps without leaving the one-tap pick flow, and friends see the reasoning beside the market chance.
- Easier: settled estimates are compared with Vegas on the same picks, with thin samples faded and thresholds visible, so calibration feedback is grounded rather than noisy.
- Easier: bankroll suggestions now respond to conviction while capping any lift at 1.25x market scale and trimming `Pure vibes` tickets, so an extreme estimate cannot blow up a stake.
- Harder: conviction display and sizing now depend on keeping the owner filter and single `playerEstimateProduct` helper in sync across slip, tray, wager, and Co-Op paths; a teammate's estimate must never move the viewer's numbers.
- Harder: the reasoning sheet's live preview math is duplicated in `web/static/app.js`, so changes to bankroll conviction rules must be mirrored client-side.
- Revisit: a line that has no fair reference falls back to the raw price's implied chance, labeled `Implied from the price: N%`; that makes Vegas look a few points too strong on those picks. Revisit if a reliable fair reference covers more markets.

## Alternatives considered

- Free-text form or blank probability box: typing raw numbers and paragraphs on a phone gets skipped. Anchored quick-tap chips keep input to two taps while still allowing a custom `%` and one-line take.
- Raw user probabilities into Kelly sizing: even modest overconfidence on longshots leads to reckless stakes. Shrinking 75/25 toward market and capping the scale ratio at `[0.75, 1.25]` keeps sizing helpful without hurting bankrolls.
- Running hit-rate averages for improvement: misses cancel (20 points high one pick, 20 low the next looks perfect) and a lucky month reads as skill. Scoring the player and Vegas on the same picks with the same Brier rule removes much of that luck.
- Building a second compounding calculator: the existing Hit chance by legs card already owns the staircase, so a single comparison line was added instead of duplicating it.
- Storing reasoning outside `legs`: keeping the columns on `db.Leg` lets existing loading and Versus pre-reveal privacy gates cover reasoning automatically.
- Shipping together with bankroll management: splitting kept bankroll foundations focused and let this change layer reasoning and calibration on top.

## Implementation notes

- The migration shipped as `0049_leg_reasoning.sql`; `0048` was already taken by historical lines.
- `SetLegReasoning` enforces the leg's own kickoff directly, because `checkKickoff` exempts past-week slips for historical entry; reasoning still freezes at kickoff on past-week legs.
- `PUT /legs/{id}/reasoning` returns `200` with an empty body for `hx-swap="none"`, following the existing HTMX mutation convention rather than `204`.
- The below-Vegas `Drop this leg` action sits beside `Save` whenever the slip allows removal, and stays hidden on locked or graded slips.
- Co-Op wager sizing and the slip comparison line read only the viewer's own legs; teammates' legs contribute market chance. A two-member test pins the viewer's response byte-identical when only the teammate has reasoning.
- Sizing operates on the viewer's product through one shared `playerEstimateProduct` helper owned by the owner filter, so the displayed `Your estimates` line and the stake nudge cannot disagree.
- `MemberBet` and `VersusMemberMatch` do not carry a kickoff timestamp, so Record Book picks order by week, slip creation time, slip ID, and leg ID rather than by kickoff.
- `BuildConvictionRows` filters decided legs separately from the chart-rated filter, so `Pure vibes` and reason-tag rows can include legs without an estimate while charts require values of both `est_hit_pct` and `vegas_hit_pct`.
- An exact Brier tie in the last-20 window captions `Last 20 picks: Too close to call.`, matching the calibration card and popover tie threshold.
- Unpriced `OTHER` legs reject estimate tiers with `ErrEstimateUnavailable` and allow `Pure vibes`, tags, and take; only owners of visible legs can open or save reasoning, and outsiders get `404`.

## Follow-ups

- Carry a kickoff timestamp on `MemberBet` and `VersusMemberMatch` and order `ratedLegs` by week, kickoff, and leg ID so Record Book calibration matches the design's stated ordering.
- Test client-side conviction preview math against the Go bankroll helper from one shared fixture table so `app.js` and `internal/bankroll` cannot drift when sizing rules change.
- Evaluate a fair-reference source for more `OTHER` markets so saved `vegas_hit_pct` avoids the book-cut fallback on unpriced legs.
- Consider surfacing how many picks were rated versus total on more conviction views so selective rating remains visible outside the chart thresholds.
