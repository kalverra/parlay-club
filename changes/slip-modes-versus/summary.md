---
slug: slip-modes-versus
run: 20261222-014553-slip-modes-versus
outcome: done
generated: 2026-12-22T18:09:04Z
---

# Run summary: slip-modes-versus

## Outcome

- Status: done
- Branch: slip-modes-versus
- Close-out: written
- Close: pending
- Final verdict: no final review

## Totals

- Tasks: 12 of 12
- Phases: 5
- Checkpoints: 16
- Duration: 55m33s
- Cost: $—
- Fresh input tokens: 2870715
- Cache read tokens: 39756779
- Cache write tokens: 0
- Output tokens: 440854

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 35077599 | $— |
| gemini-4-neon-medium | 7990749 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 42m16s | 76% |
| Gate checks | 3m9s | 6% |
| Review | 10m5s | 18% |
| Other | 4s | 0% |

## Phases

### Phase 1: Schema, slip modes, and Versus domain engine

Tasks:

- [x] Add migration `internal/db/migrations/0041_slip_modes_versus.sql` adding `mode`, `chance_rule`, `chance_min_pct`, `chance_max_pct` to `slips` and `group_slip_schedules`, `ready_at` to `slip_members`, and `pick_hit_pct` to `legs`, and extend `internal/db/slips.go`, `internal/db/schedules.go`, and `internal/db/legs.go` (CRUD, validation errors, `SetSlipMemberReady`, `ClearSlipMemberPlaced`) with DB tests and `docs/reference/schema.md` updates.
- [x] Add `internal/slips/mode.go` (`EffectiveDisplayMode` for automatic `Single-Player` vs. `Co-Op` vs. `Versus`) and `internal/slips/versus.go` (presets, pick-time Hit chance validation for `per_leg` and `ticket` rules, `RevealTime`, `IsVersusRevealed`, `VisibleLegsForViewer`, `RankVersus` with permanent **The House** row and longer-odds hit-leg tiebreakers), plus unit tests and new `Slip mode` and `Versus slip` entries in `GLOSSARY.md`.
- [x] Update `internal/slips/next.go` (`StepReady`, kickoff reveal/auto-lock transitions, non-blocking Versus states) and `gradeSlip` in `internal/slips/rules.go` (wait for all legs of all entered players on Versus slips before grading, setting `WON`/`LOST`/`PUSH` relative to The House) with comprehensive tests.

Phase totals: 4 checkpoints, 11m4s, $—, 6424020 input / 90762 output / 5892232 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3, phase-1-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 1: Add migration `internal/db/migrations/0041_slip_modes_versus.sql` adding `mode`…

- Added migration `internal/db/migrations/0041_slip_modes_versus.sql` adding `mode`, `chance_rule`, `chance_min_pct`, and `chance_max_pct` to `slips` and `group_slip_schedules`, `ready_at` to `slip_members`, and `pick_hit_pct` to `legs` with `CHECK` constraints and Co-Op defaults.
- Extended `internal/db/slips.go` with `SlipMode`, `ChanceRule`, `VersusRules`, validation errors (`ErrSlipModeInvalid`, `ErrChanceRuleInvalid`, `ErrChanceBoundsInvalid`), `SlipCreateOptions`, `CreateSlipWithOptions`, `SlipMember.ReadyAt`, `SetSlipMemberReady`, and `ClearSlipMemberPlaced`.
- Extended `internal/db/schedules.go` with `Mode`/`Rules` fields, `CreateGroupSlipScheduleWithOptions`, and `UpdateGroupSlipScheduleWithOptions`, and updated `internal/db/record.go` (`scanGradedSlip`) to scan the new `slipColumns`.
- Extended `internal/db/legs.go` with `Leg.PickHitPct` across `legColumns`, `CreateLeg`, `UpdateLeg`, `scanLeg`, and `PendingLegsOnFinalGames`.
- Added `TestMigration0041SlipModesVersus` and `internal/db/slip_modes_test.go`, bumped schema version assertions to `41`, and updated `docs/reference/schema.md` (with `max_lines` raised from 660 to 670 to keep `docs lint` passing).

### Task 2: Add `internal/slips/mode.go` (`EffectiveDisplayMode` for automatic `Single-Player` vs.…

