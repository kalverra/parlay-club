## Done

- Added `BuildGroupConvictionScatter` in `internal/record/conviction.go` with 5-rated-leg per-member and 2-member thresholds, shared rated-leg filtering, solid player-average dots, hollow Vegas dots on the same picks, faint connecting lines, initials, bounded geometry, popovers, and member drill-down links.
- Wired the group scatter into `buildRecordPage` and `web/templates/record_group.html`, rendering **Conviction vs. Vegas** beside **Skill vs. Chalk** in a phone-first responsive grid on the Co-Op `/record` page.
- Added builder tests for thresholds, filtering, averages, dot geometry, copy-Vegas overlap, all-time links, and viewBox bounds, plus handler tests for Co-Op rendering, period scoping, one-member hiding, and Versus omission.
- Updated `docs/concepts/record-book.md` with the group chart and chart table row, and `docs/concepts/slips.md` with the pick reasoning sheet, locking/preservation, warning, slip/tray display, and privacy rules.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `BuildGroupConvictionScatter` takes a `GroupConvictionInput` of `GroupConvictionMember{UserID, Name, Bets}` populated from `report.Book.Leaderboard` and `report.MemberBets`; it is Co-Op only and hidden on Versus and Pick-Em.
- Threshold constants are `MinGroupConvictionPicks` (5) and `MinGroupConvictionMembers` (2).
- The group card uses `data-record-chart="conviction-scatter"` and shares the `sm:grid-cols-2` grid with `skill-chalk` only when both charts show.

## Commit

feat(record): add group conviction scatter

Members can now compare each other's saved estimates against Vegas on the group Record Book, with the same bounded chart geometry and member drill-down links as Skill vs. Chalk.
