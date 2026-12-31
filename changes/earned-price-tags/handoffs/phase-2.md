# Phase 2: Phase 2: Make every reader follow the new rule

## Done

### Task 4: Check the board readers (highlights pools, Quick Picks, the Signals `Good Price` tab…

- Changed the balanced and longshot highlight pools to prefer `Good Price`, widen to `Fair Price` to fill, and never emit `Rip Off`; the balanced fit path now filters to Good/Fair as well, and Safe keeps its existing Fair fallback.
- Verified the optimizer, Quick Picks, Signals `Good Price` tab, and explorer tag filter follow the Price tag instead of a score, and updated the highlights strip copy to say Good Price or Fair Price where pools now fall back.
- Removed the score from the glossary `Signal` definition and updated the analyzer docs for Fair fallback highlights; kept `docs/concepts/analyzer.md` within its 340-line concept budget.
- Added tests pinning Fair Price fills and no `Rip Off` output for every highlights risk mode and the fit path, every optimizer mode, Quick Picks, plus tests that the explorer and Signals filters read tags rather than high scores.
- `go test -short ./...` and `good-vibes docs lint` pass; no analyzer docs error remains.

### Task 5: Bump `eval.SnapshotVersion` so no stale market-eval snapshot is served, keep policy…

- Bumped `eval.SnapshotVersion` from `v3` to `v4` so persisted market-eval snapshots with old Price tags are invalidated, and pinned `"v4"` in a test; stale fixture payloads now represent `v3`.
- Pinned that Good Price policy rows still print with zero slips in the text report, the eval report, and the market-eval web page, including a zero-slip Good Price row in the web sample report.
- Confirmed replayed settled slips report the new tags through both `replay.BuildRecordGrades` and the Record Book report: measured positive rows earn `Good Price`, measured hold alone stays `Fair Price`, estimated hold stays `Fair Price`, and heavy chalk stays `Rip Off`.
- Updated the affected eval, replay, and web tests, including the Record Book replay-grade report assertions for `Fair Price`.

## Deviations

None.

## Open issues

### Task 4

- None for this task. The remaining eval snapshot version bump, empty `Good Price` policy rows, and replay/record/web test updates belong to Task 5; the archive before/after measurement belongs to Task 6.

## Next-phase notes

### Task 4

- Task 5 still needs `eval.SnapshotVersion` bumped and pinned, policy rows kept when `Good Price` finds no legs, and replayed settled-slip tag assertions across record/replay/eval/web tests.
- Task 6 should run `go run ./cmd/eval --db <prod clone> --format text` before and after and report tag mix, ROI, Parlay letters, and `Good Price` policy counts, naming any shelf or letter-band follow-up without tuning constants.
- The existing Signals fixture carries three intended `Good Price` rows; the `Good Price` tab copy now stays score-free through the glossary entry.

### Task 5

- Task 6 still needs the before/after archive run (`go run ./cmd/eval --db <prod clone> --format text`), reporting tag mix, per-tag ROI, Parlay letter mix, and `Good Price` policy sample counts, and naming any shelf or Parlay letter-band follow-up without tuning constants.
- The new snapshot version is `v4`; any deploy check that prints or reads `eval/market-eval-<SnapshotVersion>/` will now look under `v4`.

## Files touched

- `GLOSSARY.md`
- `cmd/eval/main_test.go`
- `docs/concepts/analyzer.md`
- `docs/concepts/slips.md`
- `docs/reference/analyzer-rules.md`
- `internal/board/explorer_test.go`
- `internal/board/highlights.go`
- `internal/board/highlights_test.go`
- `internal/board/optimizer_test.go`
- `internal/board/signal_filter_test.go`
- `internal/board/starter_bases_test.go`
- `internal/eval/cache.go`
- `internal/eval/eval_test.go`
- `internal/eval/report_cache_test.go`
- `internal/replay/record_test.go`
- `internal/web/market_eval_test.go`
- `internal/web/record_parts_test.go`
- `internal/web/slips_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: generate 600ms, mod 0s, lint 12s, test 10.6s, betterleaks 100ms; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
