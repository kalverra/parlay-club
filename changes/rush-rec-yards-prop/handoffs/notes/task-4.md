# Task 4: Document `RUSH_REC_YDS` in the ESPN game log market list

## Done

- `docs/reference/data-sources.md` now lists `RUSH_REC_YDS` among the markets `espn.GameLog` populates, noting it is
  rushing plus receiving yards, emitted whenever either yard column exists, with a missing column counted as zero.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 3 still owes the analyzer, board, modelv2, and web branches for `RUSH_REC_YDS`. When those land, the same doc's
  analyzer-rules and odds-math references may also need the market; `docs/concepts/slips.md`,
  `docs/reference/odds-math.md`, and `docs/reference/analyzer-rules.md` still mention only the eight original player
  markets (carried over from task 2).
- The alias table in this doc must stay in sync with `propMarketAliases` and `propsMarkets` in
  `internal/ingest/odds/props.go`.

## Commit

Document rush plus rec yards in the game log markets

The game log section is the reference for what `espn.GameLog` persists, so it would silently understate the new
`RUSH_REC_YDS` series and its one-column-missing behavior without this entry.
