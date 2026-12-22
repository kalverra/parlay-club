# Phase 1: Phase 1: Schema, slip modes, and Versus domain engine

## Done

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

## Deviations

### Task 1

- Added `scanGradedSlip` updates in `internal/db/record.go` because it scans `prefixedSlipColumns("s")`, and bumped the hardcoded version assertion in `internal/db/migrate_internal_test.go` from 40 to 41.
- Raised `docs/reference/schema.md` `max_lines` budget from 660 to 670 so the new column documentation passes `good-vibes docs lint`.

### Task 2

- `RankVersus` takes `slip db.Slip` as its first parameter (`RankVersus(slip, members, legs, liveEvalByUser)`) so it can validate completeness and Versus rules via `IsVersusEntryValid` and identify DNS members cleanly.

## Open issues

### Task 2

- `GLOSSARY.md` reports `entries-unused` warnings for `Slip mode` and `Versus slip` until living docs reference them in Phase 4/5.

### Task 3

- `internal/web/home.go`, `internal/web/slips.go`, and `internal/web/pick.go` do not yet handle `slips.StepReady` explicitly; those surfaces are scheduled for Phases 3 and 4.

## Next-phase notes

### Task 1

- `CreateSlip`, `CreateSlipWithGames`, `CreateGroupSlipSchedule`, and `UpdateGroupSlipSchedule` continue to default to Co-Op (`mode='coop'`, `chance_rule='none'`) for existing callers; new Versus callers should use the `*WithOptions` variants.
- `ClearSlipMemberPlaced` returns `(bool, error)` indicating whether a non-NULL `placed_at` timestamp was cleared.
- `VersusRules.Validate()` validates the rule and bounds (`1..99`, `min <= max`, at least one bound when rule != `none`); Co-Op normalization clears bounds automatically in `normalizeModeAndRules`.

### Task 2

- Reuse `IsVersusRevealed`, `RevealTime`, `IsVersusEntryValid`, `ValidateVersusLegs`, and `RankVersus` directly in `internal/slips/next.go`, `internal/slips/rules.go`, `internal/web`, and `internal/record`.
- `VisibleLegsForViewer` returns `nil` for unauthenticated callers (`viewerID <= 0`) on unrevealed Versus slips, making it safe for public `/s/{token}`.

### Task 3

- `NextStep` delegates Versus state evaluation to `IsVersusRevealed` and `IsVersusEntryValid`, so Phase 2's `AutoLockVersusIfDue` and mutation guards will align with `StepReady`/`StepLive`/`StepClosed` automatically.
- `gradeVersusSlip` uses the same `IsVersusEntryValid` and `slipResult` semantics as `RankVersus`, keeping slip grading and House podium rankings consistent.

## Files touched

- `GLOSSARY.md`
- `docs/reference/schema.md`
- `internal/db/legs.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0041_slip_modes_versus.sql`
- `internal/db/record.go`
- `internal/db/schedules.go`
- `internal/db/slip_modes_test.go`
- `internal/db/slips.go`
- `internal/slips/grade_test.go`
- `internal/slips/mode.go`
- `internal/slips/mode_test.go`
- `internal/slips/next.go`
- `internal/slips/next_test.go`
- `internal/slips/rules.go`
- `internal/slips/versus.go`
- `internal/slips/versus_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3, phase-1-review-2
- Verify: verify passed: gv-fix 200ms, generate 400ms, mod 0s, lint 8.1s, test 3.3s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 1