- Added `internal/slips/mode.go` with `DisplayMode` (`single_player`, `coop`, `versus`), `Label()`, and `EffectiveDisplayMode(slip, groupMemberCount, slipMemberCount)`.
- Added `internal/slips/versus.go` with `VersusPresets`, `VersusRuleSummary`, `PctInBounds`, `ResolvePickHitPct`, `TicketHitPct`, `ValidateVersusLegs`, `IsVersusEntryValid`, `RevealTime`, `IsVersusRevealed`, `VisibleLegsForViewer`, and `RankVersus` (with permanent **The House** row, standard competition ranking `1, 2, 2, 4`, and longer combined odds on hit legs for busted tiebreakers).
- Added unit tests in `internal/slips/mode_test.go` and `internal/slips/versus_test.go` covering display modes, presets, `per_leg`/`ticket`/`open` rules, drift protection via stored `pick_hit_pct`, reveal/privacy filtering, live alive ordering, push ranking, DNS separation, and House-anchored podium tiebreaks.
- Added `Slip mode` and `Versus slip` entries to `GLOSSARY.md`.

### Task 3: Update `internal/slips/next.go` (`StepReady`, kickoff reveal/auto-lock transitions…

- Added `StepReady` (`"ready"`, label `"Ready · Waiting for kickoff"`) and `nextVersusStep` in `internal/slips/next.go` so Versus members never block each other before kickoff (`StepJoin` / `StepPick` / `StepReady`) and transition cleanly at `FirstKickoff` (`StepLive` when at least one valid entry exists or the slip is locked, `StepClosed` when zero valid entries exist, `StepDone` once graded).
- Updated `gradeSlip` in `internal/slips/rules.go` with `gradeVersusSlip` to wait until every leg of every entered (complete and rule-valid) player has a decided result (`WON`/`LOST`/`PUSH`/`VOID`), ignoring incomplete DNS members and grading `WON` if any player cashed, `PUSH` if every entered player pushed, and `LOST` otherwise (The House won).
- Re-grading an entered Versus leg back to `PENDING` or `NEEDS_GRADING` un-grades a `GRADED` slip back to `LOCKED` / `PENDING`; slips with zero entered players stay `OPEN` / `PENDING`.
- Added `TestNextStepVersus` in `internal/slips/next_test.go` and `TestVersusGradeSlipWaitsForAllEnteredLegs` / `TestVersusGradeSlipWithNoEnteredPlayersStaysOpen` in `internal/slips/grade_test.go`, verified with `go test -short -race ./internal/slips/...`.

### Phase review fix

The worker wrote no notes.

### Phase 2: Versus mutation service, pre-reveal privacy, and refresh/push safety

Tasks:

- [x] Extend `internal/slips/rules.go` (`AddLeg`, `AddLegs`, `UpdateLeg`, `DeleteLeg`, `SetReady`, `AutoLockVersusIfDue`, per-member `SetPlaced` and `clearPlacedForEdit`, rejecting `Vote`/`Finalize`/`Reopen` on Versus, and rejecting edits after `RevealTime`) and `EnsureWeekSlips` in `internal/slips/slips.go` (copying schedule `Mode` and `Rules`), with full service tests.
- [x] Update `internal/push/notify.go` (suppress `EventLegsAdded` and cross-member `EventSlipChangedAfterPlaced` on Versus; Versus copy for `EventSlipGraded`), `internal/refresh/grade.go` (auto-lock due Versus slips before grading), `internal/refresh/leg_lines.go` (per-member `placed_at` check preserving `pick_hit_pct`), and `internal/refresh/live_snapshots.go` (skip pre-reveal Versus slips, record per-leg snapshots post-reveal), with unit tests in each package.

