# Design: Clean-slate grading: risk, value, and a construction linter

## Context

Grading lives in `internal/analyzer` (about 13k lines without tests) plus `internal/modelv2` (the prop model and
copula), `ml/` (offline Python training), and `internal/eval` (about 9k lines of leak-free replay, calibration metrics,
gates, and exports). One interface, `GradingEngine`, has two implementations (`EngineV2` active, `EngineV1` kept for
evals), and every surface reads its `LegGrade` and `SlipGrade` structs.

```mermaid
flowchart TD
  subgraph analyzer
    Sharp[sharp.go: BuildSharpBenchmarks / SharpLineBenchmarks]
    Fair[ResolveFairRef]
    Rules[rules.go + combo_rules.go: 18 warnings]
    V2[grade_v2 + fit + reach + on_pace + diagnostics + overlays]
    V1[grade.go v1 + rubric.go]
    Signals[signals.go: LoadSlipSignals, LoadBoardSignals, research loaders]
  end
  Model[modelv2: GBDT, copula, gates] --> V2
  ML[ml/ Python] -.artifact.-> Model
  Nfelo[ingest/nfelo + refresh + db.nfelo] --> Signals
  Sharp --> Fair --> V2
  Rules --> V2
  Signals --> V2
  V2 --> Board[board: Row.Grade, sort/group by grade, highlights]
  V2 --> Web[web: GradeView on slip, tray, research, explorer]
  V2 --> Eval[eval: replay + metrics + gates + cache]
  V1 --> Eval
  Eval --> Record[web/record + slips: Process vs. Outcome]
  Eval --> Results[/docs/evals Grading Results/]
  V2 --> Guide[/docs/grading guide via RuleDocs + GradeRubric/]
```

Facts the design leans on:

- **Prices.** `analyzer.Leg` carries the picked American `Odds` and `Line`. `internal/parlay` already has `ImpliedProb`,
  `AmericanToDecimal`, and `DevigTwoWayPower`.
- **Market benchmarks.** `BuildSharpLineBenchmarks` groups `db.CurrentOdds` by game, market, subject, side, and exact
  line, and emits a `SharpQuote` per tier (Tier 1–2 sharp books, Tier 3 consensus across 3+ traditional books, Tier 4
  same-book two-way). `SharpQuote.VigPct` is a two-way overround. It does not record the median price people can get,
  which price vs. consensus needs.
- **Feeds.** Game lines arrive from about nine books (LowVig and BetOnline are the only sharp-tier books returned).
  Standard props are two-way. `ANYTIME_TD` is one-way; the current code assumes a 12% hold for it.
- **Kickoffs.** `db.Game.Kickoff` exists, but `analyzer.Game` has no kickoff. `internal/tz` holds the ET helpers.
- **Positions.** The linter needs to tell a QB from a runner or receiver. Markets imply most of it (`PASS_YDS` is a
  passer); `roster_players.position` covers anytime touchdown scorers.
- **Record Book.** `/record`, `/record/members/{id}`, and `/slips/{id}` get letters from `eval.Cache.GetOrCompute`,
  which rebuilds each settled slip's pre-kickoff games from the response archive and runs the active engine. Without
  that replay, a settled slip has no pre-kickoff odds to grade from.
- **Docs hub.** `/docs/grading` renders `analyzer.RuleDocs()` and `GradeRubric()`. `/docs/evals` renders the eval cache.
  Help bubbles link to anchors such as `#leg-grades` and `#rule-<id>`.
- **Guardrails.** Everything stays pure Go on the request path with no new API calls. The highlights latency test holds
  the full-slate strip under 100 ms.

## Approach

### One engine, three outputs

The new engine is a small set of pure functions in `internal/analyzer`. There is no engine interface and no versioning;
the old engines are deleted once nothing reads them.

