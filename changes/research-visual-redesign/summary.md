---
slug: research-visual-redesign
run: 20261230-035026-research-visual-redesign
outcome: done
generated: 2026-12-30T04:40:20Z
---

# Run summary: research-visual-redesign

## Outcome

- Status: done
- Branch: research-visual-redesign
- Close-out: written
- Close: pending
- Final verdict: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)
- Final verdict: docs:opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 4
- Checkpoints: 13
- Duration: 45m30s
- Cost: $2.66
- Fresh input tokens: 2436670
- Cache read tokens: 67556558
- Cache write tokens: 0
- Output tokens: 494881

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 21605373 | $2.04 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 48882736 | $0.61 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 19m1s | 42% |
| Worker commands | 6m0s | 13% |
| Worker other | 1m14s | 3% |
| Gate checks | 1m11s | 3% |
| Review | 15m12s | 33% |
| Other | 2m53s | 6% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify --exec -- go test -race ./...` | other | 2 | 1m49s |
| `good-vibes verify test` | other | 9 | 1m10s |
| `good-vibes verify lint` | other | 6 | 53s |
| `gofmt -w internal/web/research_test.go && good-vibes verify test` | lint | 2 | 13s |
| `gofmt -w internal/research/team_charts.go && go test ./internal/research ./internal/web -run 'TestTeamContextEPAMatchupsAndFormChart` | lint | 1 | 12s |

## Phases

### Phase 1: Research data for team trends, matchup pairs, and usage sparklines

Tasks:

- [x] Add head-to-head `EPAMatchupRow` pairings and L5 `TeamFormChart` (margins and game totals from cached `SettledGamesBeforeWeek` and optional `historical_lines`) to `TeamBetContext` in `internal/research/team_charts.go` and `internal/research/bet.go`, map them in `internal/web/research.go`, and add unit tests covering normal weeks, spread vs. total defaults, and Week 1 empty-history fallback.
- [x] Populate L5 `Sparkline` values on `UsageTile` in `internal/research/player.go` and normalized SVG polyline points for both usage sparklines and `CorrelatedStat` chart overlays in `internal/web/research.go`, with unit tests covering short/flat series and missing nflverse weeks.

