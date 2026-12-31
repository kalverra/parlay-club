## Done

- Deleted the unused `MemberBet.SlipCalloutCode` and `WeeklyCoOpSlip.CalloutCode` fields, their assignments, and their test assertions.
- Added unexported `cutDollars(share float64) int` in `internal/analyzer/cut.go` and routed `buildBookCut`, `CutShort`, and `CutBandIndex` through it.
- Removed the unreachable `grades.SlipSummaries` guard in `BuildTransparency` so the Red/clean/Green bucketing runs un-nested.
- Changed `makeSlipEntry` to take explicit `checked`, `flagged`, and `cutDollars` inputs and updated every call site.
- Rewrote the `RecordGrades.Slips` and `SlipEntry.ParlayGrade` comments to mark them as legacy-only until Phase 6 deletes them.

## Deviations

None.

## Open issues

None.

## Next-phase notes

The legacy `RecordGrades.Slips` map and `SlipEntry.ParlayGrade` field are now read by no Record Book surface and are ready for Phase 6 deletion.

## Commit

refactor: trim phase 5 leftover plumbing

The Record Book no longer reads letters, so the dead callout fields and stale comments misled readers. One shared `cutDollars` helper also keeps cut chips, bands, and headlines on the same rounding rule.
