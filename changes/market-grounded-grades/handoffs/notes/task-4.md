## Done

- Added `FindingKind` (`explains`, `unpriced`) and `Against` to `OverlayFinding`, and `Unpriced` to `ContextSignal`, tagging every built-in overlay per the design table.
- Restricted letter caps (`72` for Danger, `84` for Warn) and context score deltas to `unpriced` findings (own player Out/Doubtful/Questionable and `Unpriced` `ContextSignal`s), leaving `explains` overlays score-neutral.
- Removed `modelMarketDivergenceOverlay` from `DefaultContextOverlays` and `overlays.go`.
- Deleted the `Stability & Tail Risk` pillar, its `V2Config` weights, the v2 chalk penalty/pill, and CV/skew deductions; added the display-only `Hit Chance` meter and single chalk payout note (`-300 pays 1.33×`) in `Price & Vig`.
- Added table-driven tests for wind-unchanged-score, Questionable cap (84), Out cap (72), and `Unpriced` vs. explained `ContextSignal`s, and updated `overlays_test.go`, `board`, and `web` tests.

## Deviations

Kept `PillarContextTraps` in `LegGrade.Pillars` and `SlipGrade.Pillars` alongside `PillarHitChance` (with `explains` findings emitting `ScoreDelta = 0`) until the remaining Phase 2 tasks replace `Context & Traps` and the weighted rollup with the score-plus-explained-factors drawer.

## Open issues

- `EngineV2` still uses `rollupLegScore` over `Price & Vig`, `Script Fit`, and `Context & Traps` (reweighted after removing Stability) until the remaining Phase 2 tasks replace the weighted rollup with `evToPriceScore` + explained factors.
- `ContextNote` still uses `Tag` / `PricedIn` until the "Why the line is here" task updates `diagnostics.go` and the drawer templates.

## Next-phase notes

- `OverlayFinding.Kind` (`FindingKindExplains` / `FindingKindUnpriced`) and `OverlayFinding.Against` are populated on all overlay findings and ready for `ContextNote` / "Why the line is here" rendering.
- `PillarHitChance` is already in `Pillars` as a neutral, display-only meter; removing `PillarContextTraps` from `Pillars` will leave the three final display meters (`Price & Vig`, `Script Fit`, `Hit Chance`).

## Commit

Gate overlay score caps to unpriced risk and drop Stability

Explained market context like wind and role shifts is already priced into the line, so only unpriced player availability and explicit unpriced signals should cap a leg's letter. Removing the Stability pillar and its chalk/CV/skew deductions keeps hit probability display-only in the new Hit Chance meter while surfacing chalk payout once in Price & Vig.
