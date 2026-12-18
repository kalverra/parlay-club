# Design: Alternate player prop lines and multiple touchdown markets

## Key decisions

- **Approach:** Store alternate player prop lines and 2+/3+ non-passing touchdown markets in the existing `odds` table
  by adding a canonical `line_key` to the primary key and an `is_alt` flag on both `odds` and `legs` (zero-value
  `false` = primary, preserving backwards compatibility across every existing caller and test). Model 2+ and 3+
  touchdowns as `ANYTIME_TD` (`Side = "YES"`, `IsAlt = true`, `Line = 1.5` and `Line = 2.5`) rather than separate market
  types so ingest, board tucking, highlights exclusion, auto-grading, live progress, gamelog L5 charts, and analyzer
  linter rules unify cleanly with `ANYTIME_TD`. Enforce an exact-line DraftKings ∩ FanDuel intersection for all pickable
  alternate rungs, keep default pick board / Grade grouping / highlights / optimizer / Research Explorer primary-only,
  tuck alternate ladders and 2+/3+ TDs behind each player's primary row on the pick board and Player Lines page, keep
  alternate legs strictly exact-line bound (never auto-rewritten by unplaced-line sync, never enriched via paid The Odds
  API calls, and never silently linked to a different rung on export), and support optional exact-line lookup on Bet
  Research previews and pages.
- **Touches:** `internal/db` (migration `0038_alt_lines.sql`, `odds.go`, `legs.go`, `canonical_backfill.go`),
  `internal/ingest/odds` (`props.go`), `internal/refresh` (`research.go`, `leg_lines.go`, `refresh.go`),
  `internal/replay` (`replay.go`), `internal/slips` (`rules.go`), `internal/export` (`export.go`), `internal/grader`
  (`grader.go`), `internal/progress` (`props.go`, `segments.go`), `internal/analyzer` (`fair_ref.go`, `sharp.go`,
  `lint.go`, `combo_rules.go`), `internal/board` (`board.go`, `player.go`), `internal/web` (`pick.go`, `player.go`,
  `research.go`, `slips.go`, `protection.go`), `web/templates` (`partials.html`, `research_bet.html`), plus
  `docs/reference/schema.md`, `docs/reference/data-sources.md`, `docs/reference/analyzer-rules.md`,
  `docs/reference/odds-math.md`, `docs/concepts/slips.md`, and `docs/concepts/export.md`. Must not change:
  `ReviewSlip`/`Lint`/`GradeLeg` signatures, `Price tag` or `Parlay grade` scoring math (heavy chalk tax remains
  unchanged), `GLOSSARY.md`, credit floors or refresh schedules, or primary-only behavior in highlights, optimizer, and
  Research Explorer.
- **Done when:** Parlay API `/props` ingest stores primary and alternate player prop ladders plus 2+/3+ non-passing TDs
  while dropping DFS `goblin`/`demon` rows and non-full-game periods; the default pick board, Grade view, highlights,
  optimizer, and Research Explorer stay single-line primary-only; expanding a player's alt drawer on the pick board or
  Player Lines page reveals exact-line DK ∩ FD alternate rungs and 2+/3+ TDs with one-tap add/swap/remove and visible
  picked-alt state; unplaced-line auto-sync never rewrites an `is_alt` leg; lock-time enrichment spends zero The Odds
  API credits on `is_alt` legs and never clobbers stored alt rows; export links `is_alt` legs strictly at their exact
  line (falling back to manual `no line` when pulled); Bet Research shows exact-line L5 charts; auto-grading and live
  progress handle 2+/3+ TDs with multi-segment bars; and `go test -race ./...`, `golangci-lint run ./...`, and
  `good-vibes check alt-lines-and-multi-tds` pass.

## Context

The current prop pipeline assumes one stored row per `(game, book, market, player, side)` and relies on line-agnostic
matching everywhere downstream:

- **Ingest (`internal/ingest/odds/props.go`):** `Client.Props` requests 10 explicit full-game market keys in
  `propsMarkets` (3 flat credits per game, paginating via `x-next-offset`). `parseProps` drops any row whose `odds_type`
  or `projection_type` is non-empty and not `"standard"`, collapses every numeric market to one balanced primary line
  via `pickPrimaryPropQuote`, and ignores `item.Line` on `ANYTIME_TD` (always emitting `Line: nil`). `MergeProps` keys
  by `(book, market, team, normalizePropSubject(player), side)` without line so lock-time enrichment can replace an
  unlinked primary row's line with a linked one.
- **Storage & selection identity (`internal/db/odds.go`, `legs.go`, `canonical_backfill.go`):** `odds` has
  `PRIMARY KEY (game_id, book, market_type, team, player_name, side)` with nullable `line REAL`. `UpsertOdds` overwrites
  on that key; `CurrentOdds` filters per `(game_id, isProp)` to the newest `FetchedAt`. `db.SameSelection` intentionally
  ignores `Line`, and `db.MatchBookOdds` prefers an exact line match but falls back to the first matching row for that
  book. `backfillCanonicalPlayersTx` deduplicates `odds` on the same line-free key.
- **Refresh, votes, and export (`internal/refresh/`, `internal/slips/rules.go`, `internal/export/export.go`):**
  `syncUnplacedLegLines` runs `export.Plan` across unplaced pre-kickoff slips and rewrites `legs.line` whenever DK and
  FD agree on a moved line. `KickSlipExportEnrich` checks `legNeedsExportEnrich` on locked slips and calls The Odds API
  `EventPropsForMarkets` (1 credit per market) when DK links are missing or FD links lack the `42.*` prefix.
  `slips.Service.UpdateLeg` preserves votes via `pickChanged` whenever `db.SameSelection` holds. `export.Plan` uses
  `db.MatchBookOdds` and sets `LineMoved` on a fallback match.
