---
slug: pick-conviction-and-reasoning
run: 20261230-003654-pick-conviction-and-reasoning
outcome: done
generated: 2026-12-30T01:22:22Z
---

# Run summary: pick-conviction-and-reasoning

## Outcome

- Status: done
- Branch: pick-conviction-and-reasoning
- Close-out: written
- Close: pending
- Final verdict: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)
- Final verdict: docs:opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 8
- Duration: 43m32s
- Cost: $2.32
- Fresh input tokens: 2156050
- Cache read tokens: 86608904
- Cache write tokens: 0
- Output tokens: 493361

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 17833410 | $1.64 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 71424905 | $0.68 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 22m49s | 52% |
| Worker commands | 4m50s | 11% |
| Worker other | 44s | 2% |
| Gate checks | 1m56s | 4% |
| Review | 7m32s | 17% |
| Other | 5m42s | 13% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify --exec -- go test -race ./...` | other | 1 | 55s |
| `good-vibes verify lint` | other | 3 | 39s |
| `good-vibes verify test` | other | 3 | 26s |
| `go test -short ./...` | test | 2 | 17s |
| `golangci-lint run ./internal/web/... ./internal/record/...` | lint | 1 | 10s |

Duplicate work:

- `go test -short ./...`: 2 runs, 17s; the gate ran `test` 7 times, 49s.
## Phases

### Phase 1: Leg reasoning storage, pre-kickoff edit sheet, and slip display

Tasks:

- [x] Add migration `internal/db/migrations/0048_leg_reasoning.sql`, or the next free number if `research-visuals-and-trends` has already taken `0048` (`conviction_tier`, `est_hit_pct`, `vegas_hit_pct`, `reason_tags`, `risk_tag`, `take` on `legs`), update `db.Leg` / `legColumns` / `UpdateLegReasoning` in `internal/db/legs.go`, add allowlist validation and `slips.Service.SetLegReasoning` (pre-kickoff owner-only, vote-preserving, saving Vegas's chance with each estimate, cleared on canonical pick change in `UpdateLeg`) in `internal/slips/reasoning.go`, with store and service tests. Update `docs/reference/schema.md`.
- [x] Add `GET /legs/{id}/reasoning` and `PUT /legs/{id}/reasoning` in `internal/web` (guarded by `slips.LegVisible` and owner check, registered in `nonScreenRoutes` and `engagementTapNames`), build the compact `leg-reasoning` sheet with its below-Vegas warning in `web/templates/partials.html` + chip wiring in `web/static/app.js`, render player estimate/tags/take on `slip-panel` and `pick-tray` rows plus the one-line player-estimate comparison on `slip-compounding-card` (omitted on `/s/{token}`), and add handler and Versus-privacy tests.

Phase totals: 3 checkpoints, 17m22s, $0.71, 41450215 input / 184809 output / 40667840 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, phase-1-review-2 Review fixes: 1 Integration checks: 0

#### Done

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

### Phase 2: Bounded conviction nudge in personal bankroll sizing

Tasks:

- [x] Extend `internal/bankroll` (`SuggestInput`, `SuggestKelly`, `SuggestHorizon`) with `0.75/0.25` market shrinkage, `[0.75, 1.25]` conviction cap, and `0.75x` pure-vibes trim, wire counting legs' reasoning into `wagerView` and `pick-tray` in `internal/web`, and add unit and handler tests verifying bounded nudges, vibes trims, and unchanged output for unrated tickets. Update `docs/concepts/bankroll.md` and `docs/reference/odds-math.md`.

Phase totals: 1 checkpoints, 3m48s, $0.09, 8158675 input / 56033 output / 7970146 cache read / 0 cache write tokens

Checkpoints: task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Extend `internal/bankroll` (`SuggestInput`, `SuggestKelly`, `SuggestHorizon`) with…

- Extended `internal/bankroll` with `ConvictionInput` on `KellyInput`, `HorizonInput`, and `Service.Suggest`: 75/25 shrinkage toward the market chance, a `[0.75, 1.25]` scale-ratio cap, and a `0.75x` pure-vibes trim with both-amount helpers.
- Wired counting legs' saved estimates and vibes tiers into `wagerView` and `pick-tray` suggestions in `internal/web`, adding conviction data attributes and suggestion notes to the wager and tray templates plus matching `app.js` live-preview math.
- Added bankroll unit tests and web handler tests for bounded high/low nudges, pure-vibes trims in Kelly-inspired and Horizon modes, and byte-identical unrated suggestions.
- Updated `docs/concepts/bankroll.md` and `docs/reference/odds-math.md`.

### Phase 3: Record Book charts

Tasks:

- [x] Add `ratedLegs` and `BuildConvictionCalibration` in `internal/record/conviction.go`, share the plot frame through a `calibration-axes` partial used by `web/templates/market_eval.html`, and render the plot, its summary line, and the tier and reason rows on `/record/members/{id}` for Co-Op and Versus, with builder and handler tests. Update `docs/concepts/record-book.md` and add **Pick conviction** to `GLOSSARY.md`.
- [x] Add `BuildConfidenceByWeek` and `BuildAccuracyTrend`, and render both under the plot with their thresholds, faded weeks, popovers, and captions, with builder and handler tests. Update `docs/concepts/record-book.md`.
- [x] Add `BuildGroupConvictionScatter` and render it beside **Skill vs. Chalk** on `/record`, with builder and handler tests. Update `docs/concepts/record-book.md` and `docs/concepts/slips.md`.

Phase totals: 4 checkpoints, 22m7s, $1.51, 39012815 input / 250442 output / 37858270 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add `ratedLegs` and `BuildConvictionCalibration` in `internal/record/conviction.go`…

- Added `internal/record/conviction.go` with the shared `ratedLegs` filter, `BuildConvictionCalibration`, and `BuildConvictionRows` for Co-Op and Versus legs.
- Shared the Market-Wide Eval plot frame through a new `calibration-axes` partial in `web/templates/partials.html` and used it from `market_eval.html` and the new member calibration card.
- Rendered the Pick conviction section (calibration plot, summary and comparison line, confidence-tier and reason-tag rows, plus the below-threshold `N of 10 rated picks so far` card) on `/record/members/{id}` for Co-Op and Versus.
- Added builder tests for threshold, band averages, thin-band fading, bounds, all three comparison endings, copying Vegas, Versus input, filtering, and rows; added web handler tests for both modes, period filtering, and empty states.
- Updated `docs/concepts/record-book.md` and added **Pick conviction** to `GLOSSARY.md`.

### Task 5: Add `BuildConfidenceByWeek` and `BuildAccuracyTrend`, and render both under the plot…

- Added `BuildConfidenceByWeek` in `internal/record/conviction.go` with a bar per week with a rated pick, fixed ±60 axis, zero line, Vegas tick, clamped geometry with true gaps in popovers, faded weeks under 5 picks, 2-week threshold, and sideways scrolling past 12 bars.
- Added `BuildAccuracyTrend` with a rolling 20-pick window plotting Vegas's average Brier score minus the player's, the 20-pick threshold card, latest-window captions, popovers translating into both averages, and bounded coordinates.
- Wired both builders into `RecordConvictionView` and rendered them as `conviction-confidence-week` and `conviction-accuracy` cards in `web/templates/record_parts.html` under the calibration plot.
- Added builder tests for thresholds, fading, clamping, scrolling, rolling windows, tie/ahead/behind captions, filtering, and bounds; added handler tests for Co-Op, Versus, thin weeks, and accuracy thresholds.
- Updated `docs/concepts/record-book.md` with both charts and chart table rows.

### Task 6: Add `BuildGroupConvictionScatter` and render it beside **Skill vs. Chalk** on…

- Added `BuildGroupConvictionScatter` in `internal/record/conviction.go` with 5-rated-leg per-member and 2-member thresholds, shared rated-leg filtering, solid player-average dots, hollow Vegas dots on the same picks, faint connecting lines, initials, bounded geometry, popovers, and member drill-down links.
- Wired the group scatter into `buildRecordPage` and `web/templates/record_group.html`, rendering **Conviction vs. Vegas** beside **Skill vs. Chalk** in a phone-first responsive grid on the Co-Op `/record` page.
- Added builder tests for thresholds, filtering, averages, dot geometry, copy-Vegas overlap, all-time links, and viewBox bounds, plus handler tests for Co-Op rendering, period scoping, one-member hiding, and Versus omission.
- Updated `docs/concepts/record-book.md` with the group chart and chart table row, and `docs/concepts/slips.md` with the pick reasoning sheet, locking/preservation, warning, slip/tray display, and privacy rules.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
