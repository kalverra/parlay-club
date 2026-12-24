# Task 4: Thanksgiving holiday dates and theme

## Done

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

## Commit

feat(theme): add Thanksgiving holiday theme

Cover the full football week with a warm harvest palette that switches off and on like Christmas. The date rule is worked out from November's fourth Thursday each year, and the stitched header border decorates the page without adding height or taps.