- **Board & web (`internal/board/`, `internal/web/`, `web/templates/partials.html`):** `board.BuildDualBook` groups all
  odds rows by `(game, market, canonicalPlayer, side)`, requiring both DK and FD, and `board.Pair` pairs Over/Under onto
  one `LineGroup`. Every caller—pick board (Category, Player, Grade), `SelectHighlights`, `OptimizeParlays`, `Explore`,
  `BuildPlayerLines`, and `resolveBetContext` (`/research/bet`)—reads `BuildDualBook`.
- **Analyzer, grader, and live progress (`internal/analyzer/`, `internal/grader/`, `internal/progress/`):**
  `BuildSharpLineBenchmarks` and `BuildMarketQuotes` already pair two-way quotes across all lines via
  `pairBookRowsAllLines` keyed by `SharpLineKey` (exact line), while `ResolveFairRef` checks exact line first and falls
  back to a 12% one-way hold estimate for `ANYTIME_TD`. `grader.gradePlayerProp` hardcodes `AnytimeTDCount(player) >= 1`
  and `progress.evaluateAnytimeTD` models only `>= 1` TD with 1 bar segment. `espn.GameLog` already stores integer TD
  counts in `Markets["ANYTIME_TD"]`.

### Before

```mermaid
flowchart LR
  Props["Parlay API /props"] --> Parse["parseProps<br/>1 primary line / player"]
  Parse --> Upsert["odds PK (no line)<br/>1 row per book/player/side"]
  Upsert --> Match["db.MatchBookOdds<br/>falls back across lines"]
  Match --> Sync["syncUnplacedLegLines<br/>rewrites any line diff"]
  Match --> Enrich["KickSlipExportEnrich<br/>TOA calls for all prop legs"]
  Match --> Export["export.Plan<br/>links fallback row"]
  Upsert --> Board["BuildDualBook<br/>all surfaces share 1 primary list"]
```

## Approach

### 1. Storage schema and primary vs. alternate identity

Add migration `internal/db/migrations/0038_alt_lines.sql`:

- **`odds` table rebuild (SQLite 12-step rebuild with `PRAGMA defer_foreign_keys = ON`):**
  - Add `line_key TEXT NOT NULL DEFAULT ''` and `is_alt INTEGER NOT NULL DEFAULT 0`.
  - Change primary key to `PRIMARY KEY (game_id, book, market_type, team, player_name, side, line_key)`.
  - Backfill existing rows with `is_alt = 0` and canonical `line_key` (`''` when `line IS NULL`, integer text when
    `line = CAST(line AS INTEGER)`, else `CAST(line AS TEXT)`).
  - **Why `line_key TEXT` instead of nullable `line REAL` in the PK:** SQLite allows multiple `NULL` values in a
    `PRIMARY KEY` / `UNIQUE` index unless `WITHOUT ROWID` is used, which would break `ON CONFLICT` for `ML` and primary
    `ANYTIME_TD` (`line IS NULL`). A canonical `TEXT` key (`db.FormatLineKey`: `""` for `nil`, `"0"` for `-0.0`/`0.0`,
    `strconv.FormatFloat(*line, 'f', -1, 64)` otherwise) guarantees conflict uniqueness and avoids `-0.0` float drift.
  - **Why `is_alt` (default `0`) instead of `is_primary` (default `1`):** Go struct literals omit new bools (`false`
    zero value). Using `IsAlt bool` on `odds.Prop`, `db.Odds`, `db.Leg`, and `board.Row` makes every existing caller and
    test literal primary by default with zero fixture churn.
- **`legs` table alter:**
  - `ALTER TABLE legs ADD COLUMN is_alt INTEGER NOT NULL DEFAULT 0;`
- **Store & backfill updates (`internal/db/odds.go`, `legs.go`, `canonical_backfill.go`):**
  - Update `UpsertOdds` conflict clause to `(game_id, book, market_type, team, player_name, side, line_key)`. Update
    `is_alt = excluded.is_alt`, `price = excluded.price`, `event_sid = COALESCE(excluded.event_sid, odds.event_sid)`,
    `fetched_at = excluded.fetched_at`, preserving stored `42.*` FanDuel links over non-`42.*` links and preserving
    stored `link`/`sid` when incoming is `NULL`.
  - Update `LatestPropForPlayerMarket` ordering to `ORDER BY is_alt ASC, fetched_at DESC LIMIT 1` so headline lookups
    prefer primary rows.
  - Include `line_key` in `oddsTargetKey` inside `backfillCanonicalPlayersTx` so canonicalizing a player name never
    deletes distinct alt rungs.
  - Add `db.FormatLineKey(line *float64) string` and `db.TDTarget(line *float64) int` (returns `1` for `nil` or `< 1.5`,
    else `int(math.Floor(*line)) + 1`, so `1.5` → `2` and `2.5` → `3`).
  - Update `db.FormatSelection` and `db.BuildLegSelection` for `ANYTIME_TD`:
    - `line == nil` (or `TDTarget(line) <= 1`): `"<Player> Anytime TD"`
    - `TDTarget(line) >= 2`: `"<Player> 2+ TDs"` / `"<Player> 3+ TDs"`
- **Exact-line vs. primary matching (`db.MatchBookOdds`, `syncUnplacedLegLines`, `pickChanged`, `export.Plan`):**

