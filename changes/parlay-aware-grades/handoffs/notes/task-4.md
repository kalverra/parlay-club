# Task 4 notes

## Done

- Moved the compact percent formatter down to `parlay.FormatChance`; `internal/web` and the analyzer's Reach cap call it
  now, and the cap's duplicate `formatCapChance` is gone.
- Added `PayoutShare`, `WithoutProb`, and `TicketLine` to `LegFit`. `EvaluateSlip` fills them after the multi-leg slip
  grade from `CalibratedProb`, `CondProb`, `PayoutLift`, and `EstTicketDec`.
- The ticket line reads like `Adds 1.10× to a 22.9× ticket, 9% of the payout. Without it: 5.3% to hit, not 4.8%.` It
  says `about` when `CorrTaxPct > 0`, and it is empty when the leg adds no lift.
- The drawer renders the line under the fit reasons as `data-leg-ticket-line`, and `FitView` carries it.
- Tests cover a -1000 leg (1.10× lift, 9% share), the same-game "about" copy, the no-lift empty line, and the drawer
  output. Docs now describe the fit numbers, the ticket line, and `parlay.FormatChance`.

## Deviations

- The design said to fill the fit context "right after `attachLegFits`." `CalibratedProb` and `EstTicketDec` do not
  exist until `buildMultiLegSlipGrade` runs, so `attachFitTicketContext` runs after that grade is built. The design
  prose was corrected in place.
- The non-same-game line keeps the design's "to a 22.9× ticket" wording. The same-game branch says "to a ticket of
  about 22.9×" so the sentence stays grammatical while naming the estimated price.
- The percent formatter's unit test moved from `internal/web` to `internal/parlay` with the function; the analyzer's
  `formatCapChance` test was deleted because the private duplicate no longer exists.

## Open issues

- Thin slips still attach leg fits, but they never get `PayoutShare` or `TicketLine` because the slip has no
  `CalibratedProb` or `EstTicketDec`. The reasons still render.
- `TicketLine` uses `CorrTaxPct > 0` as the same-game signal. A future same-game estimate that rounds the tax to zero
  would lose the "about" qualifier.

## Next-phase notes

- `attachFitTicketContext` mutates the `*LegFit` pointers shared with `SlipGrade.LegGrades`; no extra copy is needed.
- The drawer test looks for `data-leg-ticket-line` and "of the payout" on the same-game fixture, so keep both when
  changing the line's wording.
- Phase 4's banned-phrase test should cover `LegFit.TicketLine` alongside role reasons and the cap line.

## Commit

Grade legs by their share of the ticket payout

Leg fit showed a role and reasons but not what the leg actually adds to the ticket. The new ticket line names the lift,
the payout share, and the chance without the leg, using the same calibrated joint the Reach chip shows.
