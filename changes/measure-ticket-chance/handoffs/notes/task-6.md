# Task 6 note

## Done

- Added `internal/eval/tickets.go` with its own PCG-seeded same-game and cross-game 2–6 leg samplers by lean (`over`, `under`, `mixed`), distinct-ticket dedupe, no repeated or opposing legs, and same-game `book_refuses` exclusion.
- Added `TicketGap`, `TicketCalibrationRow`, `TicketChanceBucket`, and `TicketCalibration` to `internal/eval/types.go` and `Report.ticket_calibration`: six lean/size rows, 30 chance buckets by lean and scope, leave-one-game-out jackknife intervals, and same-minus-cross excess intervals computed on the difference itself.
- Wired ticket calibration into `EvaluateSlateWithContext` and added tests for skewed independent legs (matching gaps and excess covering zero), tied in-game legs (same-game excess clears zero while the cross-game gap stays put), deterministic JSON across two runs, and Parlay grades staying unchanged.
- Updated the `clusteredError` comment to state that `total` counts each observation once while `byGame` adds cross-game observations to every game they touch.

## Deviations

- Ticket legs also require a decided `Won` or `Lost` result. The loader already drops push, void, and pending legs from the slate; the filter keeps unit fixtures from counting undecided legs as ticket losses.

## Open issues

None.

## Next-phase notes

- `TicketCalibration` JSON: `weeks_evaluated`, `rows`, `buckets`. Rows are ordered lean (`over`, `under`, `mixed`) outer, then size (`2-3`, `4-6`) inner. Buckets are ordered lean, scope (`same`, `cross`), then `0–5%`, `5–10%`, `10–20%`, `20–30%`, `30%+`; each bucket has `min_pct`/`max_pct` in percentage points.
- Row fields are `lean`, `size`, `same`, `cross`, `excess_pct`, `excess_low_pct`, `excess_high_pct`, and `enough`. `TicketGap` fields are `tickets`, `games`, `won`, `expected_pct`, `actual_pct`, `gap_pct`, `low_pct`, `high_pct`, and `enough`; `low_pct`/`high_pct` stay zero when `enough` is false.
- `Enough` on a gap requires at least 20 games and 10 wins; row `enough` requires both same and cross gaps to be enough plus a defined excess interval. Buckets use the same `TicketGap` threshold.
- Ticket sampling uses a separate PCG seed from the Parlay grade sampler, so Parlay grades did not move. `TicketCalibration` is already on `Report` and in `SnapshotVersion = v3`; Phase 4 can read it directly.
- `docs/concepts/analyzer.md` is still 333 body lines; Task 7's ticket calibration bullet needs matching trims.

## Commit

feat(eval): calibrate synthetic tickets

Same-game and cross-game practice tickets now compare predicted with actual hit rates so the report can separate leg bias from what sharing a game explains.