```mermaid
flowchart TD
  Leg["db.Leg + book + []db.Odds"] --> Check{"leg.IsAlt?"}
  Check -->|"true (alt or 2+/3+ TD)"| Exact["Match SameSelection AND SameLine<br/>across all book rows"]
  Exact -->|"found"| ReturnExact["Return exact row"]
  Exact -->|"missing"| NoMatch["Return false -> Export Manual (no line)<br/>Sync skips; TOA enrich skips"]
  Check -->|"false (primary)"| PrimExact["Try SameSelection AND SameLine<br/>on !row.IsAlt rows"]
  PrimExact -->|"found"| ReturnPrim["Return primary row"]
  PrimExact -->|"missing"| PrimFallback["Fallback to !row.IsAlt row matching SameSelection<br/>(never an alt row)"]
  PrimFallback -->|"found"| ReturnDrift["Return moved primary -> LineMoved / drift sync"]
  PrimFallback -->|"missing"| NoMatch2["Return false"]
```

- `syncSlipLegLines` (`internal/refresh/leg_lines.go`) skips legs where `leg.IsAlt` is `true` so intentional alternate
  or multi-TD legs are never auto-rewritten when a book pulls or shifts a rung.
- `legNeedsExportEnrich` (`internal/refresh/refresh.go`) returns `false` when `leg.IsAlt` is `true`, keeping alternate
  and multi-TD legs strictly on Parlay API's native DK/FD deep links at zero The Odds API credit cost.
- `pickChanged` (`internal/slips/rules.go`) returns `true` when `before.IsAlt != after.IsAlt` or when
  `(before.IsAlt || after.IsAlt) && !db.SameLine(before.Line, after.Line)`, clearing votes whenever a member switches
  rungs or switches between primary and alt.

### 2. Parlay API alt-ladder & multi-TD ingest, merge, and replay

- **Market keys (`internal/ingest/odds/props.go`):**
  - Confirm exact live multi-TD market key(s) from Parlay API's free metadata/coverage endpoints (`/v1/meta/markets` or
    `/v1/sports/americanfootball_nfl/props/coverage`) when implementing Phase 2 and add the active key(s) to
    `propsMarkets` (billed inside the same flat 3-credit `/props` call).
  - Extend `propMarketAliases` to recognize multi-TD keys:
    - Multi-threshold keys (`player_anytime_td`, `player_anytime_touchdown_scorer`, `anytime_td`,
      `anytime_touchdown_scorer`, `player_touchdowns_scored`, `player_tds_over`) dispatch by `item.Line`:
      - `nil` or `0.5` → `MarketAnytimeTD`, `Side: SideYES`, `Line: nil`, `IsAlt: false`
      - `1.5` → `MarketAnytimeTD`, `Side: SideYES`, `Line: &1.5`, `IsAlt: true`
      - `2.5` → `MarketAnytimeTD`, `Side: SideYES`, `Line: &2.5`, `IsAlt: true`
      - any other line (e.g., `3.5`) → skipped.
    - Fixed-threshold alias keys (e.g., `player_2_tds`, `player_2plus_tds`, `player_2_or_more_tds`,
      `player_2_touchdowns`, `player_two_touchdowns` → `Line: &1.5`, `IsAlt: true`; `player_3_tds`, `player_3plus_tds`,
      `player_3_or_more_tds`, `player_3_touchdowns`, `player_three_touchdowns` → `Line: &2.5`, `IsAlt: true`) map to the
      same `MarketAnytimeTD` / `SideYES` shape.
  - Keep `first_td` / `last_td`, `1H` / `Q1`–`Q4`, passing-attempts/completions, and longest-play markets unmapped so
    they remain dropped.
- **Filtering & primary selection (`parseProps`):**
  - Replace `isStandardPropType` with `isAllowedPropType(book, oddsType, projectionType)`:
    - Reject DFS gimmick projections (`"goblin"`, `"demon"`, `"discount"`, `"promo"`, case-insensitive) and reject
      non-standard `odds_type`/`projection_type` on DFS books (`prizepicks`, `pick6`, `underdog`, `sleeper`, `betr`) so
      flat `+100/-100` DFS ladders never leak into stored alt odds or consensus pricing.
    - Accept empty, `"standard"`, and `"alt"` / `"alternate"` / `"milestone"` on traditional sportsbooks.
  - For each `(book, marketType, normalizedSubject)` group:
    - For `TEAM_TOTAL`: continue collapsing to the single primary line (`pickPrimaryPropQuote`, `IsAlt: false`) because
      alternate team totals are out of scope.
    - For numeric player prop markets (`PASS_YDS`, `PASS_TDS`, `RUSH_YDS`, `RUSH_ATT`, `RUSH_REC_YDS`, `REC_YDS`,
      `RECEPTIONS`, `KICKER_PTS`): pick the single primary line via `pickPrimaryPropQuote` (preferring untagged/standard
      candidates when present, then two-sided balanced quotes) and emit it with `IsAlt: false`. Emit every other
      distinct line in the group with `IsAlt: true` (keeping both `OVER` and `UNDER` when quoted, or one-sided `OVER`
      when milestone-only, deduplicating same-line quotes via `addPropQuote`).
    - For `ANYTIME_TD`: deduplicate per `(book, normalizedSubject, lineKey)` preferring linked rows then prices closest
      to `-110`.
