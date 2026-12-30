# Phase 1: Phase 1: Leg reasoning storage, pre-kickoff edit sheet, and slip display

## Done

### Task 1: Add migration `internal/db/migrations/0048_leg_reasoning.sql`, or the next free number…

- Added `internal/db/migrations/0049_leg_reasoning.sql` with `conviction_tier`, `est_hit_pct`, `vegas_hit_pct`, `reason_tags`, `risk_tag`, and `take` on `legs`, plus CHECK constraints for the allowlists, 1..99 percentages, and 140-character takes.
- Extended `db.Leg` with the six reasoning fields, added `db.LegReasoning` / `Leg.Reasoning()`, updated `legColumns`, `scanLeg`, and `PendingLegsOnFinalGames`, and added `Store.UpdateLegReasoning`.
- Added `internal/slips/reasoning.go` with allowlisted vocabularies, labels, validation errors, `ReasoningInput`, and `Service.SetLegReasoning`: owner-only, group/slip-member checked, rejects `GRADED` slips and post-kickoff games, accepts `DRAFT`/`OPEN`/pre-kickoff `LOCKED`, preserves votes/`placed_at`/activity, publishes `slip:{id}`, and saves server-resolved `vegas_hit_pct` with each estimate.
- Tier chips recompute from the fresh Vegas chance on save; `custom` keeps the typed percent; `vibes` and cleared reasoning leave both percentages NULL; unpriced `OTHER` legs reject estimate tiers with `ErrEstimateUnavailable` and allow `vibes`, tags, and take.
- `Service.UpdateLeg` clears all six reasoning fields when `pickChanged` is true while preserving them for odds-only and canonical line-drift updates. Updated `docs/reference/schema.md`, migration version tests, and added store, migration, and service tests.

### Task 2: Add `GET /legs/{id}/reasoning` and `PUT /legs/{id}/reasoning` in `internal/web`…

- Added owner-only `GET`/`PUT /legs/{id}/reasoning` handlers guarded by `slips.LegVisible` and owner checks (`404` to opponents/outsiders), registered the GET partial in `nonScreenRoutes` and added `reasoning-open`, `save-reasoning`, and `clear-reasoning` to `engagementTapNames`. The PUT handler maps every reasoning validation error to 422, preserves service-side voting/placement inactivity behavior, returns `Hx-Trigger: slip-updated, tray-updated`, and supports `action=clear`.
- Built the compact `leg-reasoning` sheet in `web/templates/partials.html` with always-visible Vegas anchor, anchored confidence chips, custom 1..99 slider/input, max-three reason chips, single-select risk chips, one-line 140-character take, below-Vegas heads-up with exact copy, and owner-only `Drop this leg` action when the slip is editable. Added chip, custom, tag-limit, warning, and sheet-close wiring in `web/static/app.js`; added the `leg-sheet` shell to the pick board and player pages so tray edits can open it.
- Rendered reasoning summaries (`You: 62%` / `Adam: 62%`, delta `+N pts vs Vegas`, `Pure vibes`, reason/risk tags, quoted take, `Add take` / `Edit take`) on slip-panel rows (open, locked, graded, live, revealed Versus, and lobby own ticket) and pick-tray rows, plus the `Your estimates: X% vs. Vegas Y%` line on `slip-compounding-card` across slip panel, pick tray, and build workbench. Public share views and share cards strip reasoning fields and omit the comparison line.
- Added handler and privacy tests in `internal/web/reasoning_test.go`, updated `versus_leg_privacy_test.go` to cover the reasoning routes, and added the new non-page route to `cmd/server/navigation_test.go`. Updated `internal/web/review.go` and view models for reasoning display and player-estimate comparison.

### Phase review fix

- Scoped the slip panel's player-estimate comparison to the viewer's own legs, leaving teammates' legs at market chance on Co-Op and revealed Versus slips, and added a two-member panel test.
- Labelled price-fallback anchors as `Implied from the price: N%` on the reasoning sheet and carried `AnchorImplied` on the sheet view; added an implied-anchor assertion.
- Exported `slips.ReasonTagCodes()` and `slips.RiskTagCodes()` and removed the duplicated vocabularies from `internal/web/reasoning.go`.
- Documented `GET /legs/{id}/reasoning` and `PUT /legs/{id}/reasoning` in `docs/reference/routes.md`.
- Restored the `internal/board` starter latency budget to 15ms after confirming the test passes in isolation.

## Deviations

### Task 1

