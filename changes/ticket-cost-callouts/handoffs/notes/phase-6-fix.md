## Done

- Gated `BuildChanceBreakdown`'s `vigStackImpact` call on `review.Build.Scored` so ungraded slips cannot set `HasVigDrag` or print the vig note from their cut alone, and added tests for an ungraded high-cut slip and a `ForViewer` high-cut subset.
- Deleted the dead `Explanation.Anchor` field, `ExplanationView.AnchorHref`, and the `explanationView` anchor branch.
- Commented `sampleParlayBand`'s graded-count gate to explain that it keeps the sampled slip set identical to the old A–F report.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 6 is complete. All phase review issues are fixed.

## Commit

fix: gate vig drag and remove dead anchor plumbing

Ungraded slips could print the vig note from a guessed cut, and the deleted row partial left anchor plumbing behind. The comment on the eval grade gate preserves why the sampled slip count stays fixed.