- **Line-aware merge & ingest/replay mapping (`MergeProps`, `mapPropsToOdds`, `mapPropsToArchivedOdds`):**
  - `MergeProps`: partition merge keys so primary rows (`!IsAlt`) merge on `(book, market, team, normPlayer, side)`
    (preserving existing lock-time primary link adoption even when lines differ by 0.5), while alt rows (`IsAlt`) merge
    strictly on `(book, market, team, normPlayer, side, lineKey)`. That guarantees The Odds API primary enrichment never
    overwrites or merges into stored alt rows.
  - `mapPropsToOdds` (`internal/refresh/research.go`) and `mapPropsToArchivedOdds` (`internal/replay/replay.go`): copy
    `IsAlt: prop.IsAlt` onto `db.Odds` and include `db.FormatLineKey(row.Line)` in their local dedupe `oddsKey`.
  - Keep `EventProps` / `EventPropsForMarkets` (`parseEventProps`) emitting `IsAlt: false` and keep `propsMarkets` for
    The Odds API fallback (`EventProps`) scoped to the 10 standard markets so fallback never spends extra credits on
    unsupported multi-TD keys.

### 3. Grader, live progress, and analyzer parity

- **Auto-grader (`internal/grader/grader.go`):**
  - In `gradePlayerProp` for `ANYTIME_TD`, compute `target := db.TDTarget(leg.Line)` and grade
    `scored := AnytimeTDCount(player) >= target`. Existing `Line == nil` legs use `target = 1`; `2+ TDs` (`1.5`) grades
    `>= 2`; `3+ TDs` (`2.5`) grades `>= 3`. Numeric alt player props already grade cleanly via `gradeOverUnder` at
    `*leg.Line`.
- **Live progress (`internal/progress/props.go`, `segments.go`):**
  - Generalize `evaluateAnytimeTD` to accept `line *float64` and compute `target := db.TDTarget(line)`:
    - When `target == 1`: keep existing `"%d TD"` label, 1 segment, and closed-form `lambdaFull = -ln(1 - p0Yes)`.
    - When `target >= 2`: format `statLabel = fmt.Sprintf("%d / %d TD", curTDs, target)`. If `curTDs >= target`, return
      `earlyMonotonicResult(side == "YES", preProb, statLabel, clockLabel)` with `target` filled segments. Otherwise
      solve Poisson `lambdaFull` via the existing `solvePoissonLambda(float64(target)-0.5, p0Yes)` helper used by
      `evaluatePassTDs`, scale `lambdaRem = lambdaFull*remFrac*scriptMult + rzShare*lambdaFull`, compute remaining
      `need := target - curTDs` and `pYes = poissonTail(lambdaRem, need)`, set
      `progressPct = clamp(float64(curTDs)/float64(target)*100, 0, 100)`, and build `target` unit bar segments
      (`buildPropSegments(float64(curTDs), float64(target)-0.5, "OVER", tone, 1)`).
  - `plays.go` and `situation.go` already match non-passing TD plays and apply Q4 blowout/red-zone modifiers on
    `ANYTIME_TD` regardless of `Line`.
- **Analyzer (`internal/analyzer/fair_ref.go`, `sharp.go`, `lint.go`, `combo_rules.go`):**
  - `resolveAnytimeTDEstRef`: add `leg.Line != nil` guard
    (`if market != marketAnytimeTD || leg.Line != nil || leg.Odds == 0`) so primary `ANYTIME_TD` keeps its 12% one-way
    hold estimate (unchanged `GLOSSARY.md` and Record Book replays), while 2+ and 3+ TDs fall back to `FairSourceNone`
    (implied probability from price, matching one-sided alt milestones).
  - `BuildSharpBenchmarks` (`pairBookRows`): when a sharp book quotes multiple lines for a player market, prefer
    `!row.IsAlt` rows for `Game.Sharp` while `BuildSharpLineBenchmarks` (`Game.SharpByLine`) and `BuildMarketQuotes`
    (`Game.Quotes`) continue reading all lines via `pairBookRowsAllLines`.
  - Verify existing linter rules work without special cases: `td_cluster` and `fav_rb_td` match `ANYTIME_TD` + `YES`
    (covering 1+, 2+, and 3+ TDs), `total_contradiction` counts multi-TDs as needing points, `isDuplicateSelection`
    checks `linesEqual` (exact duplicate rung → Red `book_refuses`), and `isDuplicatePlayerMilestone` checks
    `!linesEqual` (e.g., `Anytime TD` + `2+ TDs` or `Over 245.5` + `Over 199.5` → Yellow `book_may_refuse`).
  - `value.go`: keep `chalk_tax`, `hold_drag` (measured hold at exact line, else `baselineHold` — 8% yards/rec, 9% pass
    TDs/kicker, 12% TD scorer), and `price_thin` (<3 books at exact line) completely unchanged.

### 4. Dual-book exact-line alt grouping and primary-only boundaries

