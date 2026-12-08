## Done

- Exported `TicketHoldPct` in `internal/analyzer/parlay.go` by extracting `ticketHoldStats` from `vigStackRow`, exposing the exact vig-stack ticket hold fraction without duplicating or altering scoring math.
- Added `SlipReviewSummary` and `LegReviewSummary` structs and `SlipSummaries` / `LegSummaries` maps to `replay.RecordGrades` in `internal/replay/record.go`, keeping `Slips` and `Legs` unchanged.
- Updated `replay.BuildRecordGrades` to populate `SlipSummaries` (Parlay letter, score, ticket hold, Red/Green lint codes) and `LegSummaries` (price tag, hit-chance probability/band, `NoVig` flag) from `analyzer.ReviewSlip`.
- Added unit tests in `internal/replay/record_test.go` covering `SlipSummaries`, `LegSummaries`, `NoVig` vs. implied hit chance, Red/Green finding codes, and ungraded slip/leg handling.

## Deviations

None.

## Open issues

- `TicketHoldPct` is stored as a decimal fraction (matching `MarketQuote.HoldPct` and `vigStackRow`, e.g. `0.05` for 5%), so `internal/record` and templates should multiply by 100 when formatting percentages.

## Next-phase notes

- Phase 1 task 2 (`internal/record` `TransparencySummary`) can read `SlipSummaries` and `LegSummaries` directly from `replay.RecordGrades` alongside `Slips` and `Legs`.

## Commit

feat(replay): retain slip and leg review summaries in RecordGrades

Record Book transparency needs ticket hold, Red/Green lint codes, and leg hit-chance snapshots from pre-kickoff replay without re-running ReviewSlip in the web layer. Retaining these summaries in BuildRecordGrades preserves existing Slips and Legs maps while exposing the full replay context.
