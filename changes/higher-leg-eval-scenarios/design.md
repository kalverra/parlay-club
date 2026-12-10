# Design: Higher-leg parlay construction scenarios in market evals

## Key decisions

- **Approach:** Extend the existing `internal/eval/policies.go` weekly backtester with 4-, 5-, and 6-leg scenarios built
  on the same `crossGamePolicySpec` and same-game hybrid assembly seams, bump `eval.SnapshotVersion` so cached
  `/docs/market-eval` snapshots rebuild automatically, and group policy rows by ticket size (`2–3 legs` vs. `4–6 legs`)
  in both the CLI text report and `/docs/market-eval`.
- **Touches:** `internal/eval` (`policies.go`, `cache.go`, `eval_test.go`), `cmd/eval` (`main.go`, `main_test.go`),
  `internal/web` (`market_eval.go`, `market_eval_test.go`), `web/templates/market_eval.html`, and
  `docs/concepts/analyzer.md`. `internal/analyzer` grading formulas, archive loading, and SQLite schemas stay unchanged.
- **Done when:** Running `go run ./cmd/eval --db <archive>` and loading `/docs/market-eval` both display the existing
  2–3 leg policies alongside the new 4-, 5-, and 6-leg construction scenarios (grouped by ticket size) with accurate hit
  %, average payout, average ticket hold %, Units P/L, and ROI %, and stale `v1` cached snapshots automatically refresh
  on the bumped version.

## Context

`internal/eval/policies.go` runs deterministic weekly closing-odds policy backtests over archived pre-kickoff slates:

- `groupWeeks(slate)` groups games by `(season, weekNum)` and deduplicates each `(market, team, player, side)` to one
  main line via `filterEligiblePrimaryLegs` (settled `Won`/`Lost`, `DecimalOdds > 1`, `0 < Hit.Prob < 1`).
- `assembleCrossGameSlips(week, spec)` filters `week.pool`, sorts by `spec.less`, and greedily builds disjoint-game
  slips of `spec.legCount` checking `wouldAddRedLint` (`analyzer.Lint` for `LintRed`) when `spec.avoidRed` is true.
- `assembleSameGameSlips(week, wantGreen)` builds at most one 2-leg same-game pair per game (skipping `book_refuses`).
- `eval.SnapshotVersion = "v1"` in `internal/eval/cache.go` versions the JSON blob stored in `eval_snapshots` under
  `MarketScopeKey = "market:all"`. A version mismatch invalidates both in-memory and SQLite caches cleanly.
- `cmd/eval/main.go` renders `report.PolicyBacktests` in `writePolicyBacktests` (tabwriter) and JSON.
- `internal/web/market_eval.go` maps `report.PolicyBacktests` into `MarketEvalPage.PolicyBacktests`
  (`[]MarketEvalPolicyView`), which `web/templates/market_eval.html` renders as a single flat table.

```mermaid
flowchart LR
  Slate["MarketSlate (pre-kickoff archive)"] --> Group["groupWeeks + filterEligiblePrimaryLegs"]
  Group --> Cross["assembleCrossGameSlips (2–3 legs + chalk_bloat)"]
  Group --> Same["assembleSameGameSlips (2-leg Green/Red)"]
  Cross --> Report["Report.PolicyBacktests"]
  Same --> Report
  Report --> Cache["eval.SnapshotCache (SnapshotVersion)"]
  Cache --> Web["/docs/market-eval"]
  Report --> CLI["cmd/eval (--format text|json)"]
```

## Approach

### New higher-leg policy catalog (`internal/eval/policies.go`)

Keep all 9 existing policy keys intact so existing JSON consumers and tests never break, and append 8 deterministic 4-,
5-, and 6-leg policies in `buildPolicyBacktests`:

