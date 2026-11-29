---
slug: leg-fit-grades
run: 20261129-011218-leg-fit-grades
outcome: done
generated: 2026-11-29T02:12:56Z
---

# Run summary: leg-fit-grades

## Outcome

- Status: done
- Branch: leg-fit-grades
- Close-out: written
- Close: pending
- Final verdict: claude@claude-opus-5-5 approved (issues: 0)

## Totals

- Tasks: 8 of 8
- Phases: 5
- Checkpoints: 9
- Duration: 57m20s
- Cost: $2.88
- Fresh input tokens: 1645482
- Cache read tokens: 103404079
- Cache write tokens: 143490
- Output tokens: 362138

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 103341958 | $1.52 |
| claude-opus-5-5 | 2213231 | $1.35 |

## Phases

### Phase 1: Price same-game tickets the way books do

Tasks:

- [x] Group graded legs by game, compute per-game joints and `estGroupDec` with `V2Config.SGPHoldPerLeg = 0.07`, add `SlipGrade.EstTicketDec`, and use it for the slip Price & Vig pillar, `TicketHoldPct`, `VegasImpliedProb`, and `CorrTaxPct`. Replace the SGP tax test and the `+4`/`+6` bonus with a single `+3` coherent-stack credit, and add the regression rows for the shootout stack and the spread + ML combo. Update `docs/concepts/analyzer.md`, `docs/reference/analyzer-rules.md` (score caps and SGP pricing), and `docs/reference/odds-math.md` (estimated same-game payout).
- [x] Add the eval ticket price check that compares `EstTicketDec` with logged `wagers.odds` on settled slips, reported per same-game leg count in `cmd/eval` output and Grading Results, and document it in `docs/concepts/analyzer.md` under offline evals.

Phase totals: 2 checkpoints, 16m36s, $0.51, 41079657 input / 107636 output / 40625770 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Group graded legs by game, compute per-game joints and `estGroupDec` with `V2Config.SGPHoldPerLeg = 0.07`, add `SlipGrade.EstTicketDec`, and use it for the slip Price & Vig pillar, `TicketHoldPct`, `VegasImpliedProb`, and `CorrTaxPct`. Replace the SGP tax test and the `+4`/`+6` bonus with a single `+3` coherent-stack credit, and add the regression rows for the shootout stack and the spread + ML combo. Update `docs/concepts/analyzer.md`, `docs/reference/analyzer-rules.md` (score caps and SGP pricing), and `docs/reference/odds-math.md` (estimated same-game payout).

- Grouped graded legs by game, priced each group through `estGroupDec` (`SGPHoldPerLeg = 0.07`), and multiplied the
  group payouts into `SlipGrade.EstTicketDec`.
- Priced the slip `Price & Vig` pillar, `TicketHoldPct`, `VegasImpliedProb`, and `CorrTaxPct` off `EstTicketDec`
  instead of the raw product of leg decimals.
- Removed the `SGPCorrTaxMinMult` / `SGPCorrTaxPenalty` test and the `+4`/`+6` bonus, replacing them with one `+3`
  coherent-stack credit (`CorrMultiplier >= 1.05` or a stack warning, no conflict).
- Added regression coverage for the shootout stack, the same-team spread + ML combo, and the neutral two-leg SGP, plus
  unit tests for `estGroupDec`.
- Updated `docs/concepts/analyzer.md`, `docs/reference/analyzer-rules.md`, and `docs/reference/odds-math.md`.

### Task 2: Add the eval ticket price check that compares `EstTicketDec` with logged `wagers.odds` on settled slips, reported per same-game leg count in `cmd/eval` output and Grading Results, and document it in `docs/concepts/analyzer.md` under offline evals.

- Added a ticket price check to `internal/eval`: it compares each settled slip's `EstTicketDec` with every logged
  `wagers.odds` value and reports the median gap per largest same-game leg group.
- Carried logged wager odds through replay as `ReplayedSlip.WagerOdds`, using a new bulk `Store.WagersForSlips` query.
- Rendered the check in `cmd/eval` text, markdown, and JSON (`Report.TicketPrice`) and on Grading Results under a new
  "Ticket Price Check" section, hidden in market mode and when no wagers exist.
- Documented the check in `docs/concepts/analyzer.md` under offline evals.
- Added coverage for the accumulator, the same-game leg grouping, the CLI formatters, the bulk wager query, and the
  Grading Results section.

### Phase 2: Leg fit and roles

Tasks:

- [x] Add `LegFit` and `LegRole`, compute leave-one-out `CondProb`, `PayoutLift`, and marginal EV through `evToPriceScore` in `EvaluateSlip`, apply the pair, conflict, combo, chalk, and unpriced caps from warnings naming the leg, assign roles in order, and write owner-naming reasons. Cover the proposal's audit rows, the cross-game fit == standalone property test, thin and single-leg cases, and tone. Document fit in `docs/concepts/analyzer.md` and its caps and role rules in `docs/reference/analyzer-rules.md`.
- [x] Amend `GLOSSARY.md`: redefine **Build grade** so that a leg's grade on a multi-leg slip is its fit with that slip and its standalone grade is its price, and add **Leg fit** and **Leg role**.

