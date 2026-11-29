# Phase 1: Phase 1: Cap the shown slip letter by Reach

## Done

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

## Deviations

### Task 1

- The design's "one-leg +900 slip (~9%) with an A build shows B" cannot happen through the engine: at +900 and 9% the price build is a C, and the fair chance that builds an A at +900 is above the 10% Fun shot edge. The integration test uses +1200 at 9%, which keeps the build an A and the reach a Long shot; the direct `applyReachCap` table also covers an A 91 at 9%.
- `formatCapChance` duplicates the `web` percent formatter for now. Phase 2's planned move to `parlay.FormatChance` should replace it.

### Task 2

- The design said the cap row would join `Grade.Factors` with `Rule: "reach_cap"`. A v2 slip drawer renders pillar rows,
  not factor rows, so `Grade.Factors` would never show it. `GradeView` gained `CapLine` and `CapDeltaText`, and the
  template renders a dedicated row marked `data-diag-row="reach_cap"`. The design line was corrected in place.
- The band copy mentions the cap on A, B, and C only; D and F can never come from a cap, and a Long shot caps at B
  (a squeeze can land B only), so no D claim was added.

### Task 3

- `docs/reference/analyzer-rules.md` has no Reach row in a table; its only Reach copy sat inside the `Hit Chance` bullet
  under Display Meter and Scoring Mechanics. I rewrote that bullet into a `Hit Chance` bullet plus a Reach-cap bullet
  rather than inventing a new table.
- The task named only the Reach and Build Grade paragraphs, but the Layer 1/Layer 2 bullets and the display-meter
  sentence in the same section still claimed Reach never moves the letter. I corrected those lines too so the doc does
  not contradict itself.

## Open issues

### Task 1

- The web, combo highlight, and docs still read the build letter. That is expected; the next Phase 1 task switches `SlipGradeView` and the highlight to `ShownLetter()` and adds `CapLine`.
- `Capped` is not a `GradeFactor`, so eval factor stats and price calibration never see it.

### Task 2

- The drawer header still reads "Slip build grade" above a capped letter. The cap row names the cap right below it, and
  the next docs task rewrites the Reach and Build Grade prose; consider renaming the header if that task touches it.
- Eval, the Record Book, and Process vs. Outcome still read `Letter`, as designed. A capped slip shows the capped letter
  before kickoff and the build letter in the Record Book.

### Task 3

- The drawer header still reads "Slip build grade" above a capped letter. The docs describe the cap row instead; renaming
  the header is still open from Task 2.
- `docs/decisions/leg-fit-grades.md` records the old "Reach stayed a label" decision. It is history, so it was left
  alone; the living docs now describe the cap.
- `docs/concepts/analyzer.md` runs 302 lines against its `max_lines: 290` budget, which predates this change.
  `good-vibes docs lint` reports no warning for it or for the other two files.

## Next-phase notes

### Task 1

- `SlipGrade.Capped` is nil when Reach did not move the score, so `ShownLetter()` is the safe display accessor.
- Cap copy and descriptors are constants in `internal/analyzer/reach_cap.go`; the Phase 4 banned-phrase test should include `Capped.Line`.
- The cap runs after every existing danger/warn cap, so a capped score can only come from `g.Score` above the band floor.

### Task 2

- `CapLine` and `CapDeltaText` are empty for every uncapped slip, so `{{if .Grade.CapLine}}` gates the row.
- `CapDeltaText` is only set when `Capped.Score` differs from the build score; `Capped` can be set with the same letter
  and a lower score, and the row still renders.
- The cap row sits outside the `{{if .Grade.Pillars}}` block so a capped grade without pillar data still explains itself.

### Task 3

- `docs/reference/analyzer-rules.md` now states the exact squeeze formulas. If `reach_cap.go`, `BandB`, or `BandC`
  change, update that bullet with them.
- Phase 2 moves `formatImpliedChance` to `parlay.FormatChance`; the cap line's text is described but no doc names the
  formatter, so no doc edit should be needed then.
- The tone rule now covers cap copy. The banned-phrase test should still include `ReachCap.Line`, which is quoted in both
  docs files.

## Files touched

- `AGENTS.md`
- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/concepts/record-book.md`
- `docs/reference/analyzer-rules.md`
- `internal/analyzer/docs.go`
- `internal/analyzer/grade.go`
- `internal/analyzer/grade_v2.go`
- `internal/analyzer/reach_cap.go`
- `internal/analyzer/reach_cap_test.go`
- `internal/analyzer/reach_test.go`
- `internal/board/highlights.go`
- `internal/board/highlights_test.go`
- `internal/web/analyzer.go`
- `internal/web/analyzer_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: test 600ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
