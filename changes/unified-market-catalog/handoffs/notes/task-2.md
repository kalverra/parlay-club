## Done

- Delegated `IsPlayerMarket` and `MarketLabel` in `internal/db/odds.go` to `market.IsPlayer` and `market.ShortLabel` (renaming parameters from `market` to `marketType` to avoid shadowing the imported package).
- Simplified `IsPropRow` and `IsPropLeg` in `internal/db/odds.go` to use `market.IsProp` instead of repeating `"TEAM_TOTAL"` and `IsPlayerMarket` checks.
- Verified with `go test -short ./internal/db/...` (passed in 1.027s).

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 2 can now migrate `internal/ingest/odds/lines.go`, `internal/ingest/odds/props.go`, and `internal/grader/grader.go` to `internal/market`.

## Commit

refactor(db): delegate market helpers to catalog

Centralizing player-market, short-label, and prop-group checks in `internal/market` removes the duplicated switch tables in `internal/db/odds.go` while keeping exported wrappers intact for callers across the repo.
