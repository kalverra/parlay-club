# Phase 4: Phase 4: Real-line export and gate writer in the eval suite

## Done

### Task 10: Add `cmd/eval --export-lines <path>`. - Market-mode replay emits per-book JSONL rows: price, opposite price at the same line, `FairRef`, graded result, `fetched_at` before kickoff, and archive key and hash. - Report joined and dropped counts. - Tests use a fixture archive, including a post-kickoff snapshot that must be ignored.

- Added `analyzer.ResolveFairRef` and JSON tags on `analyzer.FairRef` (`internal/analyzer/grade.go`, `internal/analyzer/grade_v2.go`).
- Extended pre-kickoff archive odds loading in `internal/eval/replay.go` to retain `archive_key`, `archive_hash`, `fetched_at`, and resolved `playerID` (`espn_id`) without duplicating snapshot loading.
- Added `eval.ExportMarketLines`, `eval.ExportedLine`, and `eval.ExportLinesSummary` in `internal/eval/export.go` to emit per-book JSONL rows with `price`, `opposite_price` at the same line, `fair_ref`, graded `result` (`hit`/`miss`/`push` + `push` flag), pre-kickoff `fetched_at`, archive provenance, and joined/dropped counts.
- Added `cmd/eval --export-lines <path>` in `cmd/eval/main.go` (requiring `--db` and `--mode market`) with atomic file output and joined/dropped summary reporting.
- Added fixture-archive tests in `internal/eval/export_test.go` and CLI tests in `cmd/eval/main_test.go` verifying post-kickoff snapshots are ignored.

### Task 11: Add `cmd/eval --write-gates <path>`. - Run the gated-blend engine variant over weeks strictly after the artifact's `CalWeeks` and write per-market `MarketGate` entries with provenance and the artifact hash. - Refuse overlapping or empty week ranges. - Add provenance (data source, samples, weeks, books) to every `SuiteReport` section and show it in Grading Results. - Tests: overlap refusal, the under-250 result, and report provenance rendering.

- Added `ArtifactBundle.CalWeeks`, `DistModelArtifact.Provenance`, `MarketCalWeeks`, `AllCalWeeks`, `FormatGateWeek`, and `ValidateEvalWeeksAfterCalWeeks` in `internal/modelv2/artifact.go` and `internal/modelv2/gates.go`.
- Added `eval.EvaluateGates` in `internal/eval/gates.go` and `cmd/eval --write-gates <path>` in `cmd/eval/main.go`, running the gated-blend `EngineV2` variant over weeks strictly after the artifact's `CalWeeks`, refusing empty or overlapping week ranges, and writing `gates.json` with per-market `MarketGate` entries, provenance, and `ArtifactSHA256`.
- Added `DataSource` and `Books` tracking to `eval.ReplayDataset` (`internal/eval/types.go`, `internal/eval/replay.go`) and `Provenance` to `SuiteReport`, `Report`, `CalibrationMetrics`, `MarketExplanationMetrics`, `MarketBeatingMetrics`, and `DiffReport` (`internal/eval/metrics.go`).
- Rendered provenance in `cmd/eval` text/markdown outputs (`cmd/eval/main.go`) and across Grading Results sections (`internal/web/eval_results.go`, `web/templates/analyzer_results.html`).
- Added tests for overlap/empty-range refusal, under-250 `Passed=false` gate output, `SuiteReport` provenance, and Grading Results provenance rendering (`internal/eval/gates_test.go`, `cmd/eval/main_test.go`, `internal/web/eval_results_test.go`).

### Task 12: Docs: update `docs/guides/local-dev.md` (offline grading evals) with the export → train → gate workflow and `mise run eval-prod` flags. Update the evals ADR-linked concept text in `docs/concepts/analyzer.md`.

- Updated `docs/guides/local-dev.md` under Offline grading evals with `mise run eval-prod` flags (`--mode`, `--season`, `--from-week`, `--to-week`, `--format`, `--export-lines`, `--write-gates`) and the export → train → gate workflow while keeping the guide within its line budget.
- Updated the `Offline evals and engine comparison` section of `docs/concepts/analyzer.md` to document suite provenance in Grading Results (`/docs/evals`), `--export-lines`, and `--write-gates` over weeks strictly after `CalWeeks`.
- Verified `good-vibes docs lint` passes with `0 error(s)` and refreshed `docs/llms.txt` via `good-vibes docs index`.

## Deviations

None.

## Open issues

### Task 12

- Phase 5 (`ml/export.py --real-lines`) has not landed yet, so the train step in `docs/guides/local-dev.md` documents `mise run train-v2` without `--real-lines`; Phase 5 should add `--real-lines` to the workflow example when it lands.

## Next-phase notes

### Task 10

- Each `ExportedLine` JSONL row carries `season`, `week`, `week_type`, `game_id`, `kickoff`, `fetched_at`, `market`, `espn_id`, `player_name`, `team`, `side`, `line`, `book`, `price`, `opposite_price`, `fair_ref`, `result` (`"hit"`, `"miss"`, `"push"`), `push`, `archive_key`, and `archive_hash`.
- Player-market rows without a resolved `espn_id` are dropped and counted under `drop_reasons["missing_player_id"]`.

### Task 11

- `ArtifactBundle` and `DistModelArtifact` now support optional `cal_weeks` and `provenance` fields so the Python export and post-retrain `--write-gates` runs can enforce strictly-after `CalWeeks` windows.

### Task 12

- Phase 5 can extend the export → train → gate snippet in `docs/guides/local-dev.md` with `--real-lines` once `ml/export.py` accepts it.

## Files touched

- `cmd/eval/main.go`
- `cmd/eval/main_test.go`
- `docs/concepts/analyzer.md`
- `docs/guides/local-dev.md`
- `docs/llms.txt`
- `internal/analyzer/grade.go`
- `internal/analyzer/grade_v2.go`
- `internal/eval/export.go`
- `internal/eval/export_test.go`
- `internal/eval/gates.go`
- `internal/eval/gates_test.go`
- `internal/eval/metrics.go`
- `internal/eval/replay.go`
- `internal/eval/types.go`
- `internal/modelv2/artifact.go`
- `internal/modelv2/gates.go`
- `internal/web/eval_results.go`
- `internal/web/eval_results_test.go`
- `web/templates/analyzer_results.html`

## Run log

- Mode: 
- Checkpoints: task-10, task-11, task-12
- Verify: verify passed: test 11.6s; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
