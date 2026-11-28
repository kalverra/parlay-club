# Task 5: Replace Context Radar with "Why the line is here."

## Done

- Replaced `ContextNote.PricedIn` and `Tag` with `Explains` and `Against` in `internal/analyzer/diagnostics.go`, removed `TagAlreadyInLine` and `TagLikelyPricedIn`, and raised the context note cap from 2 to 4 while prioritizing `Against` findings within each severity tier.
- Added `GradeView.HeadsUp` in `internal/web/analyzer.go` and a `data-heads-up` line in `web/templates/partials.html` (`build-grade-l1`) so the strongest `Against` note appears under the grade on the glance card even on A grades.
- Replaced the drawer's `Context Radar` section with `Why the line is here` (showing `Explains` and a `Heads up` badge when `Against` is true) and removed the `already_priced_in` ("Already in the line") Why popover.
- Updated the model card copy in `internal/web/analyzer.go` and `web/templates/analyzer_guide.html` to describe `Why the line is here` and unpriced risk instead of `"Already in the line"`.
- Updated `internal/analyzer/diagnostics_test.go`, `internal/web/analyzer_test.go`, and `internal/web/research_test.go` with wind-unchanged-score `Against` coverage, A-grade `HeadsUp` coverage, and assertions that `"Already in the line"` and `"Likely Priced In"` do not appear in templates or rendered output.

## Deviations

None.

## Open issues

- `EngineV2` still uses the weighted pillar rollup (`Price & Vig`, `Script Fit`, `Context & Traps`) until the remaining Phase 2 task replaces it with `evToPriceScore` plus explained factors.
- Living docs under `docs/` (`docs/reference/analyzer-rules.md`, `docs/concepts/analyzer.md`, `docs/concepts/docs-hub.md`) still mention `Context Radar` / `Already in the line` and will need updating when docs are refreshed for Phase 2.

## Next-phase notes

- `BuildDiagnostics.ContextRadar` and `GradeView.ContextRadar` retain their Go field names while holding up to 4 `ContextNote` / `ContextNoteView` items with `Label`, `Explains`, and `Against`.
- `GradeView.HeadsUp` is populated from the first `Against` note in `ContextRadar` and renders on all graded glance cards (including `Compact` leg cards and A grades).

## Commit

Replace Context Radar with Why the line is here

Public context like wind and matchups explains why the market priced a line where it did rather than acting as a hidden penalty against the grade. Surfacing the strongest opposing note as a glance-card heads-up warns users even on A-grade builds, while removing the old "Already in the line" tags and popover.