```mermaid
flowchart LR
  Leg[Leg + Game] --> Quote[MarketQuote: median implied, hold, book count]
  Quote --> HC[HitChance]
  Quote --> VG[ValueGrade]
  Leg --> Key[key-number check]
  Key --> VG
  HC --> LR[LegReport]
  VG --> LR
  LR --> PG[ParlayGrade]
  Legs[all slip legs] --> Lint[Lint rules]
  Lint -->|red count| PG
  Kick[Game.Kickoff] --> SP[SweatPacing]
  PG --> SR[SlipReview]
  Lint --> SR
  SP --> SR
  LR --> SR
```

```go
// Explanation is one scoring row. Receipts render these as-is.
type Explanation struct {
    Code   string // stable: "chalk_tax", "hold_drag", "key_good_side", "price_best", "bloat", ...
    Label  string // "Heavy chalk tax"
    Impact int    // signed points; 0 for an informational row
    Detail string // "Adds 1.25× and still sinks the ticket about 1 time in 4."
    Anchor string // optional in-page target, e.g. "construction-review"
}

func GradeLeg(leg Leg, game Game, hasGame bool) LegReport
func ReviewSlip(legs []Leg, games map[string]Game) SlipReview
func Lint(legs []Leg, games map[string]Game) []LintFinding
```

```mermaid
classDiagram
  class LegReport {
    LegID int64
    Hit HitChance
    Value ValueGrade
  }
  class HitChance {
    Prob float64
    NoVig bool
    Percent string
    Band int
    Summary string
    PayoutMult float64
    PayoutShare float64
  }
  class ValueGrade {
    Letter string
    Score int
    Verdict string
    Rows []Explanation
    Facts() []Explanation
  }
  class SlipReview {
    Legs []LegReport
    Parlay ParlayGrade
    Pacing SweatPacing
    Lints []LintFinding
  }
  class ParlayGrade {
    Letter string
    Score int
    Verdict string
    Rows []Explanation
    Ungraded int
  }
  class LintFinding {
    Code string
    Severity LintSeverity
    Title string
    Detail string
    LegIDs []int64
    SameGame bool
  }
  class SweatPacing {
    Slots []PacingSlot
    Line string
    Note string
  }
  SlipReview --> LegReport
  SlipReview --> ParlayGrade
  SlipReview --> LintFinding
  SlipReview --> SweatPacing
  LegReport --> HitChance
  LegReport --> ValueGrade
```

**Single source of copy.** Every number and sentence a pill, receipt, or banner shows comes from these structs. Web view
models only map fields to template slots and CSS classes; they never compose grading copy. A test in `internal/web`
fails if a receipt template contains literal grading sentences instead of struct fields.

### Market quote

`BuildSharpLineBenchmarks` gains a sibling output, `MarketQuote`, keyed like `SharpLineKey`, built from the same grouped
rows:

- `MedianImplied`: the median raw implied probability of that side at that line across traditional books (DFS and
  exchanges excluded, as today).
- `HoldPct`: the median two-way overround across books that quote both sides at that line.
- `BookCount`: how many books priced that side.

`Game.Quotes` carries it like `Game.SharpByLine`. `FairRef` resolution stays as-is for the no-vig probability (sharp,
consensus, two-way, one-way estimate), minus the model and line-shift paths that only the old engine used.

### Hit chance

- `Prob` is `FairRef.Prob` when a reference exists (`NoVig = true`), else `parlay.ImpliedProb(leg.Odds)`.
- `Percent` rounds to a whole percent; below 1% reads `<1%`, above 99% reads `>99%`.
- `Band` picks one of four tints: `1` at 65% or more, `2` from 45% to 65%, `3` from 25% to 45%, `4` below 25%. Bands
  only pick a tint and a summary line; the UI never shows a band name.
- `Summary` is one line per band, such as "Usually hits. Pays like it." or "A real swing. This is where the fun is." No
  line judges the pick.
