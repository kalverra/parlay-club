## Done

- Updated `db.MatchBookOdds` in `internal/db/odds.go` so `leg.IsAlt` legs match strictly on exact line across all book rows with no fallback, while primary legs ignore `row.IsAlt` rows, prefer exact line, and fall back only to primary rows.
- Guarded `syncSlipLegLines` (`internal/refresh/leg_lines.go`) and `legNeedsExportEnrich` (`internal/refresh/refresh.go`) to skip `leg.IsAlt` legs.
- Updated `pickChanged` (`internal/slips/rules.go`) to clear votes when `is_alt` changes or when either leg has `is_alt` and the line changes.
- Added unit tests in `internal/db/odds_test.go`, `internal/refresh/leg_lines_test.go`, `internal/refresh/pick_test.go`, `internal/slips/votes_test.go`, and `internal/export/export_test.go` covering exact-line matching, manual `no line` export fallback when an alt rung disappears, sync/enrich skipping, and vote clearing.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2 can now ingest `IsAlt` props and 2+/3+ TDs safely knowing unplaced-line sync, paid The Odds API export enrichment, primary-leg fallback matching, and vote preservation will respect `is_alt` boundaries.
