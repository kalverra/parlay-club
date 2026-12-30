# Phase 3: Phase 3: Team pace/pass-rush visuals, templates, and glossary explainers

## Done

### Task 4: Add `TeamStyleMatchup` (Pace, Pass Rate, and Pass Rush vs. Protection with ranks and…

- Added `TeamStyleMatchup` with away/home `PaceRows` (plays/game and pass rate) and `PassRushRows` (offensive-line sacks allowed versus opposing pass rush of sacks plus QB hits) showing values, league ranks 1..32, and rank tiers, loaded from cached nflverse team weeks for each game context.
- Mapped `TeamStyleMatchup` and `UsageTile.TermSlug` through `internal/web/research.go`, and rendered one-tap `term-tip` popovers on new player usage tiles plus a compact Pace & Pass Rush block below the EPA matchup chart in `web/templates/research_bet.html`.
- Added plain-English glossary entries for `air-yards`, `yac`, `explosive-plays`, `separation`, `stacked-box`, `ryoe`, `time-to-throw`, `tight-window-pct`, `pace`, `pass-rate`, and `pass-rush`, and updated the glossary rendering/filter tests for the expanded term list.
- Added research and web mapping/rendering tests covering ranks, tiers, Week 1 omission when pace/pass-rush values are absent, and term-tip output on advanced tiles; ran `go generate ./...`, `go test -short ./...`, and `golangci-lint run ./internal/research ./internal/web`.

### Phase review fix

- Gated team style rows per team and metric: a side without data now shows `—` with no rank or bar, missing teams are excluded from league rankings, and a row is omitted when neither game team has that metric. Added a partial-data test covering both partial sides and an all-missing matchup.
- Added a `def-snap-share` glossary entry and pointed the defensive `Def Snap %` usage tile at it instead of the offensive `snap-share` entry.
- Gated `loadTeamStyleMatchup` behind a new `IncludeStyleMatchup` request flag (mirroring `IncludeFormChart`) in `BetRequest` and `LoadTeamContext`, passed only from the full bet research page so pick-time and slip-leg previews skip the query.
- Extracted the duplicated style row markup into a shared `team-style-row` partial in `partials.html` and used it for both pace and pass-rush groups.
- Shortened the pass-rush row labels and showed each side's metric label next to its value without clipping the row label.

## Deviations

### Task 4

- None.

## Open issues

### Task 4

- None.

## Next-phase notes

### Task 4

- None.

## Files touched

- `internal/research/bet.go`
- `internal/research/player.go`
- `internal/research/player_test.go`
- `internal/research/team_charts.go`
- `internal/research/team_charts_test.go`
- `internal/web/docs.go`
- `internal/web/docs_handlers_test.go`
- `internal/web/docs_test.go`
- `internal/web/player_visual_mapping_test.go`
- `internal/web/research.go`
- `internal/web/research_test.go`
- `internal/web/team_research_mapping_test.go`
- `web/templates/partials.html`
- `web/templates/research_bet.html`

## Run log

- Mode: 
- Checkpoints: task-4, phase-3-review-2
- Verify: verify passed: gv-fix 200ms, generate 500ms, mod 0s, lint reused, changed: internal/research/team_charts.go, test 9.1s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
