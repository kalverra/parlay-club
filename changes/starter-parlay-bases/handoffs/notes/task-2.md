### Done

- Added `StarterRequest` and `Loader.LoadStarterBases` in `internal/board/loader.go`, building shelves from already-loaded `Rows` and analyzer `Games`.
- Added the in-memory `starterBaseCache`, keyed by week ID, scoped game IDs, home book, same-game flag, max legs, and max bases, with a 64-entry clear-on-overflow cap and `StarterCacheStats` accessor.
- Cache entries store `Store.OddsVersion()` and the earliest future scoped kickoff, missing on version changes or once that kickoff arrives.
- Cache is bypassed for existing `SlipLegs`, `ExactLegs`, Versus per-leg or whole-ticket Hit chance bounds, an active `Boost`, and viewer-picked rows.
- Added `TestLoaderStarterBaseCache` covering cache hit, `OddsVersion` invalidation, kickoff invalidation, and cache bypass for constrained requests.

### Deviations

- `LoadStarterBases` takes a `StarterRequest` with already-loaded rows and games rather than loading the week or game board again, so callers avoid duplicate signal loading; constrained requests call `BuildStarterBases` directly inside the loader.
- Rows carrying a nonzero `Picked` value also bypass the cache to preserve viewer isolation, and `earliestKickoff` only considers future scoped games so already-started games do not force a permanent miss.

### Open issues

- None.

### Next-phase notes

- Web handlers can call `h.deps.Board.LoadStarterBases(board.StarterRequest{WeekID, HomeBook, Now, Rows: loaded.Rows, Games: boardGames, Options: opts})` directly; constrained requests bypass the cache automatically.
- Pass viewer-visible legs in `Options.SlipLegs` whenever they exist, even though picked rows also bypass the cache.
- `Loader.StarterCacheStats()` exposes hit/miss counts for integration tests.

### Commit

feat(board): cache starter parlay shelves

Starter shelves are deterministic for a given odds version and game slate, so caching them avoids rebuilding the same bases on every page load while version and kickoff invalidation keeps lines fresh.
