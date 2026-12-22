---
slug: sweat-autopsy-weekly-recap
run: 20261222-184041-sweat-autopsy-weekly-recap
outcome: done
generated: 2026-12-22T19:02:13Z
---

# Run summary: sweat-autopsy-weekly-recap

## Outcome

- Status: done
- Branch: sweat-autopsy-weekly-recap
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 3
- Checkpoints: 8
- Duration: 20m34s
- Cost: $—
- Fresh input tokens: 1194008
- Cache read tokens: 13287874
- Cache write tokens: 0
- Output tokens: 155306

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 11396769 | $— |
| gemini-4-neon-medium | 3240419 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 14m44s | 72% |
| Gate checks | 1m46s | 9% |
| Review | 2m47s | 14% |
| Other | 1m17s | 6% |

## Phases

### Phase 1: Sweat Autopsy builder and settled slip display

Tasks:

- [x] Implement pure `progress.BuildSweatAutopsy` in `internal/progress/autopsy.go` with unit tests covering `WON`/`LOST` peak/trough extraction, biggest swing with play notes, sole-killer and clutch-leg attribution, snapshot-free degradation, and non-settled/push suppression.
- [x] Wire `Autopsy` into settled Co-Op/Single-Player views in `internal/web/slips.go` and `internal/web/share.go`, render the phone-first `#slip-autopsy` card on settled `/slips/{id}`, `#slip-share-card`, and `/s/{token}` with handler tests, and document **Sweat Autopsy** in `GLOSSARY.md` and `docs/concepts/slips.md`.

Phase totals: 2 checkpoints, 4m24s, $—, 3003400 input / 37686 output / 2786822 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Implement pure `progress.BuildSweatAutopsy` in `internal/progress/autopsy.go` with unit…

- Implemented `progress.SweatAutopsy` and pure `progress.BuildSweatAutopsy` in `internal/progress/autopsy.go`.
- Filtered combined slip snapshots (`LegID == nil`), sorted chronologically by `(RecordedAt, ID)`, extracted live peaks/troughs (falling back to non-terminal rows when no `LIVE` point exists), and found the largest directional swing (`>= 500 bps`) with fallback to the largest absolute step.
- Added deciding-leg attribution: `Sole killer` (single lost leg, with `SoleKillerUserID`), `Legs missed` (multiple lost legs), and `Clutch leg` (longest-odds winning leg, tiebreaking by lowest `Leg.ID`).
- Added deterministic sharp-friend headlines and graceful zero-snapshot degradation while suppressing non-graded, `PUSH`, Versus, and empty slips.
- Added unit tests in `internal/progress/autopsy_test.go` covering suppression, `LOST` peak/swing/sole-killer, multi-loser `LOST`, `WON` survival dip and clutch-leg tiebreak, wire-to-wire `WON` with swing fallback, and zero-snapshot degradation.

### Task 2: Wire `Autopsy` into settled Co-Op/Single-Player views in `internal/web/slips.go` and…

- Added `Autopsy progress.SweatAutopsy` to `SlipView` and refactored `loadSlipCharts` into `loadSlipChartsAndAutopsy` (returning `slipSnapshotArtifacts`) in `internal/web/slips.go` so `LiveProbSnapshotsForSlip` runs once for both charts and settled non-Versus `WON`/`LOST` autopsies while keeping `buildSlipPage` under the gocyclo threshold.
- Added the phone-first `slip-autopsy` partial in `web/templates/partials.html` (peak/dip Hit chance, biggest swing and play note when snapshots exist, deciding leg/owner/odds, no personal wagers or admin controls) and rendered it below the hero card in `slip-panel` (`#slip-autopsy`) and `slip-share-view` (`data-slip-autopsy`, covering `#slip-share-card` and public `/s/{token}` without duplicate DOM IDs).
- Added handler tests in `internal/web/share_test.go` (`TestSweatAutopsyOnSettledAndSharedSlips`) verifying snapshot-backed `LOST` sole-killer autopsy rendering, wager omission on `#slip-share-card` and `/s/{token}`, snapshot-free `WON` degradation, and `PUSH` suppression.
- Documented **Sweat Autopsy** in `GLOSSARY.md` and `docs/concepts/slips.md`.

