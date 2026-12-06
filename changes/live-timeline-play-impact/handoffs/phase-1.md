# Phase 1: Phase 1: Parlay-aware play impact evaluation in progress engine

## Done

### Task 1: Extend `NotablePlay` and `NotablePlaysForLegs` in `internal/progress/plays.go` to…

- Added `PlaySentiment` (`helps`, `hurts`, `mixed`, `neutral`) and `PlayLegImpact` (`LegID`, `Selection`, `Sentiment`, `Summary`) types and extended `NotablePlay` with `Sentiment` and `Impacts` in `internal/progress/plays.go`.
- Updated `NotablePlaysForLegs` and `buildLegPlayMatchers` to evaluate every matching leg per play instead of short-circuiting on the first match, normalizing leg sides (`OVER`, `UNDER`, `YES`/`NO` for `ANYTIME_TD`, default `OVER` for player props) and resolving backed team abbreviations from `leg.Team`, `leg.Selection`, or matched box-score players.
- Scoped `TEAM_TOTAL` matchers to the backed team when known, extended player-prop matching to include turnovers and negative-yard plays, and implemented deterministic per-market impact rules and net `aggregateSentiment`.
- Added table-driven unit tests in `internal/progress/plays_test.go` covering `SPREAD`, `ML`, `TOTAL`, `TEAM_TOTAL`, player props (`PASS_YDS`, `RUSH_YDS`, `RECEPTIONS`, `PASS_TDS`, `ANYTIME_TD`, `KICKER_PTS`), multi-leg mixed/aligned plays, and missing team/side neutral fallbacks.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- `NotablePlay.Sentiment` uses string values `"helps"`, `"hurts"`, `"mixed"`, `"neutral"` and `NotablePlay.Impacts` carries ordered `[]PlayLegImpact` entries ready for `NotablePlayView` and `NotablePlayImpactView` in `internal/web/slips.go`.

## Files touched

- `internal/progress/plays.go`
- `internal/progress/plays_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 100ms, generate 600ms, lint reused, changed: internal/progress/plays.go, internal/progress/plays_test.go, test reused; skipped: actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
