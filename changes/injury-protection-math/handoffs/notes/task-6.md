## Done

- Added `ProtectionAdviceView`, `protectionAdviceView`, `protectionLegs`, `isProtectionEligibleLeg`, and `inferLegPosition` in `internal/web/protection.go`.
- Wired `ProtectionAdviceView` into `ExportView` and `exportView` in `internal/web/export.go` using `parlay.EvaluateProtection(..., parlay.DefaultProtectionFeePct)`.
- Rendered the injury-protection callout banner above the sportsbook buttons in `slip-export` (`web/templates/partials.html`) when `Protection.Show` is true.
- Added `TestExportCardProtectionAdvice` in `internal/web/export_test.go` covering skip, borderline, take, game-line/under omission, and open-slip omission.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 7 can reuse `ProtectionAdviceView`, `protectionAdviceView`, and `protectionLegs` from `internal/web/protection.go` directly in `payoutView`.

## Commit

Surface injury protection advice on locked slip export

Locked slips with eligible player-prop overs or anytime TDs now show a deterministic take, close-call, or skip callout right above the sportsbook export buttons so members can decide before placing their tickets.