Phase totals: 2 checkpoints, 6m20s, $0.14, 8078052 input / 87186 output / 7629142 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add head-to-head `EPAMatchupRow` pairings and L5 `TeamFormChart` (margins and game…

- Added `EPAMatchupRow` / `EPAMatchupSide` and `TeamFormChart` / `TeamFormBar` in `internal/research/team_charts.go`, attaching `EPAMatchups` and `FormChart` to `TeamBetContext` in `internal/research/bet.go`.
- Built away/home offense-vs-defense pass/rush pairings with rank, 0-100 bar width (`#1` longest), and tough/neutral/soft tier, plus last-five margin and combined-total bars from `SettledGamesBeforeWeek` and cached `historical_lines` ATS/O-U pills, summaries, and opponent ATS summary.
- Mapped the new data into `TeamBetContextView` (`EPAMatchupRowView`, `EPAMatchupSideView`, `TeamFormChartView`, `TeamFormBarView`) in `internal/web/research.go`.
- Updated `db.Store.SettledGamesBeforeWeek` to select final `HomeScore` / `AwayScore`, and added research tests for normal weeks, spread vs. total defaults, Week 1 fallback, plus a web mapping test.

### Task 2: Populate L5 `Sparkline` values on `UsageTile` in `internal/research/player.go` and…

- Added `Sparkline []float64` to `UsageTile` in `internal/research/player.go`, populated from the last five chronological cached `nflverse_player_weeks` rows for each position-tailored usage metric, with opponent and unknown tiles left nil.
- Added normalized SVG polyline helpers in `internal/web/research.go`: `sparklinePoints` produces compact 48x16 coordinates for non-flat series with at least two points, and `CorrelatedOverlayView` / `CorrelatedOverlayDotView` map each `CorrelatedStat` to 0-100 coordinates at the game-log bar centers with dots and raw display values.
- Added unit tests for chronological L5 slicing, short/missing/flat series, missing weekly values, and the player view mapping (`internal/research/player_test.go`, `internal/web/player_visual_mapping_test.go`), and updated the existing usage tile expectation for the new field.

### Phase 2: Unified visual in-page dropdowns for players and team lines

Tasks:

- [x] Add shared compact preview partials (`research-preview-player-chart`, `research-preview-epa-matchup`, `research-preview-pricing`) in `web/templates/partials.html`, wire `BetPreviewView` and `LegResearchPreviewView` in `internal/web/research.go` to supply mini bar charts and head-to-head EPA rows without repeating the tapped row's own price, and update `internal/web/research_test.go` to cover both board and live-leg previews (including Versus privacy).

Phase totals: 2 checkpoints, 7m39s, $0.38, 14377519 input / 85420 output / 13963352 cache read / 0 cache write tokens

Checkpoints: task-3, phase-2-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 3: Add shared compact preview partials (`research-preview-player-chart`…

- Added shared compact preview partials `research-preview-player-chart`, `research-preview-epa-matchup`, and `research-preview-pricing` to `web/templates/partials.html` and registered them in `internal/web/render.go`: the player chart is an `h-16` L5 bar chart with dashed O/U line, values, and opponent labels; the EPA partial renders four diverging head-to-head rank bars; the pricing partial renders FD vs. DK `price-chance` pairs and a Fair reference without the tapped row's own price badge.
- Updated `BetPreviewView` in `internal/web/research.go` to carry `PlayerChart`, `EPAMatchups`, and `InjuryPills`, removed its repeated `PriceChance` badge, and filtered redundant driver tiles (`Last-5 median`, `Team offense`, `Injury report`) when the chart, EPA bars, or injury pills replace them. `PropBar` now only renders as a one-line fallback chip when no player chart exists.
- Updated `LegResearchPreviewView` to carry `PlayerChart`, `EPAMatchups`, and `InjuryPills` and changed `research-leg-preview` to use the shared chart and EPA partials, replacing the old six-column EPA table.
- Updated board and live-leg preview tests in `internal/web/research_test.go`, `internal/web/live_test.go`, and `internal/web/research_price_chance_test.go`, adding coverage for shared partial rendering, one-line prop fallback, and Versus hidden/revealed leg preview privacy.

### Phase review fix

- Capped preview injury pills at the first two key designations, matching the old injury-report tile, and added preview coverage asserting pills render without the redundant driver tile.
- Dropped duplicate `PlayerChart` and `EPAMatchups` fields from `LegResearchPreviewView`; the leg preview now reads `Player.PlayerChart` and `TeamContext.EPAMatchups` directly.
- Added stable `DriverKey` values on `research.Driver` and `LineContextView.Key`, and switched preview driver filtering to keys instead of display-label strings.
- Removed the live-leg-only `data-leg-research-epa` hook from the shared EPA partial.
- Removed dead `LinePct`/`MedianPct` fields from the preview prop fallback view and updated its comment to describe the one-line chip.

### Phase 3: Streamlined player and team research pages

Tasks:

- [x] Consolidate the top summary card in `web/templates/research_bet.html` to combine selection, Hit chance (`%`), FanDuel vs. DraftKings comparison, Fair reference with `term-tip`, `+ Add`, and an inline all-books disclosure toggle (removing the redundant Consensus/Best/Your Book cards inside `data-all-books`), and update `internal/web/research_test.go`.
- [x] Update `research-player` in `web/templates/partials.html` and `internal/web/research.go` with `Embedded` support (preserving `embedded=1` on market and window HTMX links), promote the Game Log bar chart directly under the header, group `L5 Range`, `Actual vs Expected`, and sparkline `UsageTiles` into one `Shape & Usage` card, collapse `Why this line is here` drivers, and update tests for both embedded and standalone routes.
- [x] Update the team section in `web/templates/research_bet.html` to drop the duplicate matchup and 1-tile Market box, place the head-to-head EPA matchup chart and Recent Margins / Game Totals L5 bar chart above the fold, keep conditions and key injuries compact below, and update `internal/web/research_test.go`.

Phase totals: 5 checkpoints, 9m8s, $0.50, 15489410 input / 106930 output / 14961856 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, task-6, phase-3-review-2, phase-3-review-3 Review fixes: 2 Integration checks: 0

#### Done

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

### Phase 4: Dynamic SVG overlays, bar tap-to-inspect, and term explainers

Tasks:

- [x] Implement bar tap/hover inspection popovers, correlated-stat SVG polyline overlay toggles on the player Game Log chart, and `Margin | Total` plus `Matchup | Overall` switches on the team page in `web/templates/partials.html`, `web/templates/research_bet.html`, `web/static/app.js`, and `web/tailwind/input.css`; register all new `data-track` names in `internal/web/engagement.go`, re-run `go generate ./...`, and verify engagement, price-guard, and research handler tests.

Phase totals: 4 checkpoints, 22m5s, $1.62, 31865524 input / 212154 output / 30841868 cache read / 0 cache write tokens

Checkpoints: task-7, phase-4-review-2, phase-4-review-3, final Review fixes: 2 Integration checks: 0

#### Done

### Task 7: Implement bar tap/hover inspection popovers, correlated-stat SVG polyline overlay…

- Turned the player Game Log and team recent-form bars into inspectable buttons with accessible inline detail strips (click/tap pins, hover/focus previews, auto-closes on another bar, Escape, outside tap, or HTMX swap) carrying opponent, defense rank, weather, own-line, and correlated values.
- Added correlated-stat SVG polyline and dot overlays over the player Game Log bars, with row buttons toggling `data-overlay-series` groups and `aria-pressed` state.
- Added the team `Margin | Total` and `Matchup | Overall` switches with hidden non-default panels server-side and delegated JS re-initialization on `htmx:afterSwap`.
- Registered all new `data-track` names (`research-bar-inspect`, `research-books-toggle`, `research-epa-view-toggle`, `research-overlay-toggle`, `research-team-chart-toggle`) in `internal/web/engagement.go`, added term-tips for EPA and Actual vs Expected headings, styled active states in `web/tailwind/input.css`, and refreshed `web/static/app.css` via `go generate ./...`.
- Extended `internal/web/research_test.go` to assert the new bar, overlay, toggle, term-tip, and books-disclosure hooks.

### Phase review fix

- Escape now focuses the active bar before closing the strip, so the `focusin` reopen lands before the close and a hover-opened strip stays closed.
- Added a capture `pointerleave` handler for `[data-bar-detail-strip]` that closes an unpinned hover preview when the pointer leaves the strip, while ignoring movement back into the active bar.
- Rewrote `docs/reference/routes.md` to describe the live `Margin | Total` and `Matchup | Overall` switches, the bar detail strip, and the correlated-row overlay toggles, and clarified that only margin and total bars open the form chart's detail strip while EPA matchup bars are static.
- Removed the dead `data-bar-detail` attribute from the player and team bars and deleted the unreachable fallback branch in `researchBarChips`.

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
