## Done

- Rewrote the grading sections of `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` to document `FairRef` resolution order, `evToPriceScore` over `PriceCurveAnchors`, leg-count neutrality, neutral `TicketHoldPct` in Market Reality, and `ThinData` handling.
- Updated `docs/reference/odds-math.md` for Tier 4 same-book two-way Power de-vigging (`BuildSharpLineBenchmarks` and `SharpLineKey`).
- Updated `web/templates/analyzer_guide.html`, `internal/web/analyzer.go` (`buildModelCard`, `guidePillars`), `internal/analyzer/docs.go` (`GradeRubricFor` band descriptions), and `internal/web/analyzer_test.go` for `/docs/grading`.
- Updated highlights copy in `web/templates/partials.html`, `internal/board/highlights.go`, `docs/concepts/analyzer.md`, and `docs/concepts/slips.md` to name fair-price selection (`"Picks priced at or better than fair"` / `"Fair or better price"`).

## Deviations

Kept v1 `parlay_drag` and `chalk_drag` in `GradeRubricFor`'s `SlipFactors` (`internal/analyzer/docs.go`) because `EngineV1` and `TestGradeRubricForNonActiveRubric` still test the v1 additive rubric reference, while updating the band descriptions and the v2 guide sections.

## Open issues

`EngineV2` still uses the four-pillar weighted rollup (`rollupLegScore`) ahead of Phase 2's score-plus-explained-factors refactor, so the `/docs/grading` guide still lists the four v2 pillar weights until Phase 2 lands.

## Next-phase notes

When Phase 2 replaces the four-pillar rollup with base price score plus explained script/risk factors and gated model leans, update `guidePillars` and `web/templates/analyzer_guide.html` (`#pillars`, `#leg-grades`, `#slip-grade`) to match.
