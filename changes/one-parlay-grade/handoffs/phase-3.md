# Phase 3: Phase 3: The breakdown drawer and Process vs. Outcome

## Done

### Task 6: Render the breakdown at the top of every grade drawer (slip, tray, and leg) as tappable rows with signed points and one line each, scrolling to the existing `data-diag-row` sections; update the analyzer guide page to explain the four components; cover the new lines with `TestRoastCopyNeverLectures`

- Every grade drawer (slip panel, pick tray, and leg card) now opens with the four breakdown rows: label, one-line
  reason, signed points, and a button that scrolls to the matching `data-diag-row` section. The rows render only when
  the analyzer supplies a `Breakdown`, so EngineV1 stays unchanged.
- `web.GradeView.Breakdown` carries `GradeComponentView` rows with plain price points (`86`) and signed adjustments
  (`+3`, `-7`), plus tone flags for the template.
- The analyzer guide explains Price efficiency, Script, Reach, and Cap, including the one-grade wording in the model
  card, leg section, slip section, and band descriptions.
- `TestRoastCopyNeverLectures` now covers every price, script, reach, and cap line, including the missing-price and
  marginal-reach branches.
- The analyzer concept and reference docs describe the drawer rows and their scroll anchors.

### Task 7: Reword the Process vs. Outcome summaries from price to build wording, and update `docs/concepts/record-book.md`; amend `GLOSSARY.md`: redefine **Process vs. Outcome** to read the one grade, and add **Grade breakdown**

- The four Process vs. Outcome summaries now talk about the build: "Good build, and it paid.", "Good build, didn't
  land. That's variance.", "Shaky build, but it hit.", and "Shaky build, and it didn't land."
- `docs/concepts/record-book.md` and the matching analyzer concept section quote the new summaries and say the stamp
  reads the slip's one pre-kickoff Build grade instead of a price-only process.
- `GLOSSARY.md` redefines **Process vs. Outcome** to read the one grade and adds **Grade breakdown** with the four
  components, signed points, and the sum invariant.
- The analyzer and record web tests now pin the new copy.

## Deviations

### Task 6

- The guide cards use the component keys (`price_efficiency`, `script`, `reach`, `cap`) instead of the old pillar keys,
  because the page now documents the components rather than the three display meters.
- The breakdown wrapper is `data-breakdown-rows`, not `data-grade-breakdown-rows`, because the research page's ordering
  test searches for `data-grade-breakdown` and the longer name matched inside the drawer early.
- I also removed the stale "Reach caps the shown letter" sentences from the rubric band descriptions in
  `internal/analyzer/docs.go`; they are guide-page copy, not a later task.

### Task 7

- The task named only `docs/concepts/record-book.md`, but `docs/concepts/analyzer.md` quoted the old summaries verbatim.
  I reworded those quotes too so the docs do not contradict the code.
- The design gave build wording for the A–B rows only. I used "Shaky build" for the C–F rows to keep the pair parallel
  ("Good build" / "Shaky build") without turning the stamp into a blocking lecture.

## Open issues

### Task 6

- A leg's Reach row points at `hit_rate`, but a leg drawer has no slip Reach band by design (`research_test` and
  `analyzer_test` pin its absence). Tapping that row is a no-op on a leg; the row's line already gives the reason. The
  Cap row has the same limit when no context notes render its `context` section.
- `HeaderLabel` still reads "Slip build grade" / "Leg build grade" on the non-drawer research breakdown. That is not
  this task's drawer title.
- `good-vibes docs lint` reports no errors; its 79 warnings are pre-existing. `analyzer-rules.md` is back at its
  600-line body limit and `analyzer.md` at 289 counted lines.

### Task 7

- None.

## Next-phase notes

### Task 6

- The next task owns the Process vs. Outcome wording. `internal/analyzer/diagnostics.go` still says "Fair price, and it
  paid." / "Steep price, and it didn't land."
- Phase 4's eval work should not need to touch the view: `PriceBands` can read the existing breakdown components.
- `data-breakdown-row` and `data-focus-diag` are available hooks if a later task wants to test scroll behavior or track
  which row people tap.

### Task 7

- Phase 4 starts from a clean UI and docs baseline; the eval report work only needs `PriceBands` and `SlipMonotonic`.
- `docs/concepts/analyzer.md` is still near its line ceiling, so Phase 4's eval-doc addition needs an equal cut or a
  move to `analyzer-rules.md`.
- `good-vibes docs lint` reports 0 errors and the same 79 pre-existing warnings.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/concepts/record-book.md`
- `docs/reference/analyzer-rules.md`
- `internal/analyzer/diagnostics.go`
- `internal/analyzer/diagnostics_test.go`
- `internal/analyzer/docs.go`
- `internal/analyzer/tone_guard_test.go`
- `internal/web/analyzer.go`
- `internal/web/analyzer_test.go`
- `internal/web/record_test.go`
- `web/templates/analyzer_guide.html`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-6, task-7
- Verify: verify passed: generate 400ms, lint 7s, test 9.2s; skipped: actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
