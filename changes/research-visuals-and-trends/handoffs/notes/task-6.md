# Task 6

## Done

- Added 1–32 EPA rank spectrum bars to the bet page team context, mapping each team's offensive and defensive ranks with a soft-to-tough gradient marker and rank label.
- Mapped `PlayerReport.ExpectedVsActual` into `PlayerResearchView` and rendered the expected-vs-actual visual callout on `/research/bet` when the market has a meaningful L5 gap.
- Kept the "Why this line is here" thesis headline visible and tucked the driver rows into a collapsed `<details>` toggle marked `data-track="research-why-toggle"`, registered in `engagement.go`.
- Added handler/template coverage in `internal/web/research_test.go` for the EPA spectrum bars, expected-vs-actual callout, collapsed drivers toggle, and absent-callout case.
- Updated `docs/concepts/slips.md` to describe the new Tier 2 bet-view visuals.

## Deviations

- Team EPA spectrum uses the five ranks the analyzer exposes (Off pass, Off rush, Def pass, Def rush, Def overall); there is no Off overall rank in the data model.

## Open issues

- `ExpectedVsActual` is rendered only on `/research/bet`; the standalone player research sheet does not render the callout yet.

## Next-phase notes

- `TeamEPAContext` in `internal/research/bet.go` now carries raw rank integers alongside the display strings.
- `PlayerResearchView.ExpectedVsActual` is `*ExpectedVsActualView` with `Label`, `Summary`, `ActualPct`, `ExpectedPct`, `Delta`, and `Over`.
- `TeamEPAContextView.Spectrum` carries `EPARankSpectrumView` rows (`Key`, `Label`, `Rank`, `RankText`, `Pct`, `HasRank`) for the 1–32 bars.

## Commit

feat(research): add bet page visual callouts

The bet view now shows EPA ranks as 1–32 spectrum bars, surfaces expected-vs-actual gaps, and collapses driver rows under the thesis so the chart and visual summary stay above the fold on a phone.
