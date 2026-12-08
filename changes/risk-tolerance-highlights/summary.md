---
slug: risk-tolerance-highlights
run: 20261208-230755-risk-tolerance-highlights
outcome: done
generated: 2026-12-08T23:35:10Z
---

# Run summary: risk-tolerance-highlights

## Outcome

- Status: done
- Branch: risk-tolerance-highlights
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 2 of 2
- Phases: 2
- Checkpoints: 3
- Duration: 12m46s
- Cost: $—
- Fresh input tokens: 591735
- Cache read tokens: 5431290
- Cache write tokens: 0
- Output tokens: 83705

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 4947979 | $— |
| gemini-4-neon-medium | 1158751 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 9m42s | 76% |
| Gate checks | 2s | 0% |
| Review | 1m56s | 15% |
| Other | 1m6s | 9% |

## Phases

### Phase 1: Add risk-tolerance modes to `board.SelectHighlights`

Tasks:

- [x] Add `board.RiskMode` (`RiskBalanced`, `RiskSafe`, `RiskLongshot`), `ParseRiskMode`, and `HighlightOptions.RiskMode` in `internal/board/highlights.go`, implementing Safe (higher Hit chance, `Fair Price` fallback, never `Rip Off`, 2-leg combo cap), Balanced (existing default), and Longshot (longer-payout `Good Price` pool) across both standalone and `SlipLegs` fit paths, with unit and latency tests in `internal/board/highlights_test.go`.

Phase totals: 1 checkpoints, 2m46s, $—, 1489485 input / 22293 output / 1375558 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `board.RiskMode` (`RiskBalanced`, `RiskSafe`, `RiskLongshot`), `ParseRiskMode`, and…

- Added `RiskMode` (`RiskBalanced`, `RiskSafe`, `RiskLongshot`), `ParseRiskMode`, and `HighlightOptions.RiskMode` in `internal/board/highlights.go`.
- Implemented Safe mode (prefers `Good Price` with `Hit.Prob >= 0.55`, widens to `>= 0.45` and `Fair Price` fallback, never admits `PriceTagRipOff`, and caps combos at 2 legs), Balanced mode (existing default), and Longshot mode (`Good Price` with `Hit.Prob <= 0.40`, widening to `< 0.50`) across both standalone and `SlipLegs` fit paths.
- Updated `internal/board/highlights_fit_internal_test.go` for the `selectTopFitLegs` signature and added unit and full-slate fit latency tests for all three modes in `internal/board/highlights_test.go`.

### Phase 2: Wire risk-tolerance toggle into slip and pick-board highlights

Tasks:

- [x] Thread `?risk=` (and optional `&game=`) through `GET /slips/{id}/highlights` in `internal/web/slips.go` and `internal/web/pick.go`, render the phone-first **Safe / Balanced / Longshot** segmented toggle in `web/templates/partials.html` (`highlights-strip`) preserving the selected mode across `board-updated` refreshes, and add handler tests in `internal/web/slips_test.go` and `internal/web/pick_test.go`. Update `docs/concepts/analyzer.md` to document the risk-tolerance modes.

Phase totals: 2 checkpoints, 9m29s, $—, 4409572 input / 58560 output / 3964453 cache read / 0 cache write tokens

Checkpoints: task-2, final Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Thread `?risk=` (and optional `&game=`) through `GET /slips/{id}/highlights` in…

- Extended `HighlightsView` and `GET /slips/{id}/highlights` in `internal/web/slips.go` and `internal/web/pick.go` to parse `?risk=` via `board.ParseRiskMode` and handle optional `&game=` for pick-board game detail highlights.
- Updated `highlights-strip` and `#slip-highlights` in `web/templates/partials.html` with a phone-first **Safe / Balanced / Longshot** segmented toggle, mode-specific subtitles, empty-mode fallback text, and `outerHTML` swap targets that preserve the selected `?risk=` parameter across `board-updated` refreshes.
- Added handler tests `TestSlipHighlightsRiskModes` in `internal/web/slips_test.go` and `TestPickGameHighlightsRiskModeEndpoint` in `internal/web/pick_test.go`.
- Documented the Safe, Balanced, and Longshot highlight modes and `?risk=` endpoint behavior in `docs/concepts/analyzer.md`.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