- `PayoutMult` is the leg's decimal odds. On a slip, `PayoutShare` is `ln(dec_leg) / ln(ticket_dec)`, the leg's share of
  the ticket's multiplier, shown as "Carries 31% of the ticket's payout." Off a slip it is zero and hidden.

Tints use four new tokens (`--chance-1` through `--chance-4`) in one neutral hue that steps from filled to outlined.
They never reuse grade, danger, warn, or positive colors, so a long shot never looks like a bad pick. Every step meets
text contrast in light and dark themes.

### Value grade

A leg with a price and a known market gets a Value grade. Score = `90 + Σ Impact`; letters use the existing bands with
no `+`/`-`: `A` 85–100, `B` 73–84, `C` 60–72, `D` 48–59, `F` below 48. The worst case of every factor together lands at
16, so no clamp row is needed. A test asserts `Score == 90 + Σ Rows.Impact` for every fixture.

| Code | Factor | Rule | Impact |
| ---- | ------ | ---- | ------ |
| `chalk_tax` | Heavy chalk tax | American price heavier than −250 | −251…−300: −8, −301…−400: −15, −401…−600: −25, past −600: −40 |
| `hold_drag` | Hold drag | Measured `HoldPct`, else the market baseline (marked "est.") | −2 per point of hold above 5%, capped at −25 |
| `key_good_side` | Key number | Spread at −2.5, −6.5, +3.5, or +7.5 | +3 |
| `key_bad_hook` | Key number | Spread at −3.5, −7.5, +2.5, or +6.5 | −4 |
| `price_best` / `price_good` | Price vs. market | Leg implied below `MedianImplied` by ≥ 2 / ≥ 1 points, with `BookCount ≥ 3` | +4 / +2 |
| `price_short` / `price_poor` | Price vs. market | Leg implied above `MedianImplied` by ≥ 1 / ≥ 2 points, with `BookCount ≥ 3` | −2 / −5 |
| `price_thin` | Price vs. market | Fewer than 3 books priced it | 0 (info row) |

Hold baselines when only one side is quoted: `SPREAD`, `TOTAL`, `ML` 4.5%; `TEAM_TOTAL` 7%; yardage, receptions, and
rush attempts 8%; `PASS_TDS` and `KICKER_PTS` 9%; `ANYTIME_TD` 12%. Win probability appears nowhere in the score: a fair
`+250` with ordinary hold grades A, and a `−500` grades C.

`Verdict` comes from a Go table keyed by letter and the row with the largest absolute impact, for example "Expensive
insurance. Pays almost nothing and can still sink you." for a `chalk_tax`-driven C, or "Right side of 3. Love the
number." for an A with `key_good_side`. `Facts()` returns up to three non-zero rows by absolute impact, or the info row
when none moved the score. `OTHER` markets and legs with no price get no Value grade and render no letter pill.

### Parlay grade

```mermaid
flowchart LR
  Avg["leg_average<br/>mean Value score of graded legs"] --> Sum((Σ))
  Bloat["bloat<br/>n ≥ 4 and per-leg multiplier < 1.55:<br/>−3 per leg past 3, cap −15"] --> Sum
  Vig["vig_stack<br/>ticket hold > 25%:<br/>−1 per 2 points over, cap −10"] --> Sum
  Red["conflicts<br/>−8 per Red finding, cap −20<br/>Anchor: construction-review"] --> Sum
  Sum --> Floor["floor row only if the sum is below 0"] --> Letter[Letter bands]
```

- `leg_average` is the first row and carries the mean as its impact, so `Score == Σ Rows.Impact` holds.
- Bloat uses the combined decimal of the legs' own prices, `m = ticket_dec^(1/n)`. The detail names the payout in
  standard legs: "7 legs for 3.8×. That pays like 2 standard legs."
- Ticket hold is `1 − Π(fair_i × dec_i)`, using each leg's no-vig chance or its baseline-hold estimate. The detail also
  counts legs with 8% hold or more.
