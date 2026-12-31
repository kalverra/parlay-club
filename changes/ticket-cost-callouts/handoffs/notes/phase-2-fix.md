## Done

- Exported `analyzer.CutDollars` as the one formatter for the cut's whole-dollar text and sub-dollar floor, used it in `buildBookCut`, and removed `fitCutDollars` from `internal/research`.
- Rewrote the two stale sentences in `docs/reference/analyzer-rules.md` so the slip panel strip and ticket read name the book's cut, callout, pacing, and findings.
- Updated the tray comment in `internal/web/pick.go` to say the callout's Red finding is left out of the notes and the strip keeps the cut chip, callout, and pacing.
- Renamed `lintViewsWithoutCallout` to `findingsWithoutCallout` and deleted the unused `BookCutView.Share` field and assignment.
- Assigned `BookCut.Headline` once before the short-label branch in `buildBookCut`, so the headline rule no longer appears twice.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`analyzer.CutDollars` is now the shared formatter for any later surface that needs cut dollars. `ParlayGrade` remains in place for the later phase that replaces it with `BuildScore`; the Record Book, market report, and grading guide internals still reflect the old grade until their tasks land.

## Commit

refactor: share cut dollar formatting

The research fit text repeated the analyzer's sub-dollar cut rule, so the two could drift. Exporting one formatter and fixing the stale docs and names keeps the cut copy and phase 2 comments aligned with the surfaces they describe.
