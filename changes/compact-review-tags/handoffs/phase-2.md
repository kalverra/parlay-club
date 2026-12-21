# Phase 2: Phase 2: Mount tag strip in open-slip header, deduplicate locked strip, and update docs

## Done

### Task 2: Move the compact tag strip into the open-slip header card above the legs (removing the…

- Mounted `{{template "slip-review-tags" .Slip.Review}}` inside the open-slip `<header>` card (inside a `data-slip-review` block with a top hairline divider) and gated the bottom `slip-review` call on `not .Slip.Open` in `web/templates/partials.html`.
- Replaced the duplicated pre-kickoff locked slip review block (`data-parlay-grade`, `data-pacing`, and stacked `<article>` lint banners) with `{{template "slip-review-tags" .Slip.Review}}` below `data-slip-combined-odds`.
- Updated `TestSlipPanelRendersReviewPillsParlayGradeAndConstructionReview` in `internal/web/slips_test.go` to assert single `data-slip-review>` placement above member legs on open slips, `<details>` tags (no `<article>`) for lint flags, and reuse of `slip-review-tags` on pre-kickoff locked slips.
- Updated `docs/concepts/analyzer.md` and `docs/concepts/slips.md` to describe the shared compact inline-expanding tag strip and its header placement on open and pre-kickoff locked slips.

## Deviations

None.

## Open issues

### Task 2

- Live browser visual verification at 375 px in light and dark themes (including iOS Safari fragment scrolling to `#construction-review`) has not been run yet.

## Next-phase notes

### Task 2

Both phases are complete. Ready for final checks and review.

## Files touched

- `docs/concepts/analyzer.md`
- `docs/concepts/slips.md`
- `internal/web/slips_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-2
- Verify: verify passed: gv-fix changed: docs/concepts/slips.md, generate changed: web/static/app.css, mod 0s, lint 4.9s, test 2.7s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