- **Board data structures (`internal/board/board.go`, `player.go`):**
  - Add `IsAlt bool` to `board.Row`, `IncludeAlts bool` to `board.BuildOptions`, and `Alts []LineGroup` (plus
    `PickedAlt *Row` summary) to `board.LineGroup`.
  - Keep `board.BuildDualBook` returning **primary rows only** (`!row.IsAlt`) by default. As a result, `Grade` grouping,
    `SelectHighlights`, `OptimizeParlays`, `Explore`, and `BuildSlate` counts remain automatically primary-only without
    touching their selection algorithms.
  - Add `board.BuildDualBookWithAlts(games, odds, roster, homeBook, mine, now) []Row` (wrapping
    `BuildWithOptions(..., BuildOptions{DualBook: true, IncludeAlts: true})`):
    1. Build primary rows from `!row.IsAlt` rows exactly as today (supporting DK/FD split lines).
    2. Build exact-line alt rows by grouping all candidate rows for numeric player props and `ANYTIME_TD` by
       `(game, market, canonicalPlayer, side, exactLineKey)` where:
       - both DraftKings and FanDuel quote that exact line (`dkRow != nil && fdRow != nil`),
       - at least one of the two rows has `IsAlt == true`, and
       - the exact line is not already identical to a non-split primary row
         (`primary.LinesDiffer || !db.SameLine(line, primary.Line)`).
    3. Emit each matched alt rung with `IsAlt: true`, `LinesDiffer: false`, `DK` and `FD` quotes, and home-book-first
       price (`FD` default when unset).
  - **`board.OverlayMine` and `board.Row.MatchesLeg`:**
    - Primary rows (`!r.IsAlt`) match only primary legs (`!leg.IsAlt`) via `db.SameSelection` (retaining moved-line
      drift notes).
    - Alt rows (`r.IsAlt`) match only alt legs (`leg.IsAlt`) via `db.SameSelection && db.SameLine(r.Line, leg.Line)`.
  - **`board.Pair` and `LineGroup.Alts`:**
    - `Pair(game, rows)` builds primary `LineGroup`s from `!row.IsAlt` rows, then pairs `row.IsAlt` rows by
      `(market, canonicalPlayer, exactLineKey)` into child `LineGroup`s (Over before Under, or single Over/Yes), sorted
      ascending by line, and attaches them to the parent primary `LineGroup.Alts` (creating a parent group if a player
      only has alt rungs).
    - `LineGroup.HoldsLeg(leg)` checks both primary `Options` and every child group in `Alts`, so `LineGroupForLeg`
      returns the parent `LineGroup` (with all its primary options and alt drawer) for single-row HTMX swaps!
    - `board.ScoreRows` and `board.ApplySignals` score/attach signals across both primary rows and alt rows cleanly.
    - `board.BuildPlayerLines` receives `BuildDualBookWithAlts` rows so the Player Lines page pairs each market's
      primary row with its tucked `Alts`.

### 5. Phone-first UI, HTMX swaps, Bet Research exact lines, and slip forms

```mermaid
sequenceDiagram
  actor User
  participant Board as Pick Board (pick-line-group)
  participant Web as internal/web (pick / slips / research)
  participant Store as SQLite (odds, legs)

  User->>Board: Tap "Alt lines (6)" or "2+ / 3+ TD"
  Board->>Board: Expand native <details> drawer (zero network)
  User->>Board: Tap "Over 199.5 (-240)" (is_alt=1)
  Board->>Web: POST /slips/{id}/legs (from=board, is_alt=1, line=199.5)
  Web->>Store: CreateLeg (is_alt=1) or UpdateLeg (if switching rung in LineGroup)
  Web-->>Board: Swap #pick-line-group (primary row + picked-alt badge + updated drawer)
  Web-->>Board: HX-Trigger: tray-updated
  User->>Board: Tap "Research" on alt leg
  Board->>Web: GET /research/bet?game_id=...&market=PASS_YDS&side=OVER&line=199.5
  Web-->>Board: Exact-line L5 chart, hit rate & all-book exact-line comparison
```

- **Pick board (`internal/web/pick.go`, `web/templates/partials.html`):**
  - On Category and Player detail views (and single-row `LineGroupForLeg` refreshes after add/update/delete), build rows
    with `board.BuildDualBookWithAlts`. Keep Grade grouping, highlights, optimizer, and Research Explorer on
    primary-only `board.BuildDualBook`.
  - Add `Alts []PickAltGroupView` and `PickedAlt *PickRowView` to `PickLineGroupView`.
  - Render a compact, phone-first footer strip inside `pick-line-group` when `len(Alts) > 0`:
    - When `PickedAlt != nil`, show a highlighted single-line picked-alt bar right beneath the primary row (displaying
      the picked rung, price, review pills, and one-tap remove button) so the user always sees their active alt/multi-TD
      pick even when the drawer is collapsed.
    - Render a native `<details>` disclosure labeled `Alt lines (N)` (or `2+ / 3+ TDs` on `ANYTIME_TD`) listing each
      exact-line rung compactly (Over/Under cells or single milestone cell with implied %, American odds, and review
      pills). When the user already holds one leg in the same `LineGroup`, unpicked options in that group post
      `PUT /legs/{id}` (`UpdateID`) to switch rungs in one tap rather than creating a duplicate-milestone conflict.
  - Mirror the same tucked alt drawer inside `player-line-group` on `GET /players/{id}` and
    `GET /slips/{id}/players/{playerID}` (`internal/web/player.go`).
- **Slip leg creation & custom forms (`internal/web/slips.go`, `research.go`, `protection.go`):**
  - Parse `is_alt=1` (`true`) in `legFromForm`, `addLegsBatch`, and `/bets/add-sheet` so board, player-lines, and
    bet-research adds persist `legs.is_alt`.
  - Allow the custom/manual leg form to pick `2+ TDs` (`line=1.5`, `is_alt=1`) and `3+ TDs` (`line=2.5`, `is_alt=1`)
    under `ANYTIME_TD` alongside `Anytime TD` (`line=nil`, `is_alt=0`).
  - Confirm `isProtectionEligibleLeg` (`internal/web/protection.go`) already treats `ANYTIME_TD` (`YES`, regardless of
    line) and `OVER` player props as protection-eligible; add a regression test for 2+/3+ TDs and alt Overs.
