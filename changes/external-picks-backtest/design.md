# Design: External picks CSV backtester

## Key decisions

- **Approach:** Build an offline, read-only backtest package (`internal/eval/picks`) wired into `cmd/eval` behind a
  `--picks <csv>` flag. Keep the CSV schema source- and format-agnostic (`source`, `picker`, `format`) and separate
  line-less proxy mapping (`ProxyMapper`) and ticket settlement (`PayoutModel`) into named registries, shipping
  `start_of_week`, `prizepicks`, `straight`, and `parlay` first. Grade against archived pre-kickoff slates and ESPN box
  scores first, falling back to `nflverse_player_weeks` for older weeks without archived game data.
- **Touches:** Adds `internal/eval/picks` and extends `cmd/eval` with `--picks` (plus optional source/picker/format
  filters) and text/JSON report renderers. Must not touch live slips, web routes, `internal/eval/cache.go`,
  `seed/history.yaml`, ingest, or write to SQLite.
- **Done when:** Running `go run ./cmd/eval --db <db> --picks <csv>` parses a multi-source CSV containing Starts of the
  Week and PrizePicks slips, resolves players to canonical identities, maps Starts of the Week to pre-kickoff over-prop
  proxies, excludes non-standard DFS modifiers with explicit coverage counts, grades settled legs via archived box
  scores and nflverse fallback, and prints hit rate (with 95% Wilson CI), CLV, and payout-adjusted ROI broken down by
  source, picker, format, market, and slip type.

## Context

`cmd/eval` currently opens a SQLite database read-only (`db.OpenReadOnly`), calls `eval.LoadMarketSlate`, runs
`eval.EvaluateSlateWithOptions`, and prints calibration, `Price tag` efficiency, linter correlation, and synthetic
policy tables. `internal/eval/cache.go` calls the same `eval.LoadMarketSlate` and `eval.EvaluateSlate` functions from
the web server to serve the cached Market-wide eval page, so market-wide eval types and behavior must remain unchanged.

The database already holds all data needed for offline backtesting:

- **Archived pre-kickoff odds and rosters:** `api_responses` / `api_bodies` reconstructed leak-free via
  `replay.LoadPreKickoffGameOdds` and `replay.LoadArchivedGameRoster`. Parlay API `prizepicks` standard prop quotes are
  archived alongside traditional sportsbooks, while `goblin`, `demon`, `promo`, and `discount` DFS rows are already
  dropped at ingest.
- **Canonical player matching:** `db.BatchPlayerResolver`, `db.NormalizePlayerName`, `db.StripPlayerTag`, and
  `nflverse_player_aliases`.
- **Settled outcomes:** Archived ESPN box scores (`espn:summary:{gameID}`) graded by `grader.GradeLeg`, plus
  `nflverse_player_weeks` queried via `Store.NFLversePlayerWeeksForSeasonTypes` for seasons/weeks without archived ESPN
  summaries.
- **Odds math and fair probability:** `parlay.ImpliedProb`, `parlay.AmericanToDecimal`, and `analyzer.GradeLeg`
  (`Fair reference` and `Hit chance`).

### Before

```mermaid
flowchart LR
  CLI[cmd/eval] --> LOAD[eval.LoadMarketSlate]
  LOAD --> REPLAY[internal/replay + grader]
  LOAD --> EVAL[eval.EvaluateSlateWithOptions]
  EVAL --> OUT[Market calibration & policy report]
  CACHE[internal/eval/cache.go] --> LOAD
```

## Approach

### Package and module seams

Keep all external-pick logic in a new package `internal/eval/picks` so `internal/eval` and the web server's eval cache
stay untouched. `cmd/eval` dispatches to `picks.Run` when `--picks` is non-empty and leaves the default market-wide eval
path intact when `--picks` is omitted.

### After

```mermaid
flowchart LR
  CLI["cmd/eval (--picks)"] --> PARSE[picks.ParseCSV]
  PARSE --> RUN[picks.Evaluate]
  STORE[(SQLite read-only)] --> SLATE[Archived odds, rosters, box scores]
  STORE --> NFLV[nflverse_player_weeks]
  SLATE --> PROXY[ProxyMapper registry]
  PROXY --> RUN
  SLATE --> GRADE[Dual grader: ESPN box -> nflverse]
  NFLV --> GRADE
  GRADE --> RUN
  PAYOUT[PayoutModel registry] --> RUN
  RUN --> REPORT[picks.Report: text / json]
```

