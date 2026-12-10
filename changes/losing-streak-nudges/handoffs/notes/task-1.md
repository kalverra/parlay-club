# Task 1: Build deterministic slump-nudge evaluator in analyzer

## Done

- Added `MinSlumpStreak`, `SlumpSlipInput`, `SlumpNudge`, and `BuildSlumpNudge` in `internal/analyzer/slump.go`.
- Implemented active losing-streak counting that resets on `parlay.Won` or `parlay.Push` and tracks winless (`0-N`) season framing.
- Added diagnostic classification over the trailing streak: `Tough Beat` (`A`/`B` majority with zero Red conflicts), fixable construction habits (Red conflicts, `>= 5` average or open-slip legs, bloat / high-hold props, or `C`–`F` fallback), and replay-absent fail-soft.
- Added unit and tone tests in `internal/analyzer/slump_test.go` covering streak resets, winless framing, all habit diagnostics, replay-absent fail-soft, and `assertValueCopy` lecture-word checks.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2 can call `analyzer.BuildSlumpNudge(inputs, len(legs))` from `slipPageData` in `internal/web/slips.go` for open slips (`slip.Status == db.SlipOpen`) and skip `h.loadRecordGrades` when the raw `LOST` streak from `GradedSlipsForGroupSeason` is below `analyzer.MinSlumpStreak`.
- `SlumpNudge.SuggestSafe` is `true` for `Tough Beat` streaks, heavy-leg streaks (`avgLegs >= 5` or `openSlipLegs >= 5`), `C`–`F` streaks, and replay-absent streaks.

## Commit

feat(analyzer): add deterministic slump-nudge evaluator

Groups on a 3+ slip losing streak need a plain-English read on whether
recent losses were clean tough beats or fixable ticket-building habits.
Adding this pure evaluator keeps streak rules and sharp-friend copy in
the analyzer before wiring open-slip UI banners in the next phase.
