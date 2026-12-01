# Phase 2: Phase 2: Add inline leg research preview on the Research page

## Done

### Task 4: Extract `resolveBetContext` and `buildBetLineStory` in `internal/web/research.go` for a deterministic "Why this line is here" thesis and neutral drivers (recent form vs. line, usage and teammate-injury role context, injury status, opponent defense rank, weather) from SQLite. Mount `GET /research/bet/preview` rendering `research-bet-preview` with an FD vs. DK snapshot and detail link, with unit and handler tests.

- Extracted `resolveBetContext` from `buildBetResearch` in `internal/web/research.go` to load cached game, dual-book row, analyzer signals, pricing, and player/team context from SQLite without triggering syncs.
- Replaced `buildLineContext` with `buildBetLineStory` in `internal/web/research.go` to produce a deterministic "Why this line is here" thesis and up to five neutral drivers (recent form vs. line, usage and same-position `Out` teammate role context, injury status, opponent defense rank, and weather).
- Mounted `GET /research/bet/preview` in `internal/web/research.go`, registered `research-bet-preview` in `internal/web/render.go`, and added the `research-bet-preview` template in `web/templates/partials.html` with thesis, drivers, home-book-first FD vs. DK snapshot, `"Full breakdown & charts"` link, `+ Add`, and an inline empty state for missing/kicked-off selections.
- Added unit tests (`TestBuildBetLineStoryPlayerProp`, `TestBuildBetLineStoryGameLine`) in `internal/web/research_unit_test.go` and handler tests (`TestResearchBetPreviewPlayerProp`, `TestResearchBetPreviewGameLine`, `TestResearchBetPreviewMissingAndKickedOffReturnInlineEmpty`) in `internal/web/research_test.go`.

### Task 5: Replace the three competing card links (*Research bet*, *Player sheet*, *Game sheet*) on `#research-explore` cards in `web/templates/partials.html` and `internal/web/research.go` with a one-tap `<details>` preview toggle that lazy-loads `GET /research/bet/preview` inline under the leg and links into `/research/bet` on second tap alongside `+ Add`, and update research explorer tests.

- Replaced `GameSheetHref` and `PlayerSheetHref` on `ResearchCardView` in `internal/web/research.go` with `PreviewHref` populated by `betPreviewHref` (sharing `betSelectionHref` with `betResearchHref`), while keeping `BetHref` for related-bet links.
- Replaced the *Research bet*, *Player sheet*, and *Game sheet* links on `#research-explore` cards in `web/templates/partials.html` with a native `<details>` disclosure (`Why this line?`) that lazy-loads `GET /research/bet/preview` on `click once` into `[data-bet-preview-body]` alongside `+ Add`, and links to `/research/bet` inside the loaded preview.
- Updated `TestResearchExplorerBrowsesCachedBetsWithoutRefresh` in `internal/web/research_test.go` to verify the three competing card links are removed, the `<details>` HTMX preview toggle and `+ Add` render on explorer cards, and the lazy-loaded preview links into `/research/bet` alongside `+ Add` without fetching props.

## Deviations

None.

## Open issues

### Task 4

- None.

## Next-phase notes

### Task 4

- Explorer cards in `web/templates/partials.html` and `internal/web/research.go` can now wire `<details>` lazy-loading directly to `GET /research/bet/preview`, and `web/templates/research_bet.html` can surface `Story.Thesis` directly from `BetResearchView.Story` in Phase 3.

### Task 5

- Phase 3 can now consolidate `web/templates/research_bet.html` around `BetLineStory`, remove the remaining `Full player sheet` / `Full game sheet` exit links there, and update `docs/` to match the new inline preview and consolidated bet research layout.

## Files touched

- `internal/web/render.go`
- `internal/web/research.go`
- `internal/web/research_test.go`
- `internal/web/research_unit_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: generate changed: web/static/app.css, lint reused, test 10.4s; skipped: actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
