# Phase 3: Phase 3: Calibrate tickets

## Done

### Task 6: Add the same-game and cross-game samplers, `TicketCalibration`, and its place on…

- Added `internal/eval/tickets.go` with its own PCG-seeded same-game and cross-game 2–6 leg samplers by lean (`over`, `under`, `mixed`), distinct-ticket dedupe, no repeated or opposing legs, and same-game `book_refuses` exclusion.
- Added `TicketGap`, `TicketCalibrationRow`, `TicketChanceBucket`, and `TicketCalibration` to `internal/eval/types.go` and `Report.ticket_calibration`: six lean/size rows, 30 chance buckets by lean and scope, leave-one-game-out jackknife intervals, and same-minus-cross excess intervals computed on the difference itself.
- Wired ticket calibration into `EvaluateSlateWithContext` and added tests for skewed independent legs (matching gaps and excess covering zero), tied in-game legs (same-game excess clears zero while the cross-game gap stays put), deterministic JSON across two runs, and Parlay grades staying unchanged.
- Updated the `clusteredError` comment to state that `total` counts each observation once while `byGame` adds cross-game observations to every game they touch.

### Task 7: Add the CLI's `TICKET CALIBRATION` section with its test and a bullet in…

- Added the CLI `TICKET CALIBRATION` section after `PARLAY GRADES`, printing all six lean/size rows with same-game, cross-game, excess gaps and 95% intervals, plus a second table for the 30 chance buckets. Missing intervals print `too few`.
- Added `TestWriteTicketCalibration` and extended the text/JSON report test to cover the new section's placement and fields.
- Added a ticket calibration bullet to `docs/concepts/analyzer.md` and trimmed the pair bullet to stay within the body line budget (335 body lines).
- Ran the production clone snapshot: 20.05s, 1,248,097 bytes (~1.2 MB), 2,504 estimates from 2,915 seen archetypes, 64,438 canonical legs and 59,316 settled legs.
- Done-when numbers on the clone: two-leg all-Under same-game gap +7.2% (95% CI +3.6% to +10.8%), cross-game gap +7.0% (+2.3% to +11.8%), excess +0.2% (-2.6% to +3.0%). Receiving yards over with the same player's receptions over: raw lift +15.37%, shrunk lift +15.29% (95% CI +14.20% to +16.37%). No player prop counted twice in a game: loader duplicate tests pass and the canonical leg count matches the phase-1 merged total.

## Deviations

### Task 6

- Ticket legs also require a decided `Won` or `Lost` result. The loader already drops push, void, and pending legs from the slate; the filter keeps unit fixtures from counting undecided legs as ticket losses.

## Open issues

None.

## Next-phase notes

### Task 6

- `TicketCalibration` JSON: `weeks_evaluated`, `rows`, `buckets`. Rows are ordered lean (`over`, `under`, `mixed`) outer, then size (`2-3`, `4-6`) inner. Buckets are ordered lean, scope (`same`, `cross`), then `0–5%`, `5–10%`, `10–20%`, `20–30%`, `30%+`; each bucket has `min_pct`/`max_pct` in percentage points.
- Row fields are `lean`, `size`, `same`, `cross`, `excess_pct`, `excess_low_pct`, `excess_high_pct`, and `enough`. `TicketGap` fields are `tickets`, `games`, `won`, `expected_pct`, `actual_pct`, `gap_pct`, `low_pct`, `high_pct`, and `enough`; `low_pct`/`high_pct` stay zero when `enough` is false.
- `Enough` on a gap requires at least 20 games and 10 wins; row `enough` requires both same and cross gaps to be enough plus a defined excess interval. Buckets use the same `TicketGap` threshold.
- Ticket sampling uses a separate PCG seed from the Parlay grade sampler, so Parlay grades did not move. `TicketCalibration` is already on `Report` and in `SnapshotVersion = v3`; Phase 4 can read it directly.
- `docs/concepts/analyzer.md` is still 333 body lines; Task 7's ticket calibration bullet needs matching trims.

### Task 7

- Phase 4 can read `Report.TicketCalibration` directly; the CLI renders rows as `lean/size` (`over/2-3`, etc.) and buckets under `TICKET CALIBRATION CHANCE BUCKETS`.
- `docs/concepts/analyzer.md` is now 335 body lines, leaving 5 lines before the 340-line budget.
- The snapshot and text report both ran cleanly against the clone; snapshot output is ~1.25 MB, well under the 3 MB report risk threshold.

## Files touched

- `cmd/eval/main.go`
- `cmd/eval/main_test.go`
- `docs/concepts/analyzer.md`
- `internal/eval/clustered.go`
- `internal/eval/eval.go`
- `internal/eval/tickets.go`
- `internal/eval/tickets_internal_test.go`
- `internal/eval/types.go`

## Run log

- Mode: 
- Checkpoints: task-6, task-7
- Verify: verify passed: gv-fix changed: docs/concepts/analyzer.md, mod 0s, lint 2.2s, test 6.7s, betterleaks 0s; skipped: generate (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
