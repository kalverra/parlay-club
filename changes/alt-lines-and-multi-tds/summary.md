---
slug: alt-lines-and-multi-tds
run: 20261218-192046-alt-lines-and-multi-tds
outcome: done
generated: 2026-12-18T20:26:17Z
---

# Run summary: alt-lines-and-multi-tds

## Outcome

- Status: done
- Branch: alt-lines-and-multi-tds
- Close-out: written
- Close: pending
- Final verdict: claude@claude-opus-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-opus-5-5 approved (issues: 0)

## Totals

- Tasks: 10 of 10
- Phases: 5
- Checkpoints: 2
- Duration: 8m56s
- Cost: $12.24
- Fresh input tokens: 1184280
- Cache read tokens: 26762743
- Cache write tokens: 0
- Output tokens: 5193

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-opus-5-5 | 20833630 | $10.90 |
| claude-sonnet-5-5 | 7118586 | $1.34 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 2m55s | 33% |
| Gate checks | 1s | 0% |
| Review | 4m1s | 45% |
| Other | 1m59s | 22% |

## Phases

### Phase 1: Storage schema, exact-line identity, and sync/export/vote guards

Tasks:

- [x] Add migration `internal/db/migrations/0038_alt_lines.sql` rebuilding `odds` with `line_key TEXT NOT NULL DEFAULT ''`, `is_alt INTEGER NOT NULL DEFAULT 0`, and `PRIMARY KEY (game_id, book, market_type, team, player_name, side, line_key)`, and adding `is_alt INTEGER NOT NULL DEFAULT 0` to `legs`. Update `internal/db` (`odds.go`, `legs.go`, `canonical_backfill.go`) with `FormatLineKey`, `TDTarget`, `ANYTIME_TD` 2+/3+ selection formatting in `FormatSelection`/`BuildLegSelection`, `is_alt`-aware `UpsertOdds`, `LatestPropForPlayerMarket`, and line-keyed canonical backfill, with v37→v38 migration and store tests plus `docs/reference/schema.md` updates.
- [x] Split primary vs. alternate matching in `db.MatchBookOdds` (primary legs prefer exact line then fallback only to `!row.IsAlt`; `leg.IsAlt` legs match exact line only across all rows with no fallback). Guard `syncSlipLegLines` (`internal/refresh/leg_lines.go`) and `legNeedsExportEnrich` (`internal/refresh/refresh.go`) to skip `leg.IsAlt`, update `pickChanged` (`internal/slips/rules.go`) to clear votes when switching rungs or `is_alt`, and verify `export.Plan` returns manual `no line` when an alt rung disappears, with unit tests across `db`, `refresh`, `slips`, and `export`.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add migration `internal/db/migrations/0038_alt_lines.sql` rebuilding `odds` with…

- Added migration `internal/db/migrations/0038_alt_lines.sql` rebuilding `odds` with `line_key TEXT NOT NULL DEFAULT ''` in the primary key and `is_alt INTEGER NOT NULL DEFAULT 0` (backfilling existing rows with canonical `line_key` and `is_alt = 0`), and adding `is_alt INTEGER NOT NULL DEFAULT 0` to `legs`.
- Updated `internal/db/odds.go` with `Odds.IsAlt`, `FormatLineKey`, `TDTarget`, `ANYTIME_TD` 2+/3+ selection formatting in `FormatSelection`/`BuildLegSelection`, `is_alt`-aware `UpsertOdds` and `scanOdds`, and `is_alt ASC, fetched_at DESC` ordering in `LatestPropForPlayerMarket`.
- Updated `internal/db/legs.go` with `Leg.IsAlt` across `legColumns`, `CreateLeg`, `UpdateLeg`, `PendingLegsOnFinalGames`, and `scanLeg`.
- Updated `internal/db/canonical_backfill.go` to key `odds` backfill deduplication on `line_key` when present (while staying compatible with pre-v38 migration 0013).
- Added v37→v38 migration and store tests in `migrate_test.go`, `legs_test.go`, and `odds_test.go`, updated `TestStoreUpsertOddsLinkPreservation` and `TestUpsertOddsStoresAndRefreshesLinksWithPrices` for `line_key` PK semantics, and updated `docs/reference/schema.md`.

