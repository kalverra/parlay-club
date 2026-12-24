# Task 6 handoff

## Done

- Added a shared `mode-log-emblem` partial and switched Recent Slips on `week.html`, Graded slips on `record.html`, and Graded Versus slips on `record.html` to divided Match Log cards with fixed-width `1P` / `CO` / `VS` log emblems and outcome stamps.
- Added `Mode` and `UnitsPL` to graded slip views plus Versus outcome stamp fields (`HOUSE`, `PUSH`, `1ST / N`), deriving Co-Op `1P` vs `CO` modes from active group membership and slip membership.
- Recent Slips now carry `ModePresentation` and use actual slip member counts so single-member slips in multi-person groups show `1P`.
- Updated `docs/concepts/slips.md` for the arcade mode visual system and Match Log presentation, and synced `docs/concepts/record-book.md` to the new graded lists.
- Added `TestRecordAndWeekMatchLogEmblemsAndOutcomeStamps` covering the week Recent Slips log, Record Book Graded slips log, and Graded Versus slips log.
- Extracted recent-slip member count loading into `recentSlipMemberCounts` so `groupWeek` stays under the gocyclo limit.

## Deviations

- None.

## Open issues

- `ScheduleView` still uses legacy `ModeBadge` / `ModeClass` fields on recurring schedules in `week.html`; Task 6 only upgraded Recent Slips and Record Book histories.
- `recordSlipModes` adds one `SlipMembers` query per graded Co-Op slip on `/record` to derive accurate `1P` vs `CO` modes.
- `docs/concepts/record-book.md` was also updated beyond the named `slips.md` so the concept doc matches the new Match Log markup.

## Next-phase notes

- `mode-log-emblem` uses `ModePresentation.LogCode`; Task 5's `mode-emblem` partial remains for full-code banners and rails.
- Record Book graded Versus rows keep the podium pills and `Winner: ...` line while adding the right-aligned outcome stamp.
- `good-vibes docs lint` has zero errors after the doc updates (existing unrelated warnings remain).

## Commit

feat: add arcade match log emblems

Recent slips and Record Book histories now read as one aligned match log, giving each slip a fixed-width mode emblem and crisp outcome stamp across all three themes.
