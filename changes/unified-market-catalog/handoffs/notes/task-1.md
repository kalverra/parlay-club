## Done

- Created `internal/market/catalog.go` with canonical IDs for all 27 markets plus `OTHER`, `Kind`, `Category`, `EPASplit`, `BoxStats`, and the declarative `Spec` registry indexed at `init()`.
- Added lookup and query helpers (`Lookup`, `All`, `PlayerPropIDs`, `IsKnown`, `IsPlayer`, `IsProp`, `IsTeam`, `ShortLabel`, `SectionHeading`, `CategoryOf`, `DisplayRank`, `ProminenceScale`, `ProgressSegmentUnit`, `DefenseEPASplit`, `InferredPosition`, `IsProtectionEligible`, `OddsAPIKey`, `OddsAPIFallbackKeys`, `ParlayPropsRequestParam`, `ResolvePropAlias`, `AnytimeTDCount`, `PlayerStat`).
- Added `internal/market/catalog_test.go` covering completeness across all 28 specs and 23 player props, uniqueness of IDs/ranks/aliases, exact 10-market Odds API fallback keys, `TARGETS` exclusion from Odds API enrichment, `ParlayPropsRequestParam` round-trip resolution, query helpers, protection eligibility, high-line segment thresholds, and box-score stat extraction.
- Verified with `go test -v ./internal/market/...` (5/5 tests pass).

## Deviations

None.

## Open issues

None.

## Next-phase notes

`internal/db/odds.go` can now delegate `IsPlayerMarket`, `MarketLabel`, `IsPropRow`, and `IsPropLeg` directly to `internal/market`.
