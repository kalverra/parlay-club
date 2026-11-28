# Phase 3: Phase 3: Model lean behind the real-line gate

## Done

### Task 7: Add `ModelLean` to leg grades with the input-adequacy check (stats present, games played ≥ 1, at least 75% of features non-NaN). - Make nfelo a lean for SPREAD and ML under `nfelo:<MARKET>`. - Load the embedded `gates.json` in `internal/modelv2`, checking `ArtifactSHA256`; missing or mismatched means explain-only. - Apply the gated blend with `MaxLeanShift` only for passed markets. - Ship with no passed gates. - Tests: no-gate, matching-gate, and mismatched-hash fixtures; a nil lean for missing stats; a highlights test proving model-favored, worse-than-fair legs never surface.

- Added `GateFile`, `MarketGate`, `Provenance`, and embedded `internal/modelv2/artifacts/gates.json` loading (with SHA-256 verification against the decompressed `ArtifactBundle` payload, shipping with no passed gates).
- Added `ModelLean` and `LegGrade.Lean` in `internal/analyzer` with the prop input-adequacy check (stats present, `GamesPlayed >= 1`, and at least 75% non-NaN raw features).
- Wired `nfelo` as a `ModelLean` for `SPREAD` and `ML` under `nfelo:<MARKET>` and applied the gated blend bounded by `V2Config.MaxLeanShift` (`0.04`) only when a market's gate passes.
- Added tests for no-gate, matching-gate, and mismatched-hash fixtures in `internal/modelv2` and `internal/analyzer`, nil lean for missing/inadequate stats, and an `internal/board` highlights test proving model-favored, worse-than-fair legs never surface.

### Task 8: Render the Model lean block in the drawer and the glance-card lean line (|model − fair| ≥ 4 points). - Copy: "Our model leans …", labeled "Explain-only until it beats real lines" or with the passed gate's sample note. - Add a CI test enforcing the gate provenance rules (archive source, n ≥ 250, positive skill and ROI, weeks after `CalWeeks`).

- Added `Side` and `OppositeSide` labels to `analyzer.ModelLean` in `internal/analyzer/grade.go` and populated them in `internal/analyzer/grade_v2.go`.
- Added `ModelLeanView` and `buildModelLeanView` in `internal/web/analyzer.go` formatting `"Our model leans <Side>: <X>% vs. market <Y>%."`, defaulting the gate label to `"Explain-only until it beats real lines"`, and setting `ShowOnGlance` when `|model - fair| >= 4` percentage points.
- Rendered the Model lean block in the drawer (`data-model-lean`) and the glance-card lean line (`data-model-lean-glance`) in `web/templates/partials.html`, with rendering tests in `internal/web/analyzer_test.go`.
- Added `modelv2.ValidateGateProvenance` and `modelv2.ValidateMarketGateProvenance` in `internal/modelv2/gates.go` along with CI tests (`TestEmbeddedGates_ProvenanceRules`, `TestValidateGateProvenance`) in `internal/modelv2/gates_test.go` enforcing archive source, `n >= 250`, positive `LogLossSkill` and `FlatROI`, and evaluation weeks strictly after `CalWeeks`.

### Task 9: Docs: add the glossary terms **Model lean** and **Real-line gate**. Document the lean, the gate file, and the gate lifecycle in `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.

- Added **Model lean** and **Real-line gate** to [GLOSSARY.md](../../../../GLOSSARY.md).
- Documented the model lean, `internal/modelv2/artifacts/gates.json`, and the gate lifecycle (including the `stateDiagram-v2` lifecycle) in [docs/concepts/analyzer.md](../../../../docs/concepts/analyzer.md).
- Documented input adequacy, `ModelLean`, `GateFile`/`MarketGate`/`Provenance` schema, gated `MaxLeanShift` blending, UI rendering rules, and CI provenance validation in [docs/reference/analyzer-rules.md](../../../../docs/reference/analyzer-rules.md).
- Verified `good-vibes docs lint` passes with 0 errors.

## Deviations

None.

## Open issues

### Task 7

- `LegGrade.Lean` is populated on `LegGrade` and ready for UI/template rendering ("Model lean" drawer block and >=4pt glance-card line) and `docs/` updates in the remaining tasks.

## Next-phase notes

### Task 7

- `ArtifactBundle.SHA256` is the hex SHA-256 of the decompressed JSON artifact bytes, and `LoadEmbeddedGates` returns `nil` (explain-only) whenever `gates.json` is missing, malformed, or hash-mismatched.
- `V2Config.MaxLeanShift` defaults to `0.04` in `DefaultV2Config`.

### Task 8

- `ModelLeanView` is populated on `GradeView.ModelLean` for leg grades and flips the side/probabilities when `ModelProb < FairProb`.

### Task 9

- Phase 4 can now document real-line training, eval export, and gate-writing workflows alongside the Phase 4 implementation.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/reference/analyzer-rules.md`
- `internal/analyzer/grade.go`
- `internal/analyzer/grade_v2.go`
- `internal/analyzer/model_lean_test.go`
- `internal/board/highlights_test.go`
- `internal/modelv2/artifact.go`
- `internal/modelv2/artifacts/gates.json`
- `internal/modelv2/gates.go`
- `internal/modelv2/gates_test.go`
- `internal/web/analyzer.go`
- `internal/web/analyzer_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-7, task-8, task-9
- Verify: verify passed: test 11.4s; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
