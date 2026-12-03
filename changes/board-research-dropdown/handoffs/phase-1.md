# Phase 1: Phase 1: Add quick research dropdown to pick-board rows

## Done

### Task 1: Populate `ResearchPreviewURL` on `PickOptionView` in `internal/web/pick.go` for board and highlight rows using `betPreviewHref`, extract a shared inline-research disclosure partial in `web/templates/partials.html`, and wire `pick-row`, `pick-paired-row`, and `pick-highlights` to render it with `open:basis-full` plus tests in `internal/web/`.

- Added `ResearchPreviewURL` to `PickRowView` in `internal/web/pick.go` (`pickRowView` and `pickRowFromLeg`) and `LegHighlightView` in `internal/web/slips.go` (`legHighlightView`) using `betPreviewHref`.
- Extracted the shared `bet-research-control` partial in `web/templates/partials.html` with `<details class="group min-w-0 open:basis-full">`, `hx-trigger="click once"`, `hx-target="next [data-bet-preview-body]"`, and fallback to direct `ResearchURL` links.
- Wired `slip-panel` (`Pill: true`), `pick-option`, `pick-ou-option`, and `highlights-strip` single and parlay legs (`Pill: false`) to use `bet-research-control`.
- Updated `TestBetResearchHrefSharedAcrossSurfaces` and added `TestPickBoardResearchControlFallbackAndHighlights` in `internal/web/research_test.go`; verified `good-vibes verify generate`, `good-vibes verify lint`, and `good-vibes verify test` all pass.

### Task 2: Docs: update `docs/` board-and-research documentation if it describes pick-board row research links.

- Updated `docs/concepts/slips.md` to document that pick-board options and `"Cleanest builds"` / `"Best fits"` highlight rows render a `"Research ▾"` `<details>` disclosure that lazy-loads `GET /research/bet/preview` on first tap (falling back to a direct `"Research →"` link when no preview URL is set).
- Updated `docs/reference/routes.md` under the Pick board section to describe the `bet-research-control` `<details>` disclosure (`hx-trigger="click once"`, `open:basis-full` on phone, fallback to `Research ->`) on pick-board options and `"Top plays in this game"` highlight rows while keeping the file under its 600-line budget.
- Verified with `good-vibes docs lint` that both edited docs have zero errors and zero warnings.

## Deviations

### Task 1

The design referenced `PickOptionView` and `pick-row` / `pick-paired-row` / `pick-highlights`, whereas the codebase uses `PickRowView` (`internal/web/pick.go`), `LegHighlightView` (`internal/web/slips.go`), and `pick-option` / `pick-ou-option` / `highlights-strip` (`web/templates/partials.html`). Updated `Context` and `Approach` in `design.md` to match the actual symbols and templates.

## Open issues

None.

## Next-phase notes

### Task 1

The docs task should check `docs/` for any references to pick-board row research links navigating directly to `/research/bet`.

### Task 2

Phase 1 is complete; ready for close-out.

## Files touched

- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/web/pick.go`
- `internal/web/research_test.go`
- `internal/web/slips.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: test 1.3s; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
