# Phase 4: Phase 4: Drop the Fair Price badge

## Done

### Task 8: Add `Badge` to the shared price view, hide the fair pill on every leg surface in the…

- Added `ValuePillView.Badge`, true only for `Good Price` and `Rip Off`, and hid the fair pill from `leg-value-pill`, `leg-live-review-pills`, the tray's closed leg row, and Record Book member leg history while leaving pick cells, market buttons, grouped views, filters, tables, guide, and glossary on the tag.
- Moved a `Fair Price` leg's verdict and rows into its Hit chance receipt under a plain "Price" heading with the guide link, left ungraded receipts with no Price part, and blanked the fair research `PriceLabel`.
- Reworded the highlights/Quick Picks help text to "no price problem" and the Film Room God and Glue Eater rules and explanations to "picks that weren't a Rip Off".
- Covered fair, `Good Price`, `Rip Off`, and ungraded cases with tests across the shared pill, slip and tray, research, Live, featured cards, and member history, plus research price labels and tag rules.
- Updated `GLOSSARY.md` (`Price tag`), `docs/concepts/analyzer.md`, `docs/concepts/slips.md`, and `docs/concepts/record-book.md`; the in-app FAQ answer now matches the badge behavior.

### Phase review fix

- Anchored the fair-leg receipt test to the actual Price heading markup, so deleting the heading fails the suite.
- Reworded both `docs/concepts/slips.md` descriptions of leg pills: a Price pill shows only for `Good Price` or `Rip Off`, and a `Fair Price` leg's verdict and rows sit in its chance receipt.
- Updated `LegReviewView` and `ValuePillView` comments and documented what `Has` (the leg was graded) and `Badge` (the tag renders its own pill) mean.

## Deviations

### Task 8

- Record Book member history builds its own tag pill from `LegGrade` rather than `ValuePillView`, so `RecordMemberBetView` gained `GradeBadge`, computed with the same `priceTagBadge` helper as `valuePillView`.
- Added `leg-live-review-pills` to `partialFiles` so the Live surface can be render-tested directly; the partial itself is unchanged.

### Phase review fix

- None.

## Open issues

### Task 8

- The old `ParlayGrade` and `parlay-grade` partial remain for Phase 6 cleanup, and other in-app docs copy still mentions A–F grades.
- `Fair Price` deliberately still appears in `analyzer.PriceTag`, `ValueGrade`, board pools, grouped board and tag filters, Record Book and market report tables, guide, and glossary; only leg-surface badges are hidden.
- A fair leg's moved facts reuse `data-value-receipt` inside the Hit chance receipt and add `data-price-part`; `data-value-pill` now appears only for `Good Price` and `Rip Off`.

### Phase review fix

- None.

## Next-phase notes

### Task 8

- Phase 5/6 can keep reading `ValuePillView.Has` and `RecordMemberBetView.Grade`; only `.Badge` and `.GradeBadge` decide whether a pill renders.
- `priceTagBadge` in `internal/web/review.go` is the single predicate for badge-worthy tags; reuse it on any new leg surface.
- `testHitChance` and `fairValuePill` helpers live in `internal/web/fair_price_test.go` for future render tests.

### Phase review fix

- `ValuePillView.Has` still means "graded"; use `Badge` to decide whether a separate pill renders so a fair leg stays inside the Hit chance receipt.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/concepts/record-book.md`
- `docs/concepts/slips.md`
- `internal/record/tags.go`
- `internal/record/tags_copy_internal_test.go`
- `internal/research/builder.go`
- `internal/research/builder_test.go`
- `internal/web/analyzer_test.go`
- `internal/web/docs.go`
- `internal/web/fair_price_internal_test.go`
- `internal/web/fair_price_test.go`
- `internal/web/pick_test.go`
- `internal/web/pick_tray_row_test.go`
- `internal/web/record.go`
- `internal/web/render.go`
- `internal/web/research_test.go`
- `internal/web/review.go`
- `internal/web/slips_test.go`
- `web/templates/partials.html`
- `web/templates/record_parts.html`

## Run log

- Mode: 
- Checkpoints: task-8, phase-4-review-2
- Verify: verify passed: gv-fix changed: docs/concepts/slips.md, generate 600ms, mod 0s, lint 11.6s, test 9s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