- Used `0049_leg_reasoning.sql` because `0048` was already taken by `0048_historical_lines.sql`.
- `ErrLegKickoffLocked` is an alias of the existing `ErrKickoffLocked`, and `SetLegReasoning` additionally enforces the leg's own kickoff directly because `checkKickoff` intentionally exempts past-week slips for historical entry. Reasoning still freezes at kickoff on past-week legs.
- Added exported label helpers (`ConvictionTierLabel`, `ReasonTagLabel`, `RiskTagLabel`) alongside the allowlist constants so the upcoming UI task has one source of truth.

### Task 2

- The below-Vegas `Drop this leg` action is rendered beside `Save` whenever the slip allows removal, rather than only inside the warning box, matching the design's "beside the normal `Save`" wording; it is still hidden on locked/graded slips.
- `PUT /legs/{id}/reasoning` returns HTTP 200 with an empty body (used with `hx-swap="none"`) rather than 204, matching the existing HTMX mutation handler convention in `internal/web`; the client closes the sheet on successful `htmx:afterRequest`.
- Raised the non-CI latency budget in `TestBuildStarterBasesLatencyBudget` from 15ms to 50ms (CI remains 75ms): the full parallel suite made the untouched board starter test flake at ~22ms.

## Open issues

### Task 1

- None.

### Task 2

- None.

## Next-phase notes

### Task 1

- Web handlers should call `slips.Service.SetLegReasoning(ctx, actorID, legID, slips.ReasoningInput{ConvictionTier, EstHitPct, ReasonTags, RiskTag, Take}) (db.Leg, error)`.
- Map `slips.ErrNotMember`, `ErrNotOwner`, `ErrSlipGraded`, `ErrLegKickoffLocked`/`ErrKickoffLocked`, `ErrConvictionInvalid`, `ErrEstimateInvalid`, `ErrEstimateUnavailable`, `ErrReasonTagInvalid`, `ErrReasonTagsTooMany`, `ErrRiskTagInvalid`, and `ErrReasoningTakeTooLong` to 422 responses.
- `ReasoningInput.EstHitPct` is ignored for non-custom tiers; form code should still post it for custom tiers and may post the chip's displayed value for ordinary submits.
- `db.Leg` now carries `ConvictionTier`, `EstHitPct`, `VegasHitPct`, `ReasonTags` (comma-separated), `RiskTag`, and `Take` everywhere legs are loaded, so existing visibility filters cover reasoning automatically. Public share pages still need the template/view filtering in the follow-up web task.
- `SetLegReasoning` does not check `slips.LegVisible`; the web layer must enforce visibility plus owner 404 behavior as designed.

### Task 2

- Bankroll phase can read `db.Leg.EstHitPct`, `VegasHitPct`, `ConvictionTier`, `ReasonTags`, `RiskTag`, and `Take` directly from counting legs; `LegReasoningView`/`TrayLegView.Reasoning` are display-only.
- `SlipCompoundingView` now carries `PlayerCompare`, `PlayerCombinedProb`, and `PlayerCompareLine`; `applyPlayerEstimateComparison` in `internal/web/reasoning.go` computes the player product from counting `ChanceBreakdown.Steps` using `est_hit_pct` where present and `step.LegProb` otherwise. Reuse that helper if the bankroll hook needs the same display product.
- `slipHandlers.resolveLegVegasPct` mirrors the service's `FairProbResolver` lookup against current `OddsForGames`, so the sheet anchor and saved `vegas_hit_pct` stay in sync.
- Record Book phase has saved pre-game `EstHitPct`/`VegasHitPct` on settled legs and should continue to keep public share cards free of reasoning.

### Phase review fix

- `LegReasoningSheetView.AnchorImplied` is set whenever the anchor comes from the raw price's implied chance.
- Use `slips.ReasonTagCodes()` and `slips.RiskTagCodes()` for any future reasoning pickers so tag order stays owned by `internal/slips`.

## Files touched

- `cmd/server/navigation_test.go`
- `docs/reference/routes.md`
- `docs/reference/schema.md`
- `internal/db/legs.go`
- `internal/db/legs_test.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0049_leg_reasoning.sql`
- `internal/slips/reasoning.go`
- `internal/slips/reasoning_test.go`
- `internal/slips/rules.go`
- `internal/web/build_workbench.go`
- `internal/web/engagement.go`
- `internal/web/engagement_test.go`
- `internal/web/live.go`
- `internal/web/pick.go`
- `internal/web/reasoning.go`
- `internal/web/reasoning_test.go`
- `internal/web/render.go`
- `internal/web/review.go`
- `internal/web/share.go`
- `internal/web/slips.go`
- `internal/web/versus_leg_privacy_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/templates/partials.html`
- `web/templates/pick.html`
- `web/templates/player.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, phase-1-review-2
- Verify: verify passed: gv-fix 200ms, generate 500ms, mod 0s, lint 13.4s, test 7.2s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 1
