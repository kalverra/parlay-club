# Phase 1 fix

## Done

- Scoped the slip panel's player-estimate comparison to the viewer's own legs, leaving teammates' legs at market chance on Co-Op and revealed Versus slips, and added a two-member panel test.
- Labelled price-fallback anchors as `Implied from the price: N%` on the reasoning sheet and carried `AnchorImplied` on the sheet view; added an implied-anchor assertion.
- Exported `slips.ReasonTagCodes()` and `slips.RiskTagCodes()` and removed the duplicated vocabularies from `internal/web/reasoning.go`.
- Documented `GET /legs/{id}/reasoning` and `PUT /legs/{id}/reasoning` in `docs/reference/routes.md`.
- Restored the `internal/board` starter latency budget to 15ms after confirming the test passes in isolation.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `LegReasoningSheetView.AnchorImplied` is set whenever the anchor comes from the raw price's implied chance.
- Use `slips.ReasonTagCodes()` and `slips.RiskTagCodes()` for any future reasoning pickers so tag order stays owned by `internal/slips`.

## Commit

fix(slip): scope panel estimates to viewer

Co-Op slips summed every member's saved estimate into a line labelled "Your estimates", and fallback price anchors looked like sharp Vegas chances. Counting only the viewer's legs and labelling implied anchors keeps the summary honest and the sheet clear.
