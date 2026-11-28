## Done

- Added `analyzer.ResolveFairRef` and JSON tags on `analyzer.FairRef` (`internal/analyzer/grade.go`, `internal/analyzer/grade_v2.go`).
- Extended pre-kickoff archive odds loading in `internal/eval/replay.go` to retain `archive_key`, `archive_hash`, `fetched_at`, and resolved `playerID` (`espn_id`) without duplicating snapshot loading.
- Added `eval.ExportMarketLines`, `eval.ExportedLine`, and `eval.ExportLinesSummary` in `internal/eval/export.go` to emit per-book JSONL rows with `price`, `opposite_price` at the same line, `fair_ref`, graded `result` (`hit`/`miss`/`push` + `push` flag), pre-kickoff `fetched_at`, archive provenance, and joined/dropped counts.
- Added `cmd/eval --export-lines <path>` in `cmd/eval/main.go` (requiring `--db` and `--mode market`) with atomic file output and joined/dropped summary reporting.
- Added fixture-archive tests in `internal/eval/export_test.go` and CLI tests in `cmd/eval/main_test.go` verifying post-kickoff snapshots are ignored.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Each `ExportedLine` JSONL row carries `season`, `week`, `week_type`, `game_id`, `kickoff`, `fetched_at`, `market`, `espn_id`, `player_name`, `team`, `side`, `line`, `book`, `price`, `opposite_price`, `fair_ref`, `result` (`"hit"`, `"miss"`, `"push"`), `push`, `archive_key`, and `archive_hash`.
- Player-market rows without a resolved `espn_id` are dropped and counted under `drop_reasons["missing_player_id"]`.

## Commit

Add cmd/eval --export-lines for pre-kickoff JSONL export

Emit per-book pre-kickoff odds rows with opposite prices, FairRef, graded
outcomes, and archive provenance so offline training and calibration can consume
real archived lines without post-kickoff leakage.
