## Done

- Added `BarSegment` (`FillPct`, `Tone`) and `Segments []BarSegment` to `LegProgress` and `SlipProgress` in [progress.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/live-game-ux/internal/progress/progress.go).
- Populated `SlipProgress.Segments` in [slip.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/live-game-ux/internal/progress/slip.go) with one segment per counting leg (`won` at 100%, `lost` at 100%, live legs at clamped `ProgressPct` with live tone, and scheduled/unavailable at 0% `neutral`).
- Added unit-based prop segmentation (`RECEPTIONS`, `REC_YDS`, `RUSH_YDS`, `RUSH_REC_YDS`, `PASS_YDS` with 25/50-yd threshold at 250, `PASS_TDS`, `RUSH_ATT`, `KICKER_PTS`) for `OVER` props and budget-used segmentation (`on_track` <= 75%, `trailing` > 75%, `lost` >= 100%) for `UNDER` props in [props.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/live-game-ux/internal/progress/props.go), plus single-segment output for `SPREAD`, `ML`, `TOTAL`, `TEAM_TOTAL`, and `ANYTIME_TD`.
- Added unit tests covering all market types, `OVER`/`UNDER` fill and tone transitions, and edge cases in [segments_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/live-game-ux/internal/progress/segments_test.go).

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `LegProgress.Segments` and `SlipProgress.Segments` are populated for all states (`SCHEDULED`, `LIVE`, `CASHED`, `BUSTED`, `PUSH`, `VOID`, `UNAVAILABLE`); empty or all-push/void slips leave `SlipProgress.Segments` empty.
- Settled `Lost` legs emit `FillPct: 100, Tone: "lost"` segments while keeping `LegProgress.ProgressPct` at `0` for backward compatibility.

## Commit

Add segmented progress bars to SlipProgress and LegProgress

Segmented progress bars give live parlay slips per-leg visibility and turn player prop bars into readable unit chunks or budget-used meters. This prepares the progress model for the segmented UI bars without changing existing probability or grading semantics.
