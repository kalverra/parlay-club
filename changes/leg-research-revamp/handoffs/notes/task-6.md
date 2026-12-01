# Task 6: Consolidate GET /research/bet around shared line story

## Done

- Updated `web/templates/research_bet.html` to render the shared *"Why this line is here"* thesis (`Story.Thesis`) and driver rows (`Story.Drivers`) above the player/team visualizations.
- Removed the redundant `Full player sheet` and `Full game sheet` links from `web/templates/research_bet.html` and removed the unused `LineContext`, `PlayerSheetHref`, and `GameSheetHref` fields from `BetResearchView` in `internal/web/research.go`, while keeping standalone `/research/games/{id}` and `/research/players/{espnID}` routes working.
- Updated `internal/web/research_test.go` to assert the shared thesis, prop usage/teammate-injury drivers, game-line EPA/injury drivers, ordering above visualizations, and absence of the removed sheet links.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The remaining documentation task can update `docs/` to reflect the unified `GET /research/bet` layout and inline preview flow.

## Commit

Consolidate bet research around shared line story

Surfacing the shared thesis and driver breakdown on the bet research page keeps the preview and detailed views aligned without pushing users out to separate player or game sheets.
