# Phase 1: Phase 1: Build the style-based starter parlay engine and cache

## Done

### Task 1: Add `StarterStyle`, `StarterBaseOptions`, `StarterBase`, and `BuildStarterBases` in…

- Added `StarterStyle`, `StarterBaseOptions`, `StarterBase`, and `BuildStarterBases` in `internal/board/starter_bases.go` with all five styles (`Clean Lines`, `Price Shopper`, `Game-Script Stack`, `All-Day Sweat`, `Honest Longshot`).
- Implemented one-pass `analyzer.GradeLeg` scoring, Good Price pools with Fair Price fallback and no Rip Off legs, ANYTIME_TD hold filtering for Price Shopper, natural 2–3 leg sizing, Co-Op `MaxLegs` caps, Versus `ExactLegs`/per-leg/whole-ticket bounds, Boost goal validation, SGP-tax notes, and 50% overlap deduplication.
- Added unit coverage in `internal/board/starter_bases_test.go` for each style, overlap dedupe/cap, Co-Op and slip-leg Red filtering, Versus bounds, Boost goals including SGP+, fail-soft cases, and a full 14-game slate latency budget test.
- Verified with `good-vibes verify lint` and `good-vibes verify test`.

### Task 2: Add `Loader.LoadStarterBases` and an `OddsVersion`- and kickoff-invalidated…

- Added `StarterRequest` and `Loader.LoadStarterBases` in `internal/board/loader.go`, building shelves from already-loaded `Rows` and analyzer `Games`.
- Added the in-memory `starterBaseCache`, keyed by week ID, scoped game IDs, home book, same-game flag, max legs, and max bases, with a 64-entry clear-on-overflow cap and `StarterCacheStats` accessor.
- Cache entries store `Store.OddsVersion()` and the earliest future scoped kickoff, missing on version changes or once that kickoff arrives.
- Cache is bypassed for existing `SlipLegs`, `ExactLegs`, Versus per-leg or whole-ticket Hit chance bounds, an active `Boost`, and viewer-picked rows.
- Added `TestLoaderStarterBaseCache` covering cache hit, `OddsVersion` invalidation, kickoff invalidation, and cache bypass for constrained requests.

## Deviations

### Task 2

- `LoadStarterBases` takes a `StarterRequest` with already-loaded rows and games rather than loading the week or game board again, so callers avoid duplicate signal loading; constrained requests call `BuildStarterBases` directly inside the loader.
- Rows carrying a nonzero `Picked` value also bypass the cache to preserve viewer isolation, and `earliestKickoff` only considers future scoped games so already-started games do not force a permanent miss.

## Open issues

### Task 1

- The `Loader.LoadStarterBases` in-memory cache from the next TODO task is not part of this task and remains to be added.

### Task 2

- None.

## Next-phase notes

### Task 1

- `BuildStarterBases` accepts raw `[]Row` plus `map[string]analyzer.Game` and scores rows itself; the loader can pass cached week/game rows directly.
- `StarterStyle` order is stable (`clean_lines`, `price_shopper`, `game_script_stack`, `all_day_sweat`, `honest_longshot`), and `StarterBaseName` is available for shelf copy if useful.
- Game-Script Stack evaluates pairs and optional 3-leg Green stacks (shootout/clock-drain) while staying bounded; all returned bases are validated with `analyzer.ReviewSlip`.
- `SGPNote` uses the exact text `Same-game legs pay less than straight math after the book's SGP tax.` whenever ticket legs share a game.

### Task 2

- Web handlers can call `h.deps.Board.LoadStarterBases(board.StarterRequest{WeekID, HomeBook, Now, Rows: loaded.Rows, Games: boardGames, Options: opts})` directly; constrained requests bypass the cache automatically.
- Pass viewer-visible legs in `Options.SlipLegs` whenever they exist, even though picked rows also bypass the cache.
- `Loader.StarterCacheStats()` exposes hit/miss counts for integration tests.

## Files touched

- `internal/board/loader.go`
- `internal/board/starter_bases.go`
- `internal/board/starter_bases_test.go`
- `internal/board/starter_loader_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 500ms, mod 0s, lint reused, changed: internal/board/loader.go, test reused, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
