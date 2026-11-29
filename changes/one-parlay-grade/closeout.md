# Close-out

## Overview

One additive grade now answers both "is this a good parlay leg" and "is this a good parlay". Price efficiency, Script,
Reach, and Cap add up to a single letter per leg and per slip, and the drawer shows the rows that produced it.

```mermaid
flowchart TB
  subgraph before["Before"]
    direction LR
    B1["price: Nth root of ticket EV"] --> B2["build grade"]
    B3["leg fit: raw EV + chalk cap at 84"] --> B4["second letter ('Fit B')"]
    B2 --> B5["reach cap squeeze at 10% / 2%"] --> B6["slip pill: C before, A after"]
    B4 --> B7["leg pill: A on the board, B on the slip"]
  end
  subgraph after["After"]
    direction LR
    A1["Price efficiency:<br/>EV per payout doubling"] --> A5["one grade<br/>per leg and slip"]
    A2["Script: +3 or 0"] --> A5
    A3["Reach: points by hit chance"] --> A5
    A4["Cap: absorbs every cap<br/>and the 0..100 clamp"] --> A5
    A5 --> A6["one pill letter"]
    A5 --> A7["tappable breakdown rows<br/>that sum to the score"]
    A5 --> A8["Record Book and<br/>Process vs. Outcome"]
    A1 --> A9["eval Price Bands<br/>and Slip Monotonic"]
  end
```

## Consequences

- **Easier: one meaning of "grade".** The pill, drawer, board highlights, the fit strip, the Record Book, and Process
  vs. Outcome all read the same `LegGrade`/`SlipGrade`. Removing `SlipGrade.Capped`, `ShownLetter()`, and
  `LegFit.Letter`/`Score` turned every stale reader into a compile error instead of a silent misread.
- **Easier: a grade can be explained and audited.** `Breakdown` always sums to `Score` because the Cap row absorbs
  every cap (and any clamp), so a reader can check the arithmetic rather than trust it.
- **Easier: chalk is priced where the cost lives.** Price efficiency charges juice per unit of payout bought, so a
  sharp-priced favorite can still earn an A and a cheap long shot no longer rides the Nth root into a good letter.
- **Easier: tuning is a config change.** `PayoutDoublingMin/Max` and `ReachPointsPerHalving`/`ReachFreeProb`/`ReachFloor`
  sit on `V2Config` next to the price anchors.
- **Easier: price quality stays measurable alone.** `Report.PriceBands` buckets legs and slips by the Price efficiency
  component's letter, so the old price-only read survives inside evals.
- **Harder: almost every favorite letter got worse.** A −1000 leg at −2% EV drops from B to D. Groups may read that as
  the app turning on favorites, and the only defense is the breakdown line naming the cost per doubling.
- **Harder: the new order has no real-data proof yet.** All 70 benchmark slips are ungraded, so `SlipMonotonic` is true
  only vacuously, and the 32 graded legs land non-monotonic across B/C/D/F on samples of 6/13/10/3.
- **Harder: one leg can still show two letters, on purpose.** `ScoreLeg` returns the standalone grade and
  `attachLegFits` overwrites it in context, so a leg can read A on the board and B on a slip. That seam is now explicit
  and load-bearing, where the old marks hid it at the cost of two names for it.
- **Revisit:** whether the `D` clamp (1/8 to 2 doublings) and the −3-per-halving Reach curve hold outside fixtures.
- **Revisit:** whether the non-drawer header should keep saying "Slip build grade" while the drawer says "Slip grade".
- **Revisit:** whether the leg Reach row and the Cap row should be tappable when their drawer sections are absent.

## Alternatives considered

- **Keep two letters and fix the chalk cap.** Rejected: the fit-versus-reach-cap contradiction stays, and so does the
  slip that reads C before kickoff and A after it loses.
- **Scale the chalk cap by price.** Rejected: it patches one cliff while the curve still ignores how much payout the
  juice buys.
- **Multiply chance and EV into one number.** Rejected: a product cannot be split into rows that add up, and EV already
  is chance times payout.
- **Penalize leg count directly.** Rejected: it punishes the anchors a fixed-size ticket needs. Reach measures the shot,
  not the count.
