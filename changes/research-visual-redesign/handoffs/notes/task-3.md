## Done

- Added shared compact preview partials `research-preview-player-chart`, `research-preview-epa-matchup`, and `research-preview-pricing` to `web/templates/partials.html` and registered them in `internal/web/render.go`: the player chart is an `h-16` L5 bar chart with dashed O/U line, values, and opponent labels; the EPA partial renders four diverging head-to-head rank bars; the pricing partial renders FD vs. DK `price-chance` pairs and a Fair reference without the tapped row's own price badge.
- Updated `BetPreviewView` in `internal/web/research.go` to carry `PlayerChart`, `EPAMatchups`, and `InjuryPills`, removed its repeated `PriceChance` badge, and filtered redundant driver tiles (`Last-5 median`, `Team offense`, `Injury report`) when the chart, EPA bars, or injury pills replace them. `PropBar` now only renders as a one-line fallback chip when no player chart exists.
- Updated `LegResearchPreviewView` to carry `PlayerChart`, `EPAMatchups`, and `InjuryPills` and changed `research-leg-preview` to use the shared chart and EPA partials, replacing the old six-column EPA table.
- Updated board and live-leg preview tests in `internal/web/research_test.go`, `internal/web/live_test.go`, and `internal/web/research_price_chance_test.go`, adding coverage for shared partial rendering, one-line prop fallback, and Versus hidden/revealed leg preview privacy.

## Deviations

- None.

## Open issues

- Live-leg previews still use the existing `Full player research` / `Full game research` link labels and do not show pricing, since their loaders do not build `BetPricing`; only the board preview uses `Full breakdown & charts` and `research-preview-pricing`.
- Team previews omit the EPA block when neither team has fresh EPA data; the old live-leg table rendered empty rows in that case.
- `research-preview-pricing` falls back to a `Best:` price-chance pair when no FanDuel/DraftKings snapshot exists; it never renders `data-preview-hit` or the tapped row's own price.

## Next-phase notes

- Shared partials take `*BarChartView`, `[]EPAMatchupRowView`, and `BetPricingView` respectively. Existing test hooks are `data-preview-player-chart`, `data-preview-epa-matchup`, `data-preview-epa-row`, `data-preview-fdk-snapshot`, `data-preview-fair`, `data-preview-injuries`, and `data-preview-prop-fallback`.
- `BetPreviewView.PlayerChart` is always the default L5 chart because preview requests do not pass a window; Phase 3 standalone/embedded player pages continue using `PlayerResearchView.PlayerChart`.
- Phase 4 interactions (bar tap details, correlation overlays, team chart/EPA switches, term explainers) are not wired in these preview partials yet and introduce no new `data-track` names.
- `good-vibes verify generate` refreshed `web/static/app.css` for the template class changes.

## Commit

feat(research): unify inline preview partials

Board and live-leg research previews need the same compact visual story instead of a text-table split. Shared chart, EPA matchup, and pricing partials keep both dropdowns visual-first and avoid repeating the tapped row's price.
