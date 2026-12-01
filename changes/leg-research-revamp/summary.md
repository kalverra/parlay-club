---
slug: leg-research-revamp
run: 20261201-210554-leg-research-revamp
outcome: done
generated: 2026-12-01T21:40:12Z
---

# Run summary: leg-research-revamp

## Outcome

- Status: done
- Branch: leg-research-revamp
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 3
- Checkpoints: 8
- Duration: 31m17s
- Cost: $—
- Fresh input tokens: 1524325
- Cache read tokens: 19583410
- Cache write tokens: 0
- Output tokens: 145370

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 16254126 | $— |
| gemini-4-neon-medium | 4998979 | $— |

## Phases

### Phase 1: Remove priced-in player pills and signal filters

Tasks:

- [x] Strip `Smash matchup`, `Role bump`, `High volume`, and `Fits slip` badges from `internal/board/signals.go`, `internal/board/board.go`, and `internal/board/explorer.go` (keeping `Row.ComboWarning` and `Section.Badge`). Rank `SortMatchup` and `ExploreSortMatchup` by defense EPA without badge weights, drop `ExploreQuery` signal filtering, and update board tests.
- [x] Remove player pill markup, the explorer `Signals` chip bar, the pick-board `?` badges help bubble, and the Docs `#suggestions` section across `internal/web/pick.go`, `internal/web/research.go`, `internal/web/docs.go`, and `web/templates/`, ignoring legacy `?signal=` query params, and update handler and help-bubble tests.
- [x] Docs: update `docs/concepts/slips.md`, `docs/concepts/docs-hub.md`, and `docs/reference/routes.md` to remove pick-board suggestion badges and the explorer signal filter.

Phase totals: 3 checkpoints, 13m30s, $—, 5304735 input / 39571 output / 4935825 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Add inline leg research preview on the Research page

Tasks:

- [x] Extract `resolveBetContext` and `buildBetLineStory` in `internal/web/research.go` for a deterministic "Why this line is here" thesis and neutral drivers (recent form vs. line, usage and teammate-injury role context, injury status, opponent defense rank, weather) from SQLite. Mount `GET /research/bet/preview` rendering `research-bet-preview` with an FD vs. DK snapshot and detail link, with unit and handler tests.
- [x] Replace the three competing card links (*Research bet*, *Player sheet*, *Game sheet*) on `#research-explore` cards in `web/templates/partials.html` and `internal/web/research.go` with a one-tap `<details>` preview toggle that lazy-loads `GET /research/bet/preview` inline under the leg and links into `/research/bet` on second tap alongside `+ Add`, and update research explorer tests.

Phase totals: 2 checkpoints, 6m54s, $—, 1907090 input / 17870 output / 1718498 cache read / 0 cache write tokens

Checkpoints: task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Extract `resolveBetContext` and `buildBetLineStory` in `internal/web/research.go` for a deterministic "Why this line is here" thesis and neutral drivers (recent form vs. line, usage and teammate-injury role context, injury status, opponent defense rank, weather) from SQLite. Mount `GET /research/bet/preview` rendering `research-bet-preview` with an FD vs. DK snapshot and detail link, with unit and handler tests.

- Extracted `resolveBetContext` from `buildBetResearch` in `internal/web/research.go` to load cached game, dual-book row, analyzer signals, pricing, and player/team context from SQLite without triggering syncs.
- Replaced `buildLineContext` with `buildBetLineStory` in `internal/web/research.go` to produce a deterministic "Why this line is here" thesis and up to five neutral drivers (recent form vs. line, usage and same-position `Out` teammate role context, injury status, opponent defense rank, and weather).
- Mounted `GET /research/bet/preview` in `internal/web/research.go`, registered `research-bet-preview` in `internal/web/render.go`, and added the `research-bet-preview` template in `web/templates/partials.html` with thesis, drivers, home-book-first FD vs. DK snapshot, `"Full breakdown & charts"` link, `+ Add`, and an inline empty state for missing/kicked-off selections.
- Added unit tests (`TestBuildBetLineStoryPlayerProp`, `TestBuildBetLineStoryGameLine`) in `internal/web/research_unit_test.go` and handler tests (`TestResearchBetPreviewPlayerProp`, `TestResearchBetPreviewGameLine`, `TestResearchBetPreviewMissingAndKickedOffReturnInlineEmpty`) in `internal/web/research_test.go`.

