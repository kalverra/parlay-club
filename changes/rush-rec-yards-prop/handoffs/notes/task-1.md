# Task 1: Phase 1 core market identity, odds ingest, and sandbox replay

## Done

- Added `RUSH_REC_YDS` to `db.IsPlayerMarket` and `db.MarketLabel` with the display label `Rush + Rec Yds`.
- Added `odds.MarketRushRecYds`, `player_rush_reception_yds` to `propsMarkets` and `apiMarketKeys`, and four ingest aliases
  (`player_rush_reception_yds`, `player_rushing_+_receiving_yards`, `player_rushing_receiving_yards`, `player_rush_rec_yds`).
- Mirrored `player_rush_reception_yds` in `sandbox.week9PropMarkets` so replayed `/props` requests keep matching.
- Added tests covering player-market identity and labels in `internal/db`, alias normalization, side expansion, and merging
  in `internal/ingest/odds`, and the replayed props market filter in `internal/sandbox`.

## Deviations

None.

## Open issues

- `internal/ingest/odds/testdata/props_sample.json` has no rush + rec rows, so the sandbox board replays the market filter
  but never exercises the alias end to end. Phase 1 tests cover alias parsing directly.

## Next-phase notes

- Downstream seams still need their `RUSH_REC_YDS` branches: ESPN game logs, grader, progress, eval replay, board,
  analyzer, modelv2 copula, and web surfaces. `FormatSelection`, `BuildLegSelection`, `SameSelection`, and `SameLineGroup`
  already handle the new market through their default player-prop branches.

## Commit

Add Rush + Rec Yds prop market to ingest

The app could not represent a combined rushing and receiving yards prop, so
DraftKings and FanDuel quotes for it were dropped at ingest. Normalizing both
books' keys onto one market keeps the dual-book board complete, and the new
label lets slips and research display the selection.
