---
slug: board-research-dropdown
run: 20261203-190903-board-research-dropdown
outcome: done
generated: 2026-12-03T19:17:55Z
---

# Run summary: board-research-dropdown

## Outcome

- Status: done
- Branch: board-research-dropdown
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-low approved (issues: 0)

## Totals

- Tasks: 2 of 2
- Phases: 1
- Checkpoints: 2
- Duration: 6m13s
- Cost: $—
- Fresh input tokens: 558393
- Cache read tokens: 9110742
- Cache write tokens: 0
- Output tokens: 74958

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 9744093 | $— |

## Phases

### Phase 1: Add quick research dropdown to pick-board rows

Tasks:

- [x] Populate `ResearchPreviewURL` on `PickOptionView` in `internal/web/pick.go` for board and highlight rows using `betPreviewHref`, extract a shared inline-research disclosure partial in `web/templates/partials.html`, and wire `pick-row`, `pick-paired-row`, and `pick-highlights` to render it with `open:basis-full` plus tests in `internal/web/`.
- [x] Docs: update `docs/` board-and-research documentation if it describes pick-board row research links.

Phase totals: 2 checkpoints, 5m47s, $—, 6446090 input / 49972 output / 6073828 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Populate `ResearchPreviewURL` on `PickOptionView` in `internal/web/pick.go` for board and highlight rows using `betPreviewHref`, extract a shared inline-research disclosure partial in `web/templates/partials.html`, and wire `pick-row`, `pick-paired-row`, and `pick-highlights` to render it with `open:basis-full` plus tests in `internal/web/`.

- Added `ResearchPreviewURL` to `PickRowView` in `internal/web/pick.go` (`pickRowView` and `pickRowFromLeg`) and `LegHighlightView` in `internal/web/slips.go` (`legHighlightView`) using `betPreviewHref`.
- Extracted the shared `bet-research-control` partial in `web/templates/partials.html` with `<details class="group min-w-0 open:basis-full">`, `hx-trigger="click once"`, `hx-target="next [data-bet-preview-body]"`, and fallback to direct `ResearchURL` links.
- Wired `slip-panel` (`Pill: true`), `pick-option`, `pick-ou-option`, and `highlights-strip` single and parlay legs (`Pill: false`) to use `bet-research-control`.
- Updated `TestBetResearchHrefSharedAcrossSurfaces` and added `TestPickBoardResearchControlFallbackAndHighlights` in `internal/web/research_test.go`; verified `good-vibes verify generate`, `good-vibes verify lint`, and `good-vibes verify test` all pass.

### Task 2: Docs: update `docs/` board-and-research documentation if it describes pick-board row research links.

- Updated `docs/concepts/slips.md` to document that pick-board options and `"Cleanest builds"` / `"Best fits"` highlight rows render a `"Research ▾"` `<details>` disclosure that lazy-loads `GET /research/bet/preview` on first tap (falling back to a direct `"Research →"` link when no preview URL is set).
- Updated `docs/reference/routes.md` under the Pick board section to describe the `bet-research-control` `<details>` disclosure (`hx-trigger="click once"`, `open:basis-full` on phone, fallback to `Research ->`) on pick-board options and `"Top plays in this game"` highlight rows while keeping the file under its 600-line budget.
- Verified with `good-vibes docs lint` that both edited docs have zero errors and zero warnings.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
