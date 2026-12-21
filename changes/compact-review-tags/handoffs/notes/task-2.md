## Done

- Mounted `{{template "slip-review-tags" .Slip.Review}}` inside the open-slip `<header>` card (inside a `data-slip-review` block with a top hairline divider) and gated the bottom `slip-review` call on `not .Slip.Open` in `web/templates/partials.html`.
- Replaced the duplicated pre-kickoff locked slip review block (`data-parlay-grade`, `data-pacing`, and stacked `<article>` lint banners) with `{{template "slip-review-tags" .Slip.Review}}` below `data-slip-combined-odds`.
- Updated `TestSlipPanelRendersReviewPillsParlayGradeAndConstructionReview` in `internal/web/slips_test.go` to assert single `data-slip-review>` placement above member legs on open slips, `<details>` tags (no `<article>`) for lint flags, and reuse of `slip-review-tags` on pre-kickoff locked slips.
- Updated `docs/concepts/analyzer.md` and `docs/concepts/slips.md` to describe the shared compact inline-expanding tag strip and its header placement on open and pre-kickoff locked slips.

## Deviations

None.

## Open issues

- Live browser visual verification at 375 px in light and dark themes (including iOS Safari fragment scrolling to `#construction-review`) has not been run yet.

## Next-phase notes

Both phases are complete. Ready for final checks and review.
