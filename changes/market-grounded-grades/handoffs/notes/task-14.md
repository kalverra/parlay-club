# Task 14: Extend the artifact schema in `internal/modelv2` and `ml/export.py` for per-market provenance and `cal_weeks`. - Evaluate the copula SGP check on real same-game pairs when there are at least 100. - Add a provenance column to `ml/reports/latest.md`. Regenerate parity vectors. - Regenerate the artifact when the nflverse cache is available; otherwise leave the artifact and note it in the handoff, since an unregenerated artifact is still explain-only.

## Done

- Extended `internal/modelv2.DistModelArtifact` (`RealLineStatus`), `ValidationSummary` (`OutcomeFitNLL`, `NaiveEWMANLL`, `SufficientMarkets`, `SGPCount`, `SGPStatus`, `ClasswiseECE`, `StabilityMAE`), and `Validate()` to enforce per-market `provenance` and `cal_weeks` rules.
- Extended `ml/export.py` (`build_artifact_bundle_dict` and `validate_artifact_bundle_dict`) to export and validate the new validation summary fields, `cal_weeks`, `real_line_status`, and archive provenance.
- Added unit tests for `evaluate_real_sgp_log_loss` (`< 100` vs `>= 100` pairs) in `ml/tests/test_copula.py`, and provenance guard tests in `internal/modelv2/artifact_test.go` and `internal/modelv2/gates_test.go`.
- Updated `internal/modelv2/parity_test.go` (`TestEmbeddedTrainedArtifactAndValidationGates`) to gate market-comparison assertions on `SufficientMarkets` and `SGPStatus == "sufficient"` while always checking the outcome-fit NLL gate.
- Regenerated `internal/modelv2/artifacts/v2.json.gz`, `internal/modelv2/testdata/parity_vectors.json`, and `ml/reports/latest.md` (with the Provenance column) from the local nflverse cache, and updated `internal/modelv2/artifacts/gates.json` to the new artifact SHA-256 (empty `markets`, explain-only).

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

Extend artifact schema for provenance and regenerate

Record per-market real-line status, provenance, and calibration weeks in the modelv2 artifact schema and Python exporter so CI can enforce real-line provenance guards. Regenerate the embedded artifact, parity vectors, and validation report from the cached nflverse dataset in explain-only mode.
