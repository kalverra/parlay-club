# Phase 3: Phase 3: Q4 blowout starter-pull dampening and observed-pace blending

## Done

### Task 3: Add Q4 blowout starter-pull dampening (`|margin| >= 21`) in…

- Added Q4 blowout starter-pull dampening (`blowoutDampener`) in `internal/progress/situation.go`, scaling Q4 leads of 21–27 by `0.40` and 28+ by `0.25` for passing/receiving/scoring props, Q4 leads of 21+ by `0.60` for rushing/scrimmage props, and Q4 deficits of 24+ by `0.65`, while keeping Q1–Q3 and OT neutral (`1.0`).
- Added bounded post-Q1 observed-pace blending (`blendObservedPace`) in `internal/progress/progress.go` and wired `elapsed = 1.0 - baseRemFrac` through `evaluateTotal`, `evaluateTeamTotal`, `evaluatePlayerProp`, `evaluateMonotonicNormalTotal`, and `evaluateNormalOverUnder` (`0%–20%` weight ramping over `elapsed` `0.25..0.75`, observed pace clamped to `0.4×–1.8×` of prior `muFull`).
- Updated `docs/reference/odds-math.md` to document `EvalOptions.FairProb`, timeout-aware Q4 bleed, `blendObservedPace`, `blowoutDampener`, and `EvaluateLegWithOptions`.
- Added unit tests `TestObservedPaceBlend` in `internal/progress/progress_test.go` and `TestBlowoutStarterPullDampening` in `internal/progress/props_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

- All three phases are complete; `good-vibes docs lint` reports a pre-existing line-budget error on `docs/reference/schema.md` (642 lines vs 640 max) from Phase 1.

## Files touched

- `docs/reference/odds-math.md`
- `internal/progress/progress.go`
- `internal/progress/progress_test.go`
- `internal/progress/props.go`
- `internal/progress/props_test.go`
- `internal/progress/situation.go`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: gv-fix changed: docs/reference/odds-math.md, generate 400ms, format reused, changed: internal/progress/progress.go, internal/progress/props_test.go, lint reused, test reused; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
