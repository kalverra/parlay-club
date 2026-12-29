# Task 5: Lighten Research explorer

## Done

- Lowered `board.DefaultExploreLimit` from `50` to `20` in `internal/board/explorer.go` so Research loads 20 cards at a time and "Show more" advances by 20 while keeping the default limit out of pushed URLs.
- Updated `buildExplore` and `researchPlayerOptions` in `internal/web/research.go` to resolve legacy `?player=` names against the full roster, build the board with the full roster, and then filter the player `<select>` to players with a line this week plus the selected player.
- Added `TestResearchExploreLimitPlayersAndSizeCap` in `internal/web/research_test.go` covering the 20-card default, `Show more` pagination, explicit `?limit=`, omitted default `limit` in `HX-Push-Url`, roster-only player filtering with selected/`?player=` preservation, and the 150 KB HTML cap across 800 rostered players and 60 dual-book props.
- Updated `TestResearchPage` in `internal/web/research_test.go` to expect a roster-only player without lines to be omitted from the initial `/research` page.
- Updated the `limit` parameter row in `docs/reference/routes.md` from 50 to 20.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 4 can now add the `text-2xs` (11px) token, convert all 8–11px text classes, fix chart label spacing and bottom tabs, add the minimum text-size floor test, and document the floor in `docs/reference/routes.md`.

## Commit

perf(research): cap page size and player menu

Research sent 420 KB of HTML because it rendered 50 cards and every rostered player in the menu. Showing 20 cards at a time and listing only players with lines this week (plus any selected player) keeps the page under 150 KB on phones while preserving search and deep links.
