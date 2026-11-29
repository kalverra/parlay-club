---
slug: parlay-aware-grades
run: 20261129-030059-parlay-aware-grades
outcome: done
generated: 2026-11-29T03:35:16Z
---

# Run summary: parlay-aware-grades

## Outcome

- Status: done
- Branch: parlay-aware-grades
- Close-out: written
- Close: pending
- Final verdict: claude@claude-opus-5-5 approved (issues: 0)

## Totals

- Tasks: 8 of 8
- Phases: 4
- Checkpoints: 9
- Duration: 31m10s
- Cost: $1.86
- Fresh input tokens: 913852
- Cache read tokens: 33340635
- Cache write tokens: 132701
- Output tokens: 202856

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-opus-5-5 | 1727343 | $1.17 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 32862701 | $0.70 |

## Phases

### Phase 1: Cap the shown slip letter by Reach

Tasks:

- [x] Add `ReachCap`, `SlipGrade.Capped`, `ShownLetter()`, and `applyReachCap` with the squeeze, roast descriptors, and cap lines, applied on both `V2Engine.EvaluateSlip` return paths; cover the squeeze property test, band cases, and the Week 12 regression, and prove evals unchanged with a before/after `cmd/eval` run. Change the `AGENTS.md` product rule from friendly to funny. Amend `GLOSSARY.md`: rewrite **Reach** (it now caps the shown letter), amend **Build grade** (it sits under a reach-capped shown letter and stays what Process vs. Outcome reads), and add **Reach cap**.
- [x] Show the capped letter in `SlipGradeView` and the glance card and drawer (`CapLine` as a view-only factor row), switch the combo highlight to `ShownLetter()`, and update the Hit Chance pillar note and `internal/analyzer/docs.go` band copy; cover with web view and highlight tests.
- [x] Docs: rewrite the Reach and Build Grade paragraphs in `docs/concepts/analyzer.md`, the Reach row in `docs/reference/analyzer-rules.md`, and note in `docs/concepts/record-book.md` that the Record Book and Process vs. Outcome read the build letter.

Phase totals: 3 checkpoints, 8m4s, $0.24, 11100164 input / 61722 output / 10750042 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `ReachCap`, `SlipGrade.Capped`, `ShownLetter()`, and `applyReachCap` with the squeeze, roast descriptors, and cap lines, applied on both `V2Engine.EvaluateSlip` return paths; cover the squeeze property test, band cases, and the Week 12 regression, and prove evals unchanged with a before/after `cmd/eval` run. Change the `AGENTS.md` product rule from friendly to funny. Amend `GLOSSARY.md`: rewrite **Reach** (it now caps the shown letter), amend **Build grade** (it sits under a reach-capped shown letter and stays what Process vs. Outcome reads), and add **Reach cap**.

- Added `ReachCap`, `SlipGrade.Capped`, `ShownLetter()`, and `applyReachCap` with the linear squeeze, Wishful Build / Scratch-Off descriptors, and cap lines.
- Applied the cap on both graded `V2Engine.EvaluateSlip` return paths: the one-leg builder and the multi-leg builder. `Letter`, `Score`, and `Diagnostics` still carry the build grade.
- Covered the squeeze property over every score 0–100 for both bands, the band table, the Week 12 A 91 at 4.8% regression (B 80, Wishful Build, Long shot line, still Tough Beat), and engine-level six-chalk, five -110, six -110, one-leg long shot, and thin-slip cases.
- Proved evals unchanged: ran `go run ./cmd/eval --dataset internal/eval/testdata/benchmark_dataset.json --all --format markdown` before and after the change; `diff` was empty.
- Changed the `AGENTS.md` product rule to "Funny, never blocking", rewrote **Reach** and **Build grade**, and added **Reach cap** in `GLOSSARY.md`.

### Task 2: Show the capped letter in `SlipGradeView` and the glance card and drawer (`CapLine` as a view-only factor row), switch the combo highlight to `ShownLetter()`, and update the Hit Chance pillar note and `internal/analyzer/docs.go` band copy; cover with web view and highlight tests.

- `SlipGradeView` now reads `SlipGrade.Capped`: the pill, class, score, display grade, and descriptor all use the
  capped values, and `GradeView` carries `CapLine` plus `CapDeltaText` (shown minus build).
- The drawer renders a view-only Reach cap row (`data-diag-row="reach_cap"`) with the delta and the cap line above Slip
  Diagnostics; the glance card needed no template change because it already renders the display grade and descriptor.
- The combo highlight checks `SlipGrade.ShownLetter()`, so a three-leg A build at ~8% no longer surfaces as a
  "3-leg A-grade combo".