Phase totals: 3 checkpoints, 9m10s, $—, 6021055 input / 69660 output / 5586082 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, phase-2-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 4: Extend `internal/slips/rules.go` (`AddLeg`, `AddLegs`, `UpdateLeg`, `DeleteLeg`…

- Added Versus mutation sentinel errors (`ErrVersusLocked`, `ErrVersusNoManualLock`, `ErrVersusNoVotes`, `ErrVersusNotReady`, `ErrVersusOnly`) and `checkVersusOpen` / `loadVersusFairProbResolver` helpers in `internal/slips/rules.go`.
- Extended `AddLeg`, `AddLegs`, `UpdateLeg`, `DeleteLeg`, `AddMember`, `RemoveMember`, and `UpdateSlip` to reject Versus mutations once `IsVersusRevealed` is true, validate and persist `pick_hit_pct` via `ValidateVersusLegs` (using `analyzer.FairProbResolver` over `OddsForGames`), clear the actor's `ready_at` on `DeleteLeg`, and suppress `EventLegsAdded` on Versus slips.
- Scoped `clearPlacedForEdit` to `ClearSlipMemberPlaced` on Versus slips (no cross-member clearing or `EventSlipChangedAfterPlaced`), enabled pre-kickoff per-member `SetPlaced` once a player's Versus entry is valid, rejected `Vote`/`Finalize`/`Reopen` on Versus slips, and implemented `SetReady` and idempotent `AutoLockVersusIfDue`.
- Switched `slips.Store` and `EnsureWeekSlips` in `internal/slips/slips.go` to `CreateSlipWithOptions` so recurring schedules copy `Mode` and `Rules` into newly created slips.
- Added `internal/slips/versus_service_test.go` and updated `internal/slips/slips_test.go` (`fakeStore` and `TestEnsureWeekSlipsCopiesVersusModeAndRules`).

### Task 5: Update `internal/push/notify.go` (suppress `EventLegsAdded` and cross-member…

- Updated `internal/push/notify.go` to suppress `EventLegsAdded` and cross-member `EventSlipChangedAfterPlaced` notifications on Versus slips and emit `"Results are in for " + slip.Name` for graded Versus slips.
- Added `AutoLockVersusIfDue(ctx context.Context, slipID int64) error` to `refresh.SlipGrader` in `internal/refresh/refresh.go` and called it per affected slip before `AutoGradeLegs` in `internal/refresh/grade.go` (logging a warning on error so other slips in the batch still grade).
- Updated `syncSlipLegLines` in `internal/refresh/leg_lines.go` to check `placed_at` per member on Versus slips, freezing only legs belonging to members who already marked placed while syncing unplaced members' legs and preserving `pick_hit_pct` via `SyncLegLine`.
- Updated `internal/refresh/live_snapshots.go` to skip unrevealed Versus slips in both `recordLiveSnapshots` and `recordLiveSnapshotsForSlips` and omit the shared `LegID == nil` slip series on Versus slips post-reveal so only per-leg snapshots are recorded.
- Added unit tests in `internal/push/notify_test.go`, `internal/push/notify_internal_test.go`, `internal/refresh/grade_test.go`, `internal/refresh/leg_lines_test.go`, and `internal/refresh/live_snapshots_test.go`.

### Phase review fix

The worker wrote no notes.

### Phase 3: Slip creation, schedules, mode styling, and Versus pick board

Tasks:

- [x] Wire `mode`, `chance_rule`, `chance_min_pct`, and `chance_max_pct` (with one-tap rule presets) into slip creation (`internal/web/slips.go`, `web/templates/slip_manage.html` / new-slip form) and recurring schedules (`internal/web/schedules.go`, `web/templates/week.html`), hiding the Versus option for 1-person groups, and render automatic `Single-Player`, `Co-Op`, and `Versus` badges and streamlined Single-Player copy across week cards and slip headers, with handler tests.
- [x] Scope `internal/web/pick.go` and `internal/board/` highlights/signals/tray/dock strictly to `VisibleLegsForViewer` on Versus slips, filter/badge out-of-range options for `per_leg` rules (including Cleanest Builds / Best Fits), and show the live ticket Hit chance target indicator in the dock and tray for `ticket` rules, with board and handler privacy tests.

Phase totals: 3 checkpoints, 13m40s, $—, 13251822 input / 108180 output / 12449257 cache read / 0 cache write tokens

Checkpoints: task-6, task-7, phase-3-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 6: Wire `mode`, `chance_rule`, `chance_min_pct`, and `chance_max_pct` (with one-tap rule…

- Added `internal/web/modes.go` with slip mode badge helpers (`slipModePresentation`, `modeBadgeClass`), Versus preset options, and form parsing/validation for `slip_mode`, `chance_rule`, `chance_min_pct`, and `chance_max_pct`, plus `ErrVersusNeedsGroup`.
- Wired Co-Op/Versus creation and one-tap Versus rule presets into `/slips/new` (`internal/web/slips.go`, `web/templates/slip.html`, `web/static/app.js`) for both one-off slips and recurring schedules, hiding Versus controls for 1-person groups and rejecting solo Versus submissions with 422.
- Wired `mode`, `chance_rule`, `chance_min_pct`, and `chance_max_pct` into recurring schedule JSON and form handlers (`internal/web/schedules.go`), preserving existing mode and rules when a PATCH only updates `legs_per_member`.
- Added automatic `Single-Player`, `Co-Op`, and `Versus` mode badges (plus Versus rule summaries) across week cards (`internal/web/home.go`, `web/templates/week.html`), slip headers (`web/templates/partials.html`), and manage pages (`internal/web/manage.go`, `web/templates/slip_manage.html`), with streamlined Single-Player copy (`Solo · X/Y picks` on week cards; omitting `· 1 member` on locked slip headers).
- Added handler tests in `internal/web/slip_modes_test.go` covering solo visibility, one-off and recurring Versus creation, invalid bounds, schedule API preservation on PATCH, and badges across week/slip/manage views; updated two existing assertions in `internal/web/home_test.go` and `internal/web/next_test.go` for the streamlined Single-Player copy.

### Task 7: Scope `internal/web/pick.go` and `internal/board/` highlights/signals/tray/dock…

- Added `MinHitPct` and `MaxHitPct` bounds filtering to `board.SuggestionOptions`, `board.HighlightOptions`, and `board.OptimizeOptions`, plus exported `board.RowHitPct` (preferring fair probability, falling back to implied odds, rejecting unpriced `OTHER` rows).
- Scoped `internal/web/pick.go` (`pickPageData`, `pickDetailData`, `dockFrom`, `pickPairRow`) and `internal/web/slips.go` (`highlights`, `slipHighlights`) strictly to `slips.VisibleLegsForViewer` so pre-reveal Versus picks never leak through combo warnings, Best Fits, Cleanest Builds, tray, or dock analyzer reviews.
- Added the Versus rules bar on `web/templates/pick.html`, `Outside rules` muted disabled buttons for out-of-range `per_leg` options, and the `?eligible=1` `"Hide ineligible"` toggle chip in `pick-detail`.
- Added `VersusTicketChanceView` to `PickDockView` and rendered live ticket Hit chance target indicators in both `pick-dock` and `pick-tray` for `ticket` rules, plus `"Ready up · Back to slip"` dock action copy for `slips.StepReady`.
- Added unit and handler privacy tests in `internal/board/versus_test.go` and `internal/web/pick_versus_test.go`.

### Phase review fix

The worker wrote no notes.

### Phase 4: Versus lobby, simultaneous reveal, live leaderboard, export, and public share

Tasks:

- [x] Implement the Versus pre-reveal lobby and `POST /slips/{id}/ready` in `internal/web/slips.go`, `internal/web/export.go`, and `web/templates/slip.html`: viewer's own editable ticket, personal pre-kickoff export and wager logging, Ready toggle, opponent mystery cards, filtered activity feed, and `AutoLockVersusIfDue` on slip load, with handler and pre-reveal privacy leak tests.
- [x] Implement the post-reveal Versus live and settled hub (pinned House-anchored leaderboard with per-player `progress.EvaluateSlip` live hit %, expandable per-player tickets with game cards and live bars, DNS section) and update `internal/web/share.go` + `web/templates/share.html` to redact pre-reveal Versus shares and render the revealed leaderboard post-kickoff, with handler tests.
- [x] Update `docs/concepts/slips.md`, `docs/concepts/groups.md`, and `docs/reference/routes.md` to document slip modes, Versus rules, kickoff reveal/auto-lock, `POST /slips/{id}/ready`, and share privacy.

Phase totals: 4 checkpoints, 13m17s, $—, 12111090 input / 103855 output / 11449874 cache read / 0 cache write tokens

Checkpoints: task-8, task-9, task-10, phase-4-review-2 Review fixes: 1 Integration checks: 0

#### Done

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

### Phase 5: Versus Record Book and member history

Tasks:

- [x] Isolate Co-Op Record Book queries (`mode = 'coop'`) in `internal/db/record.go`, `internal/db/wagers.go`, and `internal/replay/replay.go`, add Versus Record Book queries, and implement pure `record.BuildVersus` plus `record.Service.LoadVersusSeason` in `internal/record/versus.go` and `internal/record/service.go`, with mixed-mode isolation tests.
- [x] Add the `Co-Op | Versus | Pick-Em` toggle (`?mode=versus`) to `internal/web/record.go`, `web/templates/record.html`, and `web/templates/record_member.html` (group vs. House summary, member Versus leaderboard with crowns/cashes/podiums/units/dollars, graded Versus slip list, and per-member Versus slip history), with handler tests and updates to `docs/concepts/record-book.md` and `docs/reference/routes.md`.

Phase totals: 2 checkpoints, 7m7s, $—, 4511860 input / 62907 output / 4126768 cache read / 0 cache write tokens

Checkpoints: task-11, task-12 Review fixes: 0 Integration checks: 0

#### Done

### Task 11: Isolate Co-Op Record Book queries (`mode = 'coop'`) in `internal/db/record.go`…

- Isolated Co-Op Record Book queries in `internal/db/record.go` (`Seasons`, `GradedSeasons`, `SeasonsForGroup`, `GradedSeasonsForGroup`, `GradedSlipsForGroupSeason`, `GradedLegsForGroupSeason`, `VotesForGroupSeason`, `RecordUsersForGroupSeason`) and `internal/db/wagers.go` (`WagersForGroupSeason`) to `s.mode = 'coop'`, and skipped Versus slips inside `internal/replay/replay.go`'s `loadWeekSlips`.
- Added Versus Record Book store queries: `VersusSeasonsForGroup`, `GradedVersusSeasonsForGroup`, `GradedVersusSlipsForGroupSeason`, `GradedVersusLegsForGroupSeason`, `VersusRecordUsersForGroupSeason`, and `VersusWagersForGroupSeason`, reusing shared private query helpers.
- Implemented pure `record.BuildVersus` and `VersusBook` / `VersusMemberRow` / `VersusSlipEntry` / `VersusMemberMatch` / `VersusSeasonReport` in `internal/record/versus.go` using `slips.RankVersus` for crowns, cashes, podiums, flat-unit P/L, per-ticket wager Dollar P/L, newest-first slip entries, and per-member match history while excluding DNS and Co-Op slips.
- Added `record.Service.LoadVersusSeason` in `internal/record/service.go`.
- Added mixed-mode isolation and Versus aggregation tests in `internal/db/record_versus_test.go`, `internal/replay/replay_versus_test.go`, and `internal/record/versus_test.go`.

### Task 12: Add the `Co-Op | Versus | Pick-Em` toggle (`?mode=versus`) to…

- Extended `internal/web/record.go` with `recordModeVersus`, Versus Record Book view models (`VersusRecordView`, `VersusRecordMemberView`, `VersusRecordSlipView`, `VersusRecordPodiumPillView`, `VersusMemberMatchView`, `VersusMemberLegView`), and `?mode=versus` handling in `recordBook` and `recordMember` via `record.Service.LoadVersusSeason`.
- Updated `web/templates/record.html` with the `Co-Op | Versus | Pick-Em` mode toggle, group vs. House summary cards, phone/desktop Versus leaderboard (Crowns, Cashes, Podiums, Matches, Legs, Units P/L, Dollar P/L), and newest-first graded Versus slip list with winner and podium pills.
- Updated `web/templates/record_member.html` with the `Co-Op | Versus | Pick-Em` mode toggle and per-member Versus summary and newest-first match history (rank, Beat The House / Lost to House / Push pills, combined and hit odds, and leg rows).
- Added handler tests `TestRecordBookVersusEmptyStateAndInvalidSeason` and `TestRecordBookVersusToggleIsolationAndMemberHistory` in `internal/web/record_test.go`.
- Updated `docs/concepts/record-book.md` and `docs/reference/routes.md` to document the `Co-Op | Versus | Pick-Em` toggle and `?mode=versus` views.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