### CSV format (source- and format-agnostic)

The CSV is header-driven (column order does not matter, unknown columns return an error with line numbers, `#` comment
lines and blank lines are skipped).

| Column | Required | Values / Notes |
| --- | --- | --- |
| `source` | yes | Origin slug, e.g. `ffballers`, `action_network`, `club` |
| `picker` | yes | Analyst or person name, e.g. `Andy`, `Mike`, `Jason` |
| `format` | yes | Registered format key: `start_of_week`, `prizepicks`, `straight`, `parlay` |
| `season` | yes | NFL season year, e.g. `2026` |
| `week` | yes | Week number (`1`–`22`) |
| `player` | conditional | Player name (required for player props and line-less player calls) |
| `team` | conditional | ESPN team abbreviation (disambiguator for players; required for `SPREAD`/`ML`/`TEAM_TOTAL`) |
| `season_type` | no | `2` regular (default) or `3` postseason |
| `position` | no | `QB`, `RB`, `WR`, `TE`, `K` (inferred from roster/nflverse when blank) |
| `market` | conditional | Canonical market (`PASS_YDS`, `RUSH_YDS`, `REC_YDS`, `RECEPTIONS`, `RUSH_REC_YDS`, `PASS_TDS`, `RUSH_ATT`, `ANYTIME_TD`, `KICKER_PTS`, `SPREAD`, `ML`, `TOTAL`, `TEAM_TOTAL`); blank for line-less formats |
| `side` | conditional | `OVER`, `UNDER`, `YES`, `NO`, `TEAM` (aliases `MORE` → `OVER`, `LESS` → `UNDER`) |
| `line` | conditional | Numeric line at post time; blank for `ML`, primary `ANYTIME_TD`, or line-less formats |
| `odds` | no | American odds for sportsbook formats (e.g. `-110`, `+145`) |
| `modifier` | no | `standard` (default), `goblin`, `demon`, `promo`, `alt` |
| `slip_id` | no | Groups legs into one ticket (required for multi-leg `prizepicks` / `parlay` slips) |
| `slip_type` | no | Payout tier key (e.g. `power_2`..`power_6`, `flex_3`..`flex_6`, `straight`, `parlay`) |
| `posted_at` | no | Optional `YYYY-MM-DD` or RFC 3339 timestamp |
| `notes` | no | Free-text memo ignored by math |

### Extensible registries

Two small interfaces keep future pickers and platforms plug-and-play:

```go
// ProxyMapper resolves a line-less pick (e.g. start_of_week) onto a concrete
// pre-kickoff market leg from the archived game slate.
type ProxyMapper interface {
    Map(pick Pick, slate GameSlate) (MappedLeg, bool)
}

// PayoutModel computes total return multiplier on a 1.0 unit stake and the
// implied per-leg break-even hit rate for a settled slip.
type PayoutModel interface {
    Settle(slipType string, results []parlay.Result, decimalOdds []float64) (returnMult float64, ok bool)
    BreakEvenProb(slipType string) (prob float64, ok bool)
}
```

#### Built-in `ProxyMapper` for `start_of_week`

Deterministic primary (`IsAlt == false`) pre-kickoff `OVER` prop lookup by normalized position:

| Position | Primary proxy market | Fallback proxy market |
| --- | --- | --- |
| `QB` | `PASS_YDS` `OVER` | `PASS_TDS` `OVER` |
| `RB` | `RUSH_REC_YDS` `OVER` | `RUSH_YDS` `OVER` |
| `WR` | `REC_YDS` `OVER` | `RECEPTIONS` `OVER` |
| `TE` | `REC_YDS` `OVER` | `RECEPTIONS` `OVER` |
| `K` | `KICKER_PTS` `OVER` | — |

If the archived slate has no primary pre-kickoff prop for that player/game (such as an older season without archived
odds), the pick is recorded as `UnmatchedProxy` in coverage and never fabricated. Future line-less formats (e.g.
`sit_of_week` → `UNDER`, or `td_call` → `ANYTIME_TD` `YES`) register alongside `start_of_week` without changing the
evaluator loop.