### Task 2: Split primary vs. alternate matching in `db.MatchBookOdds` (primary legs prefer exact…

- Updated `db.MatchBookOdds` in `internal/db/odds.go` so `leg.IsAlt` legs match strictly on exact line across all book rows with no fallback, while primary legs ignore `row.IsAlt` rows, prefer exact line, and fall back only to primary rows.
- Guarded `syncSlipLegLines` (`internal/refresh/leg_lines.go`) and `legNeedsExportEnrich` (`internal/refresh/refresh.go`) to skip `leg.IsAlt` legs.
- Updated `pickChanged` (`internal/slips/rules.go`) to clear votes when `is_alt` changes or when either leg has `is_alt` and the line changes.
- Added unit tests in `internal/db/odds_test.go`, `internal/refresh/leg_lines_test.go`, `internal/refresh/pick_test.go`, `internal/slips/votes_test.go`, and `internal/export/export_test.go` covering exact-line matching, manual `no line` export fallback when an alt rung disappears, sync/enrich skipping, and vote clearing.

### Phase 2: Parlay API alt-ladder and multi-TD ingest, merge, and replay

Tasks:

- [x] Inspect Parlay API's live market metadata/coverage for 2+ and 3+ TD keys, add confirmed multi-TD key(s) to `propsMarkets` (keeping The Odds API fallback `EventProps` on the 10 standard markets), and extend `internal/ingest/odds/props.go` (`Prop.IsAlt`, `propMarketAliases`, `parseProps`) to keep traditional alternate player prop lines (`IsAlt: true`) alongside each book's primary line (`IsAlt: false`), map 2+ and 3+ TDs to `ANYTIME_TD` (`Side: YES`, `Line: 1.5`/`2.5`, `IsAlt: true`), and continue dropping DFS `goblin`/`demon` rows, `TEAM_TOTAL` alts, 4+ TDs, first-TD, and non-`FULL` periods, with unit tests on realistic fixtures.
- [x] Make `odds.MergeProps` line-aware for `IsAlt` rows (while keeping primary rows line-agnostic for lock-time link adoption), update `mapPropsToOdds` (`internal/refresh/research.go`) and `mapPropsToArchivedOdds` (`internal/replay/replay.go`) to propagate `IsAlt` and include `line_key` in dedupe keys, verify lock-time primary enrichment leaves stored alt rows intact, and update `docs/reference/data-sources.md`.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Inspect Parlay API's live market metadata/coverage for 2+ and 3+ TD keys, add confirmed…

- Inspected Parlay API `/v1/meta/markets` and confirmed `player_touchdowns_scored` as the multi-TD scored-touchdown market key alongside `player_anytime_td`, adding `player_touchdowns_scored` to `propsMarkets` while keeping The Odds API fallback `EventProps` on the 10-market `eventPropsMarkets` list.
- Added `Prop.IsAlt`, `propMarketAliases` entries (`player_touchdowns_scored`, `player_tds_over`, and fixed 2+/3+ TD aliases), and `anytimeTDLine` + `betterSingleSideProp` deduplication in `internal/ingest/odds/props.go` so 0.5/nil maps to `ANYTIME_TD` (`IsAlt: false`, `Line: nil`) and 1.5/2.5 map to `ANYTIME_TD` (`Side: YES`, `IsAlt: true`).
- Replaced `isStandardPropType` with `isAllowedPropType` to drop DFS `goblin`/`demon`/`discount`/`promo` and non-standard DFS rows (`prizepicks`, `pick6`, `underdog`, `sleeper`, `betr`) while accepting traditional sportsbook `alt`/`alternate`/`milestone` rows, keeping `TEAM_TOTAL` primary-only and emitting numeric player prop alternates with `IsAlt: true`.
- Updated `internal/sandbox/registry.go` (`week9PropMarkets`) so sandbox `/props` replay URLs match `propsMarkets`, and added unit tests in `internal/ingest/odds/props_test.go` covering alt ladders, 2+/3+ TDs, DFS filtering, `TEAM_TOTAL` exclusion, 4+ TD/first-TD/period drops, and `EventProps` market scoping.

