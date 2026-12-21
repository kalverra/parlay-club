# Phase 1: Phase 1: Create `internal/market` catalog and wire `internal/db`

## Done

### Task 1: Create `internal/market` with canonical IDs, `Kind`, `Category`, `EPASplit`…

- Created `internal/market/catalog.go` with canonical IDs for all 27 markets plus `OTHER`, `Kind`, `Category`, `EPASplit`, `BoxStats`, and the declarative `Spec` registry indexed at `init()`.
- Added lookup and query helpers (`Lookup`, `All`, `PlayerPropIDs`, `IsKnown`, `IsPlayer`, `IsProp`, `IsTeam`, `ShortLabel`, `SectionHeading`, `CategoryOf`, `DisplayRank`, `ProminenceScale`, `ProgressSegmentUnit`, `DefenseEPASplit`, `InferredPosition`, `IsProtectionEligible`, `OddsAPIKey`, `OddsAPIFallbackKeys`, `ParlayPropsRequestParam`, `ResolvePropAlias`, `AnytimeTDCount`, `PlayerStat`).
- Added `internal/market/catalog_test.go` covering completeness across all 28 specs and 23 player props, uniqueness of IDs/ranks/aliases, exact 10-market Odds API fallback keys, `TARGETS` exclusion from Odds API enrichment, `ParlayPropsRequestParam` round-trip resolution, query helpers, protection eligibility, high-line segment thresholds, and box-score stat extraction.
- Verified with `go test -v ./internal/market/...` (5/5 tests pass).

### Task 2: Delegate `IsPlayerMarket`, `MarketLabel`, `IsPropRow`, and `IsPropLeg` in…

- Delegated `IsPlayerMarket` and `MarketLabel` in `internal/db/odds.go` to `market.IsPlayer` and `market.ShortLabel` (renaming parameters from `market` to `marketType` to avoid shadowing the imported package).
- Simplified `IsPropRow` and `IsPropLeg` in `internal/db/odds.go` to use `market.IsProp` instead of repeating `"TEAM_TOTAL"` and `IsPlayerMarket` checks.
- Verified with `go test -short ./internal/db/...` (passed in 1.027s).

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

`internal/db/odds.go` can now delegate `IsPlayerMarket`, `MarketLabel`, `IsPropRow`, and `IsPropLeg` directly to `internal/market`.

### Task 2

Phase 2 can now migrate `internal/ingest/odds/lines.go`, `internal/ingest/odds/props.go`, and `internal/grader/grader.go` to `internal/market`.

## Files touched

- `internal/db/odds.go`
- `internal/market/catalog.go`
- `internal/market/catalog_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 400ms, mod 0s, lint 14.3s, test 4s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
