# Task 5: Replace explorer card links with inline preview toggle

## Done

- Replaced `GameSheetHref` and `PlayerSheetHref` on `ResearchCardView` in `internal/web/research.go` with `PreviewHref` populated by `betPreviewHref` (sharing `betSelectionHref` with `betResearchHref`), while keeping `BetHref` for related-bet links.
- Replaced the *Research bet*, *Player sheet*, and *Game sheet* links on `#research-explore` cards in `web/templates/partials.html` with a native `<details>` disclosure (`Why this line?`) that lazy-loads `GET /research/bet/preview` on `click once` into `[data-bet-preview-body]` alongside `+ Add`, and links to `/research/bet` inside the loaded preview.
- Updated `TestResearchExplorerBrowsesCachedBetsWithoutRefresh` in `internal/web/research_test.go` to verify the three competing card links are removed, the `<details>` HTMX preview toggle and `+ Add` render on explorer cards, and the lazy-loaded preview links into `/research/bet` alongside `+ Add` without fetching props.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 3 can now consolidate `web/templates/research_bet.html` around `BetLineStory`, remove the remaining `Full player sheet` / `Full game sheet` exit links there, and update `docs/` to match the new inline preview and consolidated bet research layout.

## Commit

Replace explorer card links with inline preview toggle

Consolidated the three competing navigation links on research explorer cards into a one-tap `<details>` disclosure that lazy-loads line drivers from cached SQLite data before linking into the full bet breakdown. This keeps mobile card browsing uncluttered while preserving one-tap `+ Add` access.
