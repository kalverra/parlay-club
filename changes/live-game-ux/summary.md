---
slug: live-game-ux
run: 20261203-021543-live-game-ux
outcome: done
generated: 2026-12-03T02:49:11Z
---

# Run summary: live-game-ux

## Outcome

- Status: done
- Branch: live-game-ux
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 30m39s
- Cost: $—
- Fresh input tokens: 2016821
- Cache read tokens: 29226958
- Cache write tokens: 0
- Output tokens: 263637

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 26873910 | $— |
| gemini-4-neon-medium | 4633506 | $— |

## Phases

### Phase 1: Extract plays from ESPN summary

Tasks:

- [x] Decode `drives.previous` and `drives.current` from ESPN `/summary` into `BoxScore.Plays` in `internal/ingest/espn/boxscore.go` and `internal/ingest/espn/summary.go`, filtering administrative plays and verifying against existing `summary_week9_featured.json` and `summary_401873043.json` fixtures.

Phase totals: 1 checkpoints, 2m41s, $—, 982911 input / 13518 output / 894182 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Decode `drives.previous` and `drives.current` from ESPN `/summary` into `BoxScore.Plays` in `internal/ingest/espn/boxscore.go` and `internal/ingest/espn/summary.go`, filtering administrative plays and verifying against existing `summary_week9_featured.json` and `summary_401873043.json` fixtures.

- Added `Play` struct and `BoxScore.Plays` slice in `internal/ingest/espn/boxscore.go` (`ID`, `Period`, `Clock`, `Text`, `Type`, `TeamAbbrev`, `Yards`, `ScoringPlay`, `Turnover`).
- Decoded `drives.previous` and `drives.current` inside `rawSummaryBoxScore` (`parsePlays`), filtering empty/administrative plays (`End Period`, `End of Half`, `End of Game`, `End of Overtime`, `Timeout`, `Official Timeout`, `Two-minute warning`, `Coin Toss`, `Injury Timeout`) and deduplicating by play ID.
- Updated `internal/ingest/espn/summary.go` doc comments for `GameSummary` and `Summary`, which share `rawSummaryBoxScore` and `parseBoxScore`.
- Added fixture and unit tests in `internal/ingest/espn/boxscore_test.go` and `internal/ingest/espn/summary_test.go` verifying `summary_week9_featured.json` (144 plays, 9 scoring, 1 turnover), `summary_401873043.json` (166 plays, 7 scoring, 4 turnovers), and `drives.current` merging/filtering.

### Phase 2: Segmented progress bars and notable play matching

Tasks:

- [x] Add `BarSegment` to `SlipProgress` (one segment per counting leg) and `LegProgress` (unit-based segments for `OVER` props and budget-used segments for `UNDER` props) in `internal/progress/`, with unit tests covering all market types and edge cases.
- [x] Add `NotablePlaysForLegs` in `internal/progress/plays.go` to match `BoxScore.Plays` to parlay legs and compute each play's `GamePct` on the 4-quarter timeline, with unit tests.

Phase totals: 2 checkpoints, 6m31s, $—, 1965822 input / 27036 output / 1788364 cache read / 0 cache write tokens

Checkpoints: task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Add `BarSegment` to `SlipProgress` (one segment per counting leg) and `LegProgress` (unit-based segments for `OVER` props and budget-used segments for `UNDER` props) in `internal/progress/`, with unit tests covering all market types and edge cases.

- Added `BarSegment` (`FillPct`, `Tone`) and `Segments []BarSegment` to `LegProgress` and `SlipProgress` in [progress.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/live-game-ux/internal/progress/progress.go).
- Populated `SlipProgress.Segments` in [slip.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/live-game-ux/internal/progress/slip.go) with one segment per counting leg (`won` at 100%, `lost` at 100%, live legs at clamped `ProgressPct` with live tone, and scheduled/unavailable at 0% `neutral`).
- Added unit-based prop segmentation (`RECEPTIONS`, `REC_YDS`, `RUSH_YDS`, `RUSH_REC_YDS`, `PASS_YDS` with 25/50-yd threshold at 250, `PASS_TDS`, `RUSH_ATT`, `KICKER_PTS`) for `OVER` props and budget-used segmentation (`on_track` <= 75%, `trailing` > 75%, `lost` >= 100%) for `UNDER` props in [props.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/live-game-ux/internal/progress/props.go), plus single-segment output for `SPREAD`, `ML`, `TOTAL`, `TEAM_TOTAL`, and `ANYTIME_TD`.
- Added unit tests covering all market types, `OVER`/`UNDER` fill and tone transitions, and edge cases in [segments_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/live-game-ux/internal/progress/segments_test.go).

### Task 3: Add `NotablePlaysForLegs` in `internal/progress/plays.go` to match `BoxScore.Plays` to parlay legs and compute each play's `GamePct` on the 4-quarter timeline, with unit tests.

- Added `NotablePlay` and `NotablePlaysForLegs(box *espn.BoxScore, legs []db.Leg) []NotablePlay` in [plays.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/live-game-ux/internal/progress/plays.go) to match `BoxScore.Plays` to parlay legs in play order without duplicates.
- Implemented team/total matching (`ScoringPlay || Turnover` for `SPREAD`, `ML`, `TOTAL`, `TEAM_TOTAL`) and player prop matching (`PASS_YDS`, `PASS_TDS`, `RUSH_YDS`, `RUSH_ATT`, `RUSH_REC_YDS`, `REC_YDS`, `RECEPTIONS`, `ANYTIME_TD`, `KICKER_PTS`) with `db.NormalizePlayerName` / `F.LastName` bounded matching, team disambiguation, and meaningful-play filters (`>= 10` yards, receptions, TDs, kicker scoring plays, excluding penalties/kickoffs/punts).
- Computed `GamePct` on the 4-quarter timeline via `RemainingFraction(db.GameLive, &period, &clock)` and formatted `ClockLabel` for each matched play.
- Added unit tests in [plays_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/live-game-ux/internal/progress/plays_test.go) covering empty inputs, 4-quarter/OT `GamePct` positions, team/total markets, all player prop markets, name/team disambiguation, word boundaries, and deduplication.

### Phase 3: Early-bust Live View, quartered game bars, and clean probabilities

Tasks:

- [x] Update `liveMode` in `internal/web/slips.go` to stay active when `slip.Status == db.SlipGraded` has active games, populate segmented bar views, `Quarters`, `NotablePlays`, and kickoff timestamps on `LiveGameGroup`, and add unit tests in `internal/web/slips_unit_test.go`.
- [x] Update `web/templates/partials.html` (`#slip-panel` and `slip-share-view`) to show only `Before` and `Now` probabilities on live/settled cards, condense the `GRADED` top section (drop `ui-next-card` and duplicate `GRADED`/`Placed` metadata, updating `internal/web/next_test.go`), render segmented parlay/prop bars, render 4-quarter (`Q1`–`Q4` + `OT`) game bars with notable-play markers and play feed, and rebuild `web/static/app.css` via `go generate ./...`.
- [x] Docs: update `docs/concepts/slips.md` to document early-bust Live View persistence, `Before`/`Now` probability display, segmented parlay/prop bars, quartered game bars, and notable play indicators.

Phase totals: 4 checkpoints, 20m41s, $—, 24744256 input / 210160 output / 23386835 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