- Updated the guide's Hit Chance pillar note and the A, B, and C band copy in `internal/analyzer/docs.go` to say that a
  Long shot or Lottery Reach caps the shown slip letter.
- Tests: `TestSlipGradeViewShowsReachCappedLetter` (view values, glance card and drawer render, uncapped unchanged) and
  `TestSelectHighlightsKeepsReachCappedCombosOut` (capped 8% build stays out, uncapped Fun shot combo still appears).

### Task 3: Docs: rewrite the Reach and Build Grade paragraphs in `docs/concepts/analyzer.md`, the Reach row in `docs/reference/analyzer-rules.md`, and note in `docs/concepts/record-book.md` that the Record Book and Process vs. Outcome read the build letter.

- Rewrote the Build Grades and Reach paragraph in `docs/concepts/analyzer.md`: a Long shot caps the slip's shown letter
  at B and a Lottery ticket at C, the build grade stays underneath as the price reading, a dropped letter becomes
  Wishful Build or Scratch-Off, and the cap line names the chance. The cap still never blocks a pick or caps slip size.
- Replaced the Reach copy in `docs/reference/analyzer-rules.md` (the `Hit Chance` bullet) with a `Hit Chance` bullet and a
  separate Reach-cap bullet giving both squeeze formulas, the ordering rule, the worked `A 91` examples, the descriptor
  swap, and the note that `Letter`, evals, and the Record Book keep the build grade.
- Noted in `docs/concepts/record-book.md` that the Record Book and Process vs. Outcome read the build letter, not the
  Reach-capped shown letter, in both the grade-source bullet and the Graded slips Build Grade pill.
- Corrected the neighboring stale lines in `docs/concepts/analyzer.md`: the Layer 1 and Layer 2 bullets now name the
  capped slip pill and the drawer's Reach cap row, and the display-meters paragraph no longer says the letter never moves.

### Phase 2: Give leg fit its ticket context

Tasks:

- [x] Move `formatImpliedChance` to `parlay.FormatChance` and point `web` at it; add `PayoutShare`, `WithoutProb`, and `TicketLine` to `LegFit`, filled in `EvaluateSlip` from `CalibratedProb` and `EstTicketDec`, and render `TicketLine` under the fit reasons in the drawer; cover the -1000 leg case, the same-game "about" case, and the no-lift case.
- [x] Docs: add the ticket line to the leg-fit section of `docs/reference/analyzer-rules.md` and the drawer description in `docs/concepts/analyzer.md`.

Phase totals: 2 checkpoints, 6m27s, $0.17, 8137552 input / 48126 output / 7934882 cache read / 0 cache write tokens

Checkpoints: task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Move `formatImpliedChance` to `parlay.FormatChance` and point `web` at it; add `PayoutShare`, `WithoutProb`, and `TicketLine` to `LegFit`, filled in `EvaluateSlip` from `CalibratedProb` and `EstTicketDec`, and render `TicketLine` under the fit reasons in the drawer; cover the -1000 leg case, the same-game "about" case, and the no-lift case.

- Moved the compact percent formatter down to `parlay.FormatChance`; `internal/web` and the analyzer's Reach cap call it
  now, and the cap's duplicate `formatCapChance` is gone.
- Added `PayoutShare`, `WithoutProb`, and `TicketLine` to `LegFit`. `EvaluateSlip` fills them after the multi-leg slip
  grade from `CalibratedProb`, `CondProb`, `PayoutLift`, and `EstTicketDec`.
- The ticket line reads like `Adds 1.10× to a 22.9× ticket, 9% of the payout. Without it: 5.3% to hit, not 4.8%.` It
  says `about` when `CorrTaxPct > 0`, and it is empty when the leg adds no lift.
- The drawer renders the line under the fit reasons as `data-leg-ticket-line`, and `FitView` carries it.
- Tests cover a -1000 leg (1.10× lift, 9% share), the same-game "about" copy, the no-lift empty line, and the drawer
  output. Docs now describe the fit numbers, the ticket line, and `parlay.FormatChance`.

### Task 5: Docs: add the ticket line to the leg-fit section of `docs/reference/analyzer-rules.md` and the drawer description in `docs/concepts/analyzer.md`.

- Rewrote the leg-fit paragraph in `docs/reference/analyzer-rules.md` so the ticket line has its own explanation:
  where it renders, what `PayoutShare` and `WithoutProb` mean, the example copy, the `about` qualifier, the
  `parlay.FormatChance` formatting, and the cases with no line.
- Expanded the Layer 2 drawer bullet in `docs/concepts/analyzer.md` to name the ticket line's content and its place
  between the fit reasons and the **On its own** line, with the shipped example.
- Reflowed the design's fit-context paragraph to satisfy the markdown formatter (`rumdl` MD013); no wording changed.

