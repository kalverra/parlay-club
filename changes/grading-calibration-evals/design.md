# Design: Grading calibration evals and Record Book transparency

## Key decisions

- **Approach:** Reuse `internal/replay`'s leak-free archive loader (`fetched_at < kickoff`) and
  `internal/grader.GradeLeg` for an offline `cmd/eval` market-wide audit, while extending `replay.RecordGrades` and
  `internal/record` to power a phone-first "How the grades held up" section on `GET /record`. We ruled out running
  market-wide evals on live request paths (too slow and unnecessary on Cloud Run) and ruled out evaluating Parlay grades
  by raw win rate (which rewards heavy-chalk bloat).
- **Touches:** `internal/replay` (richer `RecordGrades` snapshot from existing `ReviewSlip` calls), `internal/record`
  (pure `TransparencySummary` rollup), `internal/web/record.go` + `web/templates/record.html` (Record Book transparency
  UI), new offline `internal/eval` + `cmd/eval`, and `docs/concepts/record-book.md` + `docs/concepts/analyzer.md`. Must
  not change: SQLite schema, analyzer scoring formulas, live request paths, or external API credit usage.
- **Done when:** `go run ./cmd/eval --db <path>` prints leak-free Hit-chance calibration, hold-baseline error by market,
  Price tag payout efficiency, and Red/Green linter correlation tables over archived slates with zero external API
  calls, and `GET /record` shows the group's "How the grades held up" breakdown with explicit sample sizes and fails
  soft when replay is empty.

## Context

Today, pre-kickoff replay lives in `internal/replay`:

- `replay.LoadDataset` loads settled slips by week and reconstructs pre-kickoff `analyzer.Game` quotes and roster
  positions strictly from `api_responses`/`api_bodies` (`fetched_at < kickoff`), never falling back to overwritten live
  `odds` or `roster_players` tables.
- `replay.BuildRecordGrades` runs `analyzer.ReviewSlip` on every settled slip and discards everything except
  `Slips map[int64]string` (Parlay letter) and `Legs map[int64]string` (Price tag).
- `replay.Cache` memoizes `RecordGrades` by `(groupID, season)` and invalidates on settlement or sandbox reset.
- `internal/record.Build` computes group totals, streaks, leaderboard rows, and 14 tags purely in memory.
- `internal/grader.GradeLeg` already grades spreads, moneylines, totals, team totals, and player props purely from
  `grader.GameScore` and `*espn.BoxScore`.

```mermaid
flowchart LR
  Archive[("api_responses + api_bodies")] --> Replay["internal/replay.LoadDataset"]
  Replay --> BuildGrades["BuildRecordGrades (keeps letter + tag only)"]
  BuildGrades --> Cache["replay.Cache"]
  Cache --> WebRecord["internal/web/record.go"]
  WebRecord --> RecordBuild["internal/record.Build"]
  RecordBuild --> UI["GET /record"]
```

Constraints:

- No SQLite schema changes and no stored derived grades.
- Zero external HTTP calls or odds API credits during replay or eval runs.
- Keep all copy in sharp-friend tone; never use `+EV`, `edge`, or `win probability` language.

## Approach

### 1. Richer replay snapshots for Record Book transparency

`BuildRecordGrades` already computes the full `analyzer.SlipReview` for every settled slip. Rather than re-running
`ReviewSlip` in the web layer, extend `replay.RecordGrades` with two additive maps (keeping `Slips` and `Legs` intact
for existing callers):

```go
type SlipReviewSummary struct {
    ParlayLetter   string
    ParlayScore    int
    TicketHoldPct  float64 // implied ticket hold from vig-stack math, 0 when unknown
    RedCodes       []string
    GreenCodes     []string
}

type LegReviewSummary struct {
    PriceTag      string
    HitChanceProb float64 // fair-reference or implied chance in [0,1]
    HitChanceBand int     // 1..4 matching analyzer.HitChance.Band
    NoVig         bool
}
```

`internal/record` adds a pure `TransparencySummary` computed alongside `Book` (or via a dedicated `BuildTransparency`
helper taking the same filtered graded slips, legs, and replay summaries):

- **By Parlay grade (`A`–`F`):** slip count, Won/Lost/Push counts, Units P/L (active leg odds), average ticket hold %,
  and Process vs. Outcome counts (`Clean Hit`, `Tough Beat`, `Total Bailout`, `Book Donation`).
