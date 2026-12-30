# Task 1 handoff: leg reasoning storage and service rules

## Done

- Added `internal/db/migrations/0049_leg_reasoning.sql` with `conviction_tier`, `est_hit_pct`, `vegas_hit_pct`, `reason_tags`, `risk_tag`, and `take` on `legs`, plus CHECK constraints for the allowlists, 1..99 percentages, and 140-character takes.
- Extended `db.Leg` with the six reasoning fields, added `db.LegReasoning` / `Leg.Reasoning()`, updated `legColumns`, `scanLeg`, and `PendingLegsOnFinalGames`, and added `Store.UpdateLegReasoning`.
- Added `internal/slips/reasoning.go` with allowlisted vocabularies, labels, validation errors, `ReasoningInput`, and `Service.SetLegReasoning`: owner-only, group/slip-member checked, rejects `GRADED` slips and post-kickoff games, accepts `DRAFT`/`OPEN`/pre-kickoff `LOCKED`, preserves votes/`placed_at`/activity, publishes `slip:{id}`, and saves server-resolved `vegas_hit_pct` with each estimate.
- Tier chips recompute from the fresh Vegas chance on save; `custom` keeps the typed percent; `vibes` and cleared reasoning leave both percentages NULL; unpriced `OTHER` legs reject estimate tiers with `ErrEstimateUnavailable` and allow `vibes`, tags, and take.
- `Service.UpdateLeg` clears all six reasoning fields when `pickChanged` is true while preserving them for odds-only and canonical line-drift updates. Updated `docs/reference/schema.md`, migration version tests, and added store, migration, and service tests.

## Deviations

- Used `0049_leg_reasoning.sql` because `0048` was already taken by `0048_historical_lines.sql`.
- `ErrLegKickoffLocked` is an alias of the existing `ErrKickoffLocked`, and `SetLegReasoning` additionally enforces the leg's own kickoff directly because `checkKickoff` intentionally exempts past-week slips for historical entry. Reasoning still freezes at kickoff on past-week legs.
- Added exported label helpers (`ConvictionTierLabel`, `ReasonTagLabel`, `RiskTagLabel`) alongside the allowlist constants so the upcoming UI task has one source of truth.

## Open issues

- None.

## Next-phase notes

- Web handlers should call `slips.Service.SetLegReasoning(ctx, actorID, legID, slips.ReasoningInput{ConvictionTier, EstHitPct, ReasonTags, RiskTag, Take}) (db.Leg, error)`.
- Map `slips.ErrNotMember`, `ErrNotOwner`, `ErrSlipGraded`, `ErrLegKickoffLocked`/`ErrKickoffLocked`, `ErrConvictionInvalid`, `ErrEstimateInvalid`, `ErrEstimateUnavailable`, `ErrReasonTagInvalid`, `ErrReasonTagsTooMany`, `ErrRiskTagInvalid`, and `ErrReasoningTakeTooLong` to 422 responses.
- `ReasoningInput.EstHitPct` is ignored for non-custom tiers; form code should still post it for custom tiers and may post the chip's displayed value for ordinary submits.
- `db.Leg` now carries `ConvictionTier`, `EstHitPct`, `VegasHitPct`, `ReasonTags` (comma-separated), `RiskTag`, and `Take` everywhere legs are loaded, so existing visibility filters cover reasoning automatically. Public share pages still need the template/view filtering in the follow-up web task.
- `SetLegReasoning` does not check `slips.LegVisible`; the web layer must enforce visibility plus owner 404 behavior as designed.

## Commit

feat(slips): store optional pick reasoning on legs

Pick owners need a place to record conviction and a short take before kickoff so bankroll sizing and the Record Book can judge estimates against Vegas. Reasoning lives on the leg row, saved with Vegas's current chance and cleared whenever the canonical pick changes, while keeping votes and placement untouched.
