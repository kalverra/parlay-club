# Phase 2 fix note

## Done

- Capped preview injury pills at the first two key designations, matching the old injury-report tile, and added preview coverage asserting pills render without the redundant driver tile.
- Dropped duplicate `PlayerChart` and `EPAMatchups` fields from `LegResearchPreviewView`; the leg preview now reads `Player.PlayerChart` and `TeamContext.EPAMatchups` directly.
- Added stable `DriverKey` values on `research.Driver` and `LineContextView.Key`, and switched preview driver filtering to keys instead of display-label strings.
- Removed the live-leg-only `data-leg-research-epa` hook from the shared EPA partial.
- Removed dead `LinePct`/`MedianPct` fields from the preview prop fallback view and updated its comment to describe the one-line chip.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- `Driver` and `LineContextView` carry `Key` values (`last_five_median`, `team_offense`, `injury_report`, `role_usage`, `signal_vs_noise`, `weather`, `matchup_rank`); use those when filtering drivers in later phases.
- Preview injury pills intentionally show at most two designations and do not include a `+N more` affordance.

## Commit

fix(research): tighten inline research previews

Preview dropdowns should stay compact and avoid redundant data. Cap injury pills, drop duplicated leg-preview fields, and filter story drivers by stable keys instead of display labels.