### Task 4: Make `odds.MergeProps` line-aware for `IsAlt` rows (while keeping primary rows…

- Updated `odds.MergeProps` (`internal/ingest/odds/props.go`) to partition primary rows (`!IsAlt`, keyed line-agnostically for lock-time link adoption) from alternate rows (`IsAlt`, keyed with `formatPropLineKey(prop.Line)` so distinct alt rungs and 2+/3+ TDs never collide or merge with primary enrichment).
- Updated `oddsKey` and `oddsRowKey` in `internal/refresh/sources.go` with `isAlt` and `lineKey` so `mergeEnrichedOdds` leaves stored `IsAlt` rows intact during lock-time primary enrichment.
- Updated `mapPropsToOdds` (`internal/refresh/research.go`) and `mapPropsToArchivedOdds` (`internal/replay/replay.go`) to propagate `IsAlt: prop.IsAlt` and include `db.FormatLineKey(row.Line)` in their deduplication keys.
- Added unit tests in `internal/ingest/odds/props_test.go`, `internal/refresh/research_test.go`, and `internal/replay/replay_test.go`, and updated `docs/reference/data-sources.md` for alt-line filtering, `player_touchdowns_scored`, and line-partitioned merging.

### Phase review fix

The worker wrote no notes.

### Phase 3: Grader, live progress, and analyzer parity for alts and multi-TDs

Tasks:

- [x] Update `internal/grader/grader.go` (`gradePlayerProp`) and `internal/progress` (`props.go`, `segments.go`) to grade and track `ANYTIME_TD` at `db.TDTarget(leg.Line)` (`>= 1`, `>= 2`, `>= 3` non-passing TDs), adding multi-segment bars (`2` and `3` segments), `"<cur> / <target> TD"` labels, and Poisson tail live hit probabilities for 2+ and 3+ TDs, with unit tests and `docs/reference/odds-math.md` updates.
- [x] Update `internal/analyzer/fair_ref.go` (`resolveAnytimeTDEstRef` scoped to `leg.Line == nil`) and `internal/analyzer/sharp.go` (`pairBookRows` preferring `!row.IsAlt` for `Game.Sharp` while keeping all lines in `Game.SharpByLine` and `Game.Quotes`). Add regression tests covering exact-line alt quotes, chalk tax on juiced safe alts, implied-probability fallback for one-sided alts and 2+/3+ TDs, and linter rules (`td_cluster`, `fav_rb_td`, `total_contradiction`, `book_refuses`, `book_may_refuse` on `Anytime TD` + `2+ TDs` and duplicate alt rungs), plus `docs/reference/analyzer-rules.md` updates.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Update `internal/grader/grader.go` (`gradePlayerProp`) and `internal/progress`…

- Updated `gradePlayerProp` in `internal/grader/grader.go` to grade `ANYTIME_TD` against `db.TDTarget(leg.Line)` (`>= 1`, `>= 2`, `>= 3` non-passing touchdowns).
- Generalized `evaluateAnytimeTD` and `uniformSegments` in `internal/progress/props.go` to support `2+ TDs` and `3+ TDs` (`"<cur> / <target> TD"` labels, `2`/`3`-segment bars across scheduled, live, and settled states, and Poisson tail live probabilities via `solvePoissonLambda(target, p0Yes)` and `poissonTail(target-curTDs, lambdaRem)`).
- Added unit tests in `internal/grader/grader_test.go`, `internal/progress/props_test.go`, and `internal/progress/segments_test.go`, and updated `docs/reference/odds-math.md`.

### Task 6: Update `internal/analyzer/fair_ref.go` (`resolveAnytimeTDEstRef` scoped to…

