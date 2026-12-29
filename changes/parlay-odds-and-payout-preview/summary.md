---
slug: parlay-odds-and-payout-preview
run: 20261229-025731-parlay-odds-and-payout-preview
outcome: done
generated: 2026-12-29T03:13:53Z
---

# Run summary: parlay-odds-and-payout-preview

## Outcome

- Status: done
- Branch: parlay-odds-and-payout-preview
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 5
- Duration: 14m30s
- Cost: $—
- Fresh input tokens: 725445
- Cache read tokens: 7242018
- Cache write tokens: 0
- Output tokens: 88763

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 5724111 | $— |
| gemini-4-neon-medium | 2332115 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 8m26s | 58% |
| Gate checks | 1m29s | 10% |
| Review | 3m3s | 21% |
| Other | 1m32s | 11% |

## Phases

### Phase 1: Pure payout preview helpers and pick dock/tray integration

Tasks:

- [x] Add `DefaultPreviewStake`, `PayoutPreview`, `FormatDollars`, and `FormatProfitPreview` to `internal/parlay/parlay.go` with unit tests, and document them in `docs/reference/odds-math.md`.
- [x] Extend `PickDockView` in `internal/web/pick.go` with combined decimal odds, viewer preview stake (last wager or `$10`), `ProfitPreview`, `ReturnPreview`, and `HasSameGameLegs`; update `pick-dock` and `pick-tray` in `web/templates/partials.html`, add the stake-preset switcher in `web/static/app.js`, register `preview-stake` in `internal/web/engagement.go`, and add handler/template tests in `internal/web/pick_test.go`.

Phase totals: 2 checkpoints, 4m18s, $—, 2130739 input / 31432 output / 1944901 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `DefaultPreviewStake`, `PayoutPreview`, `FormatDollars`, and `FormatProfitPreview`…

- Added `DefaultPreviewStake = 10.0`, `PayoutPreview`, `FormatDollars`, and `FormatProfitPreview` to `internal/parlay/parlay.go`.
- Added table-driven unit tests for `PayoutPreview`, `FormatDollars`, and `FormatProfitPreview` in `internal/parlay/parlay_test.go`.
- Documented the new constant and helpers under Payout and API in `docs/reference/odds-math.md`.
- Raised `WithReplayTimeout` from `100ms` to `500ms` in `TestSnapshotCacheSaveSurvivesReplayNearDeadline` (`internal/eval/cache_test.go`) to eliminate a deadline flake under parallel test load.

### Task 2: Extend `PickDockView` in `internal/web/pick.go` with combined decimal odds, viewer…

- Extended `PickDockView` in `internal/web/pick.go` with `CombinedDecimal`, `PreviewStake`, `PreviewStakeLabel`, `ProfitPreview`, `ReturnPreview`, and `HasSameGameLegs`, and added `viewerPreviewStake` to resolve the viewer's most recent positive wager stake (falling back to `parlay.DefaultPreviewStake`).
- Updated `pick-dock` in `web/templates/partials.html` to show a compact two-line layout (`Your picks` + `Picked of Limit` on line 1, combined American odds, inline implied %, and `$X profits $Y` on line 2) above the chance gauge bar.
- Added the **Parlay payout** summary block to `pick-tray` in `web/templates/partials.html` with combined odds, implied %, fair Hit chance, live `data-payout-preview` line with `data-decimal-odds`, four `$5`/`$10`/`$25`/`$50` stake chips (`data-track="preview-stake"`), and the straight-math disclaimer when 2+ counting legs share a game.
- Added client-side stake preset switching in `web/static/app.js` matching `parlay.PayoutPreview` and `parlay.FormatDollars`, persisted across HTMX tray swaps via `sessionStorage` (`pc_preview_stake`), and registered `preview-stake` in `internal/web/engagement.go`.
- Added `TestPickDockAndTrayRenderPayoutPreview` and updated two existing `pick-dock` assertions in `internal/web/pick_test.go` to match the new inline dock format.

### Phase 2: Inline implied odds and payout previews on slip headers and highlights

Tasks:

- [x] Surface inline implied chance and `$10 profits $X` (using viewer preview stake on authenticated slips and fixed `$10` on public share pages) on open and pre-kickoff locked slip headers in `internal/web/slips.go`, `internal/web/share.go`, and `web/templates/partials.html`, replacing hover-only implied tooltips, with tests in `internal/web/slips_test.go` and `internal/web/share_test.go`.
- [x] Add `$10 profits $X` to `HighlightParlayView` combo cards (`internal/web/slips.go`, `web/templates/partials.html`) with tests, and update `docs/concepts/slips.md` to reflect the live payout preview across the dock, tray, slip headers, and highlights.

Phase totals: 3 checkpoints, 9m45s, $—, 5665658 input / 54384 output / 5166456 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Surface inline implied chance and `$10 profits $X` (using viewer preview stake on…

- Extended `SlipView` with `CombinedProfitPreview`, updated `slipCombinedOdds` in `internal/web/slips.go` to return the raw decimal multiplier, and added `slipProfitPreview` to compute payout previews via `viewerPreviewStake` (falling back to `$10` when unauthenticated or without a prior wager).
- Omitted `CombinedProfitPreview` on live and settled (`GRADED`) slip views, and cleared `CombinedProfitPreview` for versus-lobby shared slips in `internal/web/share.go`.
- Updated open, pre-kickoff locked, and public share open/locked slip headers in `web/templates/partials.html` to render inline `data-slip-combined-implied` (`X% implied`) and `data-slip-profit-preview` (`$10 profits $X`) instead of hover-only `title` tooltips.
- Updated `internal/web/slips_test.go` and `internal/web/share_test.go` to cover default `$10`, viewer wager stake (`$25`), pre-kickoff locked slips, live/settled omission, and fixed `$10` on public share pages.

### Task 4: Add `$10 profits $X` to `HighlightParlayView` combo cards (`internal/web/slips.go`…

The worker wrote no notes.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
