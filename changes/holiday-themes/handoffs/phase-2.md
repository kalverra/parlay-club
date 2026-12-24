# Phase 2: Phase 2: Thanksgiving

## Done

### Task 4: Add the Thanksgiving dates and theme with date edge tests across several years, and add…

- Added the `thanksgiving` theme with its palette, semantic tokens copied from Paper & Turf, and a still stitched border under the header.
- Added the Thanksgiving date window to `HolidayOn`, covering Monday 00:00 of the week with November's fourth Thursday through Tuesday 00:00 of the next week Eastern, keyed `thanksgiving-YYYY`.
- Registered the holiday in the browser's `holidayThemeCatalog` and added it to the shared token and contrast test lists.
- Added date edge tests for 2024 (November 1 Friday), 2026 (November 1 Sunday), and 2029 (November 1 Thursday), including next-UTC-day server clocks, plus preview, layout, and stitched-border tests and the themes table row in `docs/reference/routes.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `docs/reference/routes.md`
- `internal/web/layout_test.go`
- `internal/web/theme.go`
- `internal/web/theme_test.go`
- `web/embed_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/tailwind/input.css`

## Run log

- Mode: 
- Checkpoints: task-4
- Verify: verify passed: gv-fix 200ms, generate reused, changed: web/static/app.css, mod 0s, lint reused, test reused, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
