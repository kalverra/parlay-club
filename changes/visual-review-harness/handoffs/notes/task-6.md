## Done

- Added the `research` measurement block to `scripts/phone-harness.mjs`, recording the research sheet, chart card top and dense/hide-results flags, chart scroll geometry, bar sizes, own-line ticks, bar weather, correlated row heights, market strip geometry and chips, beat-own-line text, opponent-defense bars, clipped identities, and the minimum visible font size.
- Added research validation for chart and market-strip scroll containment, correlated rows and market chips against `rowLimit(width)` (`64px` at 412/448, `80px` at 360), clipped identities, and the `11px` text floor; existing audit checks and messages are unchanged.
- Extended `scripts/phone-audit.mjs` to read `/dev/sandbox/info` and add one `research` route per named fixture, producing `phone-audit: 96 checks passed across 16 routes, 3 viewports, and themes paper-turf, almanac` (240 checks with `--all-themes`).
- Updated the Enforcement section of `docs/concepts/phone-ui.md` to name the two research routes and the row budgets they hold.

## Deviations

- The five-bar showcase chart does not overflow (`ChartScrollable` is only set above five bars), so `[data-player-chart-scroll]` computes `overflow-x: visible`. The chart scroll rule is therefore encoded conditionally: any chart or market-strip overflow must be contained by an `auto`/`scroll` wrapper, and a scrolling market strip must carry `data-strip-scrollable`.
- The design's verification note about removing the chart's `overflow-x-auto` container cannot fail on the five-bar fixture because that wrapper is not applied there; removing the market strip's `overflow-x-auto` container or forcing chart overflow does fail the research audit.

## Open issues

- Follow-up: the player chart's five-bar wrapper (`[data-player-chart-scroll]`) has no `overflow-x-auto` container (`overflow-x: visible`). Encoding the phone-ui rule as an unconditional chart scroll-container check would fail today, and fixing the wrapper is a production template change outside this change's scope.

## Next-phase notes

- Audit route names are `Research (research-crowded)` and `Research (research-wide-markets)`; both are resolved from `/dev/sandbox/info` and declare the `research` block.
- `measure(cdp, { blocks: ["research"] })` returns the full research measurement object; `phone-review` still passes `blocks: []` so its raw output keeps only the common overflow and scroll fields.
- The crowded and wide fixtures both pass the new checks at all three viewports and all five themes; their market strips scroll with `data-strip-scrollable` and an active chip, their correlated rows stay within the row budget, and their visible text minimum is `11px`.

## Commit

test(audit): add research geometry checks

The phone audit needs to fail when the seeded research layouts regress, so it now discovers the showcase fixtures and checks the crowded and wide pages' scroll containment, row budgets, identity wrapping, and font floor.
