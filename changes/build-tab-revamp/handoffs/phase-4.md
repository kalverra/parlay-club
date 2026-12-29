# Phase 4: Phase 4: Game Scripts view and living docs

## Done

### Task 9: Implement `ClassifyGameScripts` in `internal/research` (`Shootout`, `Wind Under`…

- Implemented `ClassifyGameScripts` in `internal/research/scripts.go` with deterministic script classification (`Wind Under`, `Shootout`, `Clock Drain`, `Vacated Usage`, `Matchup Spot`), conflict-free single `TopLeg` selection per game, and optional `SGPPair` lookup from `analyzer.Lint` Green findings with an explicit SGP-tax disclaimer.
- Reused existing helpers from `internal/research/builder.go` and `internal/research/story.go` (`buildSlipContext`, `isBestFitRowKickedOff`, `matchesAnySlipLeg`, `lookupPlayerStats`, `buildPriceSpectrum`, `buildL5Proof`, `buildOpportunityProof`, `buildDefenseProof`, `buildVacatedUsageProof`, `computeBestFitScore`, `buildFitImpact`, `countBestFitRedLints`, `compareBestFitRows`, `isOutInjuryStatus`).
- Added deterministic unit tests in `internal/research/scripts_test.go` covering outdoor severe weather vs. dome games, EPA pass-mismatch shootouts (and breezy suppression), clock-drain with missing-EPA fallback, vacated-usage share filtering (including missing stats), conflict/already-picked skipping, Green-stack discovery with SGP-tax disclaimer, started games, and empty inputs.

### Task 10: Render the **Game Scripts** view inside the Build switcher (game environment cards…

- Added `GameScriptsView`, `GameScriptCardView`, `GameScriptStackView`, and `buildGameScriptsView` in `internal/web/build_scripts.go` calling `research.ClassifyGameScripts` and reusing `mapBestFitCard` and `slipVisibleAnalyzerLegs` from `internal/web/build_fits.go`.
- Wired `GameScripts` onto `ResearchExploreView` in `internal/web/research.go` when `view=scripts`.
- Added `{{define "research-game-scripts"}}` in `web/templates/partials.html` and mounted it inside the `eq .View "scripts"` branch of `#research-explore`, showing game environment cards, script badges, prominent `Top single leg` cards with one-tap `+ Add` (`from=build`), and collapsed `<details>` `Same-game stack — SGP tax applies` disclosures with the SGP-tax disclaimer, `sgp-tax` `term-tip` pop-up, and optional batch `Add pair` form.
- Added handler tests in `internal/web/build_scripts_test.go` covering full-page `/build?view=scripts`, HTMX `/research/explore?view=scripts` with `Hx-Push-Url`, script badges (`shootout`, `wind_under`, `matchup_spot`), collapsed SGP stack disclosure, one-tap add forms, empty state, and the 150 KB payload cap.

### Task 11: Update `docs/concepts/slips.md`, `docs/concepts/docs-hub.md`, and…

- Updated `docs/concepts/slips.md` to rename the bottom-bar tab to **Build** and rewrite the section into **Build and Research**, covering the Draft-first `#build-workbench`, **Best Fits** (strict `+EV`, **Auto-Finish Slip**, visual proofs, shared `term-tip` legend strip), **Game Scripts** (single-leg focus and collapsed SGP-tax stack), **Explore**, and Tier 2 sheets.
- Updated `docs/concepts/docs-hub.md` Overview diagram and added **Inline term explainers** documenting `term-tip` pop-ups backed by `glossaryEntries` in `internal/web/docs.go` and naming the covered glossary terms (`+EV`, `Vig (hold)`, `Fair odds`, implied probability, key numbers, SGP tax, xYds, EPA, WOPR, CPOE).
- Updated `docs/reference/routes.md` to document `GET /build`, `GET /build/workbench`, `GET /research` alias, `from=build` OOB `#build-workbench` swaps on leg add/batch/delete, and the `view`, `slip_id`, `draft`, `fit`, `risk`, and `legs` query parameters.
- Updated the `slips.md#research` link in `docs/concepts/analyzer.md` to `slips.md#build-and-research` so `good-vibes docs lint` passes with 0 errors.

## Deviations

### Task 9

- Used a `GameScriptsInput` struct mirroring `BestFitsInput` in `internal/research/builder.go` rather than positional parameters so `internal/web` can call `ClassifyGameScripts` with the same shape as `BuildBestFits`.

### Task 10

- Used `analyzer.Game.Home` / `Away` and formatted weather from `analyzer.Weather` (via `formatScriptWeather`), with logos read from `db.Game.AwayLogo` / `HomeLogo`.
- Reused existing `add-leg` and `add-all-legs` `data-track` names so no new engagement allowlist entries were needed.

### Task 11

- Also updated one anchor link in `docs/concepts/analyzer.md` (`slips.md#research` -> `slips.md#build-and-research`) to resolve the broken-anchor error from renaming the section heading in `docs/concepts/slips.md`.

## Open issues

None.

## Next-phase notes

### Task 9

Task 10 can call `research.ClassifyGameScripts` from the `eq .View "scripts"` branch of `#research-explore` in `web/templates/partials.html`, rendering each card's `Label`, `Summary`, `Factors`, prominent `TopLeg` with one-tap add, and collapsed `<details>` for `SGPPair` using `SGPPair.Disclaimer` and the `sgp-tax` `term-tip` pop-up.

### Task 10

Task 11 can update `docs/concepts/slips.md`, `docs/concepts/docs-hub.md`, and `docs/reference/routes.md` to document the Build tab, the three views (`Best Fits`, `Game Scripts`, `Explore`), Draft-first workbench, and inline `term-tip` explainers.

### Task 11

All Phase 4 tasks are complete; `good-vibes docs lint` passes with 0 errors and clears the previously reported `entries-unused` warnings for `Positive expected value (+EV)` and `Vig (hold)`.

## Files touched

- `docs/concepts/analyzer.md`
- `docs/concepts/docs-hub.md`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/research/scripts.go`
- `internal/research/scripts_test.go`
- `internal/web/build_scripts.go`
- `internal/web/build_scripts_test.go`
- `internal/web/research.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-9, task-10, task-11
- Verify: verify passed: gv-fix changed: docs/concepts/analyzer.md, docs/concepts/docs-hub.md, docs/concepts/slips.md, docs/reference/routes.md, betterleaks 300ms; skipped: generate (no matching files), mod (no matching files), lint (no matching files), test (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