### Phase 3: Show where a short slip is headed

Tasks:

- [x] Add `slips.TargetLegs` and use it for the "x/y Picks" label; add `analyzer.OnPace` and `OnPaceFor` with the geometric-mean projection and band lines; pass `target` into `analyzerView` from the slip page and the tray; render the on-pace chip and drawer line; cover the 3-of-6, at-target, one-leg, and 3-of-8 cases and the phone-width check. Add **On pace** to `GLOSSARY.md`.
- [x] Docs: describe the on-pace chip in `docs/concepts/slips.md` and `docs/concepts/analyzer.md`.

Phase totals: 2 checkpoints, 5m42s, $0.13, 6669086 input / 40939 output / 6517448 cache read / 0 cache write tokens

Checkpoints: task-6, task-7 Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Add `slips.TargetLegs` and use it for the "x/y Picks" label; add `analyzer.OnPace` and `OnPaceFor` with the geometric-mean projection and band lines; pass `target` into `analyzerView` from the slip page and the tray; render the on-pace chip and drawer line; cover the 3-of-6, at-target, one-leg, and 3-of-8 cases and the phone-width check. Add **On pace** to `GLOSSARY.md`.

- Added `slips.TargetLegs(members, legsPerMember, legsOnSlip)` and used it for the whole-ticket "x/y Picks" label, so
  a four-member, two-leg slip with three picks reads `3/8 Picks`.
- Added `analyzer.OnPace` and `analyzer.OnPaceFor`: the projection takes the geometric mean of the calibrated joint
  across graded legs, raises it to the target, and bands the result through `ReachFor`. It returns false with no Reach,
  at or past the target, or with no graded leg.
- Passed the target into `analyzerView` from the slip page and the pick tray; `GradeView` now carries `OnPaceKey`,
  `OnPaceChip`, and `OnPaceLine`. The glance card and tray show the muted chip after the Reach chip, and the drawer
  shows the full line under the Reach bar.
- Tests cover 3-of-6 (Lottery at ~0.5%), at-target and backwards targets, a one-leg 52% slip projected to eight legs,
  the 3-of-8 projection and `3/8 Picks` label, every band's line copy, and the phone-width wrap on the grade chip row.
- Added **On pace** to `GLOSSARY.md` and described the chip, drawer line, fields, and empty cases in
  `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.

### Task 7: Docs: describe the on-pace chip in `docs/concepts/slips.md` and `docs/concepts/analyzer.md`.

- Added an **On pace** paragraph to `docs/concepts/slips.md` that names the chip on the slip glance card and pick tray,
  the full line in the Build Grade drawer, the target (`slips.TargetLegs`), the geometric-mean projection, and the three
  cases where it hides.
- Mentioned the on-pace chip beside the Reach chip in the pick tray description.
- Extended the glance-card bullet in `docs/concepts/analyzer.md` to say the chip hides on a full slip, a slip with no
  Reach, and a slip with no graded leg.

### Phase 4: Roast the roles

Tasks:

- [x] Rename the role labels (Saboteur, Dead weight, Hail Mary) and rewrite the fallback role reasons in `fitRoleReason`; add the banned-phrase test over every role reason, cap line, and on-pace line; update role label tests. Amend the **Leg role** entry in `GLOSSARY.md` with the new labels, and replace "never blames the picker" in `docs/reference/analyzer-rules.md` with the funny-not-preachy rule.

Phase totals: 2 checkpoints, 10m2s, $1.30, 7934568 input / 45337 output / 7630139 cache read / 132701 cache write tokens

Checkpoints: task-8, final Review fixes: 0 Integration checks: 0

#### Done

### Task 8: Rename the role labels (Saboteur, Dead weight, Hail Mary) and rewrite the fallback role reasons in `fitRoleReason`; add the banned-phrase test over every role reason, cap line, and on-pace line; update role label tests. Amend the **Leg role** entry in `GLOSSARY.md` with the new labels, and replace "never blames the picker" in `docs/reference/analyzer-rules.md` with the funny-not-preachy rule.

- Renamed the role labels to Saboteur, Dead weight, and Hail Mary; Stack piece, Anchor, and Lone wolf keep their names.
- Rewrote the `fitRoleReason` fallback lines so each role roasts the bet, and added the jokes to the no-lift Hail Mary branch.
- Added `TestRoastCopyNeverLectures`, which runs the banned-phrase list over every role label, role reason, reach cap line and descriptor, and on-pace line, plus `TestFitRoleReasonCopy` to pin the new copy.
- Updated the role label test and the web role regexp to the new tags.
- Amended the **Leg role** glossary entry and replaced "never blames the picker" in `docs/reference/analyzer-rules.md` with the funny-not-preachy rule.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
