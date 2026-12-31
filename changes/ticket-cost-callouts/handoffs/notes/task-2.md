## Done

- Added `LintNote` (`-1`) below Green and moved `one_game_pile` and `same_game_parlay` to it with neutral, advice-free copy; catalog rows now carry `Note`.
- Handled `Note` in web labels, neutral styles, tray notes, the grading catalog, and eval severity names; the tray renders Note findings as quiet slip-wide notes.
- Counted Note findings with Yellow in the optimizer's single-leg, pair-table, and final scoring paths so rankings do not move.
- Added `suggestions_snapshot_test.go` pinning ordered suggestion legs from highlights, fit highlights, the optimizer in all three modes, and starter bases, plus targeted optimizer Note-count and render tests.
- Updated the linter docs in `docs/reference/analyzer-rules.md` and `docs/concepts/analyzer.md`, and the glossary's `Construction linter` entry.

## Deviations

- The design did not give exact neutral strings; kept the existing titles and removed the warning and advice clauses (`One bad quarter takes them all.` and `split across games...`), leaving `Books pay less on same-game combos.` on `same_game_parlay`.
- The snapshot test captures ordered leg keys rather than whole structs so it pins ranking without coupling to later copy changes.
- Eval correlations now include Note findings (the old explicit Red/Yellow/Green filter would have dropped them) with the label `note` ranked after yellow.

## Open issues

- The grading guide prose in `internal/web/templates/analyzer_guide.html` still names only Yellow and Green; the guide/catalog rewrite in Phase 2 should add Note wording.

## Next-phase notes

- `LintNote` is `-1`, so Green remains the zero value and the existing integer sort yields Red, Yellow, Green, Note.
- `trayLintShownOnLeg` still shows only Red and Green under leg rows; Yellow and Note go through `traySlipNotes` as slip-wide notes, with Note getting `ui-slip-note--quiet` and `.lint-note` neutral colors.
- `TestSuggestionOutputSnapshot` in `internal/board/suggestions_snapshot_test.go` should keep passing through the later phases unless an intended change alters suggestion ranking.

## Commit

feat(analyzer): add quiet Note lint level

Putting two or more legs in one game is common, so those findings should read as plain notes instead of Yellow warnings without changing suggestion rankings. The optimizer still counts them like Yellow findings, and the web, guide, eval, and docs now show the quieter level.