- **Bet Research exact-line lookup (`internal/web/research.go`, `web/templates/research_bet.html`):**
  - Add optional `line` query param support to `betResearchHref` / `betPreviewHref` (omitted for primary rows/legs so
    primary URLs keep surviving drift; emitted when `row.IsAlt` or `leg.IsAlt` is true).
  - In `resolveBetContext`: when `line` is supplied, call `board.BuildDualBookWithAlts`, match by
    `db.SameSelection && db.SameLine`, and filter `buildBetPricing` ("Compare all N books") to odds rows matching that
    exact line (`db.SameLine`) so all-book comparisons never mix primary and alt prices. Pass
    `researchLineText(bet.Line)` to `loadPlayerResearch` so L5/season charts plot the exact alt or 2+/3+ TD threshold.

### After

```mermaid
flowchart LR
  Props["Parlay API /props<br/>same 3 credits + multi-TD"]
  Parse["parseProps<br/>drop DFS goblin/demon<br/>primary + alts/2+/3+ TD"]
  Upsert["odds PK (..., line_key)<br/>+ is_alt"]
  PrimBoard["Default board, Grade,<br/>Highlights, Explorer &amp; TOA enrich"]
  AltUI["Tucked alt drawer, 2+/3+ TD<br/>&amp; Player Lines"]
  ExactSync["Sync skips; Export links exact line<br/>or manual no line; Parlay links"]
  Down["Analyzer (exact quotes, no 12% on 2+/3+ TD),<br/>Grader &amp; Live Progress (2/3 segments)"]

  Props --> Parse --> Upsert
  Upsert -->|"is_alt=0 only"| PrimBoard
  Upsert -->|"exact-line DK ∩ FD"| AltUI
  Upsert -->|"legs.is_alt=1 -> exact line"| ExactSync
  Upsert -->|"exact line + TDTarget"| Down
```

## Verification

- **Standard suite:** Run `go test -race ./...`, `golangci-lint run ./...`, `go generate ./...`, and
  `good-vibes check alt-lines-and-multi-tds`.
- **Migration & storage integration:** Migrate a populated v37 SQLite DB to v38; verify existing `ML`, `SPREAD`,
  `TOTAL`, `ANYTIME_TD`, and numeric prop rows receive `is_alt = 0` and canonical `line_key` (`""` for `nil`, `"-3.5"`,
  `"0"`), re-upserting `NULL`-line `ML`/`ANYTIME_TD` conflicts cleanly without creating duplicate rows, and
  `BackfillCanonicalPlayers` preserves distinct alt rungs when renaming a player.
- **Ingest & merge behavior:** Replay fixture payloads containing traditional two-way/one-way alt ladders, DFS
  `goblin`/`demon` rows, `1H`/`Q1` rows, `player_first_td`, and `player_anytime_td` / multi-TD lines `0.5`, `1.5`,
  `2.5`, `3.5`. Verify primary lines get `is_alt = false`, valid alts and 2+/3+ TDs get `is_alt = true`, DFS
  goblins/demons and `3.5` (4+ TD) / first-TD / quarter rows are dropped, and `MergeProps` enriching a primary prop from
  The Odds API never overwrites or collides with stored alt rows.
- **Exact-line identity, sync, enrichment, and export:**
  - Create a slip with one primary leg (`is_alt = 0`) and one alt leg (`is_alt = 1`) plus a `2+ TDs` leg (`is_alt = 1`,
    `line = 1.5`).
  - Move the primary line and remove the alt rung in SQLite; run `syncUnplacedLegLines` and verify the primary leg
    tracks the new line while the alt and 2+ TD legs stay untouched.
  - Lock the slip and run `KickSlipExportEnrich`; verify The Odds API is called only for missing/non-`42.*` primary
    markets and never for `is_alt` legs.
  - Run `export.Plan` when the alt rung is present (links exact rung) and when removed (returns manual `no line` rather
    than falling back to the primary row).
  - Verify `UpdateLeg` clears votes when switching between primary and alt or between two alt rungs.
- **Analyzer, grader, and live progress:** Verify `2+ TDs` and `3+ TDs` grade `Won`/`Lost` at `>= 2` and `>= 3`
  non-passing TDs (ignoring passing TDs), render 2 and 3 live progress segments with Poisson tail probabilities, fire
  `td_cluster`, `fav_rb_td`, `total_contradiction`, and `book_may_refuse` (`Anytime TD` + `2+ TDs`), use implied
  probability (not 12% ATD estimate) for `FairRef`, and keep heavy chalk tax active on `-450` alt legs.
- **Board, highlights, explorer, research, and phone UI:** Verify `BuildDualBook` (default), Grade view,
  `SelectHighlights`, `OptimizeParlays`, and `Explore` never emit alt or 2+/3+ TD rows; verify Category/Player detail
  and Player Lines tuck exact-line DK ∩ FD alts behind primary rows and drop single-book FD-only rungs; verify HTMX
  add/swap/remove inside the alt drawer refreshes `#pick-line-group` with a visible picked-alt indicator; and verify
  `/research/bet?...&line=199.5` and `line=1.5` render exact-line L5 charts and exact-line book comparisons.

## Risks

- **Live Parlay API multi-TD market key mismatch:** FanDuel and DraftKings may use distinct market keys or aliases for
  2+ and 3+ TDs (`player_tds_over`, `player_touchdowns_scored`, `player_2_tds`, etc.) or emit multi-TDs under
  `player_anytime_td` with `line: 1.5`/`2.5`. *Mitigation:* Check Parlay API's free `/v1/meta/markets` and
  `/v1/sports/americanfootball_nfl/props/coverage` endpoints during Phase 2, support both multi-line and fixed-key
  aliases in `propMarketAliases`, and verify on a live/sandbox capture.
