## Done

- Added `FairSource`, `FairRef`, `ThinData`, and `ThinReason` to `LegGrade` (and `ThinData`/`ThinReason` to `SlipGrade`) in `internal/analyzer/grade.go`.
- Added line-keyed `SharpLineKey`, `BuildSharpLineBenchmarks`, and Tier 4 same-book two-way Power de-vigging in `internal/analyzer/sharp.go`, wired into `Game.SharpByLine` via `LoadContext` and `attachPreKickoffOddsSignals`.
- Implemented `resolveFairRef` in `internal/analyzer/grade_v2.go` resolving Tier 1/2 sharp (with game-line shift), Tier 3 consensus at the leg's line, Tier 4 same-book two-way de-vig, and `ANYTIME_TD` one-sided estimates from `V2Config.AnytimeTDTypicalHold` (capped at B / 84 with `"Unverified Price"` descriptor).
- Removed `GameLineMarketBlend`, `nfelo`, `MarketScript`, prop model, and retail `÷ 1.045` fallbacks from the letter's probability, and marked legs with no reference `ThinData` with no letter and a neutral `"Not enough data to grade"` pill.
- Added `internal/analyzer/fair_ref_test.go` covering game-line, prop Tier 4 two-way, `ANYTIME_TD`, and `ThinData` cases, and updated existing test fixtures that previously relied on retail/model fallbacks without market odds.

## Deviations

None.

## Open issues

`EngineV2` still uses the four-pillar weighted rollup (`rollupLegScore`) and `nfelo` overlay divergence in `EvaluateOverlays` until the remaining Phase 1 and Phase 2 tasks land, so a +100 fair-priced spread still rolls up to 81 (B) rather than 85+ (A) until `evToPriceScore` replaces the pillar rollup.

## Next-phase notes

`Game.SharpByLine` is populated by `BuildSharpLineBenchmarks`; tests constructing `analyzer.Game` directly can set either `Sharp` or `SharpByLine`.
