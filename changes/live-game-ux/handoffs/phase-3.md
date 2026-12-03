# Phase 3: Phase 3: Early-bust Live View, quartered game bars, and clean probabilities

## Done

### Task 4: Update `liveMode` in `internal/web/slips.go` to stay active when `slip.Status == db.SlipGraded` has active games, populate segmented bar views, `Quarters`, `NotablePlays`, and kickoff timestamps on `LiveGameGroup`, and add unit tests in `internal/web/slips_unit_test.go`.

- Updated `liveMode` in `internal/web/slips.go` via `slipLiveMode` and `hasActiveGames` to stay active when `slip.Status == db.SlipGraded` has any `LIVE` game or `SCHEDULED` game after another leg's game has started.
- Added `BarSegmentView` and `Segments` on `SlipLiveView` and `LegLiveView`, populated from `progress.SlipProgress.Segments` and `progress.LegProgress.Segments` via `barSegmentViews`.
- Added `GameQuarterView` (`Quarters`: `Q1`–`Q4` plus `OT` when `Period >= 5`), `NotablePlayView` (`NotablePlays`, most recent first from `progress.NotablePlaysForLegs`), and guarded `KickoffISO`/`KickoffLabel` on `LiveGameGroup`.
- Added unit tests in `internal/web/slips_unit_test.go` covering `hasActiveGames`, early-bust `liveMode`, segmented bar views, quarters (including OT), notable plays, and kickoff timestamps, and updated `TestSlipLiveRefresh` in `internal/web/slips_test.go` to transition the game to `FINAL` on grade.

### Task 5: Update `web/templates/partials.html` (`#slip-panel` and `slip-share-view`) to show only `Before` and `Now` probabilities on live/settled cards, condense the `GRADED` top section (drop `ui-next-card` and duplicate `GRADED`/`Placed` metadata, updating `internal/web/next_test.go`), render segmented parlay/prop bars, render 4-quarter (`Q1`–`Q4` + `OT`) game bars with notable-play markers and play feed, and rebuild `web/static/app.css` via `go generate ./...`.

- Unified live/settled probability displays in `web/templates/partials.html` (`#slip-panel` and `slip-share-view`) to show only `Before` and `Now` (+ delta) via shared `slip-live-hero-body` and `leg-live-progress-block` templates, omitting `X% implied`, the `implied-prob` help bubble, and the pre-game `Hit chance` pill (`leg-live-review-pills`) on live/settled leg rows.
- Condensed the `GRADED` top section when `LiveMode` is false (dropping `ui-next-card`, stale `Placed X of Y` metadata, and the duplicate `GRADED` + status double-card stack) and updated `TestHubBannerShowsTheGrade` in `internal/web/next_test.go` plus `TestLegResultMenuGradesALeg`, `TestSlipHubLiveProgressStates`, and `TestSlipPanelSSERefreshesLiveProgress` in `internal/web/slips_test.go`.
- Rendered segmented parlay and prop bars via `segmented-bar`, 4-quarter (`Q1`–`Q4` + `OT`) game progress bars with notable-play marker dots (`live-game-progress-bar`), kickoff `<time>` in `LiveGameGroup` headers (`live-game-header`), and notable-play feeds with top 3 + `<details>` overflow (`live-game-plays`).
- Added `TestSlipLiveUXSegmentedBarsQuartersPlaysAndCondensedGraded` in `internal/web/slips_test.go` and rebuilt `web/static/app.css` via `go generate ./...`.

### Task 6: Docs: update `docs/concepts/slips.md` to document early-bust Live View persistence, `Before`/`Now` probability display, segmented parlay/prop bars, quartered game bars, and notable play indicators.

- Updated `docs/concepts/slips.md` (`## Live progress`) to document early-bust Live View persistence for `GRADED` slips with active games, `Before`/`Now` probability display (omitting `X% implied`, `implied-prob`, and pre-game Hit chance pills on live/settled cards), and the condensed `GRADED` top section when `LiveMode` is false.
- Documented segmented parlay and prop progress bars (unit chunks for counting-stat props, `OVER` vs. `UNDER` fill semantics, and continuous bars for spread/ML/anytime TD), 4-quarter (`Q1`–`Q4` + `OT`) game progress bars with localized kickoff timestamps, and notable-play marker dots with the `"All N plays"` feed.
- Verified `good-vibes docs lint` passes with 0 errors and 0 warnings on `docs/concepts/slips.md` and ran `good-vibes docs index`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 4

- `LiveGameGroup.NotablePlays` is ordered most recent first so templates can render the top 3 plays with `lt $i 3` and overflow plays with `ge $i 3` inside `<details>`, while still ranging over all items for timeline marker dots at `left: {{.GamePct}}%`.
- `LiveGameGroup.Quarters` always contains 4 items (`Q1`–`Q4`) or 5 items (`Q1`–`Q4`, `OT`) for linked games, each with `Label` and `FillPct` (`0..100`).
- `SlipLiveView.Segments` and `LegLiveView.Segments` contain `FillPct` (`0..100`), `BarClass`, and `Tone`.

## Files touched

- `docs/concepts/slips.md`
- `internal/web/next_test.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `internal/web/slips_unit_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6
- Verify: verify passed: test 1.1s; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
