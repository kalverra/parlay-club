# Phase 4: Phase 4: Versus lobby, simultaneous reveal, live leaderboard, export, and public share

## Done

### Task 8: Implement the Versus pre-reveal lobby and `POST /slips/{id}/ready` in…

- Added `POST /slips/{id}/ready` (`setReady`), registered `slips.ErrVersusNotReady` in `ruleErrors`, and ran `AutoLockVersusIfDue` on slip load in `loadSlip` (`internal/web/slips.go`).
- Scoped `buildSlipPage`, `activity`, `wagerView`, and `exportView` strictly to `slips.VisibleLegsForViewer` / the viewer's own legs on unrevealed Versus slips, disabled voting on Versus slips, and allowlisted opponent activity messages (`is ready`, `is still picking`, `joined`, member add/remove) via `filterVersusActivity` (`internal/web/modes.go`).
- Enabled personal pre-kickoff export and wager logging on Versus slips in `internal/web/export.go` and `renderPanel` once the viewer's own entry is complete and rule-valid, keeping opponent legs completely excluded.
- Added the pre-reveal Versus lobby template branch (`data-versus-lobby`, match rules header, kickoff reveal timestamp, viewer's editable ticket card with Ready toggle and inline export drawer, and opponent mystery cards) in `web/templates/partials.html`.
- Added `internal/web/versus_lobby_test.go` covering pre-reveal privacy across `/slips/{id}`, `/panel`, `/activity`, `/export`, and `/wagers/me`, Ready toggling, personal pre-kickoff export/placed/wager logging, and `AutoLockVersusIfDue` on slip load.

### Task 9: Implement the post-reveal Versus live and settled hub (pinned House-anchored…

- Added `VersusBoardView`, `VersusStandingView`, `buildVersusBoardView`, `buildVersusBoard`, and `loadSlipBoardGroups` in `internal/web/modes.go` and wired `ReadyCount` and `Versus` onto `SlipView` in `internal/web/slips.go`, evaluating each entered player's live hit probability with `progress.EvaluateSlip` and ranking with `slips.RankVersus`.
- Extracted the reusable `versus-board` partial in `web/templates/partials.html` (pinned House-anchored leaderboard with rank/odds/hit-odds/status, expandable per-player tickets with live game cards, locked game cards, or flat leg rows, and unranked DNS section) and rendered it as the post-reveal Versus branch of `slip-panel` alongside personal export/wager.
- Updated `internal/web/share.go` to clear member, review, breakdown, odds, and Versus board fields on unrevealed Versus public shares (`IsVersusLobby`), and updated `slip-share-view` in `web/templates/partials.html` to render a redacted lobby card pre-reveal (rules, kickoff reveal time, readiness/player counts only) and the full `versus-board` post-reveal.
- Added `internal/web/versus_revealed_test.go` covering live and settled Versus hubs (including viewer ticket default-open, House ordering, hit-odds tiebreaker display, House wins, and DNS) plus pre-reveal redaction and post-reveal rendering on `GET /s/{token}`.

### Task 10: Update `docs/concepts/slips.md`, `docs/concepts/groups.md`, and…

- Updated `docs/concepts/slips.md` with the `Slip modes and Versus slips` section, the `ready` step in `slips.NextStep`, pre-reveal `/s/{token}` lobby redaction, `slip_mode` on slip creation, and the eight Versus typed errors.
- Updated `docs/concepts/groups.md` to document `mode` and Versus Hit chance rule fields on `group_slip_schedules`, solo-group `Single-Player` presentation, and `EnsureWeekSlips` copying mode and rules onto generated slips.
- Updated `docs/reference/routes.md` with `POST /slips/{id}/ready`, `slip_mode` and Versus rule fields on `POST /slips` and schedule routes, `?eligible=1` on the pick board, pre-reveal Versus privacy notes for `/s/{token}`, `/export`, `/activity`, and `/vote`, and `ErrVersusNoManualLock` on `/finalize` and `/reopen`.
- Adjusted `budget.max_lines` in `docs/concepts/slips.md` (790) and `docs/reference/routes.md` (775) and trimmed redundant code spans in the new Versus section so `good-vibes docs lint` passes with 0 errors.

### Phase review fix

- Guarded the `My export & wager` block in `web/templates/partials.html` with `not .Slip.LiveMode` so live revealed Versus slips render `#slip-export` and `#slip-export-text` only once (inside `data-live-secondary`).
- Updated `renderPanel` in `internal/web/slips.go` to load `exportView` whenever `(slip.Status == db.SlipLocked || slip.Mode.IsVersus()) && !page.LiveMode`, keeping `My export & wager` visible on settled Versus panel refreshes.
- Updated `scopeExportLegs` in `internal/web/export.go` to require `slips.IsVersusEntryValid(slip, viewerLegs)` post-reveal so DNS and non-member viewers do not receive an unlocked export card.
- Removed the N+1 `liveUpdatedStamp` query inside `buildVersusBoard`'s per-player loop (`internal/web/modes.go`) by calling pure `buildLiveGames` per player and `h.liveUpdatedStamp(ctx, legs)` once after the loop.
- Added regression checks in `internal/web/versus_revealed_test.go` for single live `#slip-export`, settled `/panel` export retention, and DNS export lock post-reveal.

## Deviations

### Task 8

- Placed the Versus lobby markup in the `slip-panel` partial inside `web/templates/partials.html` (which `web/templates/slip.html` already renders) so HTMX swaps from leg edits and `POST /slips/{id}/ready` update the lobby in place.

### Phase review fix

- The review referenced `web/templates/partials.html:1344`; the `My export & wager` block is at line 817 in that file, so the guard was applied there.

## Open issues

None.

## Next-phase notes

### Task 8

- Task 9 can build the post-reveal Versus live/settled leaderboard and expandable per-player tickets on top of `SlipView.IsVersus`, `SlipView.Revealed`, and `SlipView.RulesSummary`, and reuse `slips.IsVersusRevealed` for redacting pre-reveal `GET /s/{token}` shares.

### Task 9

- Task 10 can document the pre-reveal Versus lobby, kickoff reveal/auto-lock, post-reveal House-anchored leaderboard, `POST /slips/{id}/ready`, and public share redaction in `docs/concepts/slips.md`, `docs/concepts/groups.md`, and `docs/reference/routes.md`.

### Task 10

- Phase 5 can add Versus Record Book isolation (`mode = 'coop'`), `record.BuildVersus`, `?mode=versus` on `/record` and `/record/members/{id}`, and update `docs/concepts/record-book.md` and `docs/reference/routes.md`.

## Files touched

- `docs/concepts/groups.md`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/web/export.go`
- `internal/web/modes.go`
- `internal/web/share.go`
- `internal/web/slips.go`
- `internal/web/versus_lobby_test.go`
- `internal/web/versus_revealed_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-8, task-9, task-10, phase-4-review-2
- Verify: verify passed: gv-fix 200ms, generate 700ms, mod 0s, lint 7.3s, test 3.2s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 1
