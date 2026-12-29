## Done

- Gated the Build screen Starter Bases shelf on `activeSlip.Next.Step == slips.StepPick` so editable slips past pick (such as a revealed Versus slip) never render failing "Load base" buttons.
- Extracted shared `starterOptionsForSlip` in `internal/web/slips.go` and routed the slip hub, pick board, and Build screen through it, each setting only its surface-specific options.
- Added Build-screen tests for a scoped Co-Op shelf with a teammate leg and viewer-only slot fill, Versus per-leg and ticket rule compliance with pre-reveal privacy, the single-open-slot guard, and the past-pick gate.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Reuse `starterOptionsForSlip(slip, remainingSlots, slipLegs, boost)` for any new Starter Bases surface before adding surface-specific `MaxBases`, `SameGameOnly`, or `LockedGameID` overrides.
- `TestBuildScreenHidesStarterBasesWhenSlipPastPick` covers the Build target path where `loadRequestedSlipView` accepts an editable slip whose `Next.Step` is past Pick.

## Commit

fix(web): gate build shelf and share starter options

The Build shelf could offer Load base on an editable slip that was past its pick step, and the same options assembly had been copied across three surfaces. Gate on StepPick and keep the shared constraints in one helper.