- **`odds` table row-count and `OddsForWeek` memory growth:** Storing full alt ladders across all books could multiply
  stored prop rows 5–10× per game. *Mitigation:* `PruneSettledWeeks` already deletes prior-week `odds`, DFS goblin/demon
  rows remain dropped at ingest, `TEAM_TOTAL` stays primary-only, and we should benchmark `OddsForWeek` and
  `BuildDualBookWithAlts` at prod scale (14 games × ladders) during Phase 4/5 and cap extreme/non-traditional book alts
  if latency regresses.
- **FanDuel mixed jurisdiction prefixes (`42.*` vs `734.*`) on combined export:** Because alt legs skip The Odds API
  enrichment, a slip mixing an enriched `42.*` primary FanDuel leg with a Parlay-native `734.*` alt FanDuel leg will not
  combine into one FanDuel URL. *Mitigation:* `fanDuelCombiner` already detects mismatched prefixes and falls back to
  working per-leg taps without dropping any pick; document this explicitly in `docs/concepts/export.md`.
- **SQLite 12-step rebuild on `odds`:** A syntax or column-order mistake in `0038_alt_lines.sql` would fail startup
  migration. *Mitigation:* Add a dedicated migration test upgrading a populated v37 database with NULL-line `ML` and
  `ANYTIME_TD` rows plus existing `legs`.
- **Phone layout crowding on `pick-line-group`:** Adding alt disclosures and picked-alt indicators could bloat mobile
  row height or break HTMX swap IDs. *Mitigation:* Keep alt ladders collapsed inside a native `<details>` behind a
  single compact toggle, test at phone width (375px), and assert `#{{.ID}}` partial swap behavior in `internal/web`
  tests.

## TODO

### Phase 1: Storage schema, exact-line identity, and sync/export/vote guards

Complexity: high (re-keying stored odds from one row per selection to line-keyed primary-plus-alt rows and splitting
primary drift matching from exact-line alt matching spans storage, canonical backfill, vote clearing, unplaced-line
sync, and export invariants)

Risk: high (modifies persistent SQLite schema via a 12-step table rebuild and changes live leg auto-sync and export
matching where fallback mistakes could silently overwrite user picks or mislink betslips)

- [x] Add migration `internal/db/migrations/0038_alt_lines.sql` rebuilding `odds` with
      `line_key TEXT NOT NULL DEFAULT ''`, `is_alt INTEGER NOT NULL DEFAULT 0`, and
      `PRIMARY KEY (game_id, book, market_type, team, player_name, side, line_key)`, and adding
      `is_alt INTEGER NOT NULL DEFAULT 0` to `legs`. Update `internal/db` (`odds.go`, `legs.go`,
      `canonical_backfill.go`) with `FormatLineKey`, `TDTarget`, `ANYTIME_TD` 2+/3+ selection formatting in
      `FormatSelection`/`BuildLegSelection`, `is_alt`-aware `UpsertOdds`, `LatestPropForPlayerMarket`, and line-keyed
      canonical backfill, with v37→v38 migration and store tests plus `docs/reference/schema.md` updates.
- [x] Split primary vs. alternate matching in `db.MatchBookOdds` (primary legs prefer exact line then fallback only to
      `!row.IsAlt`; `leg.IsAlt` legs match exact line only across all rows with no fallback). Guard `syncSlipLegLines`
      (`internal/refresh/leg_lines.go`) and `legNeedsExportEnrich` (`internal/refresh/refresh.go`) to skip `leg.IsAlt`,
      update `pickChanged` (`internal/slips/rules.go`) to clear votes when switching rungs or `is_alt`, and verify
      `export.Plan` returns manual `no line` when an alt rung disappears, with unit tests across `db`, `refresh`,
      `slips`, and `export`.

### Phase 2: Parlay API alt-ladder and multi-TD ingest, merge, and replay

Complexity: medium (coordinates provider market-key mapping, DFS vs. traditional alt filtering, primary-line flagging,
line-aware cross-provider merging, and archive replay mapping across three packages)

Risk: high (depends on external Parlay API multi-line and multi-TD wire formats and guards The Odds API lock-time
enrichment merge where collisions could corrupt stored alt rows or spend extra credits)

- [x] Inspect Parlay API's live market metadata/coverage for 2+ and 3+ TD keys, add confirmed multi-TD key(s) to
      `propsMarkets` (keeping The Odds API fallback `EventProps` on the 10 standard markets), and extend
      `internal/ingest/odds/props.go` (`Prop.IsAlt`, `propMarketAliases`, `parseProps`) to keep traditional alternate
      player prop lines (`IsAlt: true`) alongside each book's primary line (`IsAlt: false`), map 2+ and 3+ TDs to
      `ANYTIME_TD` (`Side: YES`, `Line: 1.5`/`2.5`, `IsAlt: true`), and continue dropping DFS `goblin`/`demon` rows,
      `TEAM_TOTAL` alts, 4+ TDs, first-TD, and non-`FULL` periods, with unit tests on realistic fixtures.
- [x] Make `odds.MergeProps` line-aware for `IsAlt` rows (while keeping primary rows line-agnostic for lock-time link
      adoption), update `mapPropsToOdds` (`internal/refresh/research.go`) and `mapPropsToArchivedOdds`
      (`internal/replay/replay.go`) to propagate `IsAlt` and include `line_key` in dedupe keys, verify lock-time primary
      enrichment leaves stored alt rows intact, and update `docs/reference/data-sources.md`.

