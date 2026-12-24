# Phase 1: Phase 1: Christmas

## Done

### Task 1: Add the holiday dates, `WithHoliday`, `ThemeChoice`, and the Christmas theme with its…

- Added `HolidayOn` for the December 15–26 Eastern Christmas window with `christmas-YYYY` keys, `WithHoliday` request middleware, and the `ThemeChoice` lookup result carrying the shown theme, saved pick, and active holiday.
- `ThemeFromRequest` now shows the holiday unless `pc_holiday_off` names its key, keeps `pc_theme` limited to the three permanent themes, and wraps the whole server in `cmd/server` so sign-in and shared slips get the holiday too.
- Added the Christmas theme tokens, Christmas theme metadata, and the CSS-only string-light row under the header, with all semantic win/loss/grade/chance/mode tokens copied from Paper & Turf.
- Added date boundary tests, lookup and forged-cookie tests, a server test across sign-in/shared slip/groups/slip/Research/Pick-Em, shared token-parity tests, contrast tests, and a string-lights CSS test; regenerated `web/static/app.css`.

### Task 2: Teach the theme button to switch the holiday off and on, with `pc_holiday_off` and the…

- The header theme button now carries `data-theme-saved`, `data-holiday-key`, and `data-holiday-theme`, so `app.js` can add the active holiday to its cycling catalog only when the layout reports one.
- `app.js` handles the off/on cycle: the first tap away from a holiday shows the saved pick and writes `pc_holiday_off` for 30 days without touching `pc_theme`; cycling past 90s Almanac enters the holiday and clears `pc_holiday_off`; a cycled-in holiday moves to Paper & Turf on the next tap instead of bouncing back to Almanac.
- Cookie writing moved out of `applyTheme` into the cycle logic so holiday themes never land in `pc_theme`, while permanent picks keep the one-year cookie and same path/Secure flags.
- Added a Go catalog match test comparing `themeCatalog` and `holidayThemeCatalog` in `app.js` against the server allowlist (IDs, labels, short labels, color schemes, and theme colors), plus a layout test for the holiday data attributes.
- Updated the Themes section of `docs/reference/routes.md` with the holiday row, `pc_holiday_off`, the button data attributes, and the cycling/cookie rules.

### Task 3: Add `HOLIDAY_PREVIEW` with config tests, and document it in `docs/reference/config.md`…

- Added `HOLIDAY_PREVIEW` to `internal/config`, accepting `thanksgiving` or `christmas` after trimming whitespace, rejecting unknown values, and rejecting any value in prod.
- Added `WithHolidayPreview(now, preview)` in `internal/web`, with `WithHoliday(now)` delegating to it; a valid holiday preview forces that holiday keyed to the current Eastern year on every request, while empty or unknown previews fall back to the calendar window.
- Wired `cmd/server` to call `WithHolidayPreview(appNow, cfg.HolidayPreview)`, so previews work in dev and sandbox and the sandbox scenario clock supplies the year.
- Added config tests for both values in dev and sandbox, unknown values, and prod rejection, plus web middleware tests for forced preview, empty/unknown fallback, and ignoring permanent theme names.
- Documented `HOLIDAY_PREVIEW` in `docs/reference/config.md` (variable table, behavior, rejected values) and `docs/guides/local-dev.md` (dev and sandbox commands plus how to dismiss and restore the preview).

## Deviations

None.

## Open issues

### Task 1

- `ThemeColor` uses the bar red `#7f1d1d`; unspecified neutral tokens (`--page-muted`, chrome muted/border, subtle ink, lines, `--accent-soft`) were chosen to match the given colors and pass 4.5:1 contrast.
- Thanksgiving dates remain for Phase 2, including the November 1 Thursday/Friday year cases.

### Task 2

- None.

### Task 3

- `HOLIDAY_PREVIEW=thanksgiving` is accepted by config now as the design specifies, but until Phase 2 adds the Thanksgiving theme to the allowlist, the preview middleware ignores it and falls back to the calendar. It starts working once Phase 2 registers the theme.

## Next-phase notes

### Task 1

- Task 2: the layout can read `.Theme.Holiday.Key`, `.Theme.Holiday.Theme`, `.Theme.Active`, and `.Theme.Saved`; `pc_holiday_off` already has server-side support via `web.HolidayOffCookie`, and the holiday remains in `ThemeChoice.Holiday` even when switched off so the button can still offer it.
- Task 3: `WithHoliday(now)` currently takes only the clock; add the preview hook by extending or wrapping it. `HolidayOn` only knows Christmas until Phase 2.
- Phase 2: add `thanksgiving` to `testThemeIDs`, the contrast test's `holidayThemes` list, `HolidayOn`, CSS tokens, and the themes table docs.

### Task 2

- Task 3: preview should extend or wrap `WithHoliday(now)`; the layout and button need no changes once `ThemeFromRequest` reports the previewed holiday.
- Phase 2: add the Thanksgiving holiday to `HolidayOn`, CSS tokens, `holidayThemeCatalog` in `app.js`, `testThemeIDs`, and the contrast test's `holidayThemes` list, then add its row to the themes table in `docs/reference/routes.md`; the catalog and token/contrast tests will cover it once its names match.

### Task 3

- Phase 2: add the Thanksgiving theme to `allowedThemes` and `HolidayOn`; `previewHoliday` already derives the key (`thanksgiving-YYYY`) and theme ID (`thanksgiving`) generically, so no preview code changes are needed.
- `HOLIDAY_PREVIEW` works with `SUNDAY_SANDBOX=1`; the previewed holiday uses the sandbox scenario clock's Eastern year for its key.

## Files touched

- `cmd/server/holiday_test.go`
- `cmd/server/main.go`
- `cmd/server/sandbox.go`
- `docs/guides/local-dev.md`
- `docs/llms.txt`
- `docs/reference/config.md`
- `docs/reference/routes.md`
- `internal/auth/handlers.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/groups/handlers.go`
- `internal/web/layout_test.go`
- `internal/web/page.go`
- `internal/web/pickem.go`
- `internal/web/research.go`
- `internal/web/share.go`
- `internal/web/slips.go`
- `internal/web/theme.go`
- `internal/web/theme_test.go`
- `internal/web/theme_unit_test.go`
- `web/embed_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/tailwind/input.css`
- `web/templates/layout.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: gv-fix reused, changed: docs/llms.txt, docs/reference/config.md, generate 400ms, mod 0s, lint reused, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
