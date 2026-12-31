## Done

- Every `LintFinding` now carries `Kind` (`together`, `apart`, `crowded`, `book`, `report`) and a `Short` label under 24 characters; every `Detail` is one sentence of at most 100 characters with no player, owner, team, or line.
- Removed the same-game sentence from Green findings; the cut receipt's same-game note now carries that point alone.
- `CatalogEntry` exposes `LintKind` and `Short`, and the grading guide renders the short label with a `data-lint-kind` marker. Conflict callouts use the finding's `Short` label.
- Added a kitchen-sink copy test that trips all 22 codes and checks short length, one-sentence shape, length limit, and no-name/no-line rules, alongside catalog coverage checks.
- Updated the linter tables and copy notes in `docs/reference/analyzer-rules.md` and the matching analyzer concept text. `CheckComboConflict` and its pick board messages are unchanged.

## Deviations

- The design table listed `"3 in one game"` for both `one_game_pile` and `same_game_parlay`; `one_game_pile` now builds its count dynamically (`N in one game`) and `same_game_parlay` uses `"2 in one game"`, so the label matches the slip. The catalog holds example labels (`3 in one game`, `2 in one game`).
- `injured_player` uses the listed status (`Out`, `Doubtful`, and so on) as its finding `Short`; the catalog row uses the static example `Injury status` because it cannot know a slip's status.
- Weather detail says `heavy rain` instead of the old decimal rainfall so every `Detail` ends in exactly one period; wind, gust, and snow values stay.
- Updated existing web tests that asserted the old owner- or selection-bearing `Detail` text; owner leg links arrive in the next task.

## Open issues

- The callout body still renders no leg chips or pictures; the next task's `leg-link` rows will show named legs and owners when opened.
- `LintView` does not expose `Kind` or `Short` to slip and tray templates yet; the next task will wire the symbols and row labels.
- Guide linter rows show the new short label but no kind symbol yet; the next task can map `LintKind` to symbols there too.

## Next-phase notes

- Use `LintFinding.Kind` and `.Short` for symbols and labels; `CatalogEntry` carries `.LintKind` and `.Short`, and `GuideLintView` carries `.Kind` and `.Short`.
- The same-game sentence is gone from findings; the cut receipt note is the single place for it.
- Tests updated for the new detail copy include `TestPickTrayHeadsUpLinesCarryAnalyzerCopy`, `TestPickTrayRendersReviewAndRefreshesOnTrayUpdates`, `TestSlipPanelCalloutShowsShortLabelAndDetail`, and `TestPickTrayShowsOnlyConstructionFindingsOnYourLegs`; the leg-link task should assert owners through the opened rows instead.

## Commit

Add finding kinds and short labels

Give construction findings stable row labels and symbols, and keep their details to one plain sentence so slip rows can open into the linked legs rather than repeating names.
