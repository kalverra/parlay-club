## Done

- Added the 14 canonical player prop market constants and defensive position codes (`DE`, `DT`, `DL`, `EDGE`, `LB`, `ILB`, `OLB`, `CB`, `S`, `FS`, `SS`, `DB`, `NT`) in `internal/eval/picks/types.go`, delegating `isPlayerPropMarket` to `db.IsPlayerMarket` and checking `isValidMarket` through it.
- Extended `gradeNFLversePlayerProp` in `internal/eval/picks/evaluate.go` for the 5 reusable `nflverse_player_weeks` markets: `PASS_ATT`, `PASS_RUSH_YDS`, `RUSH_TDS`, `TARGETS`, and `REC_TDS`.
- Updated `docs/reference/external-picks.md` with the 23 player prop markets, defensive positions, and archive-only vs. `nflverse_player_weeks` fallback coverage.
- Added CSV parsing, dual-grading/CLV/isolation, and CLI end-to-end tests in `internal/eval/picks/csv_test.go`, `internal/eval/picks/evaluate_test.go`, and `cmd/eval/picks_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

All 4 phases of `expand-parlay-api-markets` are implemented and verified (`go test -v ./internal/eval/picks/... ./cmd/eval/...` and `good-vibes docs lint` pass with 0 errors), ready for final checks and close-out.
