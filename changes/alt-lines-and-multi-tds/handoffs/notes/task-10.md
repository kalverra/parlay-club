# Task 10

## Done

- Persisted `is_alt` through `legFromValues` (`POST /slips/{id}/legs`, `PUT /legs/{id}`, and `POST /slips/{id}/legs/batch`), `GET /bets/add-sheet` (`BetAddSheetView.IsAlt` and `betAddSheetHref`), and `research_bet.html` add/related forms, plus added `td_tier` (`Anytime TD (1+)`, `2+ TDs`, `3+ TDs`) and an `Alt line` checkbox to `leg-form` (`web/templates/partials.html`, `internal/web/slips.go`).
- Confirmed `isProtectionEligibleLeg` (`internal/web/protection.go`) covers `OVER` alt player props and `2+` / `3+` TDs (`ANYTIME_TD` + `YES`), and added unit tests in `internal/web/market_wiring_unit_test.go`.
- Added optional `line` query param handling to `/research/bet` and `/research/bet/preview` (`internal/web/research.go`), passing exact `line` for `is_alt` rows/legs across pick board, Player Lines, slip hub, tray, and previews while keeping primary links line-free, resolving via `BuildDualBookWithAlts`, and filtering "Compare all N books" (`buildBetPricing`) to the exact line.
- Updated `docs/concepts/slips.md` and `docs/concepts/export.md` (passing `good-vibes docs lint` with 0 errors), added handler tests in `internal/web/slips_test.go` and `internal/web/research_test.go`, and verified `good-vibes verify lint` and `good-vibes verify test`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

All Phase 5 tasks are complete.

## Commit

feat(web): persist alt/multi-TD legs and exact-line bet research

Alt and 2+/3+ TD legs now persist is_alt across all leg forms, batch adds, and add-to-slip sheets, and link to exact-line Bet Research views and all-book comparisons without altering line-free primary URLs.
