# Phase 5: Phase 5: Train and validate on real lines only

## Done

### Task 13: Delete the synthetic market grid from `ml/train.py`. - Add `--real-lines` to `ml/export.py`: join by `espn_id`/season/week, tune the blend weight (range [0, 1]) and calibrator on the first 60% of real weeks, and validate on the last 40%. - Record per-market `provenance`, `cal_weeks`, and `real_line_status`; use identity calibrators for insufficient markets. - Restrict the model-vs-market gates to sufficient markets. Add the outcome-fit gate against a naive EWMA-centered distribution. - Tests: fixture real lines, the no-real-lines path, and an assertion that no synthetic `p_market` path exists.

The worker wrote no notes.

### Task 14: Extend the artifact schema in `internal/modelv2` and `ml/export.py` for per-market provenance and `cal_weeks`. - Evaluate the copula SGP check on real same-game pairs when there are at least 100. - Add a provenance column to `ml/reports/latest.md`. Regenerate parity vectors. - Regenerate the artifact when the nflverse cache is available; otherwise leave the artifact and note it in the handoff, since an unregenerated artifact is still explain-only.

- Extended `internal/modelv2.DistModelArtifact` (`RealLineStatus`), `ValidationSummary` (`OutcomeFitNLL`, `NaiveEWMANLL`, `SufficientMarkets`, `SGPCount`, `SGPStatus`, `ClasswiseECE`, `StabilityMAE`), and `Validate()` to enforce per-market `provenance` and `cal_weeks` rules.
- Extended `ml/export.py` (`build_artifact_bundle_dict` and `validate_artifact_bundle_dict`) to export and validate the new validation summary fields, `cal_weeks`, `real_line_status`, and archive provenance.
- Added unit tests for `evaluate_real_sgp_log_loss` (`< 100` vs `>= 100` pairs) in `ml/tests/test_copula.py`, and provenance guard tests in `internal/modelv2/artifact_test.go` and `internal/modelv2/gates_test.go`.
- Updated `internal/modelv2/parity_test.go` (`TestEmbeddedTrainedArtifactAndValidationGates`) to gate market-comparison assertions on `SufficientMarkets` and `SGPStatus == "sufficient"` while always checking the outcome-fit NLL gate.
- Regenerated `internal/modelv2/artifacts/v2.json.gz`, `internal/modelv2/testdata/parity_vectors.json`, and `ml/reports/latest.md` (with the Provenance column) from the local nflverse cache, and updated `internal/modelv2/artifacts/gates.json` to the new artifact SHA-256 (empty `markets`, explain-only).

### Task 15: Docs: update `docs/concepts/analyzer.md` (distributional models, market blending) and `docs/reference/analyzer-rules.md` (model families) to describe real-line calibration and the insufficient state.

- Updated `docs/concepts/analyzer.md` under distributional prop models, real-line calibration, and copula script scoring to describe `--real-lines` chronological 60/40 calibration/validation, the `insufficient` state, outcome-fit NLL checks, and the 100-pair copula SGP threshold.
- Updated `docs/reference/analyzer-rules.md` under `Prop Distributions, Shrinkage, and Calibration` with the `DistModelArtifact` / `ArtifactBundle` provenance fields, sample thresholds (`>= 2` weeks, `>= 40` calibration rows, `>= 250` validation rows, `>= 100` SGP pairs), and identity calibrator / skipped-gate behavior when `insufficient`.
- Verified `good-vibes docs lint` passes with 0 errors and no warnings on the edited files.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `docs/concepts/analyzer.md`
- `docs/reference/analyzer-rules.md`
- `internal/modelv2/artifact.go`
- `internal/modelv2/artifact_test.go`
- `internal/modelv2/artifacts/gates.json`
- `internal/modelv2/artifacts/v2.json.gz`
- `internal/modelv2/gates_test.go`
- `internal/modelv2/parity_test.go`
- `internal/modelv2/testdata/parity_vectors.json`
- `ml/copula.py`
- `ml/data.py`
- `ml/export.py`
- `ml/reports/latest.md`
- `ml/tests/test_copula.py`
- `ml/tests/test_leakage.py`
- `ml/tests/test_pipeline_stability.py`
- `ml/train.py`

## Run log

- Mode: 
- Checkpoints: task-13, task-14, task-15
- Verify: verify passed: test 500ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
