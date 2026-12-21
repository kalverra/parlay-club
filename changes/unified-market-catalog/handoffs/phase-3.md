# Phase 3: Phase 3: Migrate `internal/analyzer` and `internal/progress`

## Done

### Task 5: Migrate `internal/analyzer/rules.go` and `internal/analyzer/combo_rules.go` to…

- Aliased all 28 `market*` constants in `internal/analyzer/rules.go` to `internal/market` constants, delegated `MatchupDefenseRank` to `market.DefenseEPASplit`, delegated `marketLabel` to `market.ShortLabel` (removing the `internal/db` import), and removed the stale `isPlayerPropMarket` helper.
- Replaced `isComboPlayerPropMarket` in `internal/analyzer/combo_rules.go` with `market.IsPlayer` so duplicate selection, duplicate player milestone, and opposite-side checks cover all 23 player prop markets.
- Added `TestCheckComboConflict_PreviouslyMissedPlayerProps` in `internal/analyzer/combo_rules_test.go` covering duplicate selection, duplicate player milestone, and opposite-side Over/Under findings across all 14 previously missed player prop markets.
- Verified `go test ./internal/analyzer/...` passes with zero regressions.

### Task 6: Migrate `propSegmentUnit` and market checks in `internal/progress/props.go` to…

- Replaced local `propSegmentUnit` in `internal/progress/props.go` with `market.ProgressSegmentUnit`.
- Replaced hardcoded market string literals in `propSpecs`, `discreteCountUnits`, `evaluatePlayerProp`, `evaluateAnytimeTD`, and `uniformSegments` with `internal/market` constants, renaming shadowed `market` parameters to `marketID`.
- Kept live-probability `propSpecs` parameters (`cv`, `monotonic`, unit) and situational multipliers in `internal/progress`.
- Verified `go test ./internal/progress/...` passes unchanged.

## Deviations

### Task 5

Kept the unexported `market*` constant names in `internal/analyzer/rules.go` as aliases to `market.*` (matching `internal/ingest/odds/lines.go`) so untouched analyzer files (`lint.go`, `value.go`, `correlation.go`, `fair_ref.go`, and tests) did not need churn in this task.

## Open issues

None.

## Next-phase notes

### Task 5

Task 6 can now migrate `propSegmentUnit` and market checks in `internal/progress/props.go` to `internal/market`.

### Task 6

Phase 4 can now migrate `internal/board/board.go`, `internal/web` (`games.go`, `protection.go`, `research.go`), `internal/seed/seed.go`, and `internal/eval/picks/types.go` to `internal/market`.

## Files touched

- `internal/analyzer/combo_rules.go`
- `internal/analyzer/combo_rules_test.go`
- `internal/analyzer/rules.go`
- `internal/progress/props.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: generate 400ms, mod 0s, lint 7.2s, test 2.8s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
