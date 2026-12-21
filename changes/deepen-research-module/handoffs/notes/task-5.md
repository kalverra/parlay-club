## Done

- Added `internal/research/pricing.go` with `BetPricing`, `BookQuote`, `BuildPricing`, multi-book median/best selection, FanDuel/DraftKings snapshot ordering, exact-line filtering, and two-way de-vig calculation using `internal/market` constants.
- Added `internal/research/story.go` with `BetStory`, `Driver`, `DriverTone`, `PropBar`, `BuildLineStory`, `BuildPropBar`, and deterministic thesis/driver synthesis (L5 median, role & usage, out same-position teammates, Signal vs. noise, injury report with 5-driver no-designation drop cap, matchup rank, game offense/injuries, and weather).
- Added `internal/research/bet.go` with `BetRequest`, `BetReport`, `TeamBetContext`, `TeamEPAContext`, and `Service.LoadBet` (resolving cached game, dual-book primary/alt row, analyzer signals, pricing, player/team context, story, and prop bar without triggering paid syncs).
- Added unit tests in `internal/research/pricing_test.go`, `internal/research/story_test.go`, and `internal/research/bet_test.go`; `go test ./internal/research/...` and `golangci-lint run ./internal/research/...` pass with 0 issues.
- Verified `internal/research` imports neither `net/http` nor `internal/refresh`.

## Deviations

None.

## Open issues

- `BetPricing` stores raw numeric `HomeOdds`, `ConsensusOdds`, `BestOdds`, `BookQuote.Odds`, and `*float64` lines (plus `HasDevig`/`DevigFairProb`), so Task 6 formats American odds, implied chances, and human implied text in `internal/web/research.go`.

## Next-phase notes

Task 6 can replace `resolveBetContext`, `buildBetPricing`, `buildBetLineStory`, `buildBetPreviewPropBar`, and `buildTeamBetContext` in `internal/web/research.go` with calls to `h.researchService().LoadBet`, map `research.BetReport` into `BetResearchView` and `BetPreviewView` (keeping URL/href builders, slip preference, and related cards in `web`), delete `internal/web/research_unit_test.go`, and run the full test suite.
