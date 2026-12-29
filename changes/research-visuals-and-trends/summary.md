---
slug: research-visuals-and-trends
run: 20261229-210131-research-visuals-and-trends
outcome: done
generated: 2026-12-29T21:45:47Z
---

# Run summary: research-visuals-and-trends

## Outcome

- Status: done
- Branch: research-visuals-and-trends
- Close-out: written
- Close: pending
- Final verdict: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)
- Final verdict: docs:opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 11
- Duration: 35m47s
- Cost: $2.21
- Fresh input tokens: 2050419
- Cache read tokens: 52228732
- Cache write tokens: 0
- Output tokens: 411179

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 18789759 | $1.71 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 35900571 | $0.50 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 16m57s | 46% |
| Worker commands | 7m32s | 20% |
| Gate checks | 1m58s | 5% |
| Review | 10m21s | 28% |
| Overlap | 1m1s | 3% |

Buckets overlap by this much because lanes ran in parallel; the Duration counts each lane once.

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify --exec -- go test -race ./...` | other | 2 | 1m51s |
| `good-vibes verify lint` | other | 5 | 1m44s |
| `good-vibes verify test` | other | 7 | 1m21s |
| `gofmt -w internal/refresh/prune.go internal/refresh/prune_test.go internal/db/historical_lines.go && good-vibes verify lint` | lint | 1 | 30s |
| `go env GOMODCACHE` | other | 1 | 26s |

## Phases

### Phase 1: Preserve historical closing lines on settled-week prune

Tasks:

- [x] Add migration `0048_historical_lines.sql` (next sequence) creating `historical_lines`, snapshot primary closing lines (`is_alt = 0`) inside `Store.PruneSettledWeeks` (`internal/db/games.go`) before deleting settled `odds`, add `HistoricalLinesForGamesMarket` in `internal/db/historical_lines.go` (plus best-effort archive backfill helper), and add store tests; update `docs/reference/schema.md`.
- [x] Update `internal/research/charts.go` to fall back to `HistoricalLinesForGamesMarket` for settled games, compute per-bar `LinePct` and `BeatOwnLine` plus `OwnLineHits`/`OwnLineTotal` on `PlayerReport`, and add unit tests covering mixed current/historical games and missing lines.

Phase totals: 4 checkpoints, 10m20s, $0.57, 19538025 input / 164303 output / 18737816 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, phase-1-review-2, phase-1-review-3 Review fixes: 2 Integration checks: 0

#### Done

### Task 1: Add migration `0048_historical_lines.sql` (next sequence) creating `historical_lines`…

- Added `0048_historical_lines.sql` with the compact `historical_lines` table and `idx_historical_lines_game_market` index.
- `Store.PruneSettledWeeks` now snapshots primary (`is_alt = 0`, non-null `line`) closing lines into `historical_lines` before deleting raw settled `odds`, keeping the newest quote per book/side, DK/FD lines, consensus line (DK/FD average or book median), `captured_at`, and best-effort `player_id`.
- Added `HistoricalLinesForGamesMarket`, `HistoricalLine.PreferredLine(homeBook)`, and best-effort idempotent `BackfillHistoricalLinesFromArchive` in `internal/db/historical_lines.go`.
- Added store tests covering prune snapshotting, alt/null-line exclusion, DK/FD/median consensus, player ID matching, idempotent re-prune, archive line/prop backfill, pre-kickoff filtering, and unsettled-week exclusion.
- Updated `docs/reference/schema.md` to version 48 and documented the table, migration, and prune/backfill conventions.

### Task 2: Update `internal/research/charts.go` to fall back to `HistoricalLinesForGamesMarket`…

- Chart game-line lookup now prefers raw `odds` and falls back to `HistoricalLinesForGamesMarket` for settled games, honoring the viewer's home book via `PreferredLine` in both player and opponent-defense charts.
- Historical line matching allows backfilled rows with an empty team, prefers an exact team match when present, and matches by normalized player name and aliases.
- `HitBar` gains `LinePct` and `BeatOwnLine` (`Value > *Line`), and `buildBarChart` scales per-bar ticks on the same Y-axis as bar heights, including bar lines in the max value.
- `PlayerReport` gains `OwnLineHits` and `OwnLineTotal`, counted across chart bars that have a historical/current game line.
- Added tests covering mixed pruned/unpruned games, DK/FD/consensus line selection, missing-line bars, and zero own-line totals when no bar lines exist.

### Phase review fix

- Removed the `HasHistoricalLines` short-circuit from `refresh.backfillHistoricalLines`; the one-time `historical_lines:backfill` sync_state marker plus per-game skip now allow the archive backfill to recover older settled weeks even after the current prune snapshots new rows.
- Deleted the now-unused `Store.HasHistoricalLines` query.
- Extended the refresh backfill test to snapshot a newly settled game in the same pass and still assert an older archived settled game is backfilled.
- Preserved the prior fixes: player-ID-first historical lookup, storage-only `internal/db`, oddsync archive parsing, and lazy backfill wiring.

### Phase 2: Market-mapped correlated trends, expected-vs-actual, and L5/L10/Season windows

Tasks:

- [x] Add `internal/research/correlated.go` mapping each player prop market to its 2–3 core volume/opportunity metrics from `nflverse_player_weeks`, aligning game-by-game values to chart bars with recent-vs-season trend arrows and `ff_opportunity` expected-vs-actual gaps, with unit tests per position/market.
- [x] Add `Window` (`l5` / `l10` / `season`) support to `research.PlayerRequest`, `LoadPlayer`, and `internal/web/research.go` (`?window=`), with unit and handler tests.

Phase totals: 2 checkpoints, 6m35s, $0.09, 5434327 input / 64693 output / 5216438 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `internal/research/correlated.go` mapping each player prop market to its 2–3 core…

- Added `internal/research/correlated.go` with market-mapped correlated metrics for receiving, rushing, rush+rec, passing, and anytime touchdown markets, aligned 1:1 to chart bars by week/opponent with recent-3 vs. season averages and up/down/flat trends.
- Added `ExpectedVsActual` callouts from `ff_opportunity` fields using L5 actual vs. L5 expected means, emitted only when the gap is at least 10%.
- Wired `CorrelatedStats` and `ExpectedVsActual` onto `PlayerReport` and populated them during `LoadPlayer` after chart construction.
- Added unit tests for per-market mappings and formatters, bar alignment and missing weeks, trend thresholds, expected-vs-actual gaps per market, and a full `LoadPlayer` integration test.

### Task 4: Add `Window` (`l5` / `l10` / `season`) support to `research.PlayerRequest`…

- Added `Window` to `research.PlayerRequest` and `research.PlayerReport` with `NormalizeWindow` defaulting empty or unknown values to `l5`.
- `LoadPlayer` now slices chart bars, game contexts, correlated rows, and per-bar own-line counts to L5, L10, or Season while keeping L5 and season summary stats fixed.
- Threaded `Window` through `BetRequest`/`LoadBet` so `/research/bet?window=` reaches the player report.
- Wired `?window=` in the player partial, full research page/panel, and bet page handlers, and mapped `Window` onto `PlayerResearchView` (market links preserve a non-default window).
- Added `internal/research/window_test.go` plus `TestResearchPlayerWindowQuery` and `TestResearchBetWindowQuery`; verified lint and tests through the gate.

### Phase 3: Visual-first Research templates

Tasks:

- [x] Upgrade `research-player` in `web/templates/partials.html` to render the L5 hit-dot strip + "Beat own line" pill, horizontal range bullet bar, L5/L10/Season window toggle, per-bar historical line ticks on the chart, and aligned correlated trend rows underneath (horizontally scrollable for L10/Season), registering new `data-track` names in `internal/web/engagement.go`.
- [x] Upgrade `web/templates/research_bet.html` to render 1–32 EPA spectrum bars for team context, the expected-vs-actual visual callout when present, and collapse "Why this line is here" driver rows under the 1-line thesis headline, with handler/template tests in `internal/web/research_test.go` and doc updates in `docs/concepts/slips.md`.

Phase totals: 5 checkpoints, 18m24s, $1.55, 28878453 input / 177131 output / 27883852 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, phase-3-review-2, phase-3-review-3, final Review fixes: 2 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 1
- Final verify: passed
- Follow-ups:
  - [Naming/Comments] internal/refresh/prune.go:32 — the comment says the backfill runs "once per process lifetime", but the `historical_lines:backfill` marker lives in the persistent `sync_state` table, so the scan runs once per database and never re-arms on restart or redeploy. A maintainer reading this would assume a redeploy retries the archive scan. Fix: say it runs once until the `historical_lines:backfill` sync_state row is cleared.

## Ship

- Sync: none
- Recipe: ask
