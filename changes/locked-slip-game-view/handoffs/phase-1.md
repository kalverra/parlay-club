# Phase 1: Phase 1: Game-grouped locked legs and header decluttering

## Done

### Task 1: Add `LockedGameGroup` (`LockedGames` and `LegCount` on `SlipView`, `OwnerFirstName` on…

- Added `LockedGameGroup`, `SlipView.LockedGames`, `SlipView.LegCount`, and `LegView.OwnerFirstName` in `internal/web/slips.go`, plus `buildLockedGames` to group pre-kickoff locked slip legs by game in ascending kickoff order with unlinked legs in a trailing `"Other legs"` group and game-line markets (`SPREAD`, `TOTAL`, `MONEYLINE`, `ML`, `TEAM_TOTAL`) sorted ahead of player props.
- Updated the pre-kickoff locked `#slip-panel` card in `web/templates/partials.html` to iterate `.Slip.LockedGames` with matchup logos, kickoff `<time>` headers, `#slip-leg-{{.ID}}` anchors, leading odds, and compact `h-5 w-5` picker avatar + `OwnerFirstName` attribution.
- Added unit tests (`TestBuildLockedGamesSortingAndOtherLegs` in `internal/web/slips_unit_test.go`) and handler tests (`TestLockedSlipGroupsByGameInKickoffOrder` in `internal/web/slips_test.go`) covering full-page and panel renders, kickoff ordering, game-line-first ordering, and open-slip regression.

### Task 2: Trim pre-lock header and leg chrome on the locked `#slip-panel` in…

- Folded the pre-kickoff locked `RiskVotes` result into a compact header badge (`data-risk-vote`, `data-risk-resolved`, `aria-label="Final slip risk vote"`) in `web/templates/partials.html`, omitting it when unvoted and removing the full-width `Slip risk vibe` bar.
- Updated the locked `#slip-panel` header subline to `N legs · M members` (with singular/plural handling) and moved single-slip `+ New slip` into the `⋯` overflow menu.
- Switched locked `Research` controls in `web/templates/partials.html` to `"Pill" false`.
- Updated `internal/web/slips_test.go` and `internal/web/next_test.go` to assert the header subline, overflow `+ New slip`, voted/unvoted risk badge behavior, and non-pill `Research` controls.
- Updated `docs/concepts/slips.md` to match the decluttered pre-kickoff locked card header, overflow menu, and risk-vibe badge.

## Deviations

### Task 1

- Placed the `buildLockedGames` unit test in `internal/web/slips_unit_test.go` (`package web`) rather than `internal/web/slips_test.go` (`package web_test`) so `buildLockedGames` could remain unexported.

## Open issues

### Task 1

- None.

## Next-phase notes

### Task 1

- Phase 1 Task 2 can now use `SlipView.LegCount` for the `N legs · M members` subline and trim the remaining header/research-pill chrome in `web/templates/partials.html`.
- `LockedGameGroup` and `LegView` are ready for Phase 3 to attach `LegDriftView` right beside `.Selection` inside the locked leg top row.

### Task 2

- Phase 2 can add `original_line` to `legs` and `syncUnplacedLegLines` without further header or leg-chrome changes.
- Phase 3 will attach `LegDriftView` beside `.Selection` in the locked leg rows and declutter the inline `#slip-export` footer.

## Files touched

- `docs/concepts/slips.md`
- `internal/sandbox/snapshots_test.go`
- `internal/web/next_test.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `internal/web/slips_unit_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix changed: docs/concepts/slips.md, generate 400ms, format 5s, lint 3s, test reused; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