| Policy key | Label | Legs | Construction rule |
| ---------- | ----- | ---- | ----------------- |
| `4leg_safe` | `4-leg Safe (Good Price)` | 4 | Disjoint games, `PriceTagGood`, `Hit.Prob >= 0.55`, `avoidRed: true`, `compareSafe` |
| `5leg_safe` | `5-leg Safe (Good Price)` | 5 | Disjoint games, `PriceTagGood`, `Hit.Prob >= 0.55`, `avoidRed: true`, `compareSafe` |
| `6leg_safe` | `6-leg Safe (Good Price)` | 6 | Disjoint games, `PriceTagGood`, `Hit.Prob >= 0.55`, `avoidRed: true`, `compareSafe` |
| `5leg_balanced` | `5-leg Balanced (Good Price)` | 5 | Disjoint games, `PriceTagGood`, `0.40 <= Hit.Prob < 0.65`, `avoidRed: true`, `compareBalanced` |
| `5leg_longshot` | `5-leg Longshot (Good Price)` | 5 | Disjoint games, `PriceTagGood`, `Hit.Prob < 0.45`, `avoidRed: true`, `compareLongshot` |
| `5leg_low_hold_game_lines` | `5-leg Low-hold Game Lines` | 5 | Disjoint games, `FamilyGameLines`, `0 < HoldPct <= 0.055`, `avoidRed: true`, `compareLowHold` |
| `5leg_high_hold_props` | `5-leg High-hold Props` | 5 | Disjoint games, yardage/rec/TD props, `effectiveHold >= 0.07`, `avoidRed: true`, `compareHighHold` |
| `5leg_green_hybrid` | `5-leg Green-stack Hybrid` | 5 | 1 best `LintGreen` same-game 2-leg pair + 3 disjoint-game `Good Price` legs (`avoidRed: true`) |

`5leg_green_hybrid` adds one focused helper `assembleGreenHybridSlips(week, totalLegs)`: for each week, it takes the
same-game `LintGreen` pairs produced by `assembleSameGameSlips(week, true)`, then fills the remaining `totalLegs - 2`
slots from `week.pool` using games not already in that slip (sorted by `compareByScoreThenHold`, rejecting `LintRed` and
reusing `usedGames` across slips in the same week so slips stay disjoint). If a week has too few remaining games to
reach 5 legs, the incomplete slip is dropped.

```mermaid
flowchart LR
  Week["Weekly Primary Pool"] --> CG["assembleCrossGameSlips<br/>(4–6 leg Safe, Balanced, Longshot, Lines, Props)"]
  Week --> Hybrid["assembleGreenHybridSlips [new]<br/>(2-leg Green pair + 3 disjoint Good Price legs)"]
  CG --> Accum["policyAccum (Hit%, AvgPayout, AvgHold%, Units, ROI)"]
  Hybrid --> Accum
  Accum --> Report["Report.PolicyBacktests (17 policies)"]
```

### Snapshot cache versioning (`internal/eval/cache.go`)

Bump `SnapshotVersion` from `"v1"` to `"v2"`. Because `SnapshotCache.Get` checks `snap.Version != SnapshotVersion`, any
existing `eval_snapshots` row built with 9 policies automatically misses and triggers a background refresh in `Kick()`
without needing a manual migration or cache purge.

### Grouped presentation (`cmd/eval` and `/docs/market-eval`)

Keep `Report.PolicyBacktests` as a single flat slice in JSON (no breaking schema change). Group rows at render time by
`LegCount <= 3` ("Core builds (2–3 legs)") and `LegCount >= 4` ("Higher-leg group builds (4–6 legs)"):

- In `cmd/eval/main.go`, `writePolicyBacktests` prints two labeled sub-sections (`2-3 LEG POLICIES` and
  `4-6 LEG GROUP POLICIES`) using the same tabwriter columns. Note that `chalk_bloat` (4 legs) naturally lands in the
  4–6 leg group where comparing it directly against `4leg_safe` and `5leg_safe` makes the chalk-bloat contrast obvious.
