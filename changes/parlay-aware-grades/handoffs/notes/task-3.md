# Task 3: Docs: rewrite the Reach and Build Grade paragraphs

## Done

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

- `docs/reference/analyzer-rules.md` has no Reach row in a table; its only Reach copy sat inside the `Hit Chance` bullet
  under Display Meter and Scoring Mechanics. I rewrote that bullet into a `Hit Chance` bullet plus a Reach-cap bullet
  rather than inventing a new table.
- The task named only the Reach and Build Grade paragraphs, but the Layer 1/Layer 2 bullets and the display-meter
  sentence in the same section still claimed Reach never moves the letter. I corrected those lines too so the doc does
  not contradict itself.

## Open issues

- The drawer header still reads "Slip build grade" above a capped letter. The docs describe the cap row instead; renaming
  the header is still open from Task 2.
- `docs/decisions/leg-fit-grades.md` records the old "Reach stayed a label" decision. It is history, so it was left
  alone; the living docs now describe the cap.
- `docs/concepts/analyzer.md` runs 302 lines against its `max_lines: 290` budget, which predates this change.
  `good-vibes docs lint` reports no warning for it or for the other two files.

## Next-phase notes

- `docs/reference/analyzer-rules.md` now states the exact squeeze formulas. If `reach_cap.go`, `BandB`, or `BandC`
  change, update that bullet with them.
- Phase 2 moves `formatImpliedChance` to `parlay.FormatChance`; the cap line's text is described but no doc names the
  formatter, so no doc edit should be needed then.
- The tone rule now covers cap copy. The banned-phrase test should still include `ReachCap.Line`, which is quoted in both
  docs files.

## Commit

Document how Reach caps the shown letter

Slip views now show a reach-capped letter, but the docs still said Reach never moves it and the Record Book note was
missing. The analyzer, rules, and Record Book docs now describe the shown letter, the squeeze, and that price readers
keep the build grade.