### Phase 2: Cross-mode Weekly Club Recap service, superlatives, and route

Tasks:

- [x] Add `LiveProbSnapshotsForSlips` in `internal/db/live_prob_snapshots.go` and `SettledWeeksForGroup` in `internal/db/record.go` with SQLite tests verifying ordering, empty-slice safety, and strict group scoping.
- [x] Implement pure `record.BuildWeeklyRecap` (Co-Op, Versus, and Pick-Em rollups plus deterministic Weekly Superlatives) in `internal/record/recap.go` and `Service.LoadWeeklyRecap` in `internal/record/service.go`, with unit and service tests covering award thresholds, ties, missing snapshots, and empty modes.
- [x] Mount authenticated `GET /recap` (`?week=`) in `internal/web/recap.go` and `web/templates/recap.html`, add entry links on `/groups/{id}/week` and `/record` when settled weeks exist, verify auth/group isolation and zero metered sync in handler tests, and update `docs/concepts/record-book.md`, `docs/reference/routes.md`, and `GLOSSARY.md`.

Phase totals: 3 checkpoints, 7m8s, $—, 5540908 input / 61823 output / 5176309 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `LiveProbSnapshotsForSlips` in `internal/db/live_prob_snapshots.go` and…

- Added `Store.LiveProbSnapshotsForSlips` in `internal/db/live_prob_snapshots.go` using a parameterized `IN (...)` query ordered by `(slip_id ASC, recorded_at ASC, id ASC)`, returning an empty non-nil map for empty/nil input.
- Extracted `scanLiveProbSnapshot` so `LiveProbSnapshotsForSlip` and `LiveProbSnapshotsForSlips` share the same row-scanning logic.
- Added `Store.SettledWeeksForGroup` in `internal/db/record.go` returning weeks (newest first) that have at least one `GRADED` slip (Co-Op or Versus) or at least one decided `pickem_picks` row (`WON`, `LOST`, or `PUSH`) for `groupID`.
- Added SQLite tests in `internal/db/live_prob_snapshots_test.go` and `internal/db/record_test.go` covering empty-slice safety, per-slip chronological ordering, cross-mode/Pick-Em coverage, deduplication, and strict group scoping.

### Task 4: Implement pure `record.BuildWeeklyRecap` (Co-Op, Versus, and Pick-Em rollups plus…

- Added pure `record.BuildWeeklyRecap` in `internal/record/recap.go` with Co-Op, Versus, and Pick-Em rollups plus the five deterministic Weekly Superlatives (`Weekly MVP`, `Cardiologist's Nightmare`, `Brutal Beat`, `Terrorist of the Week`, and `House Slayer`).
- Added `Service.LoadWeeklyRecap` in `internal/record/service.go` using `SettledWeeksForGroup`, `SlipsWithLegsForWeek`, `LiveProbSnapshotsForSlips`, `PickEmPicksForGroupWeek`, season user loaders, and cached replay grades with zero metered syncs.
- Kept Co-Op/Versus award boundaries explicit: `Terrorist of the Week`, `Cardiologist's Nightmare`, and `Brutal Beat` inspect Co-Op slips only; `House Slayer` inspects winning Versus tickets only; `Weekly MVP` spans decided Co-Op + Versus legs with exact integer Hit% cross-multiplication and the `+120` fallback.
- Added unit tests in `internal/record/recap_test.go` and service integration tests in `internal/record/service_test.go` covering all modes, award thresholds, ties, missing snapshots, empty modes, departed member names, and cross-group week isolation.

### Task 5: Mount authenticated `GET /recap` (`?week=`) in `internal/web/recap.go` and…

