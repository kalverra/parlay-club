# Phase 3: Phase 3: Measure the archive before and after

## Done

### Task 6: Run `go run ./cmd/eval --db <prod clone> --format text` before and after the change and…

- Ran `go run ./cmd/eval --db data/prod-clone/prod-2026-12-29.db --format text` before and after the change against the same 2026-12-29 prod clone; before matched the design baseline exactly and data coverage was identical.
- Recorded the new `PRICE TAG PAYOUT EFFICIENCY`: `Good Price` 395 decided legs (0.67% of 59,316), 50.4% hit, −4.0% ROI; `Fair Price` 48,845 (82.4%), 42.5% hit, −10.6% ROI; `Rip Off` 10,076 (17.0%), 70.8% hit, −6.7% ROI. That is within the simulated ~1% / ~17% expectation (no constants tuned).
- Recorded the new `PARLAY GRADES` letter mix on 8,750 synthetic slips: A 5,701, B 3,015, C 34, D 0, F 0 (before: A 2,817, B 5,702, C 228, D 3, F 0). A rose from 32.2% to 65.2%, so the Parlay letter bands need a follow-up.
- Recorded `Good Price` policy sample counts before → after: 2-leg Safe 37 → 8, 3-leg Balanced 30 → 19, 3-leg Longshot 26 → 5, Cross-game 2-leg 48 → 32, 4-leg Safe 18 → 3, 5-leg Safe 13 → 2, 6-leg Safe 9 → 1, 5-leg Balanced 17 → 10, 5-leg Longshot 15 → 1. Every policy row still prints with nonzero slips.
- Wrote the full measurement into `changes/earned-price-tags/handoffs/phase-3.md`.

## Deviations

### Task 6

None. The archive landed inside the design's stated expectation, so no constants were tuned.

## Open issues

### Task 6

- Parlay letter bands collapse upward (A 5,701 of 8,750 slips, D and F empty). A follow-up change should retune the bands; out of scope for this change.
- `Good Price` policy samples are thin but nonzero; no row stopped printing.
- `Fair Price` ROI (−10.6%) is now worse than `Rip Off` (−6.7%) because `Rip Off` skews to high-hit chalk favorites while estimated-hold high-vig legs sit in `Fair Price`; worth a future look, not tuned here.

## Next-phase notes

### Task 6

- The change can close. The archive calls for one follow-up: retune the Parlay letter bands. No shelf stopped filling in the eval run; all `Good Price` policy rows remain nonzero.

## Files touched

None.

## Run log

- Mode: 
- Checkpoints: task-6
- Verify: verify passed: gv-fix 200ms, betterleaks 0s; skipped: generate (no matching files), mod (no matching files), lint (no matching files), test (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
