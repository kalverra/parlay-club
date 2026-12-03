## Done

- Added `NotablePlay` and `NotablePlaysForLegs(box *espn.BoxScore, legs []db.Leg) []NotablePlay` in [plays.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/live-game-ux/internal/progress/plays.go) to match `BoxScore.Plays` to parlay legs in play order without duplicates.
- Implemented team/total matching (`ScoringPlay || Turnover` for `SPREAD`, `ML`, `TOTAL`, `TEAM_TOTAL`) and player prop matching (`PASS_YDS`, `PASS_TDS`, `RUSH_YDS`, `RUSH_ATT`, `RUSH_REC_YDS`, `REC_YDS`, `RECEPTIONS`, `ANYTIME_TD`, `KICKER_PTS`) with `db.NormalizePlayerName` / `F.LastName` bounded matching, team disambiguation, and meaningful-play filters (`>= 10` yards, receptions, TDs, kicker scoring plays, excluding penalties/kickoffs/punts).
- Computed `GamePct` on the 4-quarter timeline via `RemainingFraction(db.GameLive, &period, &clock)` and formatted `ClockLabel` for each matched play.
- Added unit tests in [plays_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/live-game-ux/internal/progress/plays_test.go) covering empty inputs, 4-quarter/OT `GamePct` positions, team/total markets, all player prop markets, name/team disambiguation, word boundaries, and deduplication.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `NotablePlaysForLegs(box, legs)` expects the `espn.BoxScore` and the `[]db.Leg` belonging to that game, returning plays in chronological `BoxScore.Plays` order with `GamePct` in `[0, 100]` and `ClockLabel` formatted for display.
- When `leg.Team` is omitted, `NotablePlaysForLegs` falls back to `db.StripPlayerTag` and `grader.FindPlayer` against `box.Players` to resolve the player's team abbreviation for cross-team disambiguation.

## Commit

Add notable play matching for parlay legs

Match ESPN play-by-play entries to a game's parlay legs and map each hit onto the 4-quarter timeline. This gives the live game view positioned play markers and a concise feed of plays that mattered to the slip.
