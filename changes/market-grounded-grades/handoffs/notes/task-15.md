# Task 15: Docs: update `docs/concepts/analyzer.md` (distributional models, market blending) and `docs/reference/analyzer-rules.md` (model families) to describe real-line calibration and the insufficient state.

## Done

- Updated `docs/concepts/analyzer.md` under distributional prop models, real-line calibration, and copula script scoring to describe `--real-lines` chronological 60/40 calibration/validation, the `insufficient` state, outcome-fit NLL checks, and the 100-pair copula SGP threshold.
- Updated `docs/reference/analyzer-rules.md` under `Prop Distributions, Shrinkage, and Calibration` with the `DistModelArtifact` / `ArtifactBundle` provenance fields, sample thresholds (`>= 2` weeks, `>= 40` calibration rows, `>= 250` validation rows, `>= 100` SGP pairs), and identity calibrator / skipped-gate behavior when `insufficient`.
- Verified `good-vibes docs lint` passes with 0 errors and no warnings on the edited files.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

Document real-line calibration and insufficient state

Describe how offline prop calibration uses real archived lines and marks sparse or unbacked markets as insufficient instead of using synthetic data. Keeping the concept and reference docs aligned with the real-line training pipeline prevents confusion about why unverified markets remain explain-only.
