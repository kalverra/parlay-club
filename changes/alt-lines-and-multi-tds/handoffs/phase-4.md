# Phase 4: Phase 4: Dual-book exact-line alt grouping and primary-only board boundaries

## Done

### Task 7: Extend `internal/board/board.go` (`Row.IsAlt`, `BuildOptions.IncludeAlts`…

- Added `Row.IsAlt`, `BuildOptions.IncludeAlts`, `BuildDualBookWithAlts`, `LineGroup.Alts`, and `LineGroup.PickedAlt` in `internal/board/board.go`.
- Updated `BuildWithOptions` so primary rows (`Build`, `BuildDualBook`) filter strictly to `!row.IsAlt` (keeping Grade view, `SelectHighlights`, `OptimizeParlays`, `Explore`, and slate counts primary-only), while `BuildDualBookWithAlts` builds exact-line DraftKings ∩ FanDuel alternate rungs and 2+/3+ TDs deduplicated against non-split primary lines.
- Updated `Pair` (`attachAltGroups`) to pair `row.IsAlt` rows by `(market, canonicalPlayer, exactLineKey)` sorted ascending by line under each primary `LineGroup.Alts` (creating a parent `LineGroup` when a player only has alt rungs).
- Added unit tests in `internal/board/board_test.go` covering primary-only isolation, exact-line DK ∩ FD intersection and deduplication, alt-only parent group creation, `ScoreRows`, and `ApplySignals` on alt rows.

### Task 8: Update `board.OverlayMine`, `board.Row.MatchesLeg`, `board.LineGroup.HoldsLeg`, and…

The worker wrote no notes.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 7

Task 8 can now update `OverlayMine`, `Row.MatchesLeg`, `LineGroup.HoldsLeg`, and `BuildPlayerLines` to bind `leg.IsAlt` legs strictly by exact line and populate `LineGroup.PickedAlt`.

## Files touched

- `internal/board/board.go`
- `internal/board/board_test.go`
- `internal/board/player_test.go`

## Run log

- Mode: 
- Checkpoints: task-7, task-8
- Verify: verify passed: generate 400ms, mod 0s, lint reused, changed: internal/board/player_test.go, test reused, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
