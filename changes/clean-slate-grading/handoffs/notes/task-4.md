## Done

- The slip panel now reads `analyzer.ReviewSlip`: each leg gets tinted hit-chance and Value pills with `<details>` receipts, the Parlay card renders its signed rows and its `#construction-review` link, the pacing line and note sit under it, and Construction review banners carry severity, title, detail, and leg chips that scroll to the leg rows.
- Added `--chance-1` through `--chance-4` neutral tint tokens and `.chance-*` classes to all three themes, plus `.lint-red`, `.lint-yellow`, and `.lint-green` banner classes. A CSS test keeps the chance tokens out of the grade, danger, warning, and positive palettes.
- Removed the old slip grade, role chip, Reach chip, On pace chip, signal pills, and `data-rule` warning cards from the slip panel. Handler tests assert the new data attributes and the absence of the old ones.
- Moved the receipt sentences for chance source and payout share onto `HitChance` methods so the view only maps fields to template slots and classes.

## Deviations

- The task said "both themes," but the repo has three (`paper-turf`, `redzone`, `almanac`), so all three received the chance tokens.
- Live slips now also show the review section and leg pills, not only the open pre-lock panel.
- Removed the old median-trap panel tests with the warning cards they covered. The research line-context phase is the new home for those facts.

## Open issues

- `SlipView.Analyzer` and `LegView.Grade` are gone. The tray, board, highlights strip, and research surfaces still use `AnalyzerView` and `GradeView` through their own fields, so those phases must switch to `ReviewSlip`.
- `SlipReviewView.Legs` is used only to attach each leg's report; the template never ranges over the map.
- The pacing note renders only when the analyzer returns one. A one-window slate has a line and no note.
- Payout share reads 100% on a one-leg slip, because that leg is the whole ticket.

## Next-phase notes

- `leg-review-pills` and `slip-review` are standalone partials and can be reused by the tray and board phases.
- The tray can mirror `slipPageData`: build analyzer legs, call `FillPositions`, then `ReviewSlip`, and attach `review.Legs[leg.ID]` to each tray leg.
- `HitChance.Band` maps to `chance-1` through `chance-4`; `LintSeverity` maps Red, Yellow, and Green to `lint-red`, `lint-yellow`, and `lint-green`.
- `Explanation.Anchor` is exposed as `AnchorHref` with a leading `#`, so any future anchored row can link without template string work.

## Commit

Render the slip panel from the new review

The slip panel now shows one source of truth for chance, value, the parlay grade, pacing, and construction findings, so the old build-grade drawer and warning cards can leave the page. The neutral chance tints and lint colors keep long shots and conflicts readable without borrowing the win or grade palettes.
