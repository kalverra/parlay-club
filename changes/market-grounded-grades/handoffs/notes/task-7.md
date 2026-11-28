## Done

- Added `GateFile`, `MarketGate`, `Provenance`, and embedded `internal/modelv2/artifacts/gates.json` loading (with SHA-256 verification against the decompressed `ArtifactBundle` payload, shipping with no passed gates).
- Added `ModelLean` and `LegGrade.Lean` in `internal/analyzer` with the prop input-adequacy check (stats present, `GamesPlayed >= 1`, and at least 75% non-NaN raw features).
- Wired `nfelo` as a `ModelLean` for `SPREAD` and `ML` under `nfelo:<MARKET>` and applied the gated blend bounded by `V2Config.MaxLeanShift` (`0.04`) only when a market's gate passes.
- Added tests for no-gate, matching-gate, and mismatched-hash fixtures in `internal/modelv2` and `internal/analyzer`, nil lean for missing/inadequate stats, and an `internal/board` highlights test proving model-favored, worse-than-fair legs never surface.

## Deviations

None.

## Open issues

- `LegGrade.Lean` is populated on `LegGrade` and ready for UI/template rendering ("Model lean" drawer block and >=4pt glance-card line) and `docs/` updates in the remaining tasks.

## Next-phase notes

- `ArtifactBundle.SHA256` is the hex SHA-256 of the decompressed JSON artifact bytes, and `LoadEmbeddedGates` returns `nil` (explain-only) whenever `gates.json` is missing, malformed, or hash-mismatched.
- `V2Config.MaxLeanShift` defaults to `0.04` in `DefaultV2Config`.

## Commit

Add gated ModelLean and embedded gates.json support

Keep model predictions and nfelo projections explain-only until an offline real-line gate file matching the embedded artifact hash confirms market skill, ensuring leg grades and board highlights stay grounded in market prices.
