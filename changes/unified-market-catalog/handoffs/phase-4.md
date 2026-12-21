# Phase 4: Phase 4: Migrate `internal/board`, `internal/web`, `internal/seed`, and `internal/eval/picks`

## Done

### Task 7: Migrate `categoryFor`, `marketSectionHeading`, `marketRank`, and `lineProminenceScore`…

- Migrated `categoryFor`, `marketSectionHeading`, `marketRank`, and `lineProminenceScore` in `internal/board/board.go` to delegate to `internal/market` (`CategoryOf`, `SectionHeading`, `DisplayRank`, `ProminenceScale`, and `market.AnytimeTD`).
- Renamed the local parameter `market` to `m` in those four functions to avoid shadowing the imported `internal/market` package.
- Preserved all existing fallback behavior (`CategoryLines` default, `db.MarketLabel` fallback for headings, `100.0` default prominence scale, and implied-probability prominence for `ANYTIME_TD` and nil lines).
- Verified `go test -v ./internal/board/...` passes unchanged.

### Task 8: Migrate `propMarketRank` (`internal/web/games.go`), `isProtectionEligibleLeg` and…

- Migrated `propMarketRank` in `internal/web/games.go` to delegate to `market.DisplayRank`.
- Migrated `isProtectionEligibleLeg` and `inferLegPosition` in `internal/web/protection.go` to delegate to `market.IsProtectionEligible` and `market.InferredPosition`, removing the unused `strings` import.
- Migrated `buildMarketOptions` in `internal/web/research.go` to iterate `market.PlayerPropIDs()` instead of a hardcoded slice.
- Verified `go test -short ./internal/web/...` passes unchanged.

### Task 9: Migrate `knownMarket` in `internal/seed/seed.go` and market constants/validators in…

- Migrated `knownMarket` in `internal/seed/seed.go` to delegate to `market.IsKnown`.
- Aliased the 27 `Market*` constants in `internal/eval/picks/types.go` to `internal/market` constants and removed the unused `internal/db` import.
- Migrated `isValidMarket` (excluding `market.Other`), `isPlayerPropMarket`, and `isTeamMarket` in `internal/eval/picks/types.go` to delegate to `market.Lookup`, `market.IsPlayer`, and `market.IsTeam`.
- Renamed the local parameter `market` to `m` in those three helpers to avoid shadowing the imported `internal/market` package.
- Verified `go test -short ./internal/seed/... ./internal/eval/picks/...` passes unchanged.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 7

Task 8 can now migrate `propMarketRank` (`internal/web/games.go`), `isProtectionEligibleLeg` and `inferLegPosition` (`internal/web/protection.go`), and `buildMarketOptions` (`internal/web/research.go`) to `internal/market`.

### Task 8

Task 9 can now migrate `knownMarket` in `internal/seed/seed.go` and market constants/validators in `internal/eval/picks/types.go` to `internal/market`.

### Task 9

All 9 tasks across Phases 1–4 are complete; ready for final checks and closeout.

## Files touched

- `internal/board/board.go`
- `internal/eval/picks/types.go`
- `internal/seed/seed.go`
- `internal/web/games.go`
- `internal/web/protection.go`
- `internal/web/research.go`

## Run log

- Mode: 
- Checkpoints: task-7, task-8, task-9
- Verify: verify passed: generate 400ms, mod 0s, lint 3.2s, test 900ms, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
