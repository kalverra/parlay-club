# Task 2: Docs: add `player_rush_reception_yds` and its aliases to the Parlay API prop table

## Done

- Added `player_rush_reception_yds` to the Parlay API prop table with its aliases
  `player_rushing_+_receiving_yards`, `player_rushing_receiving_yards`, and `player_rush_rec_yds`, mapped to
  `RUSH_REC_YDS`.
- Noted that FanDuel sends the canonical key and DraftKings sends the `+` alias, and that alias mapping is what lets the
  dual-book board pair their quotes.
- Added the market to the documented `/props` request, and refreshed the market and credit counts from 9 to 10 in the same
  doc where adding a market made them stale.

## Deviations

None.

## Open issues

- `docs/concepts/slips.md`, `docs/reference/odds-math.md`, and `docs/reference/analyzer-rules.md` still list only the
  original eight player markets. Later phases that add grading, progress, and analyzer support should update them then.

## Next-phase notes

- The alias list in the doc must match `propMarketAliases` and `propsMarkets` in `internal/ingest/odds/props.go`. If a
  later phase adds another book key, update the table in the same change.
- ADRs under `docs/decisions/` still say "9 prop markets" and "9 credits"; they record history and should stay as written.

## Commit

Document the Rush + Rec Yds prop market

Readers map raw Parlay API keys to app market types from this table, so an undocumented market hides the alias that
collapses DraftKings and FanDuel quotes onto one row. The surrounding market and credit counts moved with it so the doc
still describes what the client sends.
