## Done

- Migrated `propMarketRank` in `internal/web/games.go` to delegate to `market.DisplayRank`.
- Migrated `isProtectionEligibleLeg` and `inferLegPosition` in `internal/web/protection.go` to delegate to `market.IsProtectionEligible` and `market.InferredPosition`, removing the unused `strings` import.
- Migrated `buildMarketOptions` in `internal/web/research.go` to iterate `market.PlayerPropIDs()` instead of a hardcoded slice.
- Verified `go test -short ./internal/web/...` passes unchanged.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 9 can now migrate `knownMarket` in `internal/seed/seed.go` and market constants/validators in `internal/eval/picks/types.go` to `internal/market`.

## Commit

refactor(web): delegate market metadata lookups to catalog

Removes the last duplicated player prop rank, protection eligibility, position inference, and research option order tables in internal/web so all web views read from internal/market.
