# Phase 2: Phase 2: Segmented progress bars and notable play matching

## Done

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

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 2

- `LegProgress.Segments` and `SlipProgress.Segments` are populated for all states (`SCHEDULED`, `LIVE`, `CASHED`, `BUSTED`, `PUSH`, `VOID`, `UNAVAILABLE`); empty or all-push/void slips leave `SlipProgress.Segments` empty.
- Settled `Lost` legs emit `FillPct: 100, Tone: "lost"` segments while keeping `LegProgress.ProgressPct` at `0` for backward compatibility.

### Task 3

- `NotablePlaysForLegs(box, legs)` expects the `espn.BoxScore` and the `[]db.Leg` belonging to that game, returning plays in chronological `BoxScore.Plays` order with `GamePct` in `[0, 100]` and `ClockLabel` formatted for display.
- When `leg.Team` is omitted, `NotablePlaysForLegs` falls back to `db.StripPlayerTag` and `grader.FindPlayer` against `box.Players` to resolve the player's team abbreviation for cross-team disambiguation.

## Files touched

- `internal/progress/plays.go`
- `internal/progress/plays_test.go`
- `internal/progress/progress.go`
- `internal/progress/props.go`
- `internal/progress/segments_test.go`
- `internal/progress/slip.go`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: no checks configured
- Rounds used: 1 of 2; verify failures: 0
