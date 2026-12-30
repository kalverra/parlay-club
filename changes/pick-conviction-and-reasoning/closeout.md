# Close-out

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
