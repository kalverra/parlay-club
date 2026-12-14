# Design: More accurate live hit chances

## Key decisions

- **Approach:** Keep the deterministic Normal/Poisson progress engine in `internal/progress` and add four bounded
  refinements: (1) pass each leg's de-vigged **Fair reference** probability (`HitChance.Prob`) from `internal/analyzer`
  into `progress.EvaluateLegWithOptions` so "Before" and live anchors match the analyzer and drop stacked sportsbook
  hold; (2) ingest `homeTimeouts` and `awayTimeouts` from ESPN's existing free scoreboard situation payload into SQLite
  to drive earlier Q4 victory-formation bleed when the trailing defense has 0–1 timeouts left; (3) add a Q4 blowout
  starter-pull dampener for player props when margin ≥ 21; and (4) blend a bounded 0%–20% observed-pace weight into
  totals and yardage projections after Q1. Ruled out live sportsbook odds polling and ML/correlation copula models to
  protect the free-tier credit budget and keep evaluation deterministic.
- **Touches:** `internal/ingest/espn`, `internal/db/migrations/0036_game_timeouts.sql`, `internal/db/games.go`,
  `internal/refresh`, `internal/progress`, `internal/web/slips.go`, and `docs/reference/schema.md` +
  `docs/reference/odds-math.md`. Pre-game **Price tag**, **Parlay grade**, **Construction linter**, and leg settlement
  rules do not change.
- **Done when:** A live slip's "Before" hit chance matches its pre-game de-vigged **Fair reference** product, a
  one-score Q4 leader with 1:45 left and the defense out of timeouts bleeds toward ~98%+, a Q4 24-point blowout sharply
  dampens remaining starter prop expectations, and a stalled 3–0 halftime game projects a lower second-half total than a
  28–24 shootout—all with zero extra paid API calls.

## Context

`internal/progress/progress.go` currently anchors every leg with `parlay.ImpliedProb(leg.Odds)` inside `EvaluateLeg`.
Only two production call sites invoke `EvaluateLeg`: `internal/web/slips.go` (when rendering live slips, which already
runs `analyzer.ReviewSlip`) and `internal/refresh/live_snapshots.go` (when recording `live_prob_snapshots` during free
ESPN ticks).

`internal/ingest/espn/scoreboard.go` already decodes `competition.situation` (`situationResponse`), and real ESPN live
payloads (`internal/ingest/espn/testdata/scoreboard_live.json`) already include `"homeTimeouts"` and `"awayTimeouts"`
integers alongside `downDistanceText` and `possession`. Currently those fields are ignored and `db.Game` stores only
`situation TEXT`.

In `internal/progress/situation.go`, `effectiveRemainingFraction` applies Q4 one-score clock bleed only at
`clockSec <= 75` because timeouts are unknown. In `internal/progress/props.go` and `progress.go`,
`evaluateNormalOverUnder` projects remaining production strictly from `muFull * remFrac * scriptMult` without adjusting
for Q4 starter pulls or observed scoring/yardage pace.

## Approach

### End-to-end data flow

```mermaid
flowchart LR
  ESPN["ESPN scoreboard JSON<br/>situation.homeTimeouts / awayTimeouts (NEW)"] --> Sync["refresh.SyncLive"]
  Sync --> DB[("games<br/>home_timeouts, away_timeouts (NEW)")]
  DB --> Eval["progress.EvaluateLegWithOptions (NEW)"]
  Fair["analyzer Fair reference<br/>HitChance.Prob"] --> Eval
  Box["espn.BoxScore"] --> Eval
  Eval --> Bleed["Timeout-aware Q4 bleed"]
  Eval --> Damp["Q4 blowout dampener + pace blend"]
  Bleed --> Prob["Calibrated LegProgress & SlipProgress"]
  Damp --> Prob
```

### 1. Timeout ingest and persistence

- **Schema (`internal/db/migrations/0036_game_timeouts.sql`):** Add nullable `home_timeouts INTEGER` and
  `away_timeouts INTEGER` columns to `games`.
- **ESPN parser (`internal/ingest/espn/scoreboard.go`):** Extend `situationResponse` with `HomeTimeouts *int` and
  `AwayTimeouts *int` (`json:"homeTimeouts"`, `json:"awayTimeouts"`), clamp valid values to `0..3`, and attach them to
  the parsed scoreboard game when status is live (leave `nil` for scheduled/final games).
