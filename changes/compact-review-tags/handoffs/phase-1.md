# Phase 1: Phase 1: Unify slip-review into compact inline-expanding colored tags

## Done

### Task 1: Build the shared `slip-review-tags` partial in `web/templates/partials.html` (colored…

- Replaced `parlay-grade` in `web/templates/partials.html` with a compact pill `<details class="group max-w-full open:basis-full">` that expands its receipt inline beneath the row with zero JS (including its existing caller on `data-highlight-parlay`).
- Added the shared `slip-review-tags` flex-wrap partial combining **Parlay grade**, **Sweat pacing** (expandable `<details>` when `.Pacing.Note` is non-empty, static pill otherwise), and Red/Yellow/Green construction flag `<details>` pills with severity dots, rotating carets, `/docs/grading#lint-*` help bubbles, and `#slip-leg-*` jump chips.
- Placed `id="construction-review"` and `data-construction-review` directly on the non-`contents` `data-slip-review-tags` flex wrapper when `.Lints` is non-empty so `#construction-review` anchor scrolling works reliably in Safari/WebKit without `display: contents`.
- Simplified `slip-review` into a compact `ui-card` wrapper around `slip-review-tags` and rebuilt `web/static/app.css` via `good-vibes verify generate`.
- Updated `internal/web/analyzer_test.go`, `internal/web/pick_test.go`, and `internal/web/share_test.go` to assert `data-slip-review-tags`, `open:basis-full`, help bubble links, empty-review omission, and the absence of stacked `<article>` lint banners; `good-vibes verify test` passed.

## Deviations

### Task 1

Left `web/tailwind/input.css` unchanged because `.lint-red`, `.lint-yellow`, `.lint-green`, and `.grade-*` already provide border, tinted background, and high-contrast ink tokens across `paper-turf`, `redzone`, and `almanac`. Rebuilt `web/static/app.css` with `good-vibes verify generate`.

## Open issues

### Task 1

- Open slips still render `slip-review` at the bottom and pre-kickoff locked slips still have the duplicated inline review markup; both are scoped to Phase 2.
- Live browser visual verification at 375 px in light and dark themes has not been run yet.

## Next-phase notes

### Task 1

Phase 2 can drop `{{template "slip-review-tags" .Slip.Review}}` directly into the open-slip header card (inside a `data-slip-review` container) and the pre-kickoff locked summary strip, remove the duplicate bottom `slip-review` on open slips, update `internal/web/slips_test.go`, and update `docs/concepts/analyzer.md` and `docs/concepts/slips.md`.

## Files touched

- `internal/web/analyzer_test.go`
- `internal/web/pick_test.go`
- `internal/web/share_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 200ms, generate reused, changed: web/static/app.css, mod 0s, lint changed: internal/web/analyzer_test.go, test 2.9s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
