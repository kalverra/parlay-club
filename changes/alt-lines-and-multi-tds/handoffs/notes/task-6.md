## Done

- Scoped `resolveAnytimeTDEstRef` in `internal/analyzer/fair_ref.go` to `leg.Line == nil` so primary `ANYTIME_TD` keeps its 12% one-way hold estimate while `2+ TDs` (`Line = 1.5`) and `3+ TDs` (`Line = 2.5`) fall back to `FairSourceNone` (implied probability).
- Updated `pairBookRows` in `internal/analyzer/sharp.go` to prefer `!row.IsAlt` rows for `Game.Sharp` while keeping all lines in `Game.SharpByLine` and `Game.Quotes`.
- Added regression tests in `internal/analyzer/sharp_test.go`, `internal/analyzer/fair_ref_test.go`, `internal/analyzer/value_test.go`, and `internal/analyzer/lint_test.go` covering primary-over-balanced-alt sharp selection, exact-line alt quotes, implied fallback for one-sided alts and 2+/3+ TDs, chalk tax on juiced safe alts, and `td_cluster`, `fav_rb_td`, `total_contradiction`, `book_refuses`, and `book_may_refuse`.
- Updated `docs/reference/analyzer-rules.md` to document primary-preferred `Game.Sharp` pairing and `line == nil` scoping for `one_way_est`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 4 can now build `BuildDualBookWithAlts` and alt `LineGroup` pairing knowing `internal/analyzer` resolves exact-line fair references, keeps `Game.Sharp` primary-preferred, and lints alt rungs and 2+/3+ TDs without extra changes.
