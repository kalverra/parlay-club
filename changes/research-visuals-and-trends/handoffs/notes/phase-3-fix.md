## Done

- Correlated stat rows now carry formatted recent-average, season-average, and signed delta strings built from each metric's formatter, so percent metrics show `+4%` instead of `+0.0` beside `90%` cells; handler and research tests assert the percent formatting.
- Removed the unused `L5MinMax`, `BeatOwnLineHits`, `ExpectedVsActualView.Label`, and `ExpectedVsActualView.Delta` view fields and their assignments, and made the range bullet's max percentage a local variable.
- Dropped `pointer-events-none` from the per-bar own-line tick so its tooltip is reachable.
- Updated `docs/reference/routes.md` table rows and route descriptions for collapsed drivers, the visual player summary, per-bar own-line ticks, correlated trend rows, and `?window=l5|l10|season` on both `/research/players/{espnID}` and `/research/bet`.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- Phase 3 remains complete; no new constraints for later work.

## Commit

fix(web): format correlated trend deltas

Correlated usage rows showed raw fractional values with `%.1f`, so a percent metric like target share could display an upward arrow next to `+0.0`. Formatting the recent, season, and signed delta strings with each metric's own formatter keeps them consistent with the per-game cells, and the accompanying dead-field, tooltip, and route-doc fixes bring the phase to a clean close.
