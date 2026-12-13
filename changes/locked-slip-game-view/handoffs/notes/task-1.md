# Task 1 Notes

## Done

- Added `LockedGameGroup`, `SlipView.LockedGames`, `SlipView.LegCount`, and `LegView.OwnerFirstName` in `internal/web/slips.go`, plus `buildLockedGames` to group pre-kickoff locked slip legs by game in ascending kickoff order with unlinked legs in a trailing `"Other legs"` group and game-line markets (`SPREAD`, `TOTAL`, `MONEYLINE`, `ML`, `TEAM_TOTAL`) sorted ahead of player props.
- Updated the pre-kickoff locked `#slip-panel` card in `web/templates/partials.html` to iterate `.Slip.LockedGames` with matchup logos, kickoff `<time>` headers, `#slip-leg-{{.ID}}` anchors, leading odds, and compact `h-5 w-5` picker avatar + `OwnerFirstName` attribution.
- Added unit tests (`TestBuildLockedGamesSortingAndOtherLegs` in `internal/web/slips_unit_test.go`) and handler tests (`TestLockedSlipGroupsByGameInKickoffOrder` in `internal/web/slips_test.go`) covering full-page and panel renders, kickoff ordering, game-line-first ordering, and open-slip regression.

## Deviations

- Placed the `buildLockedGames` unit test in `internal/web/slips_unit_test.go` (`package web`) rather than `internal/web/slips_test.go` (`package web_test`) so `buildLockedGames` could remain unexported.

## Open issues

- None.

## Next-phase notes

- Phase 1 Task 2 can now use `SlipView.LegCount` for the `N legs · M members` subline and trim the remaining header/research-pill chrome in `web/templates/partials.html`.
- `LockedGameGroup` and `LegView` are ready for Phase 3 to attach `LegDriftView` right beside `.Selection` inside the locked leg top row.

## Commit

feat(web): group pre-kickoff locked slips by game

Grouping locked slips by game in kickoff order lets members scan the slate as games start instead of hunting across member sections. Keeping each leg anchor and compact picker attribution preserves construction lint links and attribution at phone width.
