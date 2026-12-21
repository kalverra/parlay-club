# Phase 3: Phase 3: Extract Bet context, multi-book pricing, and thesis/driver synthesis

## Done

### Task 5: Move bet context resolution, multi-book pricing/de-vigging, team bet context, prop bar…

- Added `internal/research/pricing.go` with `BetPricing`, `BookQuote`, `BuildPricing`, multi-book median/best selection, FanDuel/DraftKings snapshot ordering, exact-line filtering, and two-way de-vig calculation using `internal/market` constants.
- Added `internal/research/story.go` with `BetStory`, `Driver`, `DriverTone`, `PropBar`, `BuildLineStory`, `BuildPropBar`, and deterministic thesis/driver synthesis (L5 median, role & usage, out same-position teammates, Signal vs. noise, injury report with 5-driver no-designation drop cap, matchup rank, game offense/injuries, and weather).
- Added `internal/research/bet.go` with `BetRequest`, `BetReport`, `TeamBetContext`, `TeamEPAContext`, and `Service.LoadBet` (resolving cached game, dual-book primary/alt row, analyzer signals, pricing, player/team context, story, and prop bar without triggering paid syncs).
- Added unit tests in `internal/research/pricing_test.go`, `internal/research/story_test.go`, and `internal/research/bet_test.go`; `go test ./internal/research/...` and `golangci-lint run ./internal/research/...` pass with 0 issues.
- Verified `internal/research` imports neither `net/http` nor `internal/refresh`.

### Task 6: Update `buildBetResearch` and `buildBetPreview` in `internal/web/research.go` to call…

- Updated `buildBetPreview` and `buildBetResearch` in `internal/web/research.go` to call `h.researchService().LoadBet` and map `research.BetReport` into `BetPreviewView` and `BetResearchView` via `mapBetPricingView`, `mapBetBookView`, `mapBetLineStory`, `mapBetPreviewPropBarView`, and `mapTeamBetContextView`.
- Extracted shared `mapTeamInjuriesViews` and reused it in both `mapTeamBetContextView` and `gameResearchViewFromReport`.
- Kept URL/href builders (`DetailHref`, `AddHref`, `BackHref`, `ReturnURL`), slip preference (`preferBetSlip`), and related card links (`relatedBetCards`) in `internal/web/research.go`.
- Removed the migrated domain logic (`resolvedBetContext`, `resolveBetContext`, `buildBetLineStory`, `buildBetPreviewPropBar`, `buildBetPricing`, `buildTeamBetContext`, and their helpers) from `internal/web/research.go` (3,341 lines down to 1,935 lines).
- Deleted `internal/web/research_unit_test.go` after confirming all four remaining tests already live in `internal/research/story_test.go`; verified `go test ./...` and `golangci-lint run ./internal/research/... ./internal/web/...` pass with 0 issues, and that `internal/research` imports neither `net/http` nor `internal/refresh`.

## Deviations

None.

## Open issues

### Task 5

- `BetPricing` stores raw numeric `HomeOdds`, `ConsensusOdds`, `BestOdds`, `BookQuote.Odds`, and `*float64` lines (plus `HasDevig`/`DevigFairProb`), so Task 6 formats American odds, implied chances, and human implied text in `internal/web/research.go`.

## Next-phase notes

### Task 5

Task 6 can replace `resolveBetContext`, `buildBetPricing`, `buildBetLineStory`, `buildBetPreviewPropBar`, and `buildTeamBetContext` in `internal/web/research.go` with calls to `h.researchService().LoadBet`, map `research.BetReport` into `BetResearchView` and `BetPreviewView` (keeping URL/href builders, slip preference, and related cards in `web`), delete `internal/web/research_unit_test.go`, and run the full test suite.

### Task 6

All three phases are complete. Ready for close-out.

## Files touched

- `internal/research/bet.go`
- `internal/research/bet_test.go`
- `internal/research/pricing.go`
- `internal/research/pricing_test.go`
- `internal/research/story.go`
- `internal/research/story_test.go`
- `internal/web/research.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: generate 500ms, mod 0s, lint 3.7s, test 2.6s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
