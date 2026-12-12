---
slug: compact-locked-slip-view
run: 20261212-185152-compact-locked-slip-view
outcome: done
generated: 2026-12-12T19:19:01Z
---

# Run summary: compact-locked-slip-view

## Outcome

- Status: done
- Branch: compact-locked-slip-view
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 3
- Checkpoints: 5
- Duration: 26m3s
- Cost: $—
- Fresh input tokens: 1274496
- Cache read tokens: 21642690
- Cache write tokens: 0
- Output tokens: 185680

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 14918855 | $— |
| gemini-4-neon-medium | 8184011 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 18m48s | 72% |
| Gate checks | 14s | 1% |
| Review | 4m12s | 16% |
| Other | 2m48s | 11% |

## Phases

### Phase 1: Retire the Payout calculator and add inline combined odds

Tasks:

- [x] Remove `GET /slips/{id}/payout`, `PayoutView`, `payoutView`, `slip-payout`, and its `render.go` and `slip.html` references; compute and populate `HasCombinedOdds`, `CombinedOdds`, `CombinedDecimal`, and `CombinedImplied` on `SlipView` via `internal/parlay`, render the combined odds inline on the slip header/summary, and update `internal/web/slips_test.go`, `internal/web/help_bubble_test.go`, and `docs/reference/routes.md`.

Phase totals: 1 checkpoints, 3m58s, $—, 3560992 input / 30153 output / 3381512 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Remove `GET /slips/{id}/payout`, `PayoutView`, `payoutView`, `slip-payout`, and its…

- Removed `GET /slips/{id}/payout`, `PayoutView`, `payoutView`, `referenceOdds`, `slip-payout`, and its `render.go`, `share.go`, and `slip.html` references.
- Added `HasCombinedOdds`, `CombinedOdds`, `CombinedDecimal`, and `CombinedImplied` to `SlipView` and populated them in `buildSlipPage` via `slipCombinedOdds` using `parlay.CombinedOdds`, `parlay.DecimalToAmerican`, `parlay.DecimalImpliedProb`, and `parlay.FormatChance`.
- Rendered combined American odds inline in the `slip-panel` headers and updated `slip-share-view` to read the new `SlipView` fields.
- Updated `internal/web/slips_test.go`, `internal/web/slips_unit_test.go`, `internal/web/help_bubble_test.go`, and `docs/reference/routes.md` to reflect the retired payout route and inline combined odds.

### Phase 2: Move "My wager" to an optional modal triggered by "I placed it"

Tasks:

- [x] Add `GET /slips/{id}/wagers/me` (`h.getWager`), add `<dialog id="wager-dialog">` outside `#slip-shell` in `web/templates/slip.html`, remove the permanent `slip-wager` card from the slip page and Live secondary drawer, add book quick-select chips and a `Skip`/`Close` button to `slip-wager`, and emit `wager-prompt` from `POST /slips/{id}/placed` (when marking placed without a saved wager) and `wager-saved` from `PUT`/`DELETE /slips/{id}/wagers/me`.
- [x] Add `ViewerHasWager` and `ViewerWagerSummary` to `ExportView` and `SlipView` to render compact `Log wager` / `$10 @ +118 ✎` modal triggers on locked, live, and graded slips; wire `#wager-dialog` open, close, backdrop, book preset, and boost preset handlers in `web/static/app.js`; update `internal/web/wagers_test.go`, `internal/web/export_test.go`, `docs/concepts/slips.md`, and `docs/reference/routes.md`.

Phase totals: 2 checkpoints, 6m3s, $—, 4797154 input / 49111 output / 4515061 cache read / 0 cache write tokens

Checkpoints: task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Add `GET /slips/{id}/wagers/me` (`h.getWager`), add `<dialog id="wager-dialog">`…

The worker wrote no notes.

### Task 3: Add `ViewerHasWager` and `ViewerWagerSummary` to `ExportView` and `SlipView` to render…

- Added `ViewerHasWager` and `ViewerWagerSummary` (via `formatWagerSummary` and `viewerWagerSummary`) to `ExportView` (`internal/web/export.go`) and `SlipView` (`internal/web/slips.go`), and extracted `slipProcessOutcome` to keep `buildSlipPage` within cyclomatic complexity limits.
- Rendered compact `Log wager` / `$10 @ +118 ✎` modal triggers (`hx-get="/slips/{id}/wagers/me"` targeting `#wager-dialog-body`) in `slip-export` (used on pre-kickoff locked slips and inside Live's `<details data-live-secondary>`) and in the `GRADED` header of `slip-panel` (`web/templates/partials.html`).
- Wired `#wager-dialog` open (`htmx:afterSwap` on `#wager-dialog-body` and `wager-prompt` Hx-Trigger), close (`wager-saved` and `[data-close-wager-dialog]`), backdrop click, body cleanup on `close`, and `[data-book-preset]` / `[data-boost-preset]` click handlers in `web/static/app.js`.
- Added coverage in `internal/web/export_test.go` and `internal/web/wagers_test.go` (`TestWagerTriggerOnLockedLiveAndGradedSlips`), and updated `docs/concepts/slips.md` and `docs/reference/routes.md` (`good-vibes docs lint` passes with 0 errors).

### Phase 3: Consolidate the pre-kickoff locked slip into a single unified ticket card

Tasks:

- [x] Restructure `web/templates/slip.html` and `web/templates/partials.html` for `Status == LOCKED && !LiveMode`: move the sibling switcher above the card, omit the `NEXT: Ready to place` banner, render one unified `.ui-slip-card` with hairline dividers for header (`Share` + `⋯` overflow menu containing `Reopen to edit` and `Manage slip`), summary strip (combined odds, compact `Parlay grade`, `Sweat pacing`, and Construction linter rows when present), decluttered member leg rows (hiding pre-kickoff `PENDING` and cross-slip `+ Add`), and the shaded `#slip-export` footer (side-by-side book buttons + `Copy`, placed bar, and timestamp, without duplicate `slip-updated` self-triggers). Update `internal/web/slips_test.go`, `internal/web/next_test.go`, `internal/web/export_test.go`, and `docs/concepts/slips.md`.

Phase totals: 2 checkpoints, 15m31s, $—, 14404941 input / 102544 output / 13628845 cache read / 0 cache write tokens

Checkpoints: task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Restructure `web/templates/slip.html` and `web/templates/partials.html` for…

- Restructured `web/templates/slip.html` and `web/templates/partials.html` for `Status == LOCKED && !LiveMode`, moving `[data-sibling-switcher]` above the unified `.ui-slip-card`, omitting the `NEXT: Ready to place` banner, and organizing the card with hairline dividers.
- Added the `⋯` overflow menu (`[data-slip-overflow]`) in the locked header for `Reopen to edit` (preserving `hx-confirm`) and `Manage slip`, plus the inline summary strip (combined odds, compact `Parlay grade` pill with expandable receipt, `Sweat pacing` pill, and Construction linter rows when present) and decluttered member leg rows (hiding pre-kickoff `PENDING` and cross-slip `+ Add`).
- Embedded `#slip-export` as the shaded bottom footer inside `#slip-panel` via `ExportView.Inline` (populated in `renderPanel` as well as `renderSlip` and `exportView`), rendering side-by-side book buttons + `Copy slip as text` when `AllBooksCombined` is true and omitting duplicate `hx-trigger="slip-updated from:body"` on the inline variant.
- Updated `internal/web/slips_test.go`, `internal/web/next_test.go`, `internal/web/export_test.go`, and `docs/concepts/slips.md`.

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