Phase totals: 2 checkpoints, 6m19s, $0.16, 8344143 input / 49080 output / 8155398 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `LegFit` and `LegRole`, compute leave-one-out `CondProb`, `PayoutLift`, and marginal EV through `evToPriceScore` in `EvaluateSlip`, apply the pair, conflict, combo, chalk, and unpriced caps from warnings naming the leg, assign roles in order, and write owner-naming reasons. Cover the proposal's audit rows, the cross-game fit == standalone property test, thin and single-leg cases, and tone. Document fit in `docs/concepts/analyzer.md` and its caps and role rules in `docs/reference/analyzer-rules.md`.

- Added `LegRole`, `LegFit`, and `LegGrade.Fit`. `EvaluateSlip` fills fit for every graded leg when the ticket has two
  or more graded legs, including the thin path where the gradable legs still fit against each other.
- Fit is leave-one-out: `CondProb` and `PayoutLift` come from each leg's game group (including a fresh copula call for
  the reduced group), the base score runs through `evToPriceScore(CondProb × PayoutLift − 1)`, and the single `+3`
  stack credit applies for a positive pair.
- Applied the danger/warn caps for negative pairs, `trailing_rb`, `total_contradiction`, `blowout_passing`,
  `book_combo_ineligible`, `book_combo_restricted`, `chalk`, and the leg's own unpriced overlays. Only signals that name
  the leg move its fit.
- Assigned roles in order and wrote owner-naming reasons, with a note when a thin leg was left out of the fit ticket.
- Covered the proposal's audit rows, the cross-game fit == standalone property, thin and single-leg cases, order
  determinism, and tone in `internal/analyzer/grade_v2_fit_test.go`. Documented fit in `docs/concepts/analyzer.md` and
  its caps and role rules in `docs/reference/analyzer-rules.md`.

### Task 4: Amend `GLOSSARY.md`: redefine **Build grade** so that a leg's grade on a multi-leg slip is its fit with that slip and its standalone grade is its price, and add **Leg fit** and **Leg role**.

- Redefined **Build grade** so a slip's grade covers price, script, and unpriced risk while a leg's grade is its fit on a
  slip of two or more graded legs and its price on its own.
- Added **Leg fit**: the leave-one-out chance the leg hits given the rest of the slip times the payout it adds, scored on
  the same curve as a standalone price, with no fit for thin legs or one-leg slips.
- Added **Leg role**: the Odd one out, Passenger, Stack piece, Anchor, Payout kicker, and Lone wolf tags, assigned first
  match from fit signals and never changing a letter grade.
- Kept the glossary's term uniqueness and `_Avoid:_` lines; `good-vibes docs lint` reports no glossary warnings.

### Phase 3: Reach and percentages only

Tasks:

- [x] Add `SlipGrade.Reach` from the fair joint with the four bands, replace `computeRealism` with it, and add the **Reach** term to `GLOSSARY.md`. Document it in `docs/concepts/analyzer.md`.
- [x] Delete `parlay.FormatOneIn`, make `FormatImpliedReality` and the `GradeView` and payout copy percent-only with one decimal under 1%, and add the template-wide `1 in` assertion. Update `docs/reference/odds-math.md`, `docs/concepts/slips.md`, and `docs/concepts/analyzer.md` where they quote `1 in X`.

Phase totals: 2 checkpoints, 7m24s, $0.17, 7406629 input / 44545 output / 7159746 cache read / 0 cache write tokens

Checkpoints: task-5, task-6 Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add `SlipGrade.Reach` from the fair joint with the four bands, replace `computeRealism` with it, and add the **Reach** term to `GLOSSARY.md`. Document it in `docs/concepts/analyzer.md`.

- Added `analyzer.Reach` (`Key`, `Label`, `Pct`) and `ReachFor`, banding a fair joint hit chance into Realistic (>= 25%),
  Fun shot (10-25%), Long shot (2-10%), and Lottery ticket (< 2%).
- Filled `SlipGrade.Reach` for one-leg and multi-leg slips, so an eight-leg -110 ticket reads Lottery ticket at about
  0.4%.
- Deleted the web's `computeRealism`; `GradeView` now reads `SlipGrade.Reach`, and the drawer row is titled **Reach**
  with Realistic and Lottery ticket as its scale ends.
- Added **Reach** to `GLOSSARY.md`, documented the bands in `docs/concepts/analyzer.md`, and recorded them in
  `docs/reference/analyzer-rules.md`.
- Covered the band edges and both slip sizes with tests, and updated the web assertions that named the old labels.

### Task 6: Delete `parlay.FormatOneIn`, make `FormatImpliedReality` and the `GradeView` and payout copy percent-only with one decimal under 1%, and add the template-wide `1 in` assertion. Update `docs/reference/odds-math.md`, `docs/concepts/slips.md`, and `docs/concepts/analyzer.md` where they quote `1 in X`.

