## Done

- Replaced local `propSegmentUnit` in `internal/progress/props.go` with `market.ProgressSegmentUnit`.
- Replaced hardcoded market string literals in `propSpecs`, `discreteCountUnits`, `evaluatePlayerProp`, `evaluateAnytimeTD`, and `uniformSegments` with `internal/market` constants, renaming shadowed `market` parameters to `marketID`.
- Kept live-probability `propSpecs` parameters (`cv`, `monotonic`, unit) and situational multipliers in `internal/progress`.
- Verified `go test ./internal/progress/...` passes unchanged.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 4 can now migrate `internal/board/board.go`, `internal/web` (`games.go`, `protection.go`, `research.go`), `internal/seed/seed.go`, and `internal/eval/picks/types.go` to `internal/market`.