- In `internal/web/market_eval.go`, split `MarketEvalPage` policy views into `SmallPolicyBacktests` (`LegCount <= 3`)
  and `LargePolicyBacktests` (`LegCount >= 4`) while keeping `PolicyBacktests` populated if existing templates or tests
  check non-empty count. Update `web/templates/market_eval.html` to render both tables cleanly at 375 px phone width
  (including `Avg payout` so readers see the hit-rate vs. payout trade-off across 4–6 leg builds).

## Verification

- **Unit & lint:** `go test -race ./internal/eval/... ./cmd/eval/... ./internal/web/... && golangci-lint run ./...`
- **Deterministic policy tests:** Verify all 17 policies appear in deterministic order; verify `4leg_safe`, `5leg_safe`,
  `6leg_safe`, `5leg_balanced`, `5leg_longshot`, `5leg_low_hold_game_lines`, `5leg_high_hold_props`, and
  `5leg_green_hybrid` enforce leg count, disjoint games (except the Green pair in `5leg_green_hybrid`), `avoidRed`, and
  drop incomplete slips when a week has fewer than `legCount` games.
- **Cache invalidation:** Verify `SnapshotVersion == "v2"` invalidates a stored `"v1"` snapshot in SQLite and triggers
  rebuild.
- **CLI & web rendering:** Verify `cmd/eval --format text` prints both `2-3 LEG` and `4-6 LEG` sections and
  `--format json` includes all 17 policy keys; verify `GET /docs/market-eval` renders both grouped policy tables with no
  horizontal overflow at phone width.

## Risks

- **Sparse weeks produce zero 6-leg slips:** Short slates (such as bye-heavy weeks or partial archives) may yield fewer
  than 6 qualifying `Good Price` `Safe` games in a week. Mitigated by showing `0` slips cleanly (matching existing
  behavior for sparse policies) without fabricating duplicate-game legs.
- **Longer background refresh time on `/docs/market-eval`:** Running 8 extra weekly policies adds linear work over the
  already-loaded `week.pool`. Mitigated by `singleflight` coalescing in `SnapshotCache.RefreshIfStale` and bounded
  per-week pools; verify runtime stays well under a second in unit benchmarks.

## TODO

### Phase 1: Add 4–6 leg policies and bump snapshot version

Complexity: low (extends existing pure weekly policy assembly in `internal/eval/policies.go` with one hybrid helper and
a version constant bump)

Risk: low (offline read-only archive computation with deterministic unit test coverage and no schema changes)

- [x] Add the 8 higher-leg policies (`4leg_safe`, `5leg_safe`, `6leg_safe`, `5leg_balanced`, `5leg_longshot`,
  `5leg_low_hold_game_lines`, `5leg_high_hold_props`, `5leg_green_hybrid`) and `assembleGreenHybridSlips` in
  `internal/eval/policies.go`, bump `SnapshotVersion` to `"v2"` in `internal/eval/cache.go`, and add unit tests in
  `internal/eval/eval_test.go` and `internal/eval/cache_test.go` covering leg counts, disjoint games, Green-hybrid
  pairing, sparse-week drop behavior, and `v1` cache invalidation.

### Phase 2: Group policy tables in CLI and Market-Wide Eval

Complexity: low (straightforward view-model partitioning and template/tabwriter formatting over existing
`PolicyBacktestRow` data)

Risk: low (read-only presentation change covered by CLI and HTTP handler tests with no state mutations)

- [x] Group policy output into 2–3 leg and 4–6 leg sections in `cmd/eval/main.go`, split `MarketEvalPage` policy views
      in `internal/web/market_eval.go` and `web/templates/market_eval.html` (showing `Avg payout` alongside hold and ROI
      at phone width), update tests in `cmd/eval/main_test.go` and `internal/web/market_eval_test.go`, and update the
      offline eval policy summary in `docs/concepts/analyzer.md`.
