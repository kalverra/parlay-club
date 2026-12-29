# Phase 3: Phase 3: Visual-first Research templates

## Done

### Task 5: Upgrade `research-player` in `web/templates/partials.html` to render the L5 hit-dot…

- Upgraded `research-player` in `web/templates/partials.html` with an L5 hit-dot strip, Season hit progress bar, "Beat own line" pill, and a shared-scale horizontal range bullet bar for L5 range, median, season mean, and target line.
- Added the L5/L10/Season window toggle, dynamic chart heading, per-bar historical line ticks with `vs <line>` labels, and aligned market-mapped correlated trend rows under the bars; L10/Season charts scroll horizontally with a fixed minimum column width.
- Added view mapping in `internal/web/research.go` for window options, hit dots, range bullet positions, chart scroll sizing, per-bar own-line fields, and correlated stat/trend presentation.
- Registered `research-window-toggle` in `internal/web/engagement.go` and regenerated `web/static/app.css`.
- Added handler/template coverage for the new visual primitives, historical line ticks, correlated trend rows, window toggle links, and long-window scrolling.

### Task 6: Upgrade `web/templates/research_bet.html` to render 1–32 EPA spectrum bars for team…

- Added 1–32 EPA rank spectrum bars to the bet page team context, mapping each team's offensive and defensive ranks with a soft-to-tough gradient marker and rank label.
- Mapped `PlayerReport.ExpectedVsActual` into `PlayerResearchView` and rendered the expected-vs-actual visual callout on `/research/bet` when the market has a meaningful L5 gap.
- Kept the "Why this line is here" thesis headline visible and tucked the driver rows into a collapsed `<details>` toggle marked `data-track="research-why-toggle"`, registered in `engagement.go`.
- Added handler/template coverage in `internal/web/research_test.go` for the EPA spectrum bars, expected-vs-actual callout, collapsed drivers toggle, and absent-callout case.
- Updated `docs/concepts/slips.md` to describe the new Tier 2 bet-view visuals.

### Phase review fix

- Correlated trend arrows now stay flat whenever the formatted delta renders as zero at display precision (`0`, `0%`, `+0.0%`, `+0.0`), so rows never show an arrow beside a zero delta; unit tests cover a small whole-number delta and percent/decimal zero forms.
- Preserved the prior round's fixes: metric-formatted recent/season/delta strings with handler assertions, removed dead view fields, reachable own-line tick tooltip, and updated `docs/reference/routes.md` for the shipped rendering and `?window=l5|l10|season`.

## Deviations

### Task 5

- Registered only `research-window-toggle` now. `research-why-toggle` is not used by any template until Task 6, and `TestTemplatesMarkEveryButtonAndSavingControl` requires every allowlisted tap name to appear in a template, so Task 6 must register `research-why-toggle` when it adds the collapsible "Why this line is here" control.

### Task 6

- Team EPA spectrum uses the five ranks the analyzer exposes (Off pass, Off rush, Def pass, Def rush, Def overall); there is no Off overall rank in the data model.

### Phase review fix

- None.

## Open issues

### Task 5

- Window toggle links target `/research/players/{id}` like the existing market tabs, so on `/research/bet` they HTMX-swap the player partial without preserving the bet page URL or reload window. Task 6 should decide whether the bet page needs its own window links.
- Position-tailored static `UsageTiles` still render below the visual summary; correlated trend rows now carry the game-by-game usage detail.

### Task 6

- `ExpectedVsActual` is rendered only on `/research/bet`; the standalone player research sheet does not render the callout yet.

### Phase review fix

- None.

## Next-phase notes

### Task 5

- Task 6 can render expected-vs-actual from `PlayerReport.ExpectedVsActual` (not yet mapped in `PlayerResearchView`) and reuse `LineBar` styling for 1–32 EPA spectrum bars in `research_bet.html`.
- New `PlayerResearchView` fields: `WindowOptions`, `HitDots`, `SeasonHitPct`, `BeatOwnLineHits`, `BeatOwnLineTotal`, `BeatOwnLineRate`, `RangeBullet`, `CorrelatedStats`, `ChartScrollable`, `ChartMinWidthPx`.
- `HitBarView` now carries `LineValue`, `LinePct`, `HasOwnLine`, and `BeatOwnLine`; `mapBarChartView` still keeps `LineStr` for compatibility.

### Task 6

- `TeamEPAContext` in `internal/research/bet.go` now carries raw rank integers alongside the display strings.
- `PlayerResearchView.ExpectedVsActual` is `*ExpectedVsActualView` with `Label`, `Summary`, `ActualPct`, `ExpectedPct`, `Delta`, and `Over`.
- `TeamEPAContextView.Spectrum` carries `EPARankSpectrumView` rows (`Key`, `Label`, `Rank`, `RankText`, `Pct`, `HasRank`) for the 1–32 bars.

### Phase review fix

- Phase 3 remains complete; no new constraints for later work.

## Files touched

- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/research/bet.go`
- `internal/research/correlated.go`
- `internal/research/correlated_test.go`
- `internal/web/engagement.go`
- `internal/web/research.go`
- `internal/web/research_test.go`
- `web/static/app.css`
- `web/templates/partials.html`
- `web/templates/research_bet.html`

## Run log

- Mode: 
- Checkpoints: task-5, task-6, phase-3-review-2, phase-3-review-3
- Verify: verify passed: gv-fix reused, changed: docs/reference/routes.md, generate 400ms, mod 0s, lint 9s, test 6.5s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 0
