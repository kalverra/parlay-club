## Done

- Extended `internal/web/record.go` with `recordModeVersus`, Versus Record Book view models (`VersusRecordView`, `VersusRecordMemberView`, `VersusRecordSlipView`, `VersusRecordPodiumPillView`, `VersusMemberMatchView`, `VersusMemberLegView`), and `?mode=versus` handling in `recordBook` and `recordMember` via `record.Service.LoadVersusSeason`.
- Updated `web/templates/record.html` with the `Co-Op | Versus | Pick-Em` mode toggle, group vs. House summary cards, phone/desktop Versus leaderboard (Crowns, Cashes, Podiums, Matches, Legs, Units P/L, Dollar P/L), and newest-first graded Versus slip list with winner and podium pills.
- Updated `web/templates/record_member.html` with the `Co-Op | Versus | Pick-Em` mode toggle and per-member Versus summary and newest-first match history (rank, Beat The House / Lost to House / Push pills, combined and hit odds, and leg rows).
- Added handler tests `TestRecordBookVersusEmptyStateAndInvalidSeason` and `TestRecordBookVersusToggleIsolationAndMemberHistory` in `internal/web/record_test.go`.
- Updated `docs/concepts/record-book.md` and `docs/reference/routes.md` to document the `Co-Op | Versus | Pick-Em` toggle and `?mode=versus` views.

## Deviations

None.

## Open issues

None.

## Next-phase notes

All planned tasks in Phase 5 are complete.

## Commit

feat(record): add Versus tab and member history

Add the Co-Op | Versus | Pick-Em toggle and ?mode=versus views to the Record Book and member profile pages so players can track House wins, crowns, cashes, podiums, units, dollar P/L, and per-match leg histories without mixing them into Co-Op totals.