### Phase 3: Grader, live progress, and analyzer parity for alts and multi-TDs

Parallel: downstream

Complexity: medium (extends pure deterministic grading, Poisson live-progress segments/probabilities, and analyzer
fair-ref/sharp/linter behavior across three domain packages without changing exported signatures)

Risk: low (pure functions with strong table-driven test coverage and zero persistent-state, network, or DOM blast
radius)

- [x] Update `internal/grader/grader.go` (`gradePlayerProp`) and `internal/progress` (`props.go`, `segments.go`) to
      grade and track `ANYTIME_TD` at `db.TDTarget(leg.Line)` (`>= 1`, `>= 2`, `>= 3` non-passing TDs), adding
      multi-segment bars (`2` and `3` segments), `"<cur> / <target> TD"` labels, and Poisson tail live hit probabilities
      for 2+ and 3+ TDs, with unit tests and `docs/reference/odds-math.md` updates.
- [x] Update `internal/analyzer/fair_ref.go` (`resolveAnytimeTDEstRef` scoped to `leg.Line == nil`) and
      `internal/analyzer/sharp.go` (`pairBookRows` preferring `!row.IsAlt` for `Game.Sharp` while keeping all lines in
      `Game.SharpByLine` and `Game.Quotes`). Add regression tests covering exact-line alt quotes, chalk tax on juiced
      safe alts, implied-probability fallback for one-sided alts and 2+/3+ TDs, and linter rules (`td_cluster`,
      `fav_rb_td`, `total_contradiction`, `book_refuses`, `book_may_refuse` on `Anytime TD` + `2+ TDs` and duplicate alt
      rungs), plus `docs/reference/analyzer-rules.md` updates.

### Phase 4: Dual-book exact-line alt grouping and primary-only board boundaries

Parallel: downstream

Complexity: medium (adds exact-line DraftKings ∩ FanDuel alt pairing, `LineGroup.Alts` nesting, and exact-line alt pick
binding inside `internal/board` while preserving primary-only defaults across highlights, optimizer, and explorer)

Risk: medium (pure board-layer logic with strong unit test coverage, though mistakes in dual-book pairing or
`OverlayMine` could affect primary split-line rows or leak alts into highlights and explorer)

- [x] Extend `internal/board/board.go` (`Row.IsAlt`, `BuildOptions.IncludeAlts`, `BuildDualBookWithAlts`,
      `LineGroup.Alts`, `LineGroup.PickedAlt`) so `BuildDualBook` remains primary-only (keeping Grade view,
      `SelectHighlights`, `OptimizeParlays`, `Explore`, and slate counts primary-only) while `BuildDualBookWithAlts`
      attaches exact-line DK ∩ FD alternate rungs and 2+/3+ TDs sorted by line under each primary `LineGroup`, scoring
      and attaching signals to alt rows cleanly.
- [x] Update `board.OverlayMine`, `board.Row.MatchesLeg`, `board.LineGroup.HoldsLeg`, and `board.BuildPlayerLines`
      (`internal/board/player.go`) so primary legs bind only to primary rows with drift tracking, `leg.IsAlt` legs bind
      strictly by exact line to matching alt rows and populate `PickedAlt` on the parent group, and `LineGroupForLeg`
      locates the parent group for alt picks, with unit tests and a prod-scale board benchmark check.

### Phase 5: Phone-first tucked alt UI, Player Lines, Bet Research exact lines, and slip forms

Complexity: medium (wires `BuildDualBookWithAlts`, `is_alt` mutations, exact-line Bet Research queries, and tucked HTMX
drawers across web handlers and templates)

Risk: high (modifies phone-first HTML templates, HTMX row-swap targets, and picked-alt indicators where Go handler tests
verify contracts and markup but mobile layout and tap ergonomics require manual verification)

- [x] Wire `BuildDualBookWithAlts` into pick-board Category/Player views, single-row `LineGroupForLeg` HTMX refreshes
      (`internal/web/pick.go`), and Player Lines (`internal/web/player.go`), while keeping Grade grouping, highlights,
      optimizer, and Research Explorer primary-only. Render a phone-first tucked `<details>` alt drawer (`Alt lines (N)`
      / `2+ / 3+ TDs`) and an always-visible picked-alt indicator bar inside `pick-line-group` and `player-line-group`
      (`web/templates/partials.html`), supporting one-tap add, remove, and in-group rung swap with `is_alt=1`, plus
      handler and markup tests.
- [x] Persist `is_alt` through `POST /slips/{id}/legs`, `PUT /legs/{id}`, batch add, `/bets/add-sheet`, and the custom
      leg form (adding 2+ and 3+ TD options under `ANYTIME_TD`), confirm `isProtectionEligibleLeg` covers Over alts and
      multi-TDs, and add optional exact-line `line` query param handling to `/research/bet` and `/research/bet/preview`
      (`internal/web/research.go`, `web/templates/research_bet.html`) so alt and multi-TD research links render
      exact-line L5 charts and exact-line all-book comparisons without affecting line-free primary links. Update
      `docs/concepts/slips.md` and `docs/concepts/export.md` with tests.

## Reviews

- [x] Phase 2 review: agy@gemini-4-neon-medium
- [x] Phase 4 review: agy@gemini-4-neon-medium
- [x] Phase 5 review: agy@gemini-4-neon-medium
- [x] Final review: claude@claude-opus-5-5
