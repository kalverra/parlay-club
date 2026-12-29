## Done

- Implemented `ClassifyGameScripts` in `internal/research/scripts.go` with deterministic script classification (`Wind Under`, `Shootout`, `Clock Drain`, `Vacated Usage`, `Matchup Spot`), conflict-free single `TopLeg` selection per game, and optional `SGPPair` lookup from `analyzer.Lint` Green findings with an explicit SGP-tax disclaimer.
- Reused existing helpers from `internal/research/builder.go` and `internal/research/story.go` (`buildSlipContext`, `isBestFitRowKickedOff`, `matchesAnySlipLeg`, `lookupPlayerStats`, `buildPriceSpectrum`, `buildL5Proof`, `buildOpportunityProof`, `buildDefenseProof`, `buildVacatedUsageProof`, `computeBestFitScore`, `buildFitImpact`, `countBestFitRedLints`, `compareBestFitRows`, `isOutInjuryStatus`).
- Added deterministic unit tests in `internal/research/scripts_test.go` covering outdoor severe weather vs. dome games, EPA pass-mismatch shootouts (and breezy suppression), clock-drain with missing-EPA fallback, vacated-usage share filtering (including missing stats), conflict/already-picked skipping, Green-stack discovery with SGP-tax disclaimer, started games, and empty inputs.

## Deviations

- Used a `GameScriptsInput` struct mirroring `BestFitsInput` in `internal/research/builder.go` rather than positional parameters so `internal/web` can call `ClassifyGameScripts` with the same shape as `BuildBestFits`.

## Open issues

None.

## Next-phase notes

Task 10 can call `research.ClassifyGameScripts` from the `eq .View "scripts"` branch of `#research-explore` in `web/templates/partials.html`, rendering each card's `Label`, `Summary`, `Factors`, prominent `TopLeg` with one-tap add, and collapsed `<details>` for `SGPPair` using `SGPPair.Disclaimer` and the `sgp-tax` `term-tip` pop-up.