- Same-game pricing is not modeled. The linter's same-game note tells people books cut those payouts.
- `Ungraded` counts legs without a Value grade; the receipt says "1 leg has no price yet" and the rest still grade. A
  slip with no graded legs has no Parlay grade.

### Sweat pacing

Each leg with a game gets a slot from its kickoff in `America/New_York`: Thursday `TNF`, Friday or Saturday `Sat`,
Sunday before noon `Intl`, Sunday noon to 3:59 PM `Early`, 4:00 to 6:59 PM `Late`, 7:00 PM or later `SNF`, Monday `MNF`,
any other day its short weekday name. `Line` joins non-empty slots in kickoff order ("3 Early · 2 Late · 1 SNF"). `Note`
picks the first match:

1. One or two legs sit outside Sunday while three or more are on Sunday: "1 leg waits for Monday night. Long sweat."
2. Three or more legs all in `Early`: "All eggs in the 1 PM basket. Done by 4:30."
3. Otherwise empty.

Pacing never moves a grade. `analyzer.Game` gains `Kickoff time.Time`, set by `GameFromDB`.

### Construction linter

`Lint` runs every rule over the slip, de-duplicates by code and leg set, and sorts Red, Yellow, then Green, then by
first leg in slip order. Each finding names its legs (with owners when two people own them, reusing today's owner-naming
helper).

| Severity | Code | Fires when | Reuses |
| -------- | ---- | ---------- | ------ |
| Red | `fav_spread_under` | Favorite spread at −6.5 or shorter plus the game total `UNDER` | new |
| Red | `pass_vs_rush` | A `PASS_YDS` `OVER` plus a different same-team player's `RUSH_YDS` or `RUSH_ATT` `OVER` | new |
| Red | `dog_spread_fav_ml` | An underdog spread plus the opponent's `ML` | new |
| Red | `trailing_rb` | Underdog at +4.5 or longer (or dog `ML`) plus a same-team rushing `OVER` | `trailing_rb` predicate |
| Red | `total_contradiction` | Total `UNDER` plus two or more same-game legs that need points | `total_contradiction` predicate |
| Red | `blowout_passing` | Spread at −7 or shorter plus a same-team passing or receiving yards `OVER` | `blowout_passing` predicate |
| Red | `book_refuses` | Combos DraftKings and FanDuel reject | `book_combo_ineligible` |
| Yellow | `one_game_pile` | Three or more legs in one game | new |
| Yellow | `td_cluster` | Two or more `ANYTIME_TD` `YES` legs on one team | new |
| Yellow | `book_may_refuse` | Combos the books often block | `book_combo_restricted` |
| Green | `pass_catch_stack` | `PASS_YDS` or `PASS_TDS` `OVER` plus a same-team `REC_YDS` or `RECEPTIONS` `OVER` | new |
| Green | `fav_rb_td` | Favorite spread or `ML` plus a same-team runner's `ANYTIME_TD` | new |
| Green | `shootout_stack` | Today's `stack_shootout` | predicate |
| Green | `clock_drain_stack` | Today's `stack_clock_drain` | predicate |

A runner is a player with a rushing prop on the slip or `Leg.Position == "RB"`. The slip and board loaders' roster
reads fill `Leg.Position` from `roster_players` when the analyzer legs are built; an empty position fails soft and the
rule stays quiet. Every Green finding
with `SameGame = true` appends: "Books know these move together, so same-game payouts come in lower than the straight
math." `CheckComboConflict` keeps its signature for the pick board's inline note.

### Surfaces

```mermaid
sequenceDiagram
  participant B as Browser
  participant W as web handler
  participant L as LoadSlipSignals
  participant A as analyzer.ReviewSlip
  B->>W: GET /slips/{id} (or tray, SSE refresh)
  W->>L: legs, games, odds rows (SQLite only)
  L-->>W: Legs with Position, Games with Quotes + Kickoff
  W->>A: ReviewSlip(legs, games)
  A-->>W: SlipReview
  W-->>B: leg pills + receipts, Parlay card, pacing line, lint banners
```