#### Built-in `PayoutModel` implementations

- **`prizepicks`:** Standard payout tables on a 1u stake:
  - Power: `power_2` (`3.0x`), `power_3` (`5.0x`), `power_4` (`10.0x`), `power_5` (`20.0x`), `power_6` (`37.5x`).
  - Flex: `flex_3` (`2.25x`/`1.25x`), `flex_4` (`5.0x`/`1.5x`), `flex_5` (`10.0x`/`2.0x`/`0.4x`), `flex_6`
    (`25.0x`/`2.0x`/`0.4x`).
  - **Void/Push step-down:** Any `Void` or `Push` leg reduces the active leg count by one and settles on the reduced
    tier (e.g. a 3-pick Power with 1 DNP settles as a 2-pick Power; a 2-pick Power with 1 DNP refunds `1.0x`).
  - **Non-standard modifiers (`goblin`, `demon`, `promo`):** Excluded from standard ROI/hit-rate aggregates and tracked
    under `Coverage.ExcludedModifiers` (with a slip containing an excluded modifier also flagged as excluded from slip
    ROI so partial slips never distort payout math).
- **`straight` (and `start_of_week` singles):** 1u stake settled at the pick's American `odds` (or the archived
  pre-kickoff canonical median odds for proxies, defaulting to `-110` only when explicitly marked as unpriced in
  fallback mode and noted in coverage).
- **`parlay`:** Multiplies `parlay.AmericanToDecimal` across active (`Won`/`Lost`) legs; `Void`/`Push` legs drop out
  (all-void refunds `1.0x`).

### Grading and CLV flow

```mermaid
flowchart TD
  P[CSV Pick] --> MOD{Non-standard DFS modifier?}
  MOD -- yes --> EXCL[Count in ExcludedModifiers]
  MOD -- no --> MATCH[Resolve player & game]
  MATCH --> PROXY{Line-less format?}
  PROXY -- yes --> MAP[ProxyMapper against pre-kickoff archive]
  MAP -- miss --> UNM[Count in UnmatchedProxy]
  MAP -- hit --> GRADE
  PROXY -- no --> GRADE{Archived ESPN box score?}
  GRADE -- yes --> BOX[grader.GradeLeg + archive CLV]
  GRADE -- no --> NFLV[Grade vs nflverse_player_weeks]
  BOX --> AGG[Aggregate legs, slips, CLV, Wilson CI]
  NFLV --> AGG
```

- **Line CLV (when archived pre-kickoff canonical line exists):**
  - `OVER`: `closingLine - pickLine` (positive means the market moved up after the pick was posted).
  - `UNDER`: `pickLine - closingLine` (positive means the market moved down after the pick was posted).
- **Fair-probability CLV (when closing line equals pick line, or for `ML`/`ANYTIME_TD`/proxies):**
  - `fairProb - breakEvenProb`, where `fairProb` comes from the archived leg's `Fair reference` (`analyzer.GradeLeg`)
    and `breakEvenProb` comes from `PayoutModel.BreakEvenProb` (or `parlay.ImpliedProb(pickOdds)` for sportsbook bets).
- **Uncertainty:** Every leg-level summary row includes a 95% Wilson score confidence interval (`HitCILowPct`,
  `HitCIHighPct`) alongside `Decided`, `Won`, `Lost`, `Push`, `Void`, `HitPct`, `AvgLineCLV`, `AvgProbCLV`, `UnitsPL`,
  and `ROIPct`.

### Report shape (`--format text|json`)

1. **Coverage:** rows parsed, graded via archive, graded via nflverse fallback, excluded modifiers, unmatched proxies,
   unmatched players, pending/needs-grading.
2. **Leg Summary:** Overall, by `(source, format)`, by `(source, picker, format)`, and by `market`.
3. **Slip Summary:** Grouped by `(source, format, slip_type)` and `(source, picker, slip_type)` with `Slips`, `Won`,
   `Partial` (Flex cashes), `Lost`, `Refund`, `AvgReturn`, `BreakEvenHit%`, `ActualLegHit%`, `UnitsPL`, and `ROIPct`.

## Verification

