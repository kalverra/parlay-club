# Task 1: Parlay-aware play impact evaluation in progress engine

## Done

- Added `PlaySentiment` (`helps`, `hurts`, `mixed`, `neutral`) and `PlayLegImpact` (`LegID`, `Selection`, `Sentiment`, `Summary`) types and extended `NotablePlay` with `Sentiment` and `Impacts` in `internal/progress/plays.go`.
- Updated `NotablePlaysForLegs` and `buildLegPlayMatchers` to evaluate every matching leg per play instead of short-circuiting on the first match, normalizing leg sides (`OVER`, `UNDER`, `YES`/`NO` for `ANYTIME_TD`, default `OVER` for player props) and resolving backed team abbreviations from `leg.Team`, `leg.Selection`, or matched box-score players.
- Scoped `TEAM_TOTAL` matchers to the backed team when known, extended player-prop matching to include turnovers and negative-yard plays, and implemented deterministic per-market impact rules and net `aggregateSentiment`.
- Added table-driven unit tests in `internal/progress/plays_test.go` covering `SPREAD`, `ML`, `TOTAL`, `TEAM_TOTAL`, player props (`PASS_YDS`, `RUSH_YDS`, `RECEPTIONS`, `PASS_TDS`, `ANYTIME_TD`, `KICKER_PTS`), multi-leg mixed/aligned plays, and missing team/side neutral fallbacks.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `NotablePlay.Sentiment` uses string values `"helps"`, `"hurts"`, `"mixed"`, `"neutral"` and `NotablePlay.Impacts` carries ordered `[]PlayLegImpact` entries ready for `NotablePlayView` and `NotablePlayImpactView` in `internal/web/slips.go`.

## Commit

feat(progress): evaluate per-leg play impact and sentiment

Live timeline plays previously stopped at boolean matching, leaving the UI unable to tell whether a scoring play or turnover helped or hurt the slip. Collecting every matched leg per play and aggregating deterministic directional sentiment gives the web layer accurate parlay-aware dot colors and impact summaries.