- **Keep `LegFit.Letter` beside a standalone letter.** Rejected: two letters per leg again, which the proposal rules
  out.
- **Model the breakdown as `GradeFactor` rows.** Rejected: factors carry v1 rubric meaning, so eval factor attribution
  would start counting Reach as a price factor.
- **Derive a leg-on-slip Reach from the leg's own chance.** Rejected: a −300 on an eight-leg ticket would show zero
  Reach, hiding the exact trade-off the change exists to show.
- **Floor the leg-on-slip marginal at zero like the slip.** Rejected: on any lottery ticket every leg would show zero
  for the same reason, so the marginal runs unfloored and is clamped only at the row.
- **Pass the target slip size into the engine.** Rejected: it changes `GradingEngine` for a display-only number, so On
  pace stays in the web layer.

## Implementation notes

- The 0..100 clamp cannot bind today: the price curve tops out at 92 and a slip subtotal peaks at 95, so the Cap row
  absorbs caps but never a bare clamp. The sum invariant still holds by construction, but no fixture exercises a pure
  clamp, which is the case most likely to break silently.
- The severe-vig cap (price under 45) is inert for the same reason: the subtotal is already below 72 whenever the rule
  fires. It is kept as a guard, not as live behavior.
- The six-leg Week 12 fixture cannot reproduce the design's "A 91 at 4.8%" with cross-game odds. It pins the same shape
  at a 3.8% joint: price 92, Reach −8, score 84 B. The test's point holds, but the design's literal number does not
  exist in the suite.
- Benchmark reads are a fixture artifact, not a signal: every graded leg carries the same −11% juice, so leg bands
  track payout length mechanically (before: 32 legs in C at +0.99%; after: B 6 at +84%, C 13 at −40%, D 10 at +23%,
  F 3 at −61%).
- `analyzer.ScoreLetter` reads `DefaultV2Config` band thresholds, not the active rubric, so eval price-band letters stay
  fixed even when a different rubric is under test.
- Breakdown rows are buttons inside the grade drawer only, and each scrolls to its `data-diag-row`. A leg's Reach row
  points at `hit_rate`, which renders only for slips, so the tap is a no-op there. The Cap row has the same problem when
  neither the uncertainty badge nor the context radar renders.
- Script and Cap rows are omitted at zero; Price efficiency and Reach always render. That makes a two-row drawer normal.
- `attachLegFits` rewrites the leg's `Letter`, `Score`, `Breakdown`, `Diagnostics.DisplayGrade`, and `Descriptor`, so the
  pill and the drawer cannot show two letters. `FitView` keeps only role, reasons, and the ticket line.
- The non-drawer research breakdown still passes `HeaderLabel` values of "Slip build grade" and "Leg build grade". The
  glossary now defines Build grade as the one grade, so the wording is defensible, but it differs from the drawer.
- `docs/concepts/analyzer.md` sits at 289 counted lines against a 290-line budget, and `analyzer-rules.md` at its
  600-line body limit. New mechanics need an equal cut or a move between the two docs.
- The checked-in `web/static/app.css` was regenerated by `go generate`; that diff is expected build output.

## Follow-ups

- Show Price Bands and Slip Monotonic on `/docs/evals`. `EvalReportView` and `analyzer_results.html` still render only
  leg and slip bands, so the new fields are visible only in the JSON report and `cmd/eval` text/Markdown.
- Gate the Price Bands section in `cmd/eval` so EngineV1 rubrics do not print two empty tables.
- Add a benchmark fixture with graded slips and varied juice across odds buckets. Today slip bands carry no signal and
  the leg bands cannot test ordering or monotonicity.
- Add a permanent long-shot tilt guard: a test over the graded benchmark market legs asserting that no plus-money leg
  reaches A. The tuning pass checked this by hand and left no assertion behind.
- Give a leg's Reach row a real scroll target, or suppress the button when the matching `data-diag-row` is absent. The
  same fix applies to a Cap row with no context notes.
- Rename the non-drawer `HeaderLabel` call sites to "Slip grade" and "Leg grade" so research and the drawer agree.
- Trim `docs/concepts/analyzer.md` below its budget so the next eval or UI note has room. It is at 289 of 290 counted
  lines.