- **Leg row** (slip panel, pick tray, board row, explorer, research, highlights): two pills side by side, the tinted Hit
  chance percent and the Value letter. Each is a `<details>` toggle that opens its receipt in place, so it works without
  JavaScript and at 375 px. No other chip remains on a leg.
- **Slip summary**: the Parlay grade pill with its receipt (rows with signed points; the `conflicts` row links to
  `#construction-review`), the pacing line and note under it, then the **Construction review** section with Red, Yellow,
  and Green banners. Each banner shows title, detail, and leg chips that scroll to the legs.
- **Tray**: same review computed against the whole shared slip; banners filter to findings naming one of your legs, as
  today.
- **Board**: `Row.Grade` becomes `Row.Report LegReport`. Sort and group by grade use the Value letter.
- **Highlights**: "Cleanest builds" keeps A Value grades ranked by score then payout. "Best fits for this slip" drops
  any candidate that adds a Red finding, puts candidates that add a Green finding first, then ranks by Value score.
  Combos keep only sets with no Red finding.
- **Research**: the bet page shows the two pills and receipts, and a **Line context** list of plain facts the deleted
  warnings used: forecast wind and rain, the player's injury status, last-5 median vs. the line, and the opponent's
  matchup rank. These are facts, not scores, and read from the loaders research already uses.
- **Docs hub**: `/docs/grading` renders from `analyzer.Catalog()`, which lists every explanation code and lint code with
  its label, rule, and points, so the guide is built from the same table the engine scores with. Anchors are
  `#hit-chance`, `#value-grade`, `#parlay-grade`, `#sweat-pacing`, and `#lint-<code>`. `/docs/evals` and
  `/analyzer/results` redirect to `/docs/grading`.

### Record Book replay

```mermaid
flowchart LR
  Settled[settled slips for group + season] --> Replay[replay: pre-kickoff games + odds from archive]
  Replay --> Bench[BuildSharpLineBenchmarks + MarketQuote]
  Bench --> Review[analyzer.ReviewSlip]
  Review --> Cache[replay.Cache: slip letter + leg letters]
  Cache --> PVO[ClassifyProcessResult on Parlay grade]
  PVO --> Pages[/record, /record/members, /slips/id/]
```

`internal/eval` shrinks to the replay loader and cache and is renamed `internal/replay`. It keeps the archive reads,
game rebuild, odds snapshot, and `Cache` with `GetOrCompute`, `InvalidateGroup`, and `InvalidateAll`, and drops
nflverse, usage, stats, nfelo, and the market-wide loaders. It returns `RecordGrades{Slips, Legs map[int64]string}`.
`ClassifyProcessResult` moves from diagnostics into a small file and keeps its 2×2 mapping on the Parlay letter.
Metrics, gates, exports, line-move reports, `cmd/eval`, `scripts/eval-prod.sh`, the `eval-prod` and `train-v2` mise
tasks, and the CI benchmark step are deleted.

### What gets deleted

```mermaid
flowchart LR
  subgraph gone [deleted]
    E2[EngineV2, EngineV1, GradingEngine, rubric]
    Fit[fit, roles, reach, on pace, diagnostics, pills, nudge]
    Ov[overlays + ContextSignal]
    Ctx[11 context warnings, including hook and chalk]
    M[modelv2 + ml/ + gates.json]
    N[ingest/nfelo, refresh nfelo source, db nfelo, nfelo chip]
    EV[eval metrics, gates, export, market mode, cmd/eval, Grading Results]
  end
  subgraph kept [kept]
    S[sharp benchmarks + FairRef + MarketQuote]
    C[combo rules + 5 correlation predicates]
    R[research loaders: nflverse, ESPN logs, injuries, weather]
  end
```

