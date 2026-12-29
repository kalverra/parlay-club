## Done

- Added `StarterStyle`, `StarterBaseOptions`, `StarterBase`, and `BuildStarterBases` in `internal/board/starter_bases.go` with all five styles (`Clean Lines`, `Price Shopper`, `Game-Script Stack`, `All-Day Sweat`, `Honest Longshot`).
- Implemented one-pass `analyzer.GradeLeg` scoring, Good Price pools with Fair Price fallback and no Rip Off legs, ANYTIME_TD hold filtering for Price Shopper, natural 2–3 leg sizing, Co-Op `MaxLegs` caps, Versus `ExactLegs`/per-leg/whole-ticket bounds, Boost goal validation, SGP-tax notes, and 50% overlap deduplication.
- Added unit coverage in `internal/board/starter_bases_test.go` for each style, overlap dedupe/cap, Co-Op and slip-leg Red filtering, Versus bounds, Boost goals including SGP+, fail-soft cases, and a full 14-game slate latency budget test.
- Verified with `good-vibes verify lint` and `good-vibes verify test`.

## Deviations

None.

## Open issues

- The `Loader.LoadStarterBases` in-memory cache from the next TODO task is not part of this task and remains to be added.

## Next-phase notes

- `BuildStarterBases` accepts raw `[]Row` plus `map[string]analyzer.Game` and scores rows itself; the loader can pass cached week/game rows directly.
- `StarterStyle` order is stable (`clean_lines`, `price_shopper`, `game_script_stack`, `all_day_sweat`, `honest_longshot`), and `StarterBaseName` is available for shelf copy if useful.
- Game-Script Stack evaluates pairs and optional 3-leg Green stacks (shootout/clock-drain) while staying bounded; all returned bases are validated with `analyzer.ReviewSlip`.
- `SGPNote` uses the exact text `Same-game legs pay less than straight math after the book's SGP tax.` whenever ticket legs share a game.

## Commit

feat(board): add starter parlay base engine

Starter shelves need deterministic, named parlay starts that respect Co-Op, Versus, and Boost constraints instead of running one generic optimizer search five times. The new engine scores the slate once, builds bounded style-specific pools, and returns deduplicated bases validated by the analyzer.
