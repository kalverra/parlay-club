# Phase 3: Phase 3: Streamlined player and team research pages

## Done

### Task 4: Consolidate the top summary card in `web/templates/research_bet.html` to combine…

- Merged the bet selection, Hit chance (`%`), FanDuel vs. DraftKings snapshot, Fair reference, `+ Add` form, and all-books disclosure into one `data-bet-summary` top card in `web/templates/research_bet.html`.
- Attached the `term-tip` explainer (`fair-odds`, label `Fair reference`) to the Fair reference row while preserving `data-provenance="Fair No-Vig Est."` and the `De-vig fair` note.
- Moved `<details data-all-books>` inside the top card and removed the redundant Consensus, Best price, and Your book summary cards, leaving the compact book-price list.
- Updated `internal/web/research_test.go` to assert the unified top card contains selection, pricing, fair reference term-tip, all-books toggle, and add form, and adjusted hierarchy/order checks for the moved all-books disclosure.

### Task 5: Update `research-player` in `web/templates/partials.html` and…

- Added `Embedded bool` to `PlayerResearchView`, set it when mapping player research on `/build/bet`, read `embedded=1` on `/build/players/{espnID}`, and preserved `embedded=1` on market-tab and window-toggle HTMX links.
- Reworked `research-player` so standalone pages keep their header and matchup strip while embedded pages omit both, and promoted the Game Log chart card directly under the header/embed mount point.
- Grouped L5 Hit, Season Hit, Beat own line, L5 Range, Actual vs Expected, and usage tiles into one `Shape & Usage` card below the chart, rendering usage sparkline polylines from `SparklinePoints`; removed the separate `ExpectedVsActual` card from `research_bet.html`.
- Kept the `Why this line is here` drivers disclosure collapsed in `research_bet.html` and kept its existing toggle contract.
- Updated `internal/web/research_test.go` for embedded/standalone layouts, chart-to-shape ordering, Expected vs Actual placement, sparkline rendering, and `embedded=1` round-trips through market/window swaps.

### Task 6: Update the team section in `web/templates/research_bet.html` to drop the duplicate…

- Replaced the team context card in `web/templates/research_bet.html` with an above-the-fold hero (`data-team-hero`) holding the four-row head-to-head EPA matchup chart (`data-epa-matchup-chart`, `data-epa-matchup-row`) and the Recent form L5 scoring-margin plus game-total bar charts (`data-team-form-chart`, `data-default-mode`, `data-team-form-panel="margin"` / `"total"`) with target line, summaries, and cached ATS/O-U pills.
- Dropped the duplicate matchup strip and the 1-tile Market box from the team section.
- Kept the existing overall EPA rank spectrum inside a collapsed `Overall EPA ranks` disclosure (`data-epa-overall`), and moved venue, weather, kickoff, and key injuries into a compact `Conditions & key injuries` card (`data-team-conditions`) below the hero.
- Updated `TestResearchBetGameMarketRendersTeamContext` with prior-week settled games and cached historical lines, asserting the new chart hooks, summaries, ATS/O-U labels, collapsed overall ranks, and hero-before-conditions order.

### Phase review fix

- Gated `?embedded=1` in the player research handler on `Hx-Request`, so plain visits to a swap link render the self-contained sheet with its header and matchup strip, and added a plain-visit test case.
- Embedded player mode now keeps a compact injury pill, games-played badge, spread/O-U, and game weather line on the game-log chart card so bet pages retain that context.
- Switched the team form ATS/O-U pill tones to branch on the machine outcome values (`over`/`under`) instead of display labels.
- Removed the unused `HomeBook`, `HomeLine`, `HomePriceChance`, `ConsensusLine`, `ConsensusPriceChance`, and `BestLine` fields from `BetPricingView`, along with their mapping and now-unused implied locals.
- Updated `docs/reference/routes.md`, `docs/decisions/board-and-research/research-visuals-and-trends.md`, and `docs/concepts/slips.md` to describe the unified top card, team EPA/form hero, `embedded=1` HTMX-only behavior, and expected-vs-actual on both player routes; removed the stale expected-vs-actual follow-up and clarified that both team form panels render today with `data-default-mode` carrying the Phase 4 default; wrapped the remaining long Mermaid labels so markdown formatting passes.

