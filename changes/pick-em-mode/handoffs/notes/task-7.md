## Done

- Added `POST /pickem/to-slip` in `internal/web/pickem.go` (`toSlip`) to validate 1–5 upcoming unlocked Pick-Em picks, reuse `nextSlipName` for `"Week N Pick-Em"` (`#2`, `#3`, ...), create an `OPEN` `SlateScopeCustom` slip via `CreateSlipWithGames`, add one `ML` leg per pick via `Slips.AddLegs` priced from cached odds (home book, then FanDuel, DraftKings, any cached ML price, or `-110` fallback), sync reminders best-effort, and redirect via `HX-Redirect` or `303 See Other` to `/slips/{id}`.
- Added the `pickem-to-slip` partial and `<dialog id="pickem-to-slip-dialog">` in `web/templates/pickem.html` (pre-selecting up to 5 upcoming picks) with OOB updates inside `pickem-card-swap` so the button and list stay current after HTMX picks and clears.
- Wired `[data-open-pickem-slip]`, `[data-close-pickem-slip]`, and backdrop click handling in `web/static/app.js`.
- Added handler tests `TestPickEmToSlipCreatesCustomSlipWithMLLegsAndDuplicateName` and `TestPickEmToSlipRejectsInvalidCountsAndLockedGames` in `internal/web/pickem_test.go`.
- Updated `docs/concepts/pick-em.md` and `docs/reference/routes.md` to document the opt-in slip hand-off and `POST /pickem/to-slip`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

All Pick-Em design phases are complete; the change is ready for final verification and close-out.
