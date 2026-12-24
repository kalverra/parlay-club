# Task 2: Holiday theme button, off cookie, catalog test, and theme docs

## Done

- The header theme button now carries `data-theme-saved`, `data-holiday-key`, and `data-holiday-theme`, so `app.js` can add the active holiday to its cycling catalog only when the layout reports one.
- `app.js` handles the off/on cycle: the first tap away from a holiday shows the saved pick and writes `pc_holiday_off` for 30 days without touching `pc_theme`; cycling past 90s Almanac enters the holiday and clears `pc_holiday_off`; a cycled-in holiday moves to Paper & Turf on the next tap instead of bouncing back to Almanac.
- Cookie writing moved out of `applyTheme` into the cycle logic so holiday themes never land in `pc_theme`, while permanent picks keep the one-year cookie and same path/Secure flags.
- Added a Go catalog match test comparing `themeCatalog` and `holidayThemeCatalog` in `app.js` against the server allowlist (IDs, labels, short labels, color schemes, and theme colors), plus a layout test for the holiday data attributes.
- Updated the Themes section of `docs/reference/routes.md` with the holiday row, `pc_holiday_off`, the button data attributes, and the cycling/cookie rules.

## Deviations

None.

## Open issues

- None.

## Next-phase notes

- Task 3: preview should extend or wrap `WithHoliday(now)`; the layout and button need no changes once `ThemeFromRequest` reports the previewed holiday.
- Phase 2: add the Thanksgiving holiday to `HolidayOn`, CSS tokens, `holidayThemeCatalog` in `app.js`, `testThemeIDs`, and the contrast test's `holidayThemes` list, then add its row to the themes table in `docs/reference/routes.md`; the catalog and token/contrast tests will cover it once its names match.

## Commit

feat(theme): cycle holiday themes off and on

Let people dismiss a holiday theme with one tap and cycle it back on without losing their saved pick. The holiday stays a temporary server-driven theme while the button persists only the off key, keeping holiday IDs out of `pc_theme`.
