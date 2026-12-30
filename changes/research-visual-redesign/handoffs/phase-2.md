# Phase 2: Phase 2: Unified visual in-page dropdowns for players and team lines

## Done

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

## Deviations

### Task 3

- None.

### Phase review fix

- None.

## Open issues

### Task 3

- Live-leg previews still use the existing `Full player research` / `Full game research` link labels and do not show pricing, since their loaders do not build `BetPricing`; only the board preview uses `Full breakdown & charts` and `research-preview-pricing`.
- Team previews omit the EPA block when neither team has fresh EPA data; the old live-leg table rendered empty rows in that case.
- `research-preview-pricing` falls back to a `Best:` price-chance pair when no FanDuel/DraftKings snapshot exists; it never renders `data-preview-hit` or the tapped row's own price.

### Phase review fix

- None.

## Next-phase notes

### Task 3

- Shared partials take `*BarChartView`, `[]EPAMatchupRowView`, and `BetPricingView` respectively. Existing test hooks are `data-preview-player-chart`, `data-preview-epa-matchup`, `data-preview-epa-row`, `data-preview-fdk-snapshot`, `data-preview-fair`, `data-preview-injuries`, and `data-preview-prop-fallback`.
- `BetPreviewView.PlayerChart` is always the default L5 chart because preview requests do not pass a window; Phase 3 standalone/embedded player pages continue using `PlayerResearchView.PlayerChart`.
- Phase 4 interactions (bar tap details, correlation overlays, team chart/EPA switches, term explainers) are not wired in these preview partials yet and introduce no new `data-track` names.
- `good-vibes verify generate` refreshed `web/static/app.css` for the template class changes.

### Phase review fix

- `Driver` and `LineContextView` carry `Key` values (`last_five_median`, `team_offense`, `injury_report`, `role_usage`, `signal_vs_noise`, `weather`, `matchup_rank`); use those when filtering drivers in later phases.
- Preview injury pills intentionally show at most two designations and do not include a `+N more` affordance.

## Files touched

- `internal/research/story.go`
- `internal/web/live_test.go`
- `internal/web/render.go`
- `internal/web/research.go`
- `internal/web/research_price_chance_test.go`
- `internal/web/research_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-3, phase-2-review-2
- Verify: verify passed: gv-fix 100ms, generate 400ms, mod 0s, lint 9.6s, test 7s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