- Standard verification: `go test -race ./...` and `golangci-lint run ./...` pass with zero warnings.
- **CSV validation tests:** Header-order independence, comment/blank skipping, `MORE`/`LESS` normalization, unknown
  column rejection, invalid season/week/market/side/modifier errors with line numbers.
- **Payout table tests:** Every PrizePicks Power (2–6) and Flex (3–6) tier, DNP/Void step-downs down to refund, straight
  odds settlement, parlay void drop-out, and exclusion of slips containing `goblin`/`demon`/`promo` legs.
- **End-to-end SQLite fixture tests:** In-memory DB seeded with both (a) an archived pre-kickoff week (rosters,
  sportsbook + PrizePicks odds, ESPN box score) and (b) an archive-free older week populated only in
  `nflverse_player_weeks`. Verify `start_of_week` maps each position (`QB`, `RB`, `WR`, `TE`, `K`) to the right primary
  or fallback proxy, CLV sign is correct for both `OVER` and `UNDER`, nflverse fallback grades accurately, and
  `cmd/eval --db ... --picks ... --format text|json` renders deterministic output without modifying the database.
- **Regression check:** `cmd/eval --db ...` without `--picks` produces identical market-wide eval output.

## Risks

- **Partial archive coverage on older weeks:** Past seasons before archiving started have no pre-kickoff odds, so
  `start_of_week` proxies cannot be priced for those weeks and `prizepicks` picks have no CLV (only hit rate and slip
  ROI via `nflverse_player_weeks`). Mitigated by surfacing exact `GradedArchive`, `GradedNFLverse`, `CLVSamples`, and
  `UnmatchedProxy` counts in the report so gaps are never silent.
- **PrizePicks payout changes over time:** PrizePicks occasionally adjusts Power/Flex multipliers or introduces custom
  multipliers per leg. Mitigated by keeping payout tables explicit, versioned in one table, and excluding non-standard
  modifiers (`goblin`/`demon`/`promo`) rather than guessing multipliers.
- **nflverse `ANYTIME_TD` omission of return TDs:** `nflverse_player_weeks` tracks `rush_tds` and `rec_tds` but not
  punt/kick return TDs. Mitigated by preferring archived ESPN box scores whenever present and documenting the fallback
  scope in the report coverage/docs.

## TODO

### Phase 1: CSV parser, registries, and payout models

Complexity: low (self-contained parsing and pure payout/statistics math in a new `internal/eval/picks` package with no
database or cross-package state)

Risk: low (pure functions with deterministic unit tests covering every CSV validation rule, payout tier, void step-down,
and Wilson interval)

- [x] Create `internal/eval/picks` with the source- and format-agnostic CSV parser/validator (`ParseCSV`), normalized
      `Pick` types, `ProxyMapper` and `PayoutModel` registries, Wilson score CI helper, and built-in payout models
      (`prizepicks` Power 2–6 and Flex 3–6 with void/push step-downs, `straight`, `parlay`) plus unit tests.

### Phase 2: Dual grading, prop-proxy mapping, and CLV evaluation

Complexity: medium (coordinates read-only SQLite reads across archived rosters/odds/box scores, `nflverse_player_weeks`
fallback, `db.BatchPlayerResolver`, `grader.GradeLeg`, and `analyzer.GradeLeg` fair references)

Risk: low (strictly read-only offline evaluation with no effect on live slips or cached market evals, verified by
end-to-end in-memory SQLite fixture tests)

- [x] Implement the built-in `start_of_week` position `ProxyMapper`, dual grader (archived ESPN box score primary +
      `nflverse_player_weeks` fallback), line and fair-probability CLV calculation, non-standard modifier exclusion, and
      grouped report aggregation (`Evaluate`) in `internal/eval/picks` with in-memory SQLite integration tests.

### Phase 3: CLI wiring and documentation

Complexity: low (follows the existing `cmd/eval` flag, tabwriter, and JSON encoder patterns)

Risk: low (additive `--picks` mode that leaves the default `cmd/eval` market-wide path untouched, verified by CLI tests)

- [x] Add `--picks`, `--source`, `--picker`, and `--pick-format` flags plus text and JSON report rendering to `cmd/eval`
      with CLI tests, and document the CSV columns and usage in a reference doc under `docs/reference/` (updating the
      docs index).

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
