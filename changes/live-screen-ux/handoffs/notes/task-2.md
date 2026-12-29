## Done

- Added `Jersey string` to `research.PlayerReport` (`internal/research/player.go`) and `web.PlayerResearchView` (`internal/web/research.go`).
- Added `PlayerJersey string` to `web.LegView` and populated it in `applyLegMedia` (`internal/web/slips.go`) from `db.RosterPlayer.Jersey` even when a headshot URL is absent.
- Updated `player-portrait` in `web/templates/media.html` to render a compact `#NN` badge (`data-player-jersey`) beneath portraits when `Jersey` is non-empty while keeping `data-media` on the image/fallback wrapper so `app.js` fallback logic continues to work unchanged.
- Passed `Jersey` across `/live`, slip hubs, versus board, share views, and player research in `web/templates/partials.html`, including a `#NN` tag beneath the team-logo fallback when a player leg has no headshot URL.
- Added jersey display and empty-omission assertions in `internal/web/research_test.go`, `internal/web/slips_test.go`, and `TestLivePageRendersPlayerJersey` in `internal/web/live_test.go`.

## Deviations

None.

## Open issues

Existing `roster_players` rows have empty `jersey` until the next roster refresh; those players omit the `#NN` badge cleanly.

## Next-phase notes

Phase 2 updates `/live` sorting, collapsible `<details>` slip cards, the alive/busted summary strip and `Alive only` toggle, `WON`-leg dimming, and `app.js` swap persistence. Keep `"Jersey" .PlayerJersey` and the team-logo jersey fallback when editing the live leg rows in `web/templates/partials.html`.
