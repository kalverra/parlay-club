# Task 3: Compute `RUSH_REC_YDS` from rushing + receiving yards

## Done

- `espn/gamelog.go` now emits a `RUSH_REC_YDS` series whenever either rushing or receiving yard columns exist, summing
  `statOrZero(rushYds) + statOrZero(recYds)` per game so a single missing column counts as zero.
- `grader.PlayerMarketStat` returns `RushingYards + ReceivingYards` for `RUSH_REC_YDS`, which also feeds
  `progress.EvaluateLeg` through the existing player-prop path.
- `progress/propSpecs` gains `RUSH_REC_YDS` at `cv: 0.40`, `monotonic: false`, `unit: "yds"`, so live progress can drop
  on negative plays and never settles early.
- `eval/replay.go` adds the market to the nflverse L5 fallback game logs as `RushYds + RecYds`.
- Tests cover positive, zero, negative-yard, combine-one-column-only, push, void, and missing-input cases in gamelog,
  grader, progress, and replay.

## Deviations

- The design named the replay helper `buildPlayerGameLog`; the real function is `buildNFLversePlayerGames`. Corrected the
  approach line in `design.md` in place. No behavior change.

## Open issues

None.

## Next-phase notes

- Phase 3 must add `RUSH_REC_YDS` to the analyzer, board, modelv2, and web switches; nothing in this task touches those
  seams, so the market still grades and tracks live but has no analyzer rules or UI surface yet.
- `docs/reference/data-sources.md` still needs the ESPN game-log market list entry; that is the next task in this phase.
- Progress uses `cv: 0.40` for this market. If phase 3's analyzer variance assumptions differ, keep the two in mind
  together, but the live-progress spec is independent of the model artifact.

## Commit

Add rush plus rec yards to game logs and grading

The new market needs a reproducible stat everywhere the app reads player history or settles a slip, otherwise it only
exists at ingest. Game logs, box-score grading, live progress, and replay now all derive the same combined scrimmage
yardage from the two component columns.