- Scoped `resolveAnytimeTDEstRef` in `internal/analyzer/fair_ref.go` to `leg.Line == nil` so primary `ANYTIME_TD` keeps its 12% one-way hold estimate while `2+ TDs` (`Line = 1.5`) and `3+ TDs` (`Line = 2.5`) fall back to `FairSourceNone` (implied probability).
- Updated `pairBookRows` in `internal/analyzer/sharp.go` to prefer `!row.IsAlt` rows for `Game.Sharp` while keeping all lines in `Game.SharpByLine` and `Game.Quotes`.
- Added regression tests in `internal/analyzer/sharp_test.go`, `internal/analyzer/fair_ref_test.go`, `internal/analyzer/value_test.go`, and `internal/analyzer/lint_test.go` covering primary-over-balanced-alt sharp selection, exact-line alt quotes, implied fallback for one-sided alts and 2+/3+ TDs, chalk tax on juiced safe alts, and `td_cluster`, `fav_rb_td`, `total_contradiction`, `book_refuses`, and `book_may_refuse`.
- Updated `docs/reference/analyzer-rules.md` to document primary-preferred `Game.Sharp` pairing and `line == nil` scoping for `one_way_est`.

### Phase 4: Dual-book exact-line alt grouping and primary-only board boundaries

Tasks:

