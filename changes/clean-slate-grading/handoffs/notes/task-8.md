## Done

- The research bet page now renders the chance and value pills with their receipts through `leg-review-pills`, using `analyzer.GradeLeg` and `board.ValueReason`.
- Removed the Build Grade pill, pillar grid, warning cards, and the lower `Grade & analyzer` breakdown with its factor rows.
- Added a **Line context** card with plain facts: forecast wind/rain, player injury status, last-5 median vs. the line, and the opponent's matchup rank.
- Game-market bets reuse the same card for the forecast and the opponent's overall EPA rank from Team context; player bets read the player and nflverse loaders already loaded for research.
- Handler tests cover the pills, receipts, line facts, ordering, and the absence of the removed blocks.

## Deviations

- The old research warning list is gone instead of sitting beside the new facts, because the facts it carried are what the Line context list now shows. `betWarnings` and `AnalyzerWarningView` went with it.
- `board.ExploreReason` is deleted. The bet page now uses `board.ValueReason`, as the board and explorer already do, so one rule names the top value row everywhere.

## Open issues

- Game-market bets have no player injury or last-5 median row; the Team context card still owns those injury details.
- The summary still prints the implied percentage beside the odds even though the chance pill is now there. The docs pass should decide whether that duplicate goes away.
- `GradeView` and the build-grade partials remain for slips, record pages, and the highlights strip until their later phases.

## Next-phase notes

- Reuse `leg-review-pills` and `analyzer.GradeLeg` for the highlights strip; `Review` is the field shape those templates expect.
- Use `board.ValueReason` anywhere a per-leg reason is still needed.
- `AnalyzerWarningView` is gone. `AnalyzerLegView` stays because construction banners use it.
- `buildLineContext` is specific to the bet page and does not need a shared abstraction.

## Commit

Render research bet pills and line facts

The bet page now leads with the same chance and value pills as the board and explorer, so one leg reads the same everywhere. The Line context list keeps the forecast, injury, median, and matchup facts the old warnings carried without scoring them.
