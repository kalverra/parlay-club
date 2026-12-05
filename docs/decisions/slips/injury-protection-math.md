---
id: adr-injury-protection-math
title: Account for injury protection in slip math
type: decision
summary: Add an optional protection fee percentage to the parlay payout math, payout calculator, personal wager log, and Record Book Dollar P/L, paired with a lightweight protection-value heads-up in the payout calculator.
area: slips
touched:
    - internal/db
    - internal/db/migrations
    - internal/parlay
    - internal/record
    - internal/slips
    - internal/web
    - web/static
    - web/templates
related:
    - export
    - odds-math
    - record-book
    - routes
    - schema
    - slips
closed: "2026-11-28"
---

# Account for injury protection in slip math

## Context

FanDuel (`Bet Protect+`) and DraftKings (`Early Exit+`) offer optional full-game player injury protection on parlays for
a flat **3% fee on the stake** (for example, $10.30 total cost for a $10.00 bet). Both books already include a free
early-exit baseline—first quarter on FanDuel, first half on DraftKings—so the paid 3% add-on only buys coverage for the
remaining quarters (Q2–Q4 + OT on FanDuel, second half + OT on DraftKings).

When a protected player leaves with an injury or illness and does not return, the book removes that leg and reprices the
parlay on the surviving legs. Only pre-game player-prop Overs and Anytime TDs qualify; Unders, game lines, benchings,
and players who return do not.

Research into the math shows the 3% tax is not simply always good or always bad—it depends on how many eligible player
props share the flat fee:

- **Cost is flat per slip (3% of stake), while benefit scales with eligible legs.** For an eligible leg $i$ with
  uncashed incremental exit risk $q_i$, adding protection raises expected return by roughly
  $E_0 \times \sum (q_i / (p_i \cdot d_i))$, where $E_0$ is the parlay's baseline expected return.
- **1–2 eligible props: usually a bad deal.** Skill-position players exit injured roughly 2.5% (QB) to 5.2% (RB) across
  a full game, and less than half of that happens uncashed in the paid window (roughly 1.0%–2.0% per leg). Paying 3% for
  one or two legs adds more house edge than protection.
- **3 eligible props: borderline.** Roughly break-even for high-contact positions (RB/TE/WR) on FanDuel, still slightly
  behind on DraftKings where the first half is already free.
- **4+ eligible props with moderate vig: marginally favorable.** Because one flat 3% fee insures every eligible leg on
  the ticket, the expected value of the protection can exceed 3% on a 4+ prop parlay—unless steep same-game correlation
  tax or longshot vig has already dragged $E_0$ down.
- **Mixed slips dilute the value.** Game lines and Unders add vig (lowering $E_0$) while receiving zero protection, yet
  the 3% fee still applies to the full wager.

Today, Sunday Parlay Club already handles the void half of the equation: marking an injured leg `VOID` drops it from
combined odds and reprices the slip. What is missing is the fee itself. The payout calculator, personal wager form, and
Record Book Dollar P/L all assume total outlay equals the base stake, so anyone who toggles injury protection sees
overstated net profit on wins, understated losses on misses, and $0 instead of a lost fee on all-voided slips.

```mermaid
flowchart LR
  Wager["Wager: stake, odds, boost"] --> Calc["Payout calculator"]
  Wager --> Log["Personal wager log"]
  Log --> Record["Record Book Dollar P/L"]
  Calc --> Out1["Profit = return - stake<br/>(ignores 3% fee)"]
  Record --> Out2["Win: return - stake<br/>Loss: -stake<br/>Push: $0"]
```

## Goals and non-goals

### Goals

- Account for an optional injury-protection fee percentage (defaulting to 0%, with a 3% quick toggle) in parlay payout
  and net profit math.
- Keep payout calculations faithful to sportsbook rules: gross return still computes on the base stake, total cash
  risked is `stake × (1 + fee%)`, net profit subtracts the non-refundable fee on wins, losses forfeit `stake + fee`, and
  all-push/all-void slips record `-fee`.
- Show effective odds alongside combined odds when protection is toggled on in the payout calculator, plus a short,
  non-blocking heads-up on whether the 3% fee pulls its weight for the slip's current mix of eligible player props.
- Persist each member's protection fee choice on their personal wager so Record Book Dollar P/L reflects true
  out-of-pocket results.

### Non-goals

- Changing group Units P/L. Group units track pure active-leg parlay odds, independent of personal sportsbook promos,
  boosts, or protection toggles.
- Changing pre-kickoff Build Grades or analyzer warning rules. Injury protection is a personal checkout choice at the
  sportsbook, not a structural property of the shared picks.
- Auto-detecting in-game injuries to auto-void legs. Members already mark injured legs `VOID` manually, which reprices
  combined odds automatically.
- Modeling loyalty-tier fee rebates or promotional 0%-fee waivers as separate rule engines. A member who gets protection
  for free simply leaves the fee at 0%.

