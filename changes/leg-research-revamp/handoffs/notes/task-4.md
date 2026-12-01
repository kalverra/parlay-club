# Task 4

## Done

- Extracted `resolveBetContext` from `buildBetResearch` in `internal/web/research.go` to load cached game, dual-book row, analyzer signals, pricing, and player/team context from SQLite without triggering syncs.
- Replaced `buildLineContext` with `buildBetLineStory` in `internal/web/research.go` to produce a deterministic "Why this line is here" thesis and up to five neutral drivers (recent form vs. line, usage and same-position `Out` teammate role context, injury status, opponent defense rank, and weather).
- Mounted `GET /research/bet/preview` in `internal/web/research.go`, registered `research-bet-preview` in `internal/web/render.go`, and added the `research-bet-preview` template in `web/templates/partials.html` with thesis, drivers, home-book-first FD vs. DK snapshot, `"Full breakdown & charts"` link, `+ Add`, and an inline empty state for missing/kicked-off selections.
- Added unit tests (`TestBuildBetLineStoryPlayerProp`, `TestBuildBetLineStoryGameLine`) in `internal/web/research_unit_test.go` and handler tests (`TestResearchBetPreviewPlayerProp`, `TestResearchBetPreviewGameLine`, `TestResearchBetPreviewMissingAndKickedOffReturnInlineEmpty`) in `internal/web/research_test.go`.

## Deviations

None.

## Open issues

- None.

## Next-phase notes

- Explorer cards in `web/templates/partials.html` and `internal/web/research.go` can now wire `<details>` lazy-loading directly to `GET /research/bet/preview`, and `web/templates/research_bet.html` can surface `Story.Thesis` directly from `BetResearchView.Story` in Phase 3.

## Commit

Add shared bet line story and inline preview endpoint

Extract resolveBetContext and buildBetLineStory in internal/web/research.go so both the inline preview and the detailed bet research view share one deterministic explanation built strictly from cached SQLite data. Mount GET /research/bet/preview to serve the compact thesis, neutral drivers, FD vs. DK snapshot, and detail link for explorer cards.
