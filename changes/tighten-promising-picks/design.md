# Design: Tighten Promising Picks

## Key decisions

**Approach.** Apply Option C from the proposal:

1. In `internal/signals`, require a relative gap of at least `10%` (`|expected - actual| / expected >= 0.10`, in the
   favorable direction) for `OpportunitySignal.Favorable`.
2. In `internal/signals`, add a small shared helper `IsHotL5(l5 L5Signal) bool` (`l5.Total == 5 && l5.Hits >= 4`) and a
   shared `IsPromisingGate(cueCount int, ripOff bool, l5 L5Signal, l5OK bool) bool` predicate so the live board and
   offline eval evaluate the exact same rule.
3. In `internal/board/signal_filter.go`, keep `RowStatsCues` returning all favorable cues, and update `RowHasStatsEdge`
   to call `signals.IsPromisingGate`.
4. In `internal/eval/loader.go`, track the distinct book count per canonical line (`BookCount`) during
   `buildCanonicalLegs` and call `signals.IsPromisingGate` for `EvaluatedLeg.IsPromising`.
5. In `internal/eval/promising.go`, filter `PromisingSummary` tier and cue rows to consensus lines (`BookCount >= 2`) so
   single-book outliers no longer pollute eval numbers.
6. Update `GLOSSARY.md` (`Signal` term) and `internal/web/docs.go` (`Promising Picks` entry) to describe the tightened
   rule and note why hot streaks are excluded.

**Touches.** `internal/signals/signals.go` (+ tests); `internal/board/signal_filter.go` (+ tests);
`internal/eval/types.go`, `internal/eval/loader.go`, `internal/eval/promising.go` (+ tests); `internal/web/docs.go` (+
tests if asserted); `GLOSSARY.md`.

**Must not change.**

- `signals.L5` return values (`Series`, `Median`, `Hits`, `Total`, `Favorable`) — research cards and L5 charts keep
  showing the exact same trend.
- `+EV` or `Good Price` signal logic, thresholds, or counts.
- Whether a pick is allowed (every pick stays allowed; signals are hints only).
- Database schema or production API calls (zero new network or DB calls).
- Live board `SignalList` sorting/filtering structure or phone-row layout.

**Done when.**

- `signals.Opportunity` only sets `Favorable: true` when `|expected - actual| / expected >= 0.10` in the favorable
  direction.
- `signals.IsHotL5` returns `true` only for `Total == 5 && Hits >= 4`.
- Both `board.RowHasStatsEdge` and `eval`'s `IsPromising` delegate to `signals.IsPromisingGate` (no duplicated gate
  logic).
- `eval` tracks `BookCount` per canonical leg and `buildPromisingSummary` excludes single-book legs (`BookCount < 2`)
  from its tier and cue buckets.
- `GLOSSARY.md` and `internal/web/docs.go` describe the updated `Promising Picks` rule in plain English.
- Re-running `scripts/eval-report.sh 2027-01-01` on the local prod clone produces consensus-only `PromisingSummary`
  numbers matching the investigation (`~17.8` legs/game on core main lines, no single-book Bovada/Novig distortion).
- `go test -short ./...` and `golangci-lint run ./...` pass.

## Context

Today the `Promising Picks` rule is duplicated in two places:

- `internal/board/signal_filter.go` (`RowHasStatsEdge`, lines 83–91): checks
  `row.Report.Value.Tag == analyzer.PriceTagRipOff && row.DK != nil && row.FD != nil`, then
  `len(RowStatsCues(...)) >= 2`.
- `internal/eval/loader.go` (line 219): checks `len(cues) >= 2 && report.Value.Tag != analyzer.PriceTagRipOff` (note:
  does not even match the `DK != nil && FD != nil` nuance).

And in `internal/signals/signals.go`:

- `Opportunity` (lines 118–121) sets `favorable := expected > actual` (or `actual > expected` for `UNDER`), with no
  minimum gap threshold. Any tiny floating-point difference flips `Favorable` on.
- `L5` (lines 28–69) marks a player favorable whenever their L5 median clears the line or `n >= 3 && hits >= (n+1)/2`.
  Research cards reuse `L5` directly, so changing `L5.Favorable` would silently change unrelated UI displays — keeping
  the hot-streak veto in `IsHotL5` / `IsPromisingGate` is safer and cleaner.

In `internal/eval/loader.go`:

- `buildCanonicalLegs` groups pre-kickoff `db.Odds` rows by `(market, team, playerKey, side, line)`, then discards the
  number of distinct books that quoted that line. As a result, 60.5% of current-gate legs in the 2026 prod backup sit on
  single-book lines (mostly Novig alt ladders and Bovada low outlier lines like `PASS_YDS` 23.5–59.5).
- `buildPromisingSummary` in `internal/eval/promising.go` iterates over every settled `EvaluatedLeg`, mixing single-book
  outliers with consensus main lines.