`hook` and `chalk` become Value grade rows, so the warnings go. A migration drops `nfelo_games` and deletes the
`nfelo:projections` row from `sync_state`. nflverse ingestion stays because research and the pick board's matchup badge
read it.

### Rejected options

- **Build the new engine in a new package.** Cleaner import graph, but every caller already imports `analyzer`, and
  board and research share its loaders. Rebuilding in place keeps imports stable and lets the old files go file by file.
- **Keep an engine interface for future versions.** Nothing needs two engines once evals go; the interface only kept
  `EngineV1` alive.
- **Freeze grades at lock time in SQLite.** Saves the replay, but needs a schema change and a backfill that needs the
  replay anyway. The replay already exists and is cached per group.
- **Model same-game payouts.** That needs the copula the proposal removes. Bloat and vig stack read the legs' own
  prices, and the Green note covers the haircut in words.

## Verification

- `go generate ./...`, `golangci-lint run ./...`, and `go test -short ./...` pass after every phase.
- **Value grade table tests.** A fair `+250` two-way prop at 4.5% hold scores 90 (A). `−110` spread at −3 with median
  price scores 90. `−500` ML grades C. `−800` grades D. `−3.5` and `+2.5` lose 4; `−2.5` and `+7.5` gain 3. A prop at
  15% hold loses 20. An anytime TD with no two-way quote uses the 12% baseline and its row says "est.". Fewer than 3
  books gives the `price_thin` info row and no price impact.
- **No win probability in grades.** A property test grades the same leg at the same hold and price gap across prices
  from `+400` to `−240` and asserts the Value score never changes; only `chalk_tax` moves it past `−250`.
- **Sum invariants.** For every fixture, `Value.Score == 90 + Σ Rows.Impact` and `Parlay.Score == Σ Rows.Impact`.
- **Parlay cases.** Seven legs paying `+280` take a 12-point bloat charge. Four `−110` legs across games take none. A Red
  finding moves the score by −8 and the row anchors to `construction-review`. A slip with one unpriced leg grades the
  rest and reports `Ungraded = 1`.
- **Linter cases.** Each rule in the table fires on its minimal fixture and stays quiet when legs are in different games
  or on different teams. `BUF −7.5` + `Under 37.5` is Red. QB pass over + WR receiving over is Green with the same-game
  note. Three legs in one game is Yellow. Owners appear when two people own the legs.
- **Pacing cases.** Kickoffs at Thursday 8:15 PM, Sunday 9:30 AM, 1 PM, 4:25 PM, 8:20 PM, and Monday 8:15 PM ET map to
  `TNF`, `Intl`, `Early`, `Late`, `SNF`, and `MNF`, including across the November DST change.
- **Copy guard.** The existing tone guard test runs over every verdict, summary, explanation, and lint string: no "+EV",
  "edge", "bankroll", "bet fewer", or win-probability wording.
- **Surfaces.** Handler tests render the slip panel, tray, board row, research page, and record pages and assert the two
  pills, receipt rows, Parlay card, pacing line, and lint banners from fixture data, and that no removed class or copy
  (`grade-descriptor`, role chip, Reach, On pace, Model lean, signal pill) remains.
- **Phone check.** Run `mise sandbox`, open a slip, the pick tray, the board, and a research page at 375 px in light and
  dark themes. Tap each pill and the Parlay grade; confirm the receipts open in place, banners scroll to legs, nothing
  scrolls sideways, and the four chance tints are distinct.
- **Record Book.** With the sandbox's settled slips, `/record` and `/record/members/{id}` show Parlay letters and
  Process vs. Outcome stamps; invalidating a group recomputes them.
- **Highlights budget.** `TestSelectHighlightsFitLatencyBudget` still passes.
- **Dead code.** After the deletion phases, `rg "modelv2|nfelo|EngineV2|LegFit|OnPace|Reach|SignalPill" internal web`
  returns nothing outside migrations and ADRs.

