---
slug: live-timeline-play-impact
run: 20261206-052158-live-timeline-play-impact
outcome: done
generated: 2026-12-06T05:37:42Z
---

# Run summary: live-timeline-play-impact

## Outcome

- Status: done
- Branch: live-timeline-play-impact
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 2
- Checkpoints: 5
- Duration: 14m55s
- Cost: $—
- Fresh input tokens: 1028962
- Cache read tokens: 11468131
- Cache write tokens: 0
- Output tokens: 144041

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 7981308 | $— |
| gemini-4-neon-medium | 4659826 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 9m37s | 64% |
| Gate checks | 3s | 0% |
| Review | 4m1s | 27% |
| Other | 1m14s | 8% |

## Phases

### Phase 1: Parlay-aware play impact evaluation in progress engine

Tasks:

- [x] Extend `NotablePlay` and `NotablePlaysForLegs` in `internal/progress/plays.go` to collect all matching legs per play, compute per-leg `PlayLegImpact` (`Sentiment`, `Selection`, `Summary`) across `SPREAD`, `ML`, `TOTAL`, `TEAM_TOTAL` (scoped to backed team), and player prop markets (`OVER`/`UNDER`/`ANYTIME_TD`), and aggregate net `PlaySentiment` (`helps`, `hurts`, `mixed`, `neutral`) with table-driven tests in `internal/progress/plays_test.go`.

Phase totals: 1 checkpoints, 2m25s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Extend `NotablePlay` and `NotablePlaysForLegs` in `internal/progress/plays.go` to…

- Added `PlaySentiment` (`helps`, `hurts`, `mixed`, `neutral`) and `PlayLegImpact` (`LegID`, `Selection`, `Sentiment`, `Summary`) types and extended `NotablePlay` with `Sentiment` and `Impacts` in `internal/progress/plays.go`.
- Updated `NotablePlaysForLegs` and `buildLegPlayMatchers` to evaluate every matching leg per play instead of short-circuiting on the first match, normalizing leg sides (`OVER`, `UNDER`, `YES`/`NO` for `ANYTIME_TD`, default `OVER` for player props) and resolving backed team abbreviations from `leg.Team`, `leg.Selection`, or matched box-score players.
- Scoped `TEAM_TOTAL` matchers to the backed team when known, extended player-prop matching to include turnovers and negative-yard plays, and implemented deterministic per-market impact rules and net `aggregateSentiment`.
- Added table-driven unit tests in `internal/progress/plays_test.go` covering `SPREAD`, `ML`, `TOTAL`, `TEAM_TOTAL`, player props (`PASS_YDS`, `RUSH_YDS`, `RECEPTIONS`, `PASS_TDS`, `ANYTIME_TD`, `KICKER_PTS`), multi-leg mixed/aligned plays, and missing team/side neutral fallbacks.

### Phase 2: Parlay-accurate view models, interactive timeline popovers, and docs

Tasks:

- [x] Update `NotablePlayView` and `gameNotablePlays` in `internal/web/slips.go` to carry `Sentiment`, semantic `DotClass`/`TextClass`, and `Impacts`, and update `live-game-progress-bar` and `live-game-plays` in `web/templates/partials.html` (used by both live slip and share views) to render interactive `button[data-play-marker]` dots with server-rendered impact popovers and parlay-accurate coloring, with unit and rendered-HTML tests in `internal/web/slips_unit_test.go` and `internal/web/slips_test.go`.
- [x] Add the delegated timeline dot popover controller in `web/static/app.js` (and any needed styles in `web/tailwind/input.css`, rebuilt via `go generate ./...`) supporting desktop hover/focus, phone tap toggle, Escape and outside-tap dismissal, and horizontal viewport clamping, with static assertions in `internal/web/static_test.go`, and update `docs/concepts/slips.md` to document parlay-aware timeline coloring and play impact popovers.

Phase totals: 4 checkpoints, 12m6s, $—, 11315208 input / 133391 output / 10387178 cache read / 0 cache write tokens

Checkpoints: task-2, task-3, phase-2-review-2, final Review fixes: 1 Integration checks: 0

#### Done

### Task 2: Update `NotablePlayView` and `gameNotablePlays` in `internal/web/slips.go` to carry…

The worker wrote no notes.

### Task 3: Add the delegated timeline dot popover controller in `web/static/app.js` (and any…

- Added the delegated timeline play popover controller in `web/static/app.js` with desktop `pointerover`/`pointerout` (`pointerType === "mouse"`) and `focusin`/`focusout` previewing, click/tap pin toggling, outside-tap (`pointerdown`) and `Escape` dismissal, `htmx:beforeSwap` cleanup, and horizontal clamping (`clampPlayPopover`) within the game card and viewport.
- Added `[data-play-marker-wrap][data-play-open="true"]` stacking (`z-index: 30`) in `web/tailwind/input.css` and rebuilt `web/static/app.css` via `good-vibes verify generate`.
- Added static assertions in `internal/web/static_test.go` (`TestAppJSControlsTimelinePlayPopovers`, `TestStaticCSSStacksOpenPlayPopovers`).
- Updated `docs/concepts/slips.md` under Live progress to document parlay-aware dot/row coloring and interactive viewport-clamped play impact popovers.

### Phase review fix

- Removed `overflow-hidden` from the `data-live-game` `<section>` cards in both the slip panel and public share views in `web/templates/partials.html` so upward-opening `[data-play-popover]` cards are not clipped.
- Added an assertion in `TestSlipLivePlayMarkersPopoverAndParlayColors` in `internal/web/slips_test.go` verifying that rendered live game cards on both slip panel and share views omit `overflow-hidden`.
- Verified `generate`, `lint`, and `test` gates pass via `good-vibes verify`.

## Final gate

- Rounds used: 0; verify failures: 1
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
