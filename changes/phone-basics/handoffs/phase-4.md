# Phase 4: Phase 4: Raise the text floor

## Done

### Task 6: Add `text-2xs`, convert every small size, fix the chart labels and bottom tabs, add the…

- Added `--text-2xs: 0.6875rem` (11px, `0.9375rem` line-height) to `@theme` in `web/tailwind/input.css` and rebuilt `web/static/app.css` via `good-vibes verify generate`.
- Converted all 420 `text-[8px]`, `text-[9px]`, `text-[10px]`, and `text-[11px]` classes across 19 templates in `web/templates/` (394 to `text-2xs`, and 26 lines, prices, Hit chance, and SVG chart `<text>` elements to `text-xs`), and updated the bottom nav in `web/templates/layout.html` to `text-2xs`.
- Updated SVG chart labels in `record_parts.html`, `record_group.html`, and `market_eval.html` to `text-xs` (12 SVG units) and shortened colliding labels (`Bailout`, `Donation`, `Low`/`B/C 73`/`High`, `Implied % (Longshots ↔ Chalk)`, `Expected hit %`).
- Shortened the bottom bar label for `TabRecord` in `internal/web/page.go` from `Record Book` to `Record` (keeping the `Record Book` page title) and updated `page_test.go`, `layout_test.go`, and `home_test.go`.
- Added `TestMinimumTextSizeFloor` in `internal/web/static_test.go` and documented the 11px floor and `Record` tab label in `docs/reference/routes.md`.

## Deviations

### Task 6

Changed the `TabRecord` label directly in `navTabs` (`internal/web/page.go`) instead of special-casing it in `layout.html`, since `Tab.Label()` is not used as a page title anywhere.

## Open issues

### Task 6

Manual visual checks at 360px across all three themes and slow 4G / 4x CPU timing comparison remain for closeout/browser verification.

## Next-phase notes

### Task 6

None. All four phases of `phone-basics` are implemented.

## Files touched

- `docs/reference/routes.md`
- `internal/web/home_test.go`
- `internal/web/layout_test.go`
- `internal/web/page.go`
- `internal/web/page_test.go`
- `internal/web/static_test.go`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/analyzer_guide.html`
- `web/templates/docs.html`
- `web/templates/groups.html`
- `web/templates/layout.html`
- `web/templates/market_eval.html`
- `web/templates/media.html`
- `web/templates/partials.html`
- `web/templates/pick.html`
- `web/templates/pickem.html`
- `web/templates/player.html`
- `web/templates/recap.html`
- `web/templates/record_group.html`
- `web/templates/record_member.html`
- `web/templates/record_parts.html`
- `web/templates/record_profile.html`
- `web/templates/research_bet.html`
- `web/templates/sandbox.html`
- `web/templates/slip_manage.html`
- `web/templates/week.html`

## Run log

- Mode: 
- Checkpoints: task-6
- Verify: verify passed: gv-fix reused, generate 400ms, mod 0s, lint reused, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