- **By Price tag (`Good Price`, `Fair Price`, `Rip Off`):** decided leg count, hit %, flat-unit ROI (payout efficiency),
  and average leg odds.
- **Hit-chance calibration:** grouped into the four analyzer `HitChance.Band` buckets (`65%+`, `45–65%`, `25–45%`,
  `<25%`), showing decided leg count, average expected Hit chance, and actual hit %.
- **Construction linter rollup:** settled slips with at least one Red finding vs. clean slips (count, Units P/L) and
  slips with Green stacks (count, Units P/L).
- **Sample-size guard:** a `LowSample` flag (e.g. `< 20` decided legs or `< 10` graded slips) so the UI displays a
  plain-English variance note instead of implying statistical certainty.

```mermaid
flowchart LR
  Replay["replay.BuildRecordGrades"] -->|"Slips, Legs, SlipSummaries, LegSummaries"| Cache["replay.Cache"]
  Cache --> WebRec["internal/web/record.go"]
  WebRec --> Trans["record.BuildTransparency"]
  Trans --> Template["web/templates/record.html: How the grades held up"]
```

### 2. Offline market-wide calibration and linter eval (`internal/eval` + `cmd/eval`)

Group slips are too small to validate de-vigging or football correlations. `internal/eval` adds a market-wide offline
evaluator that reads the same SQLite database (local or Litestream-restored) without touching live request paths:

```mermaid
flowchart LR
  DB[("SQLite: games, api_responses, api_bodies")] --> Loader["eval.LoadMarketSlate (fetched_at < kickoff)"]
  DB --> FinalBox["Archived Final ESPN Boxscores + Game Scores"]
  Loader --> Analyzer["analyzer.GradeLeg & analyzer.Lint"]
  Loader --> Grader["grader.GradeLeg"]
  FinalBox --> Grader
  Analyzer --> Agg["eval.EvaluateSlate"]
  Grader --> Agg
  Agg --> CLI["cmd/eval (text / JSON report)"]
```

- **Leak-free market loader:** For each final game in the requested season/week range, reconstruct the latest
  pre-kickoff odds snapshot (`fetched_at < game.Kickoff`) and roster positions using shared archive-decoding helpers
  from `internal/replay`. Deduplicate to one canonical quote per `(game_id, market, team, player_id, side, line)` using
  the median market price (matching `MarketQuote`) so multi-book duplication does not overweight one game.
- **Settlement:** Grade every canonical market leg with `grader.GradeLeg` against `games.home_score`/`away_score` and
  the latest archived ESPN summary/boxscore payload (`espn:boxscore:<game_id>` or `espn:summary:<game_id>`). Skip
  `Pending`, `NeedsGrading`, `Push`, and `Void` legs from hit-rate denominators and report coverage counts in
  `DataCoverage`.
- **Metrics reported:**
  1. **Hit-chance calibration:** 10% buckets (or the 4 Hit-chance bands) overall and broken down by market family
     (spreads/totals/ML, yardage/receptions, anytime TD), showing `N`, expected Hit chance, actual hit %, calibration
     error (`actual - expected`), and Brier score.
  2. **Price tag payout efficiency:** `Good Price`, `Fair Price`, and `Rip Off` counts, average hold %, flat-stake Units
     P/L (ROI), and hit %.
  3. **Linter correlation audit:** Within each game, evaluate synthetic 2-leg pairs that trigger each Red or Green
     `analyzer.Lint` code, comparing empirical joint hit rate against the independent product `P(leg1) * P(leg2)` to
     verify whether each rule has real directional lift or drag.
- **CLI (`cmd/eval`):** Accepts `--db`, `--season`, `--from-week`, `--to-week`, and `--format text|json`. Read-only
  SQLite access; zero network calls.

### 3. Pair-correlation discovery and construction-policy backtesting

To discover new construction best practices without data-mining team- or player-specific noise, `internal/eval` adds two
deterministic offline passes over the same loaded market slate:

- **Same-game market-pair correlation discovery:** Canonicalize every same-game pair of distinct settled legs into a
  structural archetype keyed by market, side, favorite/underdog role, and same-team vs. opponent relationship (for
  example, `(fav_spread, same_team_rush_att_over)` or `(pass_yds_over, same_team_rec_yds_over)`). Aggregate empirical
  joint hit rate vs. independent expectation `P(A) * P(B)`, compute the z-score / 95% confidence interval, and surface
  only archetypes meeting `--min-samples` (default `30`) whose interval excludes zero—grouped into candidate Red
  conflicts (negative lift) and candidate Green stacks (positive lift), noting which ones are already covered by
  `analyzer.Lint`.
- **Construction-policy backtesting:** For each archived week, deterministically assemble and settle simulated parlays
  under named construction policies over the closing-odds slate:
  - 2-leg Safe `Good Price` vs. 3-leg Balanced `Good Price` vs. 3-leg Longshot `Good Price`
  - Clean `Good Price` builds vs. builds containing a Red linter conflict
  - Green-stack builds vs. cross-game builds of the same leg count
  - Low-hold game lines (spreads/totals/ML) vs. high-hold props vs. heavy-chalk `Rip Off` bloat Report simulated slip
    count, hit %, average payout, average ticket hold %, and flat-stake Units P/L per policy.

### Trade-offs and rejected options

- **Running market-wide evals inside `cmd/server`:** Rejected. Scanning full-slate archived payloads on a Cloud Run
  request risks latency and memory spikes; keeping it in `cmd/eval` keeps production lean and free-tier safe.
- **Evaluating Parlay grades by raw win rate:** Rejected. Heavy-chalk `Rip Off` legs win frequently while paying poorly;
  Units P/L and hold drag measure what `Price tag` and `Parlay grade` actually grade.
- **Persisting eval results in SQLite:** Rejected. Derived reports stay idempotent and cheap to recompute from the
  archive without adding migrations.

## Verification

- Standard suite: `go test -short ./...`, `go test -short -race ./...`, and `golangci-lint run ./...`.
- **Replay & Record transparency unit tests:**
  - Verify `BuildRecordGrades` populates `SlipSummaries` and `LegSummaries` matching `ReviewSlip` outputs and preserves
    `Slips`/`Legs`.
  - Verify `BuildTransparency` handles empty datasets, ungraded/pushed/voided legs, low-sample flags, and accurate Units
    P/L and Process vs. Outcome counts per Parlay letter.
  - Verify `GET /record` renders "How the grades held up" at phone width when replay data is present, shows the
    low-sample note for small datasets, and hides the section cleanly when replay cache is nil or fails.
- **Offline market-wide eval tests:**
  - Leak-free guard test: archived odds fetched *after* kickoff are ignored in favor of pre-kickoff snapshots (or
    reported as missing in `DataCoverage`).
  - Calibration & payout test: synthetic settled slate with known outcomes verifies bucket counts, calibration error,
    Brier score, and Price tag ROI.
  - Linter correlation test: synthetic games verify Red conflict pairs and Green stack pairs are detected via
    `analyzer.Lint` and compared against `P(A)*P(B)`.
  - Pair-discovery & policy-backtest tests: synthetic multi-week slate verifies structural pair grouping,
    `--min-samples` gating, confidence-bound filtering, and deterministic simulated-slip settlement across policies.
  - CLI smoke test: `cmd/eval` outputs valid text and JSON reports against a temp SQLite fixture DB.

## Risks

- **Archive boxscore gaps for player props:** If an older week lacks an archived final ESPN boxscore payload, prop
  markets cannot be settled and will drop out of prop calibration. Mitigation: surface `DataCoverage` counts (total
  games, games with pre-kickoff odds, games with settled boxscores, settled legs by market) prominently in every
  `cmd/eval` report so partial coverage is never silent.
- **Synthetic pair explosion in linter audit:** Checking every pair of props in a game could be O(M²) over hundreds of
  props. Mitigation: filter to one canonical line per `(player, market, side)` and cap or scope pair generation to
  markets participating in `analyzer.Lint` rules, keeping a full-season eval under a few seconds.
- **Small-sample misreading in the Record Book:** Friends might misread a 3-slip `Parlay A` sample as proof the grade is
  broken. Mitigation: show exact `(N slips / N legs)` counts next to every row and render a clear variance note whenever
  `LowSample` is true.
