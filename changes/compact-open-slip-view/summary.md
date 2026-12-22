---
slug: compact-open-slip-view
run: 20261222-003723-compact-open-slip-view
outcome: done
generated: 2026-12-22T00:55:58Z
---

# Run summary: compact-open-slip-view

## Outcome

- Status: done
- Branch: compact-open-slip-view
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 3
- Checkpoints: 5
- Duration: 17m4s
- Cost: $—
- Fresh input tokens: 935470
- Cache read tokens: 10905328
- Cache write tokens: 0
- Output tokens: 143620

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 7183214 | $— |
| gemini-4-neon-medium | 4801204 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 10m20s | 60% |
| Gate checks | 48s | 5% |
| Review | 2m31s | 15% |
| Other | 3m25s | 20% |

## Phases

### Phase 1: Remove per-slip risk-vibe voting

Tasks:

- [x] Remove `POST /slips/{id}/risk-vote`, `voteSlipRisk`, `RiskVoteView`, and `data-risk-vote` template blocks from `internal/web/slips.go`, `internal/web/pick.go`, and `web/templates/partials.html`, defaulting highlights and board detail to `analyzer.RiskModeBalanced` when `?risk=` is omitted; remove unused risk-vote methods in `internal/slips/` and `internal/db/risk_votes.go` (leaving the SQLite migration table inert); update tests and `docs/concepts/slips.md` and `docs/reference/routes.md`.

Phase totals: 1 checkpoints, 2m39s, $—, 1723277 input / 19878 output / 1608033 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Remove `POST /slips/{id}/risk-vote`, `voteSlipRisk`, `RiskVoteView`, and…

- Removed the `POST /slips/{id}/risk-vote` route, `voteSlipRisk` handler, `RiskVoteView`, `RiskVoteOption`, `loadRiskVoteView`, `buildRiskVoteView`, `riskModeLabel`, and `slips.ErrInvalidRiskMode` error registration from `internal/web/slips.go`, and removed the `data-risk-vote` blocks from both `OPEN` and `LOCKED` branches in `web/templates/partials.html`.
- Defaulted `riskMode` to `board.RiskBalanced` in `internal/web/slips.go` (slip highlights when `?risk=` is omitted) and `internal/web/pick.go` (game detail highlights), preserving explicit `?risk=` overrides.
- Deleted `SetRiskVote`, `ResolveRiskPosture`, `RiskPosture`, `ErrInvalidRiskMode`, and `DeleteUserRiskVotesForSlip` calls from `internal/slips/rules.go` and `internal/slips/manage.go`; deleted `internal/db/risk_votes.go`, `internal/db/risk_votes_test.go`, and `internal/slips/risk_votes_test.go` while leaving the SQLite `slip_risk_votes` table inert.
- Updated `internal/slips/manage_test.go`, `internal/web/slips_test.go` (`TestSlipRiskVoteRemovedAndHighlightsDefaultToBalanced`), and `internal/web/pick_test.go` (`TestPickBoardGameDetailDefaultsToBalancedRisk`).
- Updated `docs/concepts/slips.md` (including trimming redundant code spans to stay within the `budget-spans` lint cap) and `docs/reference/routes.md`.

### Phase 2: Replace quadrant SVG with compact horizontal hit-chance staircase

Tasks:

- [x] Replace `SlipQuadrantView`, `SlipQuadrantDot`, and SVG geometry in `internal/web/review.go` with `SlipCompoundingView` and `CompoundingBarView` (proportional bar widths clamped to `[4, 100]`, labels, current-leg marker, vig note, takeaway, and dock summary fields), remove `QuadrantIndex` and `ShowLegBars` from `internal/web/slips.go` and `internal/web/pick.go`, and update `internal/web/review_test.go`.
- [x] Replace `slip-quadrant-card` and `leg-chance-bars` in `web/templates/partials.html` with `slip-compounding-card` (Tight Staircase horizontal stacked bars + vig note + takeaway) across open slips, pre-kickoff locked slips, and `pick-tray`; update `pick-dock` to read `.Breakdown`; update `internal/web/pick_test.go`, `internal/web/slips_test.go`, `docs/concepts/analyzer.md`, and `docs/concepts/slips.md`.

Phase totals: 2 checkpoints, 3m35s, $—, 1283551 input / 45211 output / 1130193 cache read / 0 cache write tokens

Checkpoints: task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Replace `SlipQuadrantView`, `SlipQuadrantDot`, and SVG geometry in…

