## Done

- Removed the write-only `BetResearchView.AddReason` field and its assignment, leaving `AddReasonText` as the research page's single reason representation.
- Kept the research add-target error path answering 500 through `AddTargetsError`, `BetAddTargetView` branching on `IsDraft` alone, and the missing-requested-slip reader test.
- Reworded the shared chooser/research helper comments to name both surfaces.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `BetResearchView` carries `AddReasonText` only; the chooser's `BetAddSheetView` still carries `Reason` and `ReasonText`.
- A failed `LoadAddTargets` read on bet research makes `renderBet` answer 500 with no add block, matching the chooser.

## Commit

fix(web): drop unused research add reason

The research view kept a reason-code field that no template or code read after the error-path fix. Removing it leaves one reason representation on the research page while preserving the 500 behavior and shared helper names.
