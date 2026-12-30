## Done

- Added `TeamStyleMatchup` with away/home `PaceRows` (plays/game and pass rate) and `PassRushRows` (offensive-line sacks allowed versus opposing pass rush of sacks plus QB hits) showing values, league ranks 1..32, and rank tiers, loaded from cached nflverse team weeks for each game context.
- Mapped `TeamStyleMatchup` and `UsageTile.TermSlug` through `internal/web/research.go`, and rendered one-tap `term-tip` popovers on new player usage tiles plus a compact Pace & Pass Rush block below the EPA matchup chart in `web/templates/research_bet.html`.
- Added plain-English glossary entries for `air-yards`, `yac`, `explosive-plays`, `separation`, `stacked-box`, `ryoe`, `time-to-throw`, `tight-window-pct`, `pace`, `pass-rate`, and `pass-rush`, and updated the glossary rendering/filter tests for the expanded term list.
- Added research and web mapping/rendering tests covering ranks, tiers, Week 1 omission when pace/pass-rush values are absent, and term-tip output on advanced tiles; ran `go generate ./...`, `go test -short ./...`, and `golangci-lint run ./internal/research ./internal/web`.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- None.

## Commit

feat(research): add team pace and pass-rush bars

Team pages only showed EPA ranks, and new player tiles had no plain-language explainers. Adding pace, pass rate, and pass-rush matchups with ranked bars plus glossary tips makes the advanced stats readable at phone width.
