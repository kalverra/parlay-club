# Final gate fix notes

## Commit

fix(build): preserve is_alt, bound script reviews, and sync docs

Alternate lines added from Best Fits, Auto-Finish, or Game Scripts dropped `is_alt`, breaking exact-line links and on-slip matching. Game Scripts also ran `ReviewSlip` on every candidate row before sorting, risking unnecessary latency on full slates. This fix persists `is_alt` across all four Build add forms, bounds Game Scripts `ReviewSlip` calls to the top Red-free pool, and aligns the analyzer and route reference docs with the shipped behavior.

## Changes

- Added `IsAlt bool` to `BuildAutoFinishLegView` in `internal/web/build_fits.go` populated from `row.IsAlt`.
- Emitted hidden `is_alt` / `legs[i][is_alt]` inputs in the Auto-Finish, Best Fits card, Game Scripts `TopLeg`, and Game Scripts SGP pair add forms in `web/templates/partials.html`.
- Added `TestBuildTemplatesPreserveIsAltHiddenInputs` in `internal/web/build_fits_test.go`.
- Refactored `rankGameScriptCandidates` in `internal/research/scripts.go` to score and sort candidates before running `analyzer.ReviewSlip`, stopping once `maxScriptStackPool` (12) Red-free candidates are collected.
- Added `TestClassifyGameScriptsLargeSlateLatency` in `internal/research/scripts_test.go` (16 games x 40 rows, passes in ~0.05s under `-race`).
- Updated `docs/reference/analyzer-rules.md` to document `ExpectedValue` / `ComputeEV` and its strict gating rules.
- Updated `docs/reference/routes.md` to accurately describe `from=build` responses on `POST /slips/{id}/legs`, `POST /slips/{id}/legs/batch`, and `DELETE /legs/{id}`, and updated `GET /players/{playerID}` to reference the Build tab.

## Verification

- `go test -race -v ./internal/research -run TestClassifyGameScripts` — passed.
- `go test -race -v ./internal/web -run "TestBuildTemplatesPreserveIsAltHiddenInputs|TestBuildAutoFinish|TestBuildGameScripts"` — passed.
- `good-vibes docs lint` — 0 error(s), 22 pre-existing warning(s).