## Decision

Add an optional protection fee percentage to the parlay payout math, payout calculator, personal wager log, and Record
Book Dollar P/L, paired with a lightweight protection-value heads-up in the payout calculator.

### Before

```mermaid
flowchart LR
  Legs["Active legs"] --> Odds["Parlay math<br/>Combined odds & Payout(stake, odds, boost)"]
  Odds --> Calc["Payout calculator<br/>Stake, boost -> return & profit"]
  Wager["Personal wager<br/>stake, odds, boost, book"] --> Record["Record Book<br/>Dollar P/L (no fee)"]
```

### After

```mermaid
flowchart LR
  Legs["Active legs"] --> Odds["Parlay math<br/>Combined odds, Payout, Total cost,<br/>Effective odds & Protection read"]
  Odds --> Calc["Payout calculator<br/>+ Injury protection (+3%) toggle<br/>+ Cost, net profit, effective odds & heads-up"]
  Wager["Personal wager<br/>+ protection fee %"] --> Record["Record Book<br/>Dollar P/L (subtracts non-refundable fee)"]
```

Storing the fee as a numeric percentage (default `0`, with a one-tap `3%` toggle in the UI) beats a hardcoded boolean
because sportsbooks can adjust the fee rate over time while existing wagers stay unchanged at `0%`. Modeling the fee as
a separate non-refundable outlay also beats folding `-3%` into the profit boost or shaving the odds: books compute gross
returns strictly on the base stake and keep the fee even on a push or void, which a boost or odds adjustment would
misstate. Keeping the protection heads-up inside the payout calculator—and out of Build Grades and group Units
P/L—preserves the clean boundary between shared slip quality and individual sportsbook checkout choices.

`complexity: medium` fits because the change coordinates new fee accounting across four seams—pure parlay math, personal
wager persistence, the payout calculator UI, and Record Book P/L—while keeping base-stake payouts and effective-odds
math consistent. `risk: medium` fits because it adds persistent wager state and changes user-facing payout and Record
Book dollar totals, where pure math and storage unit tests cover formulas well but template and form interactions carry
lighter automated coverage.

## Overview

```mermaid
flowchart LR
  Legs["Active legs"] --> Parlay["Pure parlay math and protection advisor"]
  Parlay --> Export["Locked export card: take, close-call, or skip callout"]
  Parlay --> Payout["Payout calculator: 3% toggle, total cost, net profit, effective odds"]
  Wager["Personal wager: numeric protection fee %"] --> Record["Record Book Dollar P/L via WagerPL"]
  Parlay --> Record
  Legs --> Group["Group Units P/L and Build Grades (unchanged)"]
```

## Consequences

- `Easier:` Deciding whether a 3% injury-protection add-on is worth taking at lock-in or stake sizing, with true
  out-of-pocket net profit and effective odds across wins, losses, and pushes or voids.
- `Easier:` Updating fee rates or position risk weights later, since all formulas and verdict thresholds sit in
  `internal/parlay` and `wagers.protection_fee_pct` stores a numeric percentage rather than a boolean.
- `Harder:` Keeping a saved wager's odds in sync after an in-game injury void, because voiding a leg reprices combined
  slip odds while an already-saved wager keeps its placement odds until the member edits it.
- `Revisit:` The static position exit-rate table and 5%-per-leg vig approximation if FanDuel or DraftKings changes its
  free early-exit window or its 3% fee rate.

## Alternatives considered

- **Boolean `protected` column vs. numeric `protection_fee_pct`:** Rejected a boolean because sportsbooks can change the
  3% surcharge over time; a numeric column defaulting to `0` preserves existing wagers and avoids another migration if
  rates change.
- **Folding `-3%` into `boost_pct` or shaving odds vs. separate non-refundable outlay:** Rejected modifying boost or
  odds because sportsbooks compute gross return strictly on the base stake and keep the fee on pushes and voids.
- **Analyzer warnings and Build Grades vs. locked export card and payout calculator:** Rejected putting protection
  advice in Build Grades so shared pick quality stays separate from personal sportsbook checkout choices.
- **Roster DB joins vs. market-inferred positions:** Rejected extra roster queries on every payout keystroke in favor of
  inferring default position risk from market type when position is absent, keeping `exportView` and `payoutView` fast
  and deterministic.

## Implementation notes

- `PayoutView` and `WagerView` added explicit `ProtectionFee` and `ProtectionFeePct` fields alongside `TotalCost` beyond
  the initial design so templates can render both the dollar fee and the `Protected (+3%)` pill.
- `EvaluateProtection` excludes game lines, `UNDER` props, `OTHER` markets, and `PUSH`/`VOID` legs, and hides the
  callout (`ProtectionNone`) when zero eligible player props remain.
- Voiding an injured leg reprices `CombinedOdds` automatically, but a member's already-saved wager retains the `odds`
  entered at placement until edited.

## Follow-ups

None.
