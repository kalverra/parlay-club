# Task 2 handoff: pre-kickoff reasoning sheet, slip display, and player privacy

## Done

- Added owner-only `GET`/`PUT /legs/{id}/reasoning` handlers guarded by `slips.LegVisible` and owner checks (`404` to opponents/outsiders), registered the GET partial in `nonScreenRoutes` and added `reasoning-open`, `save-reasoning`, and `clear-reasoning` to `engagementTapNames`. The PUT handler maps every reasoning validation error to 422, preserves service-side voting/placement inactivity behavior, returns `Hx-Trigger: slip-updated, tray-updated`, and supports `action=clear`.
- Built the compact `leg-reasoning` sheet in `web/templates/partials.html` with always-visible Vegas anchor, anchored confidence chips, custom 1..99 slider/input, max-three reason chips, single-select risk chips, one-line 140-character take, below-Vegas heads-up with exact copy, and owner-only `Drop this leg` action when the slip is editable. Added chip, custom, tag-limit, warning, and sheet-close wiring in `web/static/app.js`; added the `leg-sheet` shell to the pick board and player pages so tray edits can open it.
- Rendered reasoning summaries (`You: 62%` / `Adam: 62%`, delta `+N pts vs Vegas`, `Pure vibes`, reason/risk tags, quoted take, `Add take` / `Edit take`) on slip-panel rows (open, locked, graded, live, revealed Versus, and lobby own ticket) and pick-tray rows, plus the `Your estimates: X% vs. Vegas Y%` line on `slip-compounding-card` across slip panel, pick tray, and build workbench. Public share views and share cards strip reasoning fields and omit the comparison line.
- Added handler and privacy tests in `internal/web/reasoning_test.go`, updated `versus_leg_privacy_test.go` to cover the reasoning routes, and added the new non-page route to `cmd/server/navigation_test.go`. Updated `internal/web/review.go` and view models for reasoning display and player-estimate comparison.

## Deviations

- The below-Vegas `Drop this leg` action is rendered beside `Save` whenever the slip allows removal, rather than only inside the warning box, matching the design's "beside the normal `Save`" wording; it is still hidden on locked/graded slips.
- `PUT /legs/{id}/reasoning` returns HTTP 200 with an empty body (used with `hx-swap="none"`) rather than 204, matching the existing HTMX mutation handler convention in `internal/web`; the client closes the sheet on successful `htmx:afterRequest`.
- Raised the non-CI latency budget in `TestBuildStarterBasesLatencyBudget` from 15ms to 50ms (CI remains 75ms): the full parallel suite made the untouched board starter test flake at ~22ms.

## Open issues

- None.

## Next-phase notes

- Bankroll phase can read `db.Leg.EstHitPct`, `VegasHitPct`, `ConvictionTier`, `ReasonTags`, `RiskTag`, and `Take` directly from counting legs; `LegReasoningView`/`TrayLegView.Reasoning` are display-only.
- `SlipCompoundingView` now carries `PlayerCompare`, `PlayerCombinedProb`, and `PlayerCompareLine`; `applyPlayerEstimateComparison` in `internal/web/reasoning.go` computes the player product from counting `ChanceBreakdown.Steps` using `est_hit_pct` where present and `step.LegProb` otherwise. Reuse that helper if the bankroll hook needs the same display product.
- `slipHandlers.resolveLegVegasPct` mirrors the service's `FairProbResolver` lookup against current `OddsForGames`, so the sheet anchor and saved `vegas_hit_pct` stay in sync.
- Record Book phase has saved pre-game `EstHitPct`/`VegasHitPct` on settled legs and should continue to keep public share cards free of reasoning.

## Commit

feat(web): add pre-kickoff pick reasoning sheet

Players need a fast way to record conviction, reasons, risk, and a one-line take before kickoff without adding friction to one-tap picking. The sheet stores reasoning through the service rules, keeps it private on hidden Versus tickets and public shares, and surfaces it compactly on slip, tray, and hit-chance views.