- `vacated` has `n = 0, games = 0` in eval because `loader.go` never populates `converted.Injuries`. That is left as a
  documented limitation and non-goal here.

## Approach

### Before

```mermaid
flowchart TD
  OPP["signals.Opportunity<br/>any gap > 0"] --> CUES_B["board.RowStatsCues"]
  OPP --> CUES_E["eval.ScoreLegStatsCues"]
  L5["signals.L5"] --> CUES_B
  L5 --> CUES_E
  CUES_B --> GATE_B["board.RowHasStatsEdge<br/>len>=2 && !(RipOff && DK && FD)"]
  CUES_E --> GATE_E["eval loader<br/>len>=2 && !RipOff"]
  CANON["eval.buildCanonicalLegs<br/>(no book count)"] --> SUM["buildPromisingSummary<br/>(includes 1-book outliers)"]
```

### After

```mermaid
flowchart TD
  OPP["signals.Opportunity<br/>rel gap >= 0.10"] --> CUES_B["board.RowStatsCues"]
  OPP --> CUES_E["eval.ScoreLegStatsCues"]
  L5["signals.L5 (unchanged)"] --> CUES_B
  L5 --> CUES_E
  L5 --> HOT["NEW: signals.IsHotL5<br/>Total==5 && Hits>=4"]
  HOT --> GATE["NEW: signals.IsPromisingGate"]
  CUES_B --> GATE
  CUES_E --> GATE
  GATE --> BOARD["board.RowHasStatsEdge"]
  GATE --> EVAL["eval.EvaluatedLeg.IsPromising"]
  CANON["eval.buildCanonicalLegs<br/>+ BookCount"] --> SUM["buildPromisingSummary<br/>BookCount >= 2 only"]
```

### 1. Usage materiality (`internal/signals/signals.go`)

Add a package constant:

```go
// MinOpportunityRelGap is the minimum relative difference between expected
// and actual EWMA output required for Opportunity to mark a leg favorable.
const MinOpportunityRelGap = 0.10
```

In `Opportunity`, compute:

```go
relGap := (expected - actual) / expected
if isUnder {
    relGap = (actual - expected) / expected
}
favorable := relGap >= MinOpportunityRelGap
```

Because `expected <= 0` already returns `false` on line 114, division by zero is impossible.

### 2. Shared Promising gate (`internal/signals/signals.go`)

```go
// IsHotL5 reports whether a 5-game sample is on a hot streak (4/5 or 5/5 hits)
// that books typically shade into the line.
func IsHotL5(l5 L5Signal) bool {
    return l5.Total == L5MaxBars && l5.Hits >= 4
}

// IsPromisingGate reports whether a leg with cueCount favorable stats cues
// qualifies for Promising Picks.
func IsPromisingGate(cueCount int, ripOff bool, l5 L5Signal, l5OK bool) bool {
    if cueCount < 2 || ripOff {
        return false
    }
    if l5OK && IsHotL5(l5) {
        return false
    }
    return true
}
```

### 3. Board wiring (`internal/board/signal_filter.go`)

In `RowHasStatsEdge`:

```go
func RowHasStatsEdge(row Row, game analyzer.Game, stats analyzer.PlayerStats) bool {
    if row.Market == "" || row.Market == "OTHER" {
        return false
    }
    ripOff := row.Report.Value.Tag == analyzer.PriceTagRipOff && row.DK != nil && row.FD != nil
    cues := RowStatsCues(row, game, stats)
    l5, l5OK := signals.L5(row.Market, row.Side, row.Line, stats)
    return signals.IsPromisingGate(len(cues), ripOff, l5, l5OK)
}
```

Note: preserve the existing `row.DK != nil && row.FD != nil` guard for `ripOff` on the live board so a one-book tag does
not suppress a board row without a two-book comparison.

### 4. Eval consensus book count & gate (`internal/eval/types.go`, `loader.go`, `promising.go`)

- Add `BookCount int` to `EvaluatedLeg` (and track a `books map[string]struct{}` inside `canonicalGroup` during
  `buildCanonicalLegs`).
- Pass `l5, l5OK := signals.L5(...)` and `report.Value.Tag == analyzer.PriceTagRipOff` into `signals.IsPromisingGate`
  when building `EvaluatedLeg`.
- In `buildPromisingSummary`, skip legs where `leg.BookCount > 0 && leg.BookCount < MinConsensusBooks` (with
  `const MinConsensusBooks = 2`). Using `leg.BookCount > 0` keeps synthetic unit tests that don't populate `BookCount`
  backward-compatible, while real loaded slates always populate `BookCount >= 1` and filter out single-book lines.

