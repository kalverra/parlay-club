## Done

- Wired `lineContextSignalVsNoise(bet, signals)` into `buildBetLineStory` in `internal/web/research.go` right after `lineContextRoleAndUsage` for player markets so both `GET /research/bet/preview` and `GET /research/bet` emit the neutral **Signal vs. noise** driver.
- Omitted healthy-status `Injury report` rows (`"No designation"`) when `len(drivers) > 5` and raised the driver cap from 5 to 6 so `Signal vs. noise` never crowds out `Matchup rank` or `Weather` on outdoor games.
- Added `TestResearchBetAndPreviewSignalVsNoise` in `internal/web/research_test.go` covering missing `nflverse` data, 3+ weeks with `FFOpportunity` and `CPOE` on both preview and detail endpoints, healthy injury omission, injured 6-driver preservation, and zero badges added to `/research` explorer cards.
- Updated `docs/concepts/slips.md` and `docs/concepts/analyzer.md` to document the **Signal vs. noise** driver within both docs' line budgets (`good-vibes docs lint`: 0 errors).

## Deviations

None.

## Open issues

None. Targeted `go test -short ./internal/web -run "TestResearchBet|TestLineContext"` and `good-vibes docs lint` pass with zero errors.

## Next-phase notes

All tasks in Phase 1 are complete. Ready for full verification checks.

## Commit

feat(research): show Signal vs. noise driver in bet research

Expose recency-weighted actual vs. expected opportunity and QB CPOE from cached nflverse weeks inside both bet previews and detailed research pages without crowding out matchup or weather context.
