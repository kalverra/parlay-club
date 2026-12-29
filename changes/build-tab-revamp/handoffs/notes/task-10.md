## Done

- Added `GameScriptsView`, `GameScriptCardView`, `GameScriptStackView`, and `buildGameScriptsView` in `internal/web/build_scripts.go` calling `research.ClassifyGameScripts` and reusing `mapBestFitCard` and `slipVisibleAnalyzerLegs` from `internal/web/build_fits.go`.
- Wired `GameScripts` onto `ResearchExploreView` in `internal/web/research.go` when `view=scripts`.
- Added `{{define "research-game-scripts"}}` in `web/templates/partials.html` and mounted it inside the `eq .View "scripts"` branch of `#research-explore`, showing game environment cards, script badges, prominent `Top single leg` cards with one-tap `+ Add` (`from=build`), and collapsed `<details>` `Same-game stack — SGP tax applies` disclosures with the SGP-tax disclaimer, `sgp-tax` `term-tip` pop-up, and optional batch `Add pair` form.
- Added handler tests in `internal/web/build_scripts_test.go` covering full-page `/build?view=scripts`, HTMX `/research/explore?view=scripts` with `Hx-Push-Url`, script badges (`shootout`, `wind_under`, `matchup_spot`), collapsed SGP stack disclosure, one-tap add forms, empty state, and the 150 KB payload cap.

## Deviations

- Used `analyzer.Game.Home` / `Away` and formatted weather from `analyzer.Weather` (via `formatScriptWeather`), with logos read from `db.Game.AwayLogo` / `HomeLogo`.
- Reused existing `add-leg` and `add-all-legs` `data-track` names so no new engagement allowlist entries were needed.

## Open issues

None.

## Next-phase notes

Task 11 can update `docs/concepts/slips.md`, `docs/concepts/docs-hub.md`, and `docs/reference/routes.md` to document the Build tab, the three views (`Best Fits`, `Game Scripts`, `Explore`), Draft-first workbench, and inline `term-tip` explainers.