- **Store & refresh (`internal/db/games.go`, `internal/refresh`):** Read/write `HomeTimeouts` and `AwayTimeouts` in
  `UpsertGames` and `scanGame`, updating when either value changes.
- **Timeout-aware Q4 bleed (`internal/progress/situation.go`):** In `effectiveRemainingFraction`, when the leading team
  has possession in Q4 with a 1-score lead (1–8 points), look up the trailing defense's remaining timeouts (`defTO`):
  - `defTO == 0`: ramp bleed from `clockSec <= 120` to full bleed at `clockSec <= 95`.
  - `defTO == 1`: ramp bleed from `clockSec <= 95` to full bleed at `clockSec <= 65`.
  - `defTO >= 2` or `defTO == nil`: keep the existing `75s → 40s` window so missing timeout data fails closed.

### 2. De-vigged Fair reference anchoring

- **Progress API (`internal/progress/progress.go`):** Add `type EvalOptions struct { FairProb float64 }` and
  `EvaluateLegWithOptions(leg db.Leg, game *db.Game, box *espn.BoxScore, opts EvalOptions) LegProgress`. Keep
  `EvaluateLeg(leg, game, box)` delegating with zero `EvalOptions` so existing callers and unit tests keep working
  unchanged.
- When `opts.FairProb > 0 && opts.FairProb < 1`, use `opts.FairProb` as `preProb` (and `anchorProb(preProb)`). When
  zero, fall back to `parlay.ImpliedProb(leg.Odds)`.
- **Call sites:**
  - `internal/web/slips.go`: Pass each leg's `report.Hit.Prob` from the slip's already-computed `analyzer.SlipReview`
    into `EvaluateLegWithOptions`.
  - `internal/refresh/live_snapshots.go`: Build a lightweight map of leg **Fair reference** probabilities using the
    cached odds for the slip's games (one SQLite query per active tick, zero external API calls) so recorded snapshots
    match the rendered page identically.

### 3. Q4 blowout starter-pull dampening and observed-pace blending

```mermaid
flowchart TD
  Live["Live prop or total evaluation"] --> CheckQ4{"Q4 & |margin| >= 21?"}
  CheckQ4 -->|Yes| Pull["Apply blowout starter-pull dampener<br/>(leading team pass/rec/rush/TD)"]
  CheckQ4 -->|No| Script["Existing Q2-Q4 scriptMultiplier"]
  Pull --> Pace{"Elapsed >= 25%<br/>(after Q1)?"}
  Script --> Pace
  Pace -->|Yes| Blend["Blend 0-20% clamped observed pace<br/>with pre-game muFull"]
  Pace -->|No| Prior["100% pre-game muFull"]
  Blend --> CDF["Normal / Poisson live hit chance"]
  Prior --> CDF
```

- **Blowout dampener (`internal/progress/situation.go`):** When `period == 4` and the player's team leads by `>= 21`
  points, multiply `scriptMult` by a starter-pull factor (`0.40` for leads of 21–27, `0.25` for leads of 28+) for
  passing, receiving, and scoring props, and `0.60` for rushing props (backups still run, starters often sit). Trailing
  teams down `>= 24` in Q4 also dampen mildly (`0.65`) once starters begin pulling. Overtime stays neutral (`1.0`).
- **Observed-pace blend (`internal/progress/progress.go`):** For totals, team totals, and yardage/reception/attempt
  props evaluated by `evaluateNormalOverUnder`, compute `elapsed = 1.0 - baseRemFrac`. Once `elapsed >= 0.25`, compute
  `obsFull = clamp(cur/elapsed, 0.4*muFull, 1.8*muFull)` and `w = 0.20 * clamp((elapsed-0.25)/0.50, 0, 1)`, then use
  `muEff = (1-w)*muFull + w*obsFull` for `muRem`. At kickoff (`elapsed == 0`), `w == 0`, preserving kickoff anchoring
  exactly.

## Verification

- Standard suite:
  `go test ./internal/ingest/espn/... ./internal/db/... ./internal/progress/... ./internal/refresh/... ./internal/web/...`
  and `golangci-lint run`.
- **Timeout parsing & persistence:** Parse `internal/ingest/espn/testdata/scoreboard_live.json` and verify
  `HomeTimeouts` and `AwayTimeouts` round-trip through SQLite `UpsertGames` and `GetGame`, remaining `nil` for
  scheduled/final games.
