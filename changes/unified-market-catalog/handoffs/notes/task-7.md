## Done

- Migrated `categoryFor`, `marketSectionHeading`, `marketRank`, and `lineProminenceScore` in `internal/board/board.go` to delegate to `internal/market` (`CategoryOf`, `SectionHeading`, `DisplayRank`, `ProminenceScale`, and `market.AnytimeTD`).
- Renamed the local parameter `market` to `m` in those four functions to avoid shadowing the imported `internal/market` package.
- Preserved all existing fallback behavior (`CategoryLines` default, `db.MarketLabel` fallback for headings, `100.0` default prominence scale, and implied-probability prominence for `ANYTIME_TD` and nil lines).
- Verified `go test -v ./internal/board/...` passes unchanged.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 8 can now migrate `propMarketRank` (`internal/web/games.go`), `isProtectionEligibleLeg` and `inferLegPosition` (`internal/web/protection.go`), and `buildMarketOptions` (`internal/web/research.go`) to `internal/market`.
