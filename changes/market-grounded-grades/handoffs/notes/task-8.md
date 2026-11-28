## Done

- Added `Side` and `OppositeSide` labels to `analyzer.ModelLean` in `internal/analyzer/grade.go` and populated them in `internal/analyzer/grade_v2.go`.
- Added `ModelLeanView` and `buildModelLeanView` in `internal/web/analyzer.go` formatting `"Our model leans <Side>: <X>% vs. market <Y>%."`, defaulting the gate label to `"Explain-only until it beats real lines"`, and setting `ShowOnGlance` when `|model - fair| >= 4` percentage points.
- Rendered the Model lean block in the drawer (`data-model-lean`) and the glance-card lean line (`data-model-lean-glance`) in `web/templates/partials.html`, with rendering tests in `internal/web/analyzer_test.go`.
- Added `modelv2.ValidateGateProvenance` and `modelv2.ValidateMarketGateProvenance` in `internal/modelv2/gates.go` along with CI tests (`TestEmbeddedGates_ProvenanceRules`, `TestValidateGateProvenance`) in `internal/modelv2/gates_test.go` enforcing archive source, `n >= 250`, positive `LogLossSkill` and `FlatROI`, and evaluation weeks strictly after `CalWeeks`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `ModelLeanView` is populated on `GradeView.ModelLean` for leg grades and flips the side/probabilities when `ModelProb < FairProb`.

## Commit

Render model lean in drawer and glance card

Surface the model's lean and real-line gate status in the leg drawer and on glance cards when it differs from market fair by at least 4 points, and enforce gate provenance rules in CI.