## Risks

- **UI regressions on phone.** Receipts nested in leg rows could overflow or collide with existing tap targets. Handler
  tests catch missing fields, not layout; the 375 px sandbox pass in each surface phase is the check.
- **SSE partial drift.** The slip and tray re-render through partials on `slip-updated` and `tray-updated`. If one
  partial still expects old fields, the template fails at render. Template parse tests and handler tests over each
  partial catch it.
- **Record Book letters shift.** Every settled slip re-grades under new rules, so past stamps change. This is intended;
  the closeout and release note should say so. A replay failure logs a warning and shows no letter, as today.
- **Bad median quotes.** A stale or one-off book price can skew `MedianImplied`. The 3-book minimum and median (not
  mean) limit it; the info row makes thin pricing visible.
- **Position gaps.** Unmatched players leave `Position` empty, so `fav_rb_td` and parts of `pass_vs_rush` stay quiet.
  Quiet is the safe failure for an advisory linter.
- **Deletion breaks a hidden reader.** Sandbox fixtures, the docs glossary page, or a template may still name nfelo or
  model fields. The compiler catches Go readers; template parse tests and the dead-code search catch the rest.
- **CI and tooling.** Removing the eval CI step, mise tasks, and `scripts/eval-prod.sh` in the same phase as the package
  keeps CI green; `actionlint` checks the workflow edit.

## TODO

### Phase 1: Build the new engine beside the old one

Complexity: high (new scoring rules, sum invariants, and lint predicates must match the tables exactly while reusing old
predicates without changing old behavior)

Risk: low (pure functions with no callers yet; table tests cover every rule)

- [x] Add `MarketQuote` to the benchmark builder and `Game.Quotes` and `Game.Kickoff`, then add `Explanation`,
      `HitChance`, `ValueGrade`, `LegReport`, and `GradeLeg` with the hold baselines, chalk tax, key-number, and
      price-vs-market rows, verdict table, and `Facts()`, with table and property tests (including the
      no-win-probability property and the sum invariant). Add glossary terms Hit chance and Value grade.
- [x] Add `Lint` with every Red, Yellow, and Green rule in the design table, extracting the five reused correlation
      predicates and the combo checks so old warnings and new findings share them, plus `Leg.Position` filled by the
      slip and board loaders. Add glossary term Construction linter.
- [x] Add `ParlayGrade`, `SweatPacing`, `ReviewSlip`, and `Catalog()`, with parlay, pacing (including DST), and tone
      guard tests over every new string. Add glossary terms Parlay grade and Sweat pacing.

### Phase 2: Switch the slip panel and pick tray

Complexity: medium (rewires slip and tray handlers and SSE partials onto `SlipReview` while leaving board and research
on the old engine)

Risk: high (phone UI on the busiest screens, partly covered by handler tests only)

- [x] Render the slip panel from `ReviewSlip`: two pills with `<details>` receipts on each leg, the Parlay grade card
      with its rows and `#construction-review` link, the pacing line and note, and the Construction review banners with
      leg chips; add the `--chance-1`…`--chance-4` tokens for both themes; remove the old slip grade, role chip, Reach
      chip, On pace chip, signal pills, and warning cards from the slip templates; handler tests assert the new markup
      and the absence of old classes.
- [x] Render the pick tray from the same review against the whole shared slip, keeping the own-leg banner filter, with
      handler tests for `tray-updated` and `slip-updated` refreshes.
- [x] Docs: rewrite `docs/concepts/analyzer.md` and `docs/concepts/slips.md` for the slip and tray surfaces, and update
      the `AGENTS.md` product-rule example to a linter heads-up instead of wind.

### Phase 3: Switch the board, explorer, research, and highlights

Complexity: medium (several consumers of `LegGrade` move to `LegReport`, and highlights ranking changes shape)

Risk: medium (board sort and group plus highlights have unit tests; research layout needs the phone check)

