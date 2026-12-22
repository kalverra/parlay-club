## Done

- Added `ParlayScore int` and `UnitsPL float64` to `record.SlipEntry` in `internal/record/service.go`, populated from `grades.SlipSummaries[slipID].ParlayScore` and the existing `slipUnitsPL` helper.
- Added `ChartPoint`, `CurveChart`, `MatrixChart`, and `ScatterChart` types plus pure builders `BuildUnitsCurve`, `BuildProcessMatrix`, and `BuildSkillChalkScatter` in `internal/record/charts.go`.
- Reused Fritsch-Carlson monotone cubic Bezier smoothing (`formatSmoothPath`/`formatSmoothArea`) matching `internal/progress/chart.go`, with deterministic quadrant overlap offsets for the 2×2 matrix and label collision offsets for the Skill vs. Chalk scatter.
- Added unit tests in `internal/record/charts_test.go` covering `< 2` point suppression, chronological accumulation, zero/break-even baselines, letter-midpoint fallback, overlap offsets, label spacing, and `Service.LoadSeason` exposing `UnitsPL` and `ParlayScore`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 2 can call `record.BuildUnitsCurve(report.Slips)`, `record.BuildProcessMatrix(report.Slips)`, and `record.BuildSkillChalkScatter(report.Book.Leaderboard, report.Season)` directly when mapping `RecordPage` in `internal/web/record.go`.
