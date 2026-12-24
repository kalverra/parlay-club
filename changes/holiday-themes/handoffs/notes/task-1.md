# Task 1: Christmas holiday dates, lookup, theme, and tests

## Done

- Added `HolidayOn` for the December 15–26 Eastern Christmas window with `christmas-YYYY` keys, `WithHoliday` request middleware, and the `ThemeChoice` lookup result carrying the shown theme, saved pick, and active holiday.
- `ThemeFromRequest` now shows the holiday unless `pc_holiday_off` names its key, keeps `pc_theme` limited to the three permanent themes, and wraps the whole server in `cmd/server` so sign-in and shared slips get the holiday too.
- Added the Christmas theme tokens, Christmas theme metadata, and the CSS-only string-light row under the header, with all semantic win/loss/grade/chance/mode tokens copied from Paper & Turf.
- Added date boundary tests, lookup and forged-cookie tests, a server test across sign-in/shared slip/groups/slip/Research/Pick-Em, shared token-parity tests, contrast tests, and a string-lights CSS test; regenerated `web/static/app.css`.

## Deviations

None.

## Open issues

- `ThemeColor` uses the bar red `#7f1d1d`; unspecified neutral tokens (`--page-muted`, chrome muted/border, subtle ink, lines, `--accent-soft`) were chosen to match the given colors and pass 4.5:1 contrast.
- Thanksgiving dates remain for Phase 2, including the November 1 Thursday/Friday year cases.

## Next-phase notes

- Task 2: the layout can read `.Theme.Holiday.Key`, `.Theme.Holiday.Theme`, `.Theme.Active`, and `.Theme.Saved`; `pc_holiday_off` already has server-side support via `web.HolidayOffCookie`, and the holiday remains in `ThemeChoice.Holiday` even when switched off so the button can still offer it.
- Task 3: `WithHoliday(now)` currently takes only the clock; add the preview hook by extending or wrapping it. `HolidayOn` only knows Christmas until Phase 2.
- Phase 2: add `thanksgiving` to `testThemeIDs`, the contrast test's `holidayThemes` list, `HolidayOn`, CSS tokens, and the themes table docs.

## Commit

feat(themes): add Christmas holiday theme

Show the Christmas theme across every page during its December window without a flash while preserving the browser's saved pick. The lookup and middleware keep permanent theme cookies separate from holiday themes, and the CSS-only string lights decorate the header without adding height or taps.
