# Phase 2: Phase 2: Game logs, live progress, auto-grading, and eval replay

## Done

### Task 3: Compute `RUSH_REC_YDS` from rushing + receiving yards in `internal/ingest/espn/gamelog.go` and `internal/eval/replay.go`, grade `RUSH_REC_YDS` from box scores in `internal/grader/grader.go`, and add `RUSH_REC_YDS` to `internal/progress/props.go`, with unit tests covering positive, zero, negative-yard, and push/void edge cases.

- `espn/gamelog.go` now emits a `RUSH_REC_YDS` series whenever either rushing or receiving yard columns exist, summing
  `statOrZero(rushYds) + statOrZero(recYds)` per game so a single missing column counts as zero.
- `grader.PlayerMarketStat` returns `RushingYards + ReceivingYards` for `RUSH_REC_YDS`, which also feeds
  `progress.EvaluateLeg` through the existing player-prop path.
- `progress/propSpecs` gains `RUSH_REC_YDS` at `cv: 0.40`, `monotonic: false`, `unit: "yds"`, so live progress can drop
  on negative plays and never settles early.
- `eval/replay.go` adds the market to the nflverse L5 fallback game logs as `RushYds + RecYds`.
- Tests cover positive, zero, negative-yard, combine-one-column-only, push, void, and missing-input cases in gamelog,
  grader, progress, and replay.

### Task 4: Docs: add `RUSH_REC_YDS` to the ESPN game log market list in `docs/reference/data-sources.md`.

- `docs/reference/data-sources.md` now lists `RUSH_REC_YDS` among the markets `espn.GameLog` populates, noting it is
  rushing plus receiving yards, emitted whenever either yard column exists, with a missing column counted as zero.

## Deviations

### Task 3

- The design named the replay helper `buildPlayerGameLog`; the real function is `buildNFLversePlayerGames`. Corrected the
  approach line in `design.md` in place. No behavior change.

## Open issues

None.

## Next-phase notes

### Task 3

- Phase 3 must add `RUSH_REC_YDS` to the analyzer, board, modelv2, and web switches; nothing in this task touches those
  seams, so the market still grades and tracks live but has no analyzer rules or UI surface yet.
- `docs/reference/data-sources.md` still needs the ESPN game-log market list entry; that is the next task in this phase.
- Progress uses `cv: 0.40` for this market. If phase 3's analyzer variance assumptions differ, keep the two in mind
  together, but the live-progress spec is independent of the model artifact.

### Task 4

- Phase 3 still owes the analyzer, board, modelv2, and web branches for `RUSH_REC_YDS`. When those land, the same doc's
  analyzer-rules and odds-math references may also need the market; `docs/concepts/slips.md`,
  `docs/reference/odds-math.md`, and `docs/reference/analyzer-rules.md` still mention only the eight original player
  markets (carried over from task 2).
- The alias table in this doc must stay in sync with `propMarketAliases` and `propsMarkets` in
  `internal/ingest/odds/props.go`.

## Files touched

- `docs/reference/data-sources.md`
- `internal/eval/replay.go`
- `internal/eval/replay_test.go`
- `internal/grader/grader.go`
- `internal/grader/grader_test.go`
- `internal/ingest/espn/gamelog.go`
- `internal/ingest/espn/gamelog_test.go`
- `internal/progress/props.go`
- `internal/progress/props_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: test 600ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