- **Multiple-testing noise in pair discovery:** Testing many market-pair archetypes can produce false positives by
  chance. Mitigation: restrict grouping to structural football archetypes (never team, player, or kickoff-window
  mining), enforce `--min-samples` (default `30`), report confidence bounds alongside every lift estimate, and treat
  output as human-reviewed rule candidates rather than auto-enabled rules.

## TODO

### Phase 1: Replay summaries and pure Record Book transparency rollups

Complexity: medium (extends replay and record package seams while keeping cache invalidation and existing Record Book
contracts intact)

Risk: low (pure deterministic Go aggregation with comprehensive unit test coverage and no schema changes)

- [x] Extend `replay.RecordGrades` in `internal/replay/record.go` to retain per-slip `SlipReviewSummary` (Parlay letter,
      score, ticket hold, Red/Green finding codes) and per-leg `LegReviewSummary` (Price tag, Hit chance prob/band,
      NoVig flag) from `analyzer.ReviewSlip`, keeping existing `Slips` and `Legs` maps unchanged, with unit tests in
      `internal/replay/record_test.go`.
- [x] Add pure `TransparencySummary` aggregation in `internal/record/` rolling up settled slips and legs by Parlay
      grade, Price tag, Hit-chance band, and Red/Green linter findings (counts, Units P/L, average hold, expected vs.
      actual hit %, Process vs. Outcome counts, and `LowSample` flag), with unit tests in
      `internal/record/record_test.go`.

### Phase 2: Record Book "How the grades held up" UI

Complexity: low (follows existing Record Book view-model and phone-first template patterns with fail-soft replay
handling)

Risk: low (read-only UI section backed by `replay.Cache` and verified by HTTP handler and template tests)

- [x] Wire `TransparencySummary` into `internal/web/record.go` and render the phone-first **"How the grades held up"**
      section in `web/templates/record.html` (grade-by-grade payout/hold/Process vs. Outcome summary, Hit-chance
      calibration buckets, linter conflict summary, and low-sample variance note), hiding gracefully when replay grades
      are absent, with handler tests in `internal/web/record_test.go`. Update `docs/concepts/record-book.md` to describe
      the transparency section.

### Phase 3: Offline market-wide calibration and linter eval CLI

Complexity: medium (reconstructs leak-free pre-kickoff slates from archived HTTP payloads, settles markets via
`internal/grader`, and computes calibration and pairwise linter correlation metrics across market families)

Risk: low (strictly offline CLI and eval package with no live request path or schema impact, verified by deterministic
replay fixtures)

- [x] Build `internal/eval` to load leak-free pre-kickoff market slates from `api_responses`/`api_bodies` (reusing
      shared archive decoders from `internal/replay`), settle canonical market lines via `internal/grader.GradeLeg`
      against final scores and archived ESPN boxscores, and compute Hit-chance calibration (overall and by market
      family), Price tag payout efficiency, Red/Green linter correlation vs. independent odds, and `DataCoverage`, with
      deterministic unit tests.
- [x] Add the offline `cmd/eval` CLI (`--db`, `--season`, `--from-week`, `--to-week`, `--format text|json`) with smoke
      tests, and document its usage and metrics in `docs/concepts/analyzer.md`.

### Phase 4: Market-pair correlation discovery and construction-policy backtesting

Complexity: medium (canonicalizes same-game market pairs into structural archetypes with sample-size and confidence
bounds and simulates deterministic weekly parlay policies over settled slates)

Risk: low (strictly offline analytical extension to `internal/eval` and `cmd/eval` with no live-path impact, covered by
deterministic multi-week fixture tests)

- [x] Add structural same-game market-pair correlation discovery to `internal/eval` (grouping pairs by market, side,
      favorite/underdog role, and same-team vs. opponent relationship, computing joint hit rate vs. `P(A)*P(B)` with
      `--min-samples` and 95% confidence filtering, and flagging uncovered Red/Green linter candidates) and expose it in
      `cmd/eval` text and JSON output, with deterministic unit tests.
- [x] Add deterministic weekly construction-policy backtesting to `internal/eval` and `cmd/eval` (simulating and
      settling 2-leg Safe, 3-leg Balanced, 3-leg Longshot, Red-conflict, Green-stack, low-hold vs. high-hold, and
      chalk-bloat policies over archived closing odds and reporting hit %, payout, hold %, and Units P/L), with unit
      tests and updated CLI docs in `docs/concepts/analyzer.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