- Deleted `parlay.FormatOneIn` and rewrote `FormatImpliedReality` as percent-only copy: `"13% implied"`, `"0.4%
  implied"` under 1%, and `<1%` / `>99%` bounds.
- `formatProbWithVerb` now returns `"52% implied"`, `"54% fair"`, or `"56% est."`, so `GradeView`'s Vegas, fair, and
  model fields and every slip row, tray, dock, research card, and highlight lost the `· ~1 in N` suffix.
- `formatHitChance` keeps one decimal under 1% (`~0.4%`) instead of collapsing to `<1%`.
- Added `TestTemplatesContainNoOneInCopy`, which walks every HTML template with `\b1 in\b`, and updated the web tests to
  assert percentages.
- Updated `docs/reference/odds-math.md`, `docs/concepts/slips.md`, `docs/concepts/analyzer.md`, and
  `docs/reference/analyzer-rules.md`.

### Phase 4: Show fit, roles, and reach on the slip and tray

Tasks:

- [x] Render the fit letter and role chip on slip panel and tray leg pills, lead the leg drawer with fit reasons plus an "On its own" standalone line, and add the Reach chip to the slip glance card. Compute the tray's fit against the whole slip, cover it with `internal/web` render tests, check it at 375px in the sandbox, and update `docs/concepts/analyzer.md` (layers 1 and 2) and `docs/concepts/slips.md` (tray and leg rows).

Phase totals: 1 checkpoints, 6m12s, $0.22, 14115074 input / 37635 output / 13813382 cache read / 0 cache write tokens

Checkpoints: task-7 Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Render the fit letter and role chip on slip panel and tray leg pills, lead the leg drawer with fit reasons plus an "On its own" standalone line, and add the Reach chip to the slip glance card. Compute the tray's fit against the whole slip, cover it with `internal/web` render tests, check it at 375px in the sandbox, and update `docs/concepts/analyzer.md` (layers 1 and 2) and `docs/concepts/slips.md` (tray and leg rows).

- Slip panel and tray leg pills now show the fit letter and role chip, and the drawer leads with **Why it fits this slip** reasons plus one **On its own** line before the ground-rule banner and standalone breakdown.
- `GradeView` carries a `FitView` and the slip `Reach` label, percentage, and key, so the slip glance card and tray breakdown render the Reach chip (`Lottery ticket · 1.5% to hit`).
- The tray keeps grading against every member's legs (the shared ticket), now with a comment and a render test that proves a viewer's leg fits against a friend's pick.
- Added `internal/web` render coverage for the fit pill, role chip, fit reasons, "On its own" line, Reach chip, drawer ordering, and the no-`1 in` rule.
- Updated `docs/concepts/analyzer.md` (layers 1 and 2, banner, tray) and `docs/concepts/slips.md` (leg rows and tray), and checked the slip, drawer, tray, and pick board at 375px in the sandbox with no horizontal overflow.

### Phase 5: Best fits for this slip

Tasks:

- [x] Add `HighlightOptions.SlipLegs`, prefilter candidates by standalone grade ≥ B with a 24-candidate cap, rank by the candidate's `Fit`, title the strip "Best fits for this slip", and pass the open slip's legs from the hub and pick detail handlers. Cover stack-partner ranking, exclusion of picked legs, the unchanged no-slip path, and the latency budget, and update the Cleanest Builds section of `docs/concepts/analyzer.md` and `docs/concepts/slips.md`.

Phase totals: 2 checkpoints, 20m2s, $1.80, 33968259 input / 118097 output / 33406553 cache read / 143490 cache write tokens

Checkpoints: task-8, final Review fixes: 0 Integration checks: 0

#### Done

### Task 8: Add `HighlightOptions.SlipLegs`, prefilter candidates by standalone grade ≥ B with a 24-candidate cap, rank by the candidate's `Fit`, title the strip "Best fits for this slip", and pass the open slip's legs from the hub and pick detail handlers. Cover stack-partner ranking, exclusion of picked legs, the unchanged no-slip path, and the latency budget, and update the Cleanest Builds section of `docs/concepts/analyzer.md` and `docs/concepts/slips.md`.

- Added `HighlightOptions.SlipLegs` and a fit-ranked highlight path: unpicked candidates with a standalone grade of B or
  better, capped at 24, are scored as `SlipLegs + candidate` through `EvaluateSlip`; only A fits are kept and ranked by
  fit score, and legs already on the slip never surface.
- The hub and pick-detail handlers now pass every open slip leg into `board.SelectHighlights`, and the strip retitles to
  "Best fits for this slip" with a fit-ranked subtitle while the no-slip path keeps its "Cleanest builds" title.
- Pick detail loads signals for every slip game and slip-leg player, not just the open game, so cross-game fit ranking
  can grade the rest of the ticket.
- Added coverage for cross-game fit selection, picked-leg exclusion, the unchanged no-slip path, stack-partner fit
  ordering, the full-slate latency budget with `SlipLegs`, and the hub and pick-detail titles.
- Updated the Cleanest builds sections of `docs/concepts/analyzer.md` and `docs/concepts/slips.md`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
