## Done

- Updated `buildBetPreview` and `buildBetResearch` in `internal/web/research.go` to call `h.researchService().LoadBet` and map `research.BetReport` into `BetPreviewView` and `BetResearchView` via `mapBetPricingView`, `mapBetBookView`, `mapBetLineStory`, `mapBetPreviewPropBarView`, and `mapTeamBetContextView`.
- Extracted shared `mapTeamInjuriesViews` and reused it in both `mapTeamBetContextView` and `gameResearchViewFromReport`.
- Kept URL/href builders (`DetailHref`, `AddHref`, `BackHref`, `ReturnURL`), slip preference (`preferBetSlip`), and related card links (`relatedBetCards`) in `internal/web/research.go`.
- Removed the migrated domain logic (`resolvedBetContext`, `resolveBetContext`, `buildBetLineStory`, `buildBetPreviewPropBar`, `buildBetPricing`, `buildTeamBetContext`, and their helpers) from `internal/web/research.go` (3,341 lines down to 1,935 lines).
- Deleted `internal/web/research_unit_test.go` after confirming all four remaining tests already live in `internal/research/story_test.go`; verified `go test ./...` and `golangci-lint run ./internal/research/... ./internal/web/...` pass with 0 issues, and that `internal/research` imports neither `net/http` nor `internal/refresh`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

All three phases are complete. Ready for close-out.