- **Timeout-aware bleed:** Table tests in `internal/progress/situation_test.go` verify a 1-score leader with possession
  at `1:45` remaining bleeds sharply with `0` defensive timeouts, moderately with `1`, and falls back to baseline with
  `2` or `nil`.
- **Fair reference consistency:** Handler and snapshot tests verify `EvaluateLegWithOptions` anchors `PreGameProb` to
  the de-vigged **Fair reference** (`HitChance.Prob`), matching the pre-game slip review and `live_prob_snapshots`.
- **Blowout & pace sanity:** Unit tests verify Q4 24-point leads dampen starter passing/receiving/TD live chances below
  a 10-point lead, a 3–0 halftime game projects a lower total-Over hit chance than a 24–21 halftime game at the same
  remaining line gap, and kickoff anchoring (`elapsed == 0`) stays unchanged.

## Risks

- **Pre-game vs. recorded snapshot drift:** If `internal/web/slips.go` passes `FairProb` while `live_snapshots.go` does
  not, the hero chart's starting point and the "Now" card will disagree. Mitigate by sharing one helper to resolve leg
  fair probabilities from cached odds and testing both paths against the same fixture.
- **Over-dampening comebacks or garbage-time stats:** Too aggressive a blowout multiplier or pace weight could make late
  touchdowns feel implausible. Mitigate by capping pace weight at `20%`, clamping `obsFull` to `[0.4×, 1.8×]` of prior,
  and limiting starter-pull dampening to Q4 leads of `21+`.
- **ESPN timeout field omissions:** ESPN occasionally omits timeout fields on non-standard plays. Mitigate with nullable
  pointers (`*int`) that fail closed to the existing 75-second bleed rule.

## TODO

### Phase 1: Ingest ESPN remaining timeouts and add timeout-aware Q4 bleed

Complexity: medium (spans ESPN scoreboard parsing, SQLite migration 0036, game upsert/scan, refresh wiring, and Q4
clock-bleed thresholds in `internal/progress/situation.go`)

Risk: medium (adds nullable columns to `games` and alters late-Q4 live hit-chance math; covered by migration, ESPN
fixture, and deterministic progress unit tests)

- [x] Add `internal/db/migrations/0036_game_timeouts.sql` (`home_timeouts`, `away_timeouts` on `games`), parse both
      fields in `internal/ingest/espn/scoreboard.go`, persist them in `internal/db/games.go` and `internal/refresh`,
      update `effectiveRemainingFraction` in `internal/progress/situation.go` to bleed earlier when the trailing defense
      has 0–1 timeouts left, update `docs/reference/schema.md`, and add fixture and unit tests.

### Phase 2: Anchor live hit chances to de-vigged Fair references

Complexity: medium (adds `EvaluateLegWithOptions` in `internal/progress` and coordinates cached fair-reference
resolution across both `internal/web/slips.go` and `internal/refresh/live_snapshots.go` so UI and snapshots agree)

Risk: medium (shifts live and snapshot hit-chance baselines on active slips; verified by unit tests, snapshot capture
tests, and slip handler tests with clean fallback when quotes are missing)

- [x] Add `EvalOptions` and `EvaluateLegWithOptions` in `internal/progress/progress.go`, wire de-vigged `HitChance.Prob`
      from cached odds into both `internal/web/slips.go` and `internal/refresh/live_snapshots.go` via a shared helper,
      and add tests proving pre-game review, live cards, and recorded snapshots share the same baseline.

### Phase 3: Q4 blowout starter-pull dampening and observed-pace blending

Complexity: low (pure-Go bounded math adjustments localized to `internal/progress/situation.go`,
`internal/progress/progress.go`, and `internal/progress/props.go` with clear invariants)

Risk: low (bounded adjustments with zero schema or API impact, fully exercised by deterministic table tests in
`internal/progress`)

- [x] Add Q4 blowout starter-pull dampening (`|margin| >= 21`) in `internal/progress/situation.go` and bounded post-Q1
      observed-pace blending (`0%–20%` weight, clamped `0.4×–1.8×`) in `internal/progress/progress.go`, update
      `docs/reference/odds-math.md`, and add unit tests in `internal/progress/progress_test.go` and
      `internal/progress/props_test.go`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
