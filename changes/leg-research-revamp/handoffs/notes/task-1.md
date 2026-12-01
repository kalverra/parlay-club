## Done

- Removed `BadgeSmashMatchup`, `BadgeRoleBump`, `BadgeHighVolume`, and `BadgeFitsSlip`, along with `rowBadges`, `badgesFor`, `playerTags`, and badge-scoring helpers from `internal/board/signals.go`, while preserving `ApplySignals` for `Row.ComboWarning` and keeping shared selection helpers for `internal/board/highlights.go`.
- Removed `Row.Badge` and `PlayerGroup.Tags` from `internal/board/board.go` (keeping `DetailSection.Badge` for Grade-section headers) and updated `SortMatchup` to rank by opposing defense EPA rank with Value score and display-text tie-breaking.
- Removed `ExploreQuery.Signal`, `ExploreQuery.Signals`, `ExploreResult.SignalCounts`, `ExploreSignals`, `SignalSmash`, `SignalVolume`, `SignalRoleBump`, `SignalFitsSlip`, `SignalLabel`, and signal weights from `internal/board/explorer.go`, ranking `ExploreSortMatchup` solely by opposing defense EPA rank.
- Updated `internal/board/signals_test.go`, `internal/board/board_test.go`, and `internal/board/explorer_test.go` to drop suggestion-badge assertions and test EPA-only matchup sorting while keeping `TestApplySignalsComboWarning`.
- Updated compile-breaking references to removed `board` fields and constants in `internal/web/pick.go` and `internal/web/research.go`, and updated affected assertions in `internal/web/pick_test.go` so `go test -short ./...` and `golangci-lint run ./...` pass.

## Deviations

- Removing `Row.Badge`, `PlayerGroup.Tags`, and the explorer `Signal*` symbols from `internal/board` broke compilation in `internal/web/pick.go` and `internal/web/research.go` and caused `TestPickBoardWiresSignalsBadgesSortAndHTMXSwaps` and `TestPickBoardRoleBumpFromRosterInjury` in `internal/web/pick_test.go` to fail. Minimal compile-fix removals and assertion updates were applied there so the repository builds and passes `go test -short ./...`; template markup, `PickPlayerView.Tags`/`OptionView.Badge`/`ResearchExploreView.SignalChips` fields, the `#suggestions` docs section, and the `?` help bubble remain for the next task.

## Open issues

- `internal/web/pick.go`, `internal/web/research.go`, `internal/web/docs.go`, and `web/templates/` still contain the view-model fields, template markup, `#suggestions` docs section, and `?` help bubble for pick-board badges and explorer signal chips, which are scheduled for Task 2.

## Next-phase notes

- Remove `OptionView.Badge`, `PickPlayerView.Tags`, `ResearchExploreView.Signal`/`SignalChips`, `ResearchCardView.Badge`, `BetResearchView.Badge`, `normalizeResearchSignal`, `researchSignalChips`, the template markup, the `?` help bubble, and the `#suggestions` section in `docs.go` and `web/templates/`.
- Add a handler test verifying `GET /research/explore?signal=role_bump` returns HTTP 200 with normal results.

## Commit

Strip priced-in player pills and signal filters from board

Remove the four suggestion badges (`Smash matchup`, `Role bump`, `High volume`, and `Fits slip`) and explorer signal filtering so the board no longer surfaces redundant priced-in pills while keeping combo warnings, Grade-section headers, and EPA-based matchup sorting.