### Task 5: Replace the three competing card links (*Research bet*, *Player sheet*, *Game sheet*) on `#research-explore` cards in `web/templates/partials.html` and `internal/web/research.go` with a one-tap `<details>` preview toggle that lazy-loads `GET /research/bet/preview` inline under the leg and links into `/research/bet` on second tap alongside `+ Add`, and update research explorer tests.

- Replaced `GameSheetHref` and `PlayerSheetHref` on `ResearchCardView` in `internal/web/research.go` with `PreviewHref` populated by `betPreviewHref` (sharing `betSelectionHref` with `betResearchHref`), while keeping `BetHref` for related-bet links.
- Replaced the *Research bet*, *Player sheet*, and *Game sheet* links on `#research-explore` cards in `web/templates/partials.html` with a native `<details>` disclosure (`Why this line?`) that lazy-loads `GET /research/bet/preview` on `click once` into `[data-bet-preview-body]` alongside `+ Add`, and links to `/research/bet` inside the loaded preview.
- Updated `TestResearchExplorerBrowsesCachedBetsWithoutRefresh` in `internal/web/research_test.go` to verify the three competing card links are removed, the `<details>` HTMX preview toggle and `+ Add` render on explorer cards, and the lazy-loaded preview links into `/research/bet` alongside `+ Add` without fetching props.

### Phase 3: Consolidate and enrich the detailed leg research view

Tasks:

- [x] Wire `GET /research/bet` (`internal/web/research.go` and `web/templates/research_bet.html`) to render the shared *"Why this line is here"* thesis and expanded driver details (usage and teammate-injury context for props; EPA and injury context for game lines) above the player/team visualizations, remove redundant *Full player sheet* and *Full game sheet* links while keeping standalone sheet routes working, and update bet research tests.
- [x] Docs: update `docs/concepts/slips.md` and `docs/reference/routes.md` to document `GET /research/bet/preview` and the consolidated two-tier Research flow.

Phase totals: 3 checkpoints, 10m11s, $—, 9791411 input / 77114 output / 9033962 cache read / 0 cache write tokens

Checkpoints: task-6, task-7, final Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Wire `GET /research/bet` (`internal/web/research.go` and `web/templates/research_bet.html`) to render the shared *"Why this line is here"* thesis and expanded driver details (usage and teammate-injury context for props; EPA and injury context for game lines) above the player/team visualizations, remove redundant *Full player sheet* and *Full game sheet* links while keeping standalone sheet routes working, and update bet research tests.

- Updated `web/templates/research_bet.html` to render the shared *"Why this line is here"* thesis (`Story.Thesis`) and driver rows (`Story.Drivers`) above the player/team visualizations.
- Removed the redundant `Full player sheet` and `Full game sheet` links from `web/templates/research_bet.html` and removed the unused `LineContext`, `PlayerSheetHref`, and `GameSheetHref` fields from `BetResearchView` in `internal/web/research.go`, while keeping standalone `/research/games/{id}` and `/research/players/{espnID}` routes working.
- Updated `internal/web/research_test.go` to assert the shared thesis, prop usage/teammate-injury drivers, game-line EPA/injury drivers, ordering above visualizations, and absence of the removed sheet links.

### Task 7: Docs: update `docs/concepts/slips.md` and `docs/reference/routes.md` to document `GET /research/bet/preview` and the consolidated two-tier Research flow.

- Updated `docs/concepts/slips.md` (`## Research`) to document the consolidated two-tier Research flow: Tier 1 explorer cards with `+ Add` and lazy-loaded `"Why this line?"` `<details>` previews (`GET /research/bet/preview`), and Tier 2 `GET /research/bet` with the shared *"Why this line is here"* thesis and expanded drivers above visualizations, without redundant *Full player sheet* / *Full game sheet* exit links.
- Updated `docs/reference/routes.md` (`### Research`) to add `GET /research/bet/preview` to the route table and contract prose, update explorer card disclosure behavior, and update `GET /research/bet` to reflect the shared thesis/drivers and removed sheet exit links while keeping standalone `/research/games/{id}` and `/research/players/{espnID}` documented.
- Verified `good-vibes docs lint` passes with 0 errors and zero warnings on the edited docs.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
