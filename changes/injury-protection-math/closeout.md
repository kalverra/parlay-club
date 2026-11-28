# Close-out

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

- `Easier:` Deciding whether a 3% injury-protection add-on is worth taking at lock-in or stake sizing, with true out-of-pocket net profit and effective odds across wins, losses, and pushes or voids.
- `Easier:` Updating fee rates or position risk weights later, since all formulas and verdict thresholds sit in `internal/parlay` and `wagers.protection_fee_pct` stores a numeric percentage rather than a boolean.
- `Harder:` Keeping a saved wager's odds in sync after an in-game injury void, because voiding a leg reprices combined slip odds while an already-saved wager keeps its placement odds until the member edits it.
- `Revisit:` The static position exit-rate table and 5%-per-leg vig approximation if FanDuel or DraftKings changes its free early-exit window or its 3% fee rate.

## Alternatives considered

- **Boolean `protected` column vs. numeric `protection_fee_pct`:** Rejected a boolean because sportsbooks can change the 3% surcharge over time; a numeric column defaulting to `0` preserves existing wagers and avoids another migration if rates change.
- **Folding `-3%` into `boost_pct` or shaving odds vs. separate non-refundable outlay:** Rejected modifying boost or odds because sportsbooks compute gross return strictly on the base stake and keep the fee on pushes and voids.
- **Analyzer warnings and Build Grades vs. locked export card and payout calculator:** Rejected putting protection advice in Build Grades so shared pick quality stays separate from personal sportsbook checkout choices.
- **Roster DB joins vs. market-inferred positions:** Rejected extra roster queries on every payout keystroke in favor of inferring default position risk from market type when position is absent, keeping `exportView` and `payoutView` fast and deterministic.

## Implementation notes

- `PayoutView` and `WagerView` added explicit `ProtectionFee` and `ProtectionFeePct` fields alongside `TotalCost` beyond the initial design so templates can render both the dollar fee and the `Protected (+3%)` pill.
- `EvaluateProtection` excludes game lines, `UNDER` props, `OTHER` markets, and `PUSH`/`VOID` legs, and hides the callout (`ProtectionNone`) when zero eligible player props remain.
- Voiding an injured leg reprices `CombinedOdds` automatically, but a member's already-saved wager retains the `odds` entered at placement until edited.

## Follow-ups

None.
