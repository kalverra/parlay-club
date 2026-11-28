# Task 13: Delete the synthetic market grid from `ml/train.py`. - Add `--real-lines` to `ml/export.py`: join by `espn_id`/season/week, tune the blend weight (range [0, 1]) and calibrator on the first 60% of real weeks, and validate on the last 40%. - Record per-market `provenance`, `cal_weeks`, and `real_line_status`; use identity calibrators for insufficient markets. - Restrict the model-vs-market gates to sufficient markets. Add the outcome-fit gate against a naive EWMA-centered distribution. - Tests: fixture real lines, the no-real-lines path, and an assertion that no synthetic `p_market` path exists.

## Done

The worker wrote no notes.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.