- Mounted authenticated `GET /recap` (`?week=`) in `internal/web/recap.go` (registered in `internal/web/slips.go`, `internal/web/render.go`, and `internal/web/render_test.go`) backed by `record.Service.LoadWeeklyRecap`.
- Added phone-first `web/templates/recap.html` rendering week switcher, Co-Op/Versus/Pick-Em score strips, Weekly Superlatives cards, settled Co-Op slips with inline Sweat Autopsy, and Versus match rows without personal dollar wagers or admin controls.
- Added slim `"Week N Recap →"` entry links (`data-recap-link`) on `/groups/{id}/week` (`internal/web/home.go`, `web/templates/week.html`) and `/record` (`internal/web/record.go`, `web/templates/record.html`) whenever settled weeks exist.
- Added `internal/web/recap_test.go` covering empty state, invalid `?week=`, no active group, cross-mode rendering, superlatives, omission of personal wagers, week switching, 404 group isolation, entry link visibility, and zero metered refresh calls.
- Documented Weekly Club Recap in `GLOSSARY.md`, `docs/concepts/record-book.md` (trimmed to stay within the 250-line concept doc budget), and `docs/reference/routes.md`.

### Phase 3: Reusable share-card capture for Autopsy and Weekly Recap

Tasks:

- [x] Generalize `[data-share-card-image]` in `web/static/app.js` to accept `data-share-target`, `data-share-filename`, `data-share-title`, and `data-share-feedback` while keeping `#slip-share-card` behavior intact.
- [x] Add `#recap-share-card` with **Share Recap** on `web/templates/recap.html` and `#slip-autopsy-share-card` with **Share Autopsy** on settled slip partials, verifying via handler tests that private wagers and admin controls are absent from both capture targets and updating `docs/concepts/slips.md` and `docs/concepts/record-book.md`.

Phase totals: 3 checkpoints, 8m29s, $—, 5756548 input / 51362 output / 5183408 cache read / 0 cache write tokens

Checkpoints: task-6, task-7, final Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Generalize `[data-share-card-image]` in `web/static/app.js` to accept…

- Generalized `shareSlipCardImage` in `web/static/app.js` to read `data-share-target` (defaulting to `#slip-share-card`), `data-share-filename`, `data-share-title`, and `data-share-feedback`.
- Added `resolveShareFeedback` and updated `setShareFeedback` to accept an optional feedback element, checking `data-share-feedback`, then `#slip-share-feedback`, then `#slip-share-dialog [data-share-feedback]`.
- Extended `TestAppJSSharesSlipCardAndLink` in `internal/web/static_test.go` to cover the new share-card attributes and `resolveShareFeedback`.
- Verified syntax with `node --check web/static/app.js` and passed `go test -short -v ./internal/web -run TestAppJSSharesSlipCardAndLink`.

### Task 7: Add `#recap-share-card` with **Share Recap** on `web/templates/recap.html` and…

- Added `#recap-share-card` with club header (`Group · Week N Recap` and `Sunday Parlay Club`), **Share Recap** button (`data-share-card-image`, `data-share-target="#recap-share-card"`, `data-share-filename="recap-week-{{.WeekID}}.png"`, `data-share-feedback="#recap-share-feedback"`), and `#recap-share-feedback` in `web/templates/recap.html`.
- Extracted `slip-autopsy-body` and wrapped authenticated settled slip autopsies in `#slip-autopsy-share-card` with a **Share Autopsy** button (`data-share-target="#slip-autopsy-share-card"`, `data-share-filename="autopsy-slip-{{.SlipID}}.png"`, `data-share-feedback="#slip-autopsy-share-feedback"`) and `#slip-autopsy-share-feedback` in `web/templates/partials.html`, keeping `InShare` embeds compact without nested capture controls.
- Added handler assertions in `internal/web/recap_test.go` and `internal/web/share_test.go` verifying both `#recap-share-card` and `#slip-autopsy-share-card` exclude personal wagers, forms, `/manage` links, mutation controls, and capture buttons.
- Documented **Share Autopsy** and **Share Recap** in `docs/concepts/slips.md` and `docs/concepts/record-book.md` and trimmed `docs/concepts/record-book.md` back within its 250-line concept doc budget.

## Final gate

- Rounds used: 1; verify failures: 1
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
