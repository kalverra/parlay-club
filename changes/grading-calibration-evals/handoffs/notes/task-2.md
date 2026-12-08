## Done

- Added `TransparencySummary` and `BuildTransparency` in `internal/record/transparency.go` rolling up settled slips and legs from `replay.RecordGrades`.
- Aggregated Parlay grades (`A`–`F`) with slip counts, W-L-P record, Units P/L (active leg odds), average ticket hold %, and Process vs. Outcome quadrant counts (`Clean Hit`, `Tough Beat`, `Total Bailout`, `Book Donation`).
- Aggregated Price tags (`Good Price`, `Fair Price`, `Rip Off`) with decided leg count, hit %, flat-unit Units P/L, ROI %, and average leg odds.
- Aggregated Hit-chance calibration across the 4 `HitChance.Band` buckets (`65%+`, `45–65%`, `25–45%`, `<25%`) with expected vs. actual hit %, plus Red/Clean/Green construction linter buckets and the `LowSample` guard (`< 10` graded slips or `< 20` decided legs).
- Added unit tests in `internal/record/record_test.go` covering empty/ungraded filtering, all four rollup tables, hold averaging, Process vs. Outcome counts, and `LowSample` boundaries.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2 (`internal/web/record.go`) should pass the full `replay.RecordGrades` (not just `Slips` and `Legs` maps) into `record.BuildTransparency` and check `TransparencySummary.HasData()` to hide the section when replay grades are absent.
- All `*Pct` fields on `TransparencySummary` (`AvgTicketHoldPct`, `HitPct`, `ROIPct`, `ExpectedHitPct`, `ActualHitPct`) are already scaled to percentage points (`0..100`) and are `*float64` (nil when the denominator is zero).

## Commit

feat(record): add transparency summary rollups

Add pure Record Book transparency aggregation over pre-kickoff replay summaries so the web layer can show how Parlay grades, Price tags, Hit-chance bands, and construction linter findings held up against settled outcomes.