- Replaced `SlipQuadrantView`, `SlipQuadrantDot`, `newSlipQuadrantView`, and the inline-SVG quadrant constants/geometry (`nudgeQuadrantDots`, `quadrantX`, `quadrantY`, `clampUnitProb`) in `internal/web/review.go` with `SlipCompoundingView`, `CompoundingBarView`, and `newSlipCompoundingView` (clamping `WidthPct` to `[4, 100]`, formatting `"1 leg"` / `"N legs"`, carrying `VigNote`, `Takeaway`, and all `pick-dock` summary fields).
- Replaced `Quadrant` and `ShowLegBars` with `Breakdown` (`SlipCompoundingView`) and removed `QuadrantIndex` in `internal/web/slips.go` and `internal/web/pick.go`, simplifying `attachSlipQuadrant` into `buildSlipCompounding`.
- Updated `internal/web/review_test.go` to test `newSlipCompoundingView` for empty input, 1-leg output, 6-leg width clamping (`[4, 100]`), `Current` flag, `VigNote`, `Takeaway`, and dock summary fields.
- Replaced `slip-quadrant-card` and `leg-chance-bars` with `slip-compounding-card` (horizontal Tight Staircase bars), removed `QuadrantIndex` badges, and updated `pick-dock` to read `.Breakdown` in `web/templates/partials.html`, with matching test updates in `internal/web/pick_test.go` and `internal/web/slips_test.go`.

### Task 3: Replace `slip-quadrant-card` and `leg-chance-bars` in `web/templates/partials.html`…

- Verified `slip-compounding-card` and `pick-dock` `.Breakdown` wiring in `web/templates/partials.html` along with matching assertions in `internal/web/pick_test.go` and `internal/web/slips_test.go` (already updated in Task 2).
- Replaced `shrink-0` with `min-w-[4px]` on the staircase bar element in `web/templates/partials.html` so wide bars (`75%+`) shrink instead of pushing the tip percentage and `← now` label past the right edge on narrow phone viewports.
- Updated `docs/concepts/analyzer.md` to replace quadrant SVG, numbered badge, and Hit/Payout mini-bar descriptions with the **Hit chance by legs** staircase across slip panel and pick tray, and updated the stale risk-vote default note to state omitted `risk` defaults to **Balanced**.
- Updated `docs/concepts/slips.md` to replace quadrant SVG, numbered badge, and Hit/Payout bar descriptions with the **Hit chance by legs** staircase on the hub and pick tray.
- Verified `good-vibes docs lint` passes with 0 errors and targeted `internal/web` tests pass (`go test -short ./internal/web -run 'TestPickTray|TestPickDock|TestSlipPanelQuadrant|TestSlipRiskVoteRemoved'`).

### Phase 3: Unify open slip screen into picks-first ticket card

Tasks:

- [x] Restructure the `OPEN` branch of `slip-panel` in `web/templates/partials.html` into a unified `.ui-slip-card`: compact header (`Name`, `ScopeBadge`, `Share`, `⋯` menu with `+ New slip` and `Manage slip`, combined odds + hit % + pick count, `slip-review-tags`; no `OPEN` pill or `Log wager`), slim inline `data-next-strip` (title, deadline, primary CTA, nudge buttons), member pick sections with `PENDING` hidden on ungraded open legs, and `slip-compounding-card` in the ticket footer; place slump nudge and `#slip-highlights` below the ticket card; update `internal/web/slips_test.go` and `docs/concepts/slips.md`.

Phase totals: 2 checkpoints, 10m25s, $—, 8700630 input / 75858 output / 8069333 cache read / 0 cache write tokens

Checkpoints: task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Restructure the `OPEN` branch of `slip-panel` in `web/templates/partials.html` into a…

- Split the `GRADED` and `OPEN` branches of `slip-panel` in `web/templates/partials.html` so `GRADED` stays unchanged while `OPEN` renders a single unified `.ui-slip-card` ticket (compact header with scope badge, Share, `⋯` overflow menu for `+ New slip` and `Manage slip`, one subtitle line with combined odds + hit chance + pick count, and `slip-review-tags`; no `OPEN` pill or `Log wager` button).
- Replaced the standalone `.ui-next-card` on `OPEN` slips with a slim inline `data-next-strip` (title, deadline, detail for `closed`/`join` states, primary CTA, and nudge buttons).
- Hid `PENDING` result pills and grading menus on ungraded `OPEN` legs (matching `LOCKED`), kept conditional live progress hero and per-leg live progress blocks for open slips with started games, moved `slip-compounding-card` into the ticket card footer with `border-t border-line`, and moved slump nudges and `#slip-highlights` below the ticket card.
- Removed `border-b border-line` from `slip-compounding-card` and wrapped each caller (`LOCKED`, `OPEN`, and `pick-tray`) with the appropriate edge hairline (`border-t` or `border-b`) to avoid double borders.
- Updated `internal/web/slips_test.go` (`TestSlipPageShowsTheSlip`, `TestLegResultMenuGradesALeg`, and added `TestOpenSlipUnifiedTicketCard`) and `docs/concepts/slips.md`; regenerated `web/static/app.css`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