- [x] Extend `internal/board/board.go` (`Row.IsAlt`, `BuildOptions.IncludeAlts`, `BuildDualBookWithAlts`, `LineGroup.Alts`, `LineGroup.PickedAlt`) so `BuildDualBook` remains primary-only (keeping Grade view, `SelectHighlights`, `OptimizeParlays`, `Explore`, and slate counts primary-only) while `BuildDualBookWithAlts` attaches exact-line DK ∩ FD alternate rungs and 2+/3+ TDs sorted by line under each primary `LineGroup`, scoring and attaching signals to alt rows cleanly.
- [x] Update `board.OverlayMine`, `board.Row.MatchesLeg`, `board.LineGroup.HoldsLeg`, and `board.BuildPlayerLines` (`internal/board/player.go`) so primary legs bind only to primary rows with drift tracking, `leg.IsAlt` legs bind strictly by exact line to matching alt rows and populate `PickedAlt` on the parent group, and `LineGroupForLeg` locates the parent group for alt picks, with unit tests and a prod-scale board benchmark check.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Extend `internal/board/board.go` (`Row.IsAlt`, `BuildOptions.IncludeAlts`…

- Added `Row.IsAlt`, `BuildOptions.IncludeAlts`, `BuildDualBookWithAlts`, `LineGroup.Alts`, and `LineGroup.PickedAlt` in `internal/board/board.go`.
- Updated `BuildWithOptions` so primary rows (`Build`, `BuildDualBook`) filter strictly to `!row.IsAlt` (keeping Grade view, `SelectHighlights`, `OptimizeParlays`, `Explore`, and slate counts primary-only), while `BuildDualBookWithAlts` builds exact-line DraftKings ∩ FanDuel alternate rungs and 2+/3+ TDs deduplicated against non-split primary lines.
- Updated `Pair` (`attachAltGroups`) to pair `row.IsAlt` rows by `(market, canonicalPlayer, exactLineKey)` sorted ascending by line under each primary `LineGroup.Alts` (creating a parent `LineGroup` when a player only has alt rungs).
- Added unit tests in `internal/board/board_test.go` covering primary-only isolation, exact-line DK ∩ FD intersection and deduplication, alt-only parent group creation, `ScoreRows`, and `ApplySignals` on alt rows.

### Task 8: Update `board.OverlayMine`, `board.Row.MatchesLeg`, `board.LineGroup.HoldsLeg`, and…

The worker wrote no notes.

### Phase 5: Phone-first tucked alt UI, Player Lines, Bet Research exact lines, and slip forms

Tasks:

- [x] Wire `BuildDualBookWithAlts` into pick-board Category/Player views, single-row `LineGroupForLeg` HTMX refreshes (`internal/web/pick.go`), and Player Lines (`internal/web/player.go`), while keeping Grade grouping, highlights, optimizer, and Research Explorer primary-only. Render a phone-first tucked `<details>` alt drawer (`Alt lines (N)` / `2+ / 3+ TDs`) and an always-visible picked-alt indicator bar inside `pick-line-group` and `player-line-group` (`web/templates/partials.html`), supporting one-tap add, remove, and in-group rung swap with `is_alt=1`, plus handler and markup tests.
- [x] Persist `is_alt` through `POST /slips/{id}/legs`, `PUT /legs/{id}`, batch add, `/bets/add-sheet`, and the custom leg form (adding 2+ and 3+ TD options under `ANYTIME_TD`), confirm `isProtectionEligibleLeg` covers Over alts and multi-TDs, and add optional exact-line `line` query param handling to `/research/bet` and `/research/bet/preview` (`internal/web/research.go`, `web/templates/research_bet.html`) so alt and multi-TD research links render exact-line L5 charts and exact-line all-book comparisons without affecting line-free primary links. Update `docs/concepts/slips.md` and `docs/concepts/export.md` with tests.

Phase totals: 2 checkpoints, 8m29s, $11.97, 27743325 input / 4807 output / 26670408 cache read / 0 cache write tokens

Checkpoints: sync, final Review fixes: 0 Integration checks: 0

#### Done

### Task 9: Wire `BuildDualBookWithAlts` into pick-board Category/Player views, single-row…

- Wired `board.BuildDualBookWithAlts` into pick-board Category/Player detail views, single-row `pickPairRow` (`LineGroupForLeg`) HTMX refreshes (`internal/web/pick.go`), and standalone/slip Player Lines views (`internal/web/player.go`), while keeping Grade grouping, `gameHighlightsView`, optimizer, and Research Explorer primary-only.
- Added `PickAltGroupView`, `PickLineGroupView.Alts`/`PickedAlt`/`AltToggleLabel`, `PickRowView.IsAlt`, and `PlayerResearchAltGroupView` so in-group rung swaps set `UpdateID` across primary and alternate options, `ANYTIME_TD` 2+/3+ tiers label as `2+ TDs` / `3+ TDs`, and market-row metadata (`FromMarket`) propagates to alt options.
- Updated `pick-line-group`, `pick-market-btn-body`, `pick-ticket-cell`, and `player-line-group` (`web/templates/partials.html`) to render an always-visible `data-picked-alt-bar` with one-tap remove, a tucked `<details data-alt-drawer>` (`Alt lines (N)` / `2+ / 3+ TDs`), and `is_alt=1` hidden inputs on alt add/swap forms.
- Added handler and markup tests `TestPickBoardTuckedAltDrawerAndPickedAltBar` (`internal/web/pick_test.go`) and `TestPlayerLinesTuckedAltDrawer` (`internal/web/player_test.go`), and verified `golangci-lint run ./... --fix` and `go test -short ./...`.

### Task 10: Persist `is_alt` through `POST /slips/{id}/legs`, `PUT /legs/{id}`, batch add…

- Persisted `is_alt` through `legFromValues` (`POST /slips/{id}/legs`, `PUT /legs/{id}`, and `POST /slips/{id}/legs/batch`), `GET /bets/add-sheet` (`BetAddSheetView.IsAlt` and `betAddSheetHref`), and `research_bet.html` add/related forms, plus added `td_tier` (`Anytime TD (1+)`, `2+ TDs`, `3+ TDs`) and an `Alt line` checkbox to `leg-form` (`web/templates/partials.html`, `internal/web/slips.go`).
- Confirmed `isProtectionEligibleLeg` (`internal/web/protection.go`) covers `OVER` alt player props and `2+` / `3+` TDs (`ANYTIME_TD` + `YES`), and added unit tests in `internal/web/market_wiring_unit_test.go`.
- Added optional `line` query param handling to `/research/bet` and `/research/bet/preview` (`internal/web/research.go`), passing exact `line` for `is_alt` rows/legs across pick board, Player Lines, slip hub, tray, and previews while keeping primary links line-free, resolving via `BuildDualBookWithAlts`, and filtering "Compare all N books" (`buildBetPricing`) to the exact line.
- Updated `docs/concepts/slips.md` and `docs/concepts/export.md` (passing `good-vibes docs lint` with 0 errors), added handler tests in `internal/web/slips_test.go` and `internal/web/research_test.go`, and verified `good-vibes verify lint` and `good-vibes verify test`.

### Phase review fix

The worker wrote no notes.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: main 2a0fcd0 → c45dbf0; resolved changes/alt-lines-and-multi-tds/design.md, changes/alt-lines-and-multi-tds/proposal.md; folded 12 checkpoint(s)
- Recipe: ask