Wait — double check `internal/eval/promising_test.go` to see if existing tests set `BookCount` (they won't). Guarding on
`leg.BookCount > 0 && leg.BookCount < MinConsensusBooks` avoids churning unrelated fixture builders, while an explicit
test verifies `BookCount: 1` is excluded and `BookCount: 2` is included.

### 5. Copy & Glossary (`GLOSSARY.md`, `internal/web/docs.go`)

- `GLOSSARY.md` (`## Signal`): update the `Promising Picks` clause to: `Promising Picks` (two or more favorable stats
  cues with a meaningful usage gap, not on a 4/5 or 5/5 hot streak, and not Rip Off).
- `internal/web/docs.go` (`Promising Picks` entry): update `Summary` to explain the 10% opportunity gap and hot-streak
  exclusion in plain English ("books already price recent hot streaks into the line").

## Verification

- **Unit tests (TDD, table-driven):**
  - `internal/signals/signals_test.go`: `Opportunity` boundary cases (`9.9%`, `10.0%`, `15%`, `UNDER` direction);
    `IsHotL5` (`3/5`, `4/5`, `5/5`, `4/4`, `3/3`); `IsPromisingGate` (cue counts 0/1/2/3, `ripOff`, `l5OK` true/false).
  - `internal/board/signal_filter_test.go`: hot-streak `4/5` and `5/5` veto `RowHasStatsEdge` while `3/5` passes; small
    `<10%` usage gap no longer counts as a cue.
  - `internal/eval/promising_test.go` & `loader_internal_test.go`: `BookCount` populated from distinct `db.Odds.Book`
    names; `buildPromisingSummary` excludes `BookCount == 1` and includes `BookCount >= 2`; `IsPromising` honors the
    hot-streak veto.
  - `internal/web/docs_test.go`: passes with updated `Promising Picks` summary.
- **Prod-clone smoke check:** run `sh scripts/eval-report.sh 2027-01-01` and confirm single-book outlier distortion is
  gone from `data/market-eval.json` `promising` tiers and `tiers["2"]` / `tiers["3+"]` reflect consensus lines only.
- **Standard suite:** `go test -short ./... && golangci-lint run ./...`.

## Risks

- **Small sample overfitting (60 games):** The 10% usage threshold and `4/5` hot-streak cutoff come from a single
  half-season. Re-check `data/market-eval.json` after the full 2026–2027 season finishes; revert or tune only once
  `CI90` narrows.
- **Board count drop surprises users:** `Promising Picks` chip counts will drop ~40% on a typical slate. That is the
  intended precision improvement; plain-English copy on the Docs Hub and Glossary explains the tighter bar.
- **`BookCount > 0` compat guard:** A synthetic test could leave `BookCount == 0` and still pass through the filter. In
  production `buildCanonicalLegs`, every group has at least one row so `BookCount >= 1` always holds.
- **Unmeasured `vacated` cue in eval:** Until eval hydrates archived injuries, `vacated` will remain `n = 0` in the
  offline eval report even though it runs live on the pick board.

## TODO

### Phase 1: Tighten shared signals predicates

Complexity: low (pure deterministic functions in `internal/signals` with no external dependencies or schema changes).

Risk: low (small blast radius, fully covered by table-driven unit tests; existing `L5` UI output stays untouched).

- [x] Add `MinOpportunityRelGap = 0.10`, `IsHotL5`, and `IsPromisingGate` in `internal/signals/signals.go` with
  table-driven tests covering OVER/UNDER usage gaps around 10%, `L5` window sizes/hit counts, and gate combinations.

### Phase 2: Wire shared gate into board and eval with consensus-line filtering

Complexity: medium (coordinates `board.RowHasStatsEdge`, `eval.buildCanonicalLegs`, `eval.EvaluatedLeg`, and
`eval.buildPromisingSummary` without changing live board data loading).

Risk: medium (changes live `Promising Picks` counts and eval output; mismatches between board and eval gates must be
prevented by tests).

- [x] Update `board.RowHasStatsEdge` in `internal/board/signal_filter.go` to delegate to `signals.IsPromisingGate` while
      preserving the `DK != nil && FD != nil` `Rip Off` guard, and update `signal_filter_test.go`.
- [x] Add `BookCount` to `eval.EvaluatedLeg` (`internal/eval/types.go`), populate it from distinct books in
  `buildCanonicalLegs` (`internal/eval/loader.go`), switch `IsPromising` to `signals.IsPromisingGate`, and exclude
  `BookCount == 1` legs inside `buildPromisingSummary` (`internal/eval/promising.go`) with matching tests.

### Phase 3: Update glossary and plain-English docs copy

Complexity: low (two small copy edits matching the finalized rule).

Risk: low (checked by `internal/web/docs_test.go` and Markdown lint; amends `glossary`).

- [x] Update `Promising Picks` in `GLOSSARY.md` (`## Signal`) and `internal/web/docs.go` to explain the 10% usage gap
  requirement and hot-streak (`4/5`, `5/5`) exclusion, and confirm `docs_test.go` passes.
