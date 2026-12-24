---
slug: unified-live-page
run: 20261224-141635-unified-live-page
outcome: done
generated: 2026-12-24T14:34:33Z
---

# Run summary: unified-live-page

## Outcome

- Status: done
- Branch: unified-live-page
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 5
- Duration: 16m27s
- Cost: $—
- Fresh input tokens: 935390
- Cache read tokens: 12263508
- Cache write tokens: 0
- Output tokens: 119298

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 9669468 | $— |
| gemini-4-neon-medium | 3648728 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 10m59s | 67% |
| Gate checks | 56s | 6% |
| Review | 2m38s | 16% |
| Other | 1m54s | 12% |

## Phases

### Phase 1: Cross-group active slip query and continuous multi-topic SSE stream

Tasks:

- [x] Add `UserSlipRow` and `ActiveSlipsForUser` to `internal/db/slips.go` (joining `group_members` for strict user scoping across all groups and returning group name and member count for active/live-eligible slips) with multi-group isolation tests in `internal/db/slips_test.go`.
- [x] Add `ServeManyOptions` and `ServeMany(w, r, slipIDs, weekIDs, opts)` to `internal/live/stream.go` supporting multi-slip and multi-week hub subscriptions, deduplicated per-live-week `liveTick(0, weekID)` calls, continuous live streaming (`ContinuousLive: true`) with automatic wind-down to idle deadlines once all tracked weeks leave their live window, and clean `Shutdown` teardown, with `-race` tests in `internal/live/stream_test.go`.

Phase totals: 2 checkpoints, 3m43s, $—, 2036629 input / 26383 output / 1856484 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `UserSlipRow` and `ActiveSlipsForUser` to `internal/db/slips.go` (joining…

- Added `UserSlipRow` (`Slip`, `GroupName`, `GroupMemberCount`) and `Store.ActiveSlipsForUser(ctx, userID)` in `internal/db/slips.go`.
- Joined `group_members` on `user_id` for strict cross-group scoping, selected `OPEN`/`LOCKED` slips plus `GRADED` slips that still have a leg tied to a `LIVE` or `SCHEDULED` game, and batch-hydrated custom-scope `GameIDs`.
- Added `TestActiveSlipsForUserIsolationAndEligibility` in `internal/db/slips_test.go` covering multi-group member counts, unjoined-group isolation, early-bust `GRADED` eligibility, settled `GRADED` exclusion, custom `GameIDs` hydration, and empty results.
- Verified `go test -short -race ./internal/db -run TestActiveSlipsForUserIsolationAndEligibility` passes.

### Task 2: Add `ServeManyOptions` and `ServeMany(w, r, slipIDs, weekIDs, opts)` to…

- Added `ServeManyOptions` (`ContinuousLive bool`) and `Stream.ServeMany(w, r, slipIDs, weekIDs, opts)` in `internal/live/stream.go`.
- Deduplicated `slipIDs` and `weekIDs`, emitting `live-state` (`{"live":false,"deadlineSec":0}`) and `bye` immediately when both slices are empty.
- Added `subscribeTopics` fan-in helper (zero extra goroutines for 0 or 1 topic; `stop` channel + `sync.WaitGroup` + `unsub` cleanup for multiple topics) and `liveWeeks` deduplicated live-week filter.
- Implemented `ContinuousLive: true` streaming without the 15-minute live cutoff, running `liveTick(0, weekID)` once per live week on connect and on each tick, and winding down to `live-state` (`{"live":false,"deadlineSec":180}`) with 3-minute idle and 15-minute hard-cap deadlines when all weeks leave their live window (checked on `liveTick`, or on `ping` if no `liveTick` is configured).
- Added `-race` tests in `internal/live/stream_test.go` covering multi-topic fan-in, continuous live ticks, live-to-idle wind-down (idle deadline and hard cap), non-continuous live deadline, empty inputs, client disconnect, and `Shutdown`, and verified `go test -short -race -v ./internal/live/...` passes.

### Phase 2: Unified Live page, Versus & chart support, bottom nav, and docs

Tasks:

- [x] Add `TabLive` (`Live` -> `/live`) to `internal/web/page.go` (updating `internal/web/page_test.go` and keeping the six-tab bottom bar scannable at 375px in `web/templates/layout.html`), add optional `SlipID` prefixing to game-header `data-live-key` attributes in `web/templates/partials.html`, and implement `GET /live`, `GET /live/panel`, and `GET /live/events` in `internal/web/live.go` (wired in `internal/web/routes.go`) with `web/templates/live.html` covering Co-Op/Single-Player live cards (with Hit chance chart and sparklines), revealed Versus cards (House-anchored leaderboard + viewer's live games / DNS fallback), upcoming locked and pre-reveal Versus cards, empty state, and handler/privacy tests in `internal/web/live_test.go`.
- [x] Update `docs/concepts/live-updates.md`, `docs/concepts/groups.md`, `docs/concepts/slips.md`, and `docs/reference/routes.md` to document the cross-group `/live` page, `/live/events` multi-slip stream, and continuous live-window streaming with idle wind-down.

Phase totals: 3 checkpoints, 12m12s, $—, 10989174 input / 89778 output / 10275401 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `TabLive` (`Live` -> `/live`) to `internal/web/page.go` (updating…

- Added `TabLive` (`Live` -> `/live`) to `navTabs` in `internal/web/page.go`, updated `internal/web/page_test.go` for the 6-tab bar, and tightened the bottom-bar link classes in `web/templates/layout.html` so six tabs stay single-line at 375px.
- Added optional `SlipID` prefixing to `score:`, `clock:`, and `situation:` `data-live-key` attributes in `live-game-header` inside `web/templates/partials.html`.
- Implemented `GET /live`, `GET /live/panel`, and `GET /live/events` in `internal/web/live.go` (wired in `internal/web/routes.go` and `internal/web/render.go`), using `ActiveSlipsForUser`, batched legs/games/snapshots, `slips.IsVersusRevealed`, `buildVersusBoard`, `slipLiveView`, `slipChartView`, `buildLiveGames`, and `Stream.ServeMany` with `ContinuousLive: true`.
- Added `web/templates/live.html` and the `live-panel` partial in `web/templates/partials.html` covering Co-Op/Single-Player live cards (with Hit chance chart and sparklines), revealed Versus cards (House-anchored leaderboard + viewer's own live games / DNS note), upcoming locked and pre-reveal Versus cards, and empty state.
- Added `-race` handler and privacy tests in `internal/web/live_test.go` and updated `internal/web/render_test.go`'s minimal template fixture to include `live.html`.

### Task 4: Update `docs/concepts/live-updates.md`, `docs/concepts/groups.md`…

- Updated `docs/concepts/live-updates.md` with the `/live/events` overview diagram, `ServeMany` behavior (deduplicated topics, empty `live-state` + `bye`, continuous live window with live-to-idle wind-down), `/live` client wiring, and slip-scoped `data-live-key` headers, trimming redundant code spans to stay under the concept span budget.
- Updated `docs/concepts/groups.md` to document `/live` as the cross-group view scoped via `group_members` (`ActiveSlipsForUser`) and note that opening a slip switches `pc_group`.
- Updated `docs/concepts/slips.md` to add the cross-group Live page summary covering Co-Op, Single-Player, revealed Versus (House-anchored leaderboard plus viewer's own live games or DNS fallback), and upcoming locked/pre-reveal cards.
- Updated `docs/reference/routes.md` with `GET /live`, `GET /live/panel`, `GET /live/events`, the six-tab bottom bar, and the continuous live-state/bye SSE contract.
- Verified `good-vibes docs lint` passes with 0 errors.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
