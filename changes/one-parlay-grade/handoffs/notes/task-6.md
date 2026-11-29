# Task 6: Render the breakdown rows

## Done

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

## Deviations

- The guide cards use the component keys (`price_efficiency`, `script`, `reach`, `cap`) instead of the old pillar keys,
  because the page now documents the components rather than the three display meters.
- The breakdown wrapper is `data-breakdown-rows`, not `data-grade-breakdown-rows`, because the research page's ordering
  test searches for `data-grade-breakdown` and the longer name matched inside the drawer early.
- I also removed the stale "Reach caps the shown letter" sentences from the rubric band descriptions in
  `internal/analyzer/docs.go`; they are guide-page copy, not a later task.

## Open issues

- A leg's Reach row points at `hit_rate`, but a leg drawer has no slip Reach band by design (`research_test` and
  `analyzer_test` pin its absence). Tapping that row is a no-op on a leg; the row's line already gives the reason. The
  Cap row has the same limit when no context notes render its `context` section.
- `HeaderLabel` still reads "Slip build grade" / "Leg build grade" on the non-drawer research breakdown. That is not
  this task's drawer title.
- `good-vibes docs lint` reports no errors; its 79 warnings are pre-existing. `analyzer-rules.md` is back at its
  600-line body limit and `analyzer.md` at 289 counted lines.

## Next-phase notes

- The next task owns the Process vs. Outcome wording. `internal/analyzer/diagnostics.go` still says "Fair price, and it
  paid." / "Steep price, and it didn't land."
- Phase 4's eval work should not need to touch the view: `PriceBands` can read the existing breakdown components.
- `data-breakdown-row` and `data-focus-diag` are available hooks if a later task wants to test scroll behavior or track
  which row people tap.

## Commit

Put the grade breakdown in every drawer

The drawer only showed the component meters, so the signed rows that explain a grade were invisible. Rendering them at
the top gives every slip, tray, and leg the same four-part story and sends each tap to its detail section.
