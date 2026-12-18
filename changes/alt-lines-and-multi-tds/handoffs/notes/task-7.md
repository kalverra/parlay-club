## Done

- Added `Row.IsAlt`, `BuildOptions.IncludeAlts`, `BuildDualBookWithAlts`, `LineGroup.Alts`, and `LineGroup.PickedAlt` in `internal/board/board.go`.
- Updated `BuildWithOptions` so primary rows (`Build`, `BuildDualBook`) filter strictly to `!row.IsAlt` (keeping Grade view, `SelectHighlights`, `OptimizeParlays`, `Explore`, and slate counts primary-only), while `BuildDualBookWithAlts` builds exact-line DraftKings ∩ FanDuel alternate rungs and 2+/3+ TDs deduplicated against non-split primary lines.
- Updated `Pair` (`attachAltGroups`) to pair `row.IsAlt` rows by `(market, canonicalPlayer, exactLineKey)` sorted ascending by line under each primary `LineGroup.Alts` (creating a parent `LineGroup` when a player only has alt rungs).
- Added unit tests in `internal/board/board_test.go` covering primary-only isolation, exact-line DK ∩ FD intersection and deduplication, alt-only parent group creation, `ScoreRows`, and `ApplySignals` on alt rows.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 8 can now update `OverlayMine`, `Row.MatchesLeg`, `LineGroup.HoldsLeg`, and `BuildPlayerLines` to bind `leg.IsAlt` legs strictly by exact line and populate `LineGroup.PickedAlt`.
