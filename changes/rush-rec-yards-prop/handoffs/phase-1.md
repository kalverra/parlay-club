# Phase 1: Phase 1: Core market identity, odds ingest, and sandbox replay

## Done

### Task 1: Add `RUSH_REC_YDS` (`"Rush + Rec Yds"`) to `internal/db/odds.go` (`IsPlayerMarket`, `MarketLabel`), add `MarketRushRecYds`, `player_rush_reception_yds`, and DraftKings/defensive aliases to `internal/ingest/odds/props.go` (`propsMarkets`, `propMarketAliases`, `apiMarketKeys`), mirror the market key in `internal/sandbox/registry.go` (`week9PropMarkets`), and add unit tests in `internal/db`, `internal/ingest/odds`, and `internal/sandbox`.

- Added `RUSH_REC_YDS` to `db.IsPlayerMarket` and `db.MarketLabel` with the display label `Rush + Rec Yds`.
- Added `odds.MarketRushRecYds`, `player_rush_reception_yds` to `propsMarkets` and `apiMarketKeys`, and four ingest aliases
  (`player_rush_reception_yds`, `player_rushing_+_receiving_yards`, `player_rushing_receiving_yards`, `player_rush_rec_yds`).
- Mirrored `player_rush_reception_yds` in `sandbox.week9PropMarkets` so replayed `/props` requests keep matching.
- Added tests covering player-market identity and labels in `internal/db`, alias normalization, side expansion, and merging
  in `internal/ingest/odds`, and the replayed props market filter in `internal/sandbox`.

### Task 2: Docs: add `player_rush_reception_yds` and its aliases to the Parlay API prop table in `docs/reference/data-sources.md`.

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

### Task 1

- `internal/ingest/odds/testdata/props_sample.json` has no rush + rec rows, so the sandbox board replays the market filter
  but never exercises the alias end to end. Phase 1 tests cover alias parsing directly.

### Task 2

- `docs/concepts/slips.md`, `docs/reference/odds-math.md`, and `docs/reference/analyzer-rules.md` still list only the
  original eight player markets. Later phases that add grading, progress, and analyzer support should update them then.

## Next-phase notes

### Task 1

- Downstream seams still need their `RUSH_REC_YDS` branches: ESPN game logs, grader, progress, eval replay, board,
  analyzer, modelv2 copula, and web surfaces. `FormatSelection`, `BuildLegSelection`, `SameSelection`, and `SameLineGroup`
  already handle the new market through their default player-prop branches.

### Task 2

- The alias list in the doc must match `propMarketAliases` and `propsMarkets` in `internal/ingest/odds/props.go`. If a
  later phase adds another book key, update the table in the same change.
- ADRs under `docs/decisions/` still say "9 prop markets" and "9 credits"; they record history and should stay as written.

## Files touched

- `docs/reference/data-sources.md`
- `internal/db/odds.go`
- `internal/db/odds_test.go`
- `internal/ingest/odds/props.go`
- `internal/ingest/odds/props_test.go`
- `internal/sandbox/registry.go`
- `internal/sandbox/sandbox_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: test 400ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