## Deviations

### Task 4

- None.

### Task 5

- None.

### Task 6

- None.

### Phase review fix

- None.

## Open issues

### Task 4

- `BetPricingView` still carries `Consensus*`, `Home*`, and related fields that the templates no longer render now that the redundant summary cards are gone; no Go behavior changed.
- `data-all-books` now appears before `data-line-context` and the player panel instead of below them, so tests that slice the page after `data-all-books` should scope to the details block instead.

### Task 5

- `ExpectedVsActual` now also renders inside the Shape & Usage card on standalone `/build/players/{espnID}` pages whenever nflverse expected stats exist; previously it only appeared on `/build/bet`.
- Phase 4 bar-tap inspection and correlated-stat SVG overlay interactions are still unwired; the Game Log bars remain static and correlated stats remain text rows.

### Task 6

- The recent-form chart currently renders both the Margin and Total panels visible; Phase 4's `Margin | Total` toggle can hide the non-default panel using `data-default-mode` and `data-team-form-panel`.
- The team bar marks are static `div`s with `title` tooltips until Phase 4 turns them into inspectable buttons with bar-detail popovers.

### Phase review fix

- None.

## Next-phase notes

### Task 4

- The top card exposes `data-bet-summary`, `data-fair-reference`, and `data-term-tip="fair-odds"`; `data-snapshot-section`, `data-fdk-snapshot`, and `data-snapshot-book` remain in place for existing hooks.
- Phase 3's embedded player and team tasks should keep the unified top card as the single summary surface and avoid reintroducing duplicate summary tiles below it.
- `good-vibes verify generate` ran after the template class changes.

### Task 5

- New template hooks: `data-player-embedded` (`"true"`/`"false"`), `data-player-header`, `data-player-matchup`, `data-player-chart-card`, `data-shape-usage`, `data-usage-tile`, `data-usage-sparkline`, and `data-opp-defense-chart`; existing `data-expected-vs-actual` now lives inside `data-shape-usage`.
- Market and window links are generated in `mapPlayerResearchView` and `buildPlayerWindowOptions`; pass the embedded flag through if new query-carrying links are added in Phase 4.
- `CorrelatedStatView.Overlay` and `UsageTileView.SparklinePoints` are mapped and now surfaced in the template; Phase 4 can target the Game Log bars and correlated rows directly without changing data mapping.

### Task 6

- New template hooks on `/build/bet` team pages: `data-team-context`, `data-team-hero`, `data-epa-matchup-chart`, `data-epa-matchup-row`, `data-team-form-chart`, `data-default-mode`, `data-team-form-panel`, `data-team-form-opp-ats`, `data-epa-overall`, `data-team-conditions`, `data-team-conditions-strip`, and `data-epa-tier` on EPA bars.
- The overall EPA rank spectrum (`data-epa-spectrum`, `data-epa-rank`) still renders inside the collapsed `data-epa-overall` disclosure, so a Phase 4 `Matchup | Overall` switch can reuse it without data changes.
- Both the preview partial and the full team page now share the four matchup row keys (`away_off_pass_vs_home_def_pass`, `away_off_rush_vs_home_def_rush`, `home_off_pass_vs_away_def_pass`, `home_off_rush_vs_away_def_rush`).
- `good-vibes verify generate` refreshed `web/static/app.css` for the new template classes.

### Phase review fix

- `PlayerResearchView` embedded mode exposes its compact metadata under `data-player-embedded-meta` and keeps the full header under `data-player-header` for standalone/plain visits.
- `BetPricingView` no longer carries home/consensus line fields; only `BestBook`/`BestPriceChance`, the snapshot books, and the full book list remain for pricing UI.

## Files touched

- `docs/concepts/slips.md`
- `docs/decisions/board-and-research/research-visuals-and-trends.md`
- `docs/reference/routes.md`
- `internal/web/player_visual_mapping_test.go`
- `internal/web/research.go`
- `internal/web/research_test.go`
- `web/static/app.css`
- `web/templates/partials.html`
- `web/templates/research_bet.html`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6, phase-3-review-2, phase-3-review-3
- Verify: verify passed: gv-fix reused, generate reused, mod reused, lint reused, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 1
