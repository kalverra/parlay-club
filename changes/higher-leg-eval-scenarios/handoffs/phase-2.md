# Phase 2 handoff: Group policy tables in CLI and Market-Wide Eval

## Done

- `cmd/eval/main.go`: `writePolicyBacktests` now splits rows at `corePolicyMaxLegs` (3) and prints two labeled
  sub-sections, `2-3 LEG POLICIES` and `4-6 LEG GROUP POLICIES`, through a shared `writePolicyBacktestGroup` tabwriter.
  `partitionPolicyBacktests` keeps the split logic in one place, and an empty group still prints its heading plus
  `(none)`. JSON output is unchanged: still one flat 17-row slice.
- `internal/web/market_eval.go`: added `SmallPolicyBacktests` (`LegCount <= 3`) and `LargePolicyBacktests`
  (`LegCount >= 4`) to `MarketEvalPage`, filled by `partitionPolicyViews`. `PolicyBacktests` stays populated with the
  full flat list for existing callers.
- `web/templates/market_eval.html`: replaced the single policy table with a `market-eval-policy-group` partial rendered
  once per group. Each group shows a phone card list (`sm:hidden`) with payout, hold, ROI, and Units P/L, and a full
  table at `sm+` that adds the `Avg payout` column next to hold and ROI. Section copy now says the rows are grouped by
  ticket size.
- Tests:
  - `cmd/eval/main_test.go` asserts both section headings in text output, that 2–3 leg rows precede the boundary and 4–6
    leg rows follow it (including `Chalk Bloat`), that JSON emits the exact 17 policy keys in order, and adds
    `TestPartitionPolicyBacktests` covering the split, ordering, and empty-group `(none)` output.
  - `internal/web/market_eval_test.go` seeds a 5-leg Safe row alongside the 2-leg row and asserts both group headings,
    both `data-policy-group` containers, the `Avg payout` column, phone-card payout text, and group ordering.
- `docs/concepts/analyzer.md`: rewrote the "Weekly policy backtesting" bullet to name the core 2–3 leg policies, the 4–6
  leg group constructions (including the Green-stack Hybrid recipe), the Chalk Bloat control, and the grouped CLI /
  Market-Wide Eval presentation.

## Deviations

- The design said "both tables cleanly at 375 px phone width". A nine-column table cannot fit that width, so the policy
  groups follow the repo's existing responsive pattern (phone card list at `sm:hidden`, table at `sm+`) already used by
  the Price tag and Parlay grade sections. `Avg payout` appears in the phone cards as `Payout 3.60x` and as its own
  table column at `sm+`.
- Added the `corePolicyMaxLegs` constant separately in `cmd/eval` and `internal/web`. The threshold is a presentation
  choice in each layer, and duplicating a small constant avoided exporting view-only policy from `internal/eval`.

## Open issues

- None. Phase 2 was the last phase in the design; the change is ready for close-out.

## Files touched

- `cmd/eval/main.go`
- `cmd/eval/main_test.go`
- `internal/web/market_eval.go`
- `internal/web/market_eval_test.go`
- `web/templates/market_eval.html`
- `docs/concepts/analyzer.md`
- `changes/higher-leg-eval-scenarios/design.md` (phase 2 task ticked)

## Next-phase notes

- No schema or JSON changes: `Report.PolicyBacktests` remains one flat 17-row slice with stable keys and labels.
- Verification run: `go test -race -count=1 ./internal/eval/... ./cmd/eval/... ./internal/web/...`,
  `golangci-lint run ./...` (0 issues), and `good-vibes docs lint` (0 errors; only pre-existing warnings).
