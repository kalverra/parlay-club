## Done

- Rejected unjoined (`rv.Next.Step == slips.StepJoin`) and wrong-week (`reqSlip.WeekID != weekID`) slips in `loadRequestedSlipView`, passing `weekID` through `pickBuildTarget`, and gated `AddPostURL` in `attachCardSlipImpact` on `activeSlip.Next.Step == slips.StepPick` so full slips keep their impact preview without broken `+ Add` forms.
- Normalized `query.SlipID = targetView.Slip.ID` unconditionally in both `research` and `researchExplore` whenever `targetView != nil`, preventing stale requested IDs from leaking into `Explore.SlipID`, `ViewTabs`, `SelfExploreURL`, `#research-filters`, or `Hx-Push-Url`.
- Passed the active `slips.View` into `buildSlipOptions` so an open slip that reaches its leg limit (`StepWaiting` or `StepFinalize`) stays present and marked `Selected: true` in `#build-slip-select`.
- Extracted shared `loadEditableOpenViews` and `loadDraftSlipView` helpers (with `AddDBTiming` and optional `weekGames` reuse) and called them from both `researchHandlers` and `buildWorkbenchForSlip`.
- Added tests in `internal/web/build_workbench_test.go` covering `GET /build/workbench` (default, `?oob=1`, `?draft=1`, and Versus privacy), unjoined `?slip_id=` rejection, `Hx-Push-Url` and tab `slip_id` normalization on rejected/overridden `?slip_id=`, and disabled `+ Add` plus preserved `<select>` option on a full open slip.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 3 can build the `Best Fits` and `Game Scripts` panels directly on the normalized `query.SlipID` and `targetView` passed into `buildExploreWithSlip`, and reuse `loadEditableOpenViews` / `loadDraftSlipView` when needed.

## Commit

fix(web): tighten Build workbench slip resolution

Ensure requested slips belong to the current week and viewer membership, keep full open slips selected without active add forms, and normalize fallback slip IDs across explorer URLs and tabs. Share editable/draft slip loading helpers with DB timing and add tests for `/build/workbench` and the new edge cases.
