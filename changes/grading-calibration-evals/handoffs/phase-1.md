# Phase 1: Phase 1: Replay summaries and pure Record Book transparency rollups

## Done

### Task 1: Extend `replay.RecordGrades` in `internal/replay/record.go` to retain per-slip…

- Exported `TicketHoldPct` in `internal/analyzer/parlay.go` by extracting `ticketHoldStats` from `vigStackRow`, exposing the exact vig-stack ticket hold fraction without duplicating or altering scoring math.
- Added `SlipReviewSummary` and `LegReviewSummary` structs and `SlipSummaries` / `LegSummaries` maps to `replay.RecordGrades` in `internal/replay/record.go`, keeping `Slips` and `Legs` unchanged.
- Updated `replay.BuildRecordGrades` to populate `SlipSummaries` (Parlay letter, score, ticket hold, Red/Green lint codes) and `LegSummaries` (price tag, hit-chance probability/band, `NoVig` flag) from `analyzer.ReviewSlip`.
- Added unit tests in `internal/replay/record_test.go` covering `SlipSummaries`, `LegSummaries`, `NoVig` vs. implied hit chance, Red/Green finding codes, and ungraded slip/leg handling.

### Task 2: Add pure `TransparencySummary` aggregation in `internal/record/` rolling up settled…

- Added `TransparencySummary` and `BuildTransparency` in `internal/record/transparency.go` rolling up settled slips and legs from `replay.RecordGrades`.
- Aggregated Parlay grades (`A`–`F`) with slip counts, W-L-P record, Units P/L (active leg odds), average ticket hold %, and Process vs. Outcome quadrant counts (`Clean Hit`, `Tough Beat`, `Total Bailout`, `Book Donation`).
- Aggregated Price tags (`Good Price`, `Fair Price`, `Rip Off`) with decided leg count, hit %, flat-unit Units P/L, ROI %, and average leg odds.
- Aggregated Hit-chance calibration across the 4 `HitChance.Band` buckets (`65%+`, `45–65%`, `25–45%`, `<25%`) with expected vs. actual hit %, plus Red/Clean/Green construction linter buckets and the `LowSample` guard (`< 10` graded slips or `< 20` decided legs).
- Added unit tests in `internal/record/record_test.go` covering empty/ungraded filtering, all four rollup tables, hold averaging, Process vs. Outcome counts, and `LowSample` boundaries.

## Deviations

None.

## Open issues

### Task 1

- `TicketHoldPct` is stored as a decimal fraction (matching `MarketQuote.HoldPct` and `vigStackRow`, e.g. `0.05` for 5%), so `internal/record` and templates should multiply by 100 when formatting percentages.

## Next-phase notes

### Task 1

- Phase 1 task 2 (`internal/record` `TransparencySummary`) can read `SlipSummaries` and `LegSummaries` directly from `replay.RecordGrades` alongside `Slips` and `Legs`.

### Task 2

- Phase 2 (`internal/web/record.go`) should pass the full `replay.RecordGrades` (not just `Slips` and `Legs` maps) into `record.BuildTransparency` and check `TransparencySummary.HasData()` to hide the section when replay grades are absent.
- All `*Pct` fields on `TransparencySummary` (`AvgTicketHoldPct`, `HitPct`, `ROIPct`, `ExpectedHitPct`, `ActualHitPct`) are already scaled to percentage points (`0..100`) and are `*float64` (nil when the denominator is zero).

## Files touched

- `internal/analyzer/parlay.go`
- `internal/record/record_test.go`
- `internal/record/transparency.go`
- `internal/replay/record.go`
- `internal/replay/record_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 400ms, lint reused, test reused; skipped: gv-fix (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
