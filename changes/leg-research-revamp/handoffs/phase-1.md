# Phase 1: Phase 1: Remove priced-in player pills and signal filters

## Done

### Task 1: Strip `Smash matchup`, `Role bump`, `High volume`, and `Fits slip` badges from `internal/board/signals.go`, `internal/board/board.go`, and `internal/board/explorer.go` (keeping `Row.ComboWarning` and `Section.Badge`). Rank `SortMatchup` and `ExploreSortMatchup` by defense EPA without badge weights, drop `ExploreQuery` signal filtering, and update board tests.

- Removed `BadgeSmashMatchup`, `BadgeRoleBump`, `BadgeHighVolume`, and `BadgeFitsSlip`, along with `rowBadges`, `badgesFor`, `playerTags`, and badge-scoring helpers from `internal/board/signals.go`, while preserving `ApplySignals` for `Row.ComboWarning` and keeping shared selection helpers for `internal/board/highlights.go`.
- Removed `Row.Badge` and `PlayerGroup.Tags` from `internal/board/board.go` (keeping `DetailSection.Badge` for Grade-section headers) and updated `SortMatchup` to rank by opposing defense EPA rank with Value score and display-text tie-breaking.
- Removed `ExploreQuery.Signal`, `ExploreQuery.Signals`, `ExploreResult.SignalCounts`, `ExploreSignals`, `SignalSmash`, `SignalVolume`, `SignalRoleBump`, `SignalFitsSlip`, `SignalLabel`, and signal weights from `internal/board/explorer.go`, ranking `ExploreSortMatchup` solely by opposing defense EPA rank.
- Updated `internal/board/signals_test.go`, `internal/board/board_test.go`, and `internal/board/explorer_test.go` to drop suggestion-badge assertions and test EPA-only matchup sorting while keeping `TestApplySignalsComboWarning`.
- Updated compile-breaking references to removed `board` fields and constants in `internal/web/pick.go` and `internal/web/research.go`, and updated affected assertions in `internal/web/pick_test.go` so `go test -short ./...` and `golangci-lint run ./...` pass.

### Task 2: Remove player pill markup, the explorer `Signals` chip bar, the pick-board `?` badges help bubble, and the Docs `#suggestions` section across `internal/web/pick.go`, `internal/web/research.go`, `internal/web/docs.go`, and `web/templates/`, ignoring legacy `?signal=` query params, and update handler and help-bubble tests.

- Removed `PickPlayerView.Tags` and `PickRowView.Badge` from `internal/web/pick.go` and stripped all pick-board player tag pills, option badge pills, and the `?` badges help bubble from `web/templates/partials.html` (preserving Grade-section headers and `Row.ComboWarning`).
- Removed `Signal`, `SignalChips`, `ResearchCardView.Badge`, `BetResearchView.Badge`, `normalizeResearchSignal`, and `researchSignalChips` from `internal/web/research.go`, ignoring legacy `?signal=` query parameters without error or URL echo.
- Removed the `Signals` chip bar, hidden `signal` inputs, and card/bet badge pills from `web/templates/partials.html` and `web/templates/research_bet.html`.
- Removed the `badges` docs topic from `internal/web/docs.go` and the `#suggestions` section and nav link from `web/templates/analyzer_guide.html`.
- Updated `internal/web/docs_handlers_test.go`, `internal/web/docs_test.go`, `internal/web/help_bubble_test.go`, and `internal/web/research_test.go` (including a test for `GET /research/explore?signal=role_bump` returning HTTP 200 without a `Signals` bar or `signal=` push URL), with `go test -short ./...` and `golangci-lint run ./...` passing.

### Task 3: Docs: update `docs/concepts/slips.md`, `docs/concepts/docs-hub.md`, and `docs/reference/routes.md` to remove pick-board suggestion badges and the explorer signal filter.

- Updated `docs/concepts/slips.md` to remove the four pick-board suggestion badge definitions (`Smash matchup`, `Fits slip`, `Role bump`, `High volume`), the `?` badges bubble note, and the `Fits slip` selection-identity reference, while noting `ApplySignals` populates `Row.ComboWarning`.
- Updated `docs/concepts/docs-hub.md` to remove `badges` from the summary, update the Overview section count to six (`#sys-badges` removed), and remove `#suggestions` and the `Pick-board badges` help-bubble row.
- Updated `docs/reference/routes.md` to remove `?signal=`, the `signal` query parameter row, board badge card text, `#sys-badges`, and `#suggestions`, update `sort=matchup` to reference opposing defense EPA rank only, and remove the obsolete `budget` front-matter override so `good-vibes docs lint` passes with 0 errors.

## Deviations

### Task 1

- Removing `Row.Badge`, `PlayerGroup.Tags`, and the explorer `Signal*` symbols from `internal/board` broke compilation in `internal/web/pick.go` and `internal/web/research.go` and caused `TestPickBoardWiresSignalsBadgesSortAndHTMXSwaps` and `TestPickBoardRoleBumpFromRosterInjury` in `internal/web/pick_test.go` to fail. Minimal compile-fix removals and assertion updates were applied there so the repository builds and passes `go test -short ./...`; template markup, `PickPlayerView.Tags`/`OptionView.Badge`/`ResearchExploreView.SignalChips` fields, the `#suggestions` docs section, and the `?` help bubble remain for the next task.

### Task 2

- Also removed the `"badges"` section assertion in `internal/web/docs_test.go` (`TestDocsHubSectionsAreUniqueAndComplete`) and `"sys-badges"` in `internal/web/docs_handlers_test.go` (`TestDocsHubRendersSectionsAndAnchors`) alongside `#suggestions`, since the `Pick-board badges` system section in `internal/web/docs.go` linked directly to `/docs/grading#suggestions`.

## Open issues

### Task 1

- `internal/web/pick.go`, `internal/web/research.go`, `internal/web/docs.go`, and `web/templates/` still contain the view-model fields, template markup, `#suggestions` docs section, and `?` help bubble for pick-board badges and explorer signal chips, which are scheduled for Task 2.

### Task 2

- None.

## Next-phase notes

### Task 1

- Remove `OptionView.Badge`, `PickPlayerView.Tags`, `ResearchExploreView.Signal`/`SignalChips`, `ResearchCardView.Badge`, `BetResearchView.Badge`, `normalizeResearchSignal`, `researchSignalChips`, the template markup, the `?` help bubble, and the `#suggestions` section in `docs.go` and `web/templates/`.
- Add a handler test verifying `GET /research/explore?signal=role_bump` returns HTTP 200 with normal results.

### Task 2

- The inline preview (`GET /research/bet/preview`), shared `BetLineStory` builder, and consolidated `research_bet.html` layout can now build cleanly on the cleaned-up explorer cards and bet view.

### Task 3

- Phase 2 can add the inline preview (`GET /research/bet/preview`), shared `BetLineStory` builder, and consolidated `research_bet.html` layout and update `docs/` for those endpoints and layouts.

## Files touched

- `docs/concepts/docs-hub.md`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/board/board.go`
- `internal/board/board_test.go`
- `internal/board/explorer.go`
- `internal/board/explorer_test.go`
- `internal/board/signals.go`
- `internal/board/signals_test.go`
- `internal/web/docs.go`
- `internal/web/docs_handlers_test.go`
- `internal/web/docs_test.go`
- `internal/web/help_bubble_test.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/research.go`
- `internal/web/research_test.go`
- `web/static/app.css`
- `web/templates/analyzer_guide.html`
- `web/templates/partials.html`
- `web/templates/research_bet.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: test 700ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
