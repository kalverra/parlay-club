## Done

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

All 9 tasks across Phases 1–4 are complete; ready for final checks and closeout.
