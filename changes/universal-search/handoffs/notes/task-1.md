# Task 1 handoff

## Done

- Added `board.Search` plus `SearchInput`, `SearchResult`, and `LineSuggestion` in `internal/board/search.go`. An empty query returns up to 5 upcoming games ordered by kickoff; typed queries reuse the existing offensive-first player/game ranking (with nflverse aliases) at search defaults of 6 players and 4 games, and add up to 8 primary (`!IsAlt`) line matches.
- Multi-token line matching covers player names and aliases, team abbr/name, matchup, market/short-label/heading aliases, side, line text (including signed spread tokens), and selection text. Kicked-off/final games and alternate rows are excluded, and viewer overlay fields (`Picked`, drift) are preserved.
- Line ranking orders exact subject+market/line matches first, then game lines (`SPREAD`, `TOTAL`, `ML`, `MONEYLINE`), offensive skill props, and other props; ties break by kickoff then alphabetical selection.
- Every returned line carries an `analyzer.HitChance` populated from an existing `Row.Report.Hit` or resolved through `analyzer.NewFairProbResolver(input.Odds)`; the chance is set on both `LineSuggestion.HitChance` and `Row.Report.Hit`.
- Added unit tests in `internal/board/search_test.go` for empty-query quick games, player aliases/limits, game matching, multi-token line queries, kicked-off/alt exclusion, ranking order, picked preservation, and analyzer Hit chance population.

## Deviations

None. Added `board.Search` rather than changing `board.Suggest` (the design allowed either), so the existing pick-suggest route keeps its current behavior until Phase 3 removes it.

## Open issues

None.

## Next-phase notes

- `GET /search/results` should pass the week's `db.Odds` in `SearchInput.Odds` so lines get fair no-vig Hit chances; if `Odds` is nil, search still resolves the analyzer's implied-from-price chance.
- Slip scoping is the caller's job: pass only the slip's upcoming games in `SearchInput.Games`, and load rows with `LoadWeek` `Mine` already overlaid so `Row.Picked` reflects the viewer's legs.
- `LineSuggestion` exposes `Row`, `Matchup`, `AwayLogo`, `HomeLogo`, and `HitChance`; use `Row.GameID`, `Row.Kickoff`, and the selection fields for links/forms and `price-chance` rendering.
- Default search limits are 6 players, 4 games, 8 lines, and 5 quick-browse games; all can be overridden through `SearchInput`.

## Commit

feat(board): add unified cached search results

The universal header search needs one server-side query that returns upcoming games, ranked players, and selectable lines without extra API calls. This extends the cached board search with multi-token line matching and analyzer-backed Hit chances, leaving the existing pick-suggest route untouched until the later cleanup phase.