- [x] Replace `Row.Grade` with `Row.Report`, move board sort and group to the Value letter, and render the two pills on
      board rows and the explorer, with board and explorer tests.
- [x] Render the research bet page with both pills and receipts plus the Line context list (wind and rain, injury
      status, last-5 median vs. line, matchup rank), removing the build-grade, pillar, and factor blocks, with handler
      tests.
- [x] Rank highlights by Value grade and the linter (drop Red, lift Green), keeping the latency budget test green, and
      update `docs/concepts/analyzer.md` highlights section and the board and research concept docs.

### Phase 4: Replace evals with a Record Book replay

Complexity: medium (trims a large package to its replay seam and repoints three record views without losing cache
invalidation)

Risk: medium (Record Book letters change for every settled slip; replay and record handler tests cover the path)

- [x] Rename `internal/eval` to `internal/replay`, keep the archive replay and `Cache`, return `RecordGrades` built with
      `ReviewSlip`, and repoint `/record`, `/record/members/{id}`, and `/slips/{id}` Process vs. Outcome to the Parlay
      letter, with replay and record tests. Redefine Process vs. Outcome in `GLOSSARY.md` to read the Parlay grade.
- [x] Delete metrics, gates, exports, market mode, line-move reports, `cmd/eval`, the Grading Results view and template,
      `scripts/eval-prod.sh`, the `eval-prod` mise task, and the CI benchmark step; redirect `/docs/evals` and
      `/analyzer/results` to `/docs/grading`, with route tests.
- [x] Docs: update `docs/concepts/record-book.md` and `docs/concepts/docs-hub.md`, delete eval sections from the guides
      and runbooks, and update the `evals` area summary in `good-vibes.toml`.

### Phase 5: Delete the old engine and the model

Complexity: high (removing a large web of types without leaving dead readers, and rebuilding the grading guide from the
new catalog)

Risk: medium (the compiler catches Go readers; template parse tests and the dead-code search catch the rest)

- [x] Delete `EngineV2`, `EngineV1`, `GradingEngine`, rubric, fit, roles, reach, on pace, diagnostics, overlays,
      `ContextSignal`, model lean, and every context warning (including `hook` and `chalk`), plus `internal/modelv2`,
      `ml/`, and the `train-v2` mise task; strip grading-only fields from `Game` and `PlayerStats` while keeping the
      research loaders.
- [x] Rebuild `/docs/grading` from `analyzer.Catalog()` with the new anchors, and repoint every help bubble, with docs
      handler tests.
- [x] Docs: rewrite `docs/reference/analyzer-rules.md` and trim `docs/reference/odds-math.md` to the math still used; in
      `GLOSSARY.md` remove Build grade, Grade breakdown, Price efficiency, Reach, On pace, Leg fit, Leg role, Model
      lean, and Real-line gate, and redefine Fair reference without the one-way letter cap; in `ARCHITECTURE.md` add a
      "Grading and review" cross-cutting section showing odds math, the three outputs, and the linter, with no model
      module.

### Phase 6: Remove nfelo

Complexity: low (one free source with clear seams in ingest, refresh, db, sandbox, and one slip chip)

Risk: low (compiler and refresh tests catch dangling readers; the migration only drops an unread table)

- [x] Delete `internal/ingest/nfelo`, the refresh source, `db/nfelo.go`, sandbox nfelo fixtures, and the slip nfelo chip
      and its glossary page entry; add a migration that drops `nfelo_games` and removes the `nfelo:projections`
      `sync_state` row, with migration and refresh tests.
- [x] Docs: remove nfelo from `docs/reference/data-sources.md`, `docs/concepts/data-refresh.md`,
      `docs/reference/schema.md`, and the sandbox replay reference, then run `good-vibes docs lint` and
      `good-vibes docs index`.

## Reviews

- [x] Final review: claude@claude-opus-5-5
