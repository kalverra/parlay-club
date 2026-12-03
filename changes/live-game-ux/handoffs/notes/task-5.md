## Done

- Unified live/settled probability displays in `web/templates/partials.html` (`#slip-panel` and `slip-share-view`) to show only `Before` and `Now` (+ delta) via shared `slip-live-hero-body` and `leg-live-progress-block` templates, omitting `X% implied`, the `implied-prob` help bubble, and the pre-game `Hit chance` pill (`leg-live-review-pills`) on live/settled leg rows.
- Condensed the `GRADED` top section when `LiveMode` is false (dropping `ui-next-card`, stale `Placed X of Y` metadata, and the duplicate `GRADED` + status double-card stack) and updated `TestHubBannerShowsTheGrade` in `internal/web/next_test.go` plus `TestLegResultMenuGradesALeg`, `TestSlipHubLiveProgressStates`, and `TestSlipPanelSSERefreshesLiveProgress` in `internal/web/slips_test.go`.
- Rendered segmented parlay and prop bars via `segmented-bar`, 4-quarter (`Q1`–`Q4` + `OT`) game progress bars with notable-play marker dots (`live-game-progress-bar`), kickoff `<time>` in `LiveGameGroup` headers (`live-game-header`), and notable-play feeds with top 3 + `<details>` overflow (`live-game-plays`).
- Added `TestSlipLiveUXSegmentedBarsQuartersPlaysAndCondensedGraded` in `internal/web/slips_test.go` and rebuilt `web/static/app.css` via `go generate ./...`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

Update slip templates for segmented bars, quartered game views, and clean probabilities

Unify live and settled slip cards around Before/Now probabilities, condense the graded header, and render segmented parlay/prop bars alongside 4-quarter game timelines and notable plays.
