# Task 2: Slip risk-tolerance voting service rules

## Done

- Added `ErrInvalidRiskMode` and `(*Service).SetRiskVote` in [rules.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/slip-risk-tolerance-vote/internal/slips/rules.go) to validate modes (`""`, `"safe"`, `"balanced"`, `"longshot"`), enforce slip membership and `OPEN` status, skip no-op updates, and publish `slip:{id}` on change.
- Added `RiskPosture` and `ResolveRiskPosture` in [rules.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/slip-risk-tolerance-vote/internal/slips/rules.go) to tally votes and resolve the group's mode with deterministic tie-breaking (`Balanced` if tied for the lead, else `Safe` over `Longshot`, defaulting to `Balanced` with `Voted: false` when empty).
- Updated `(*Service).RemoveMember` in [rules.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/slip-risk-tolerance-vote/internal/slips/rules.go) to delete the departed member's risk vote via `DeleteUserRiskVotesForSlip`.
- Added unit tests in [risk_votes_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/slip-risk-tolerance-vote/internal/slips/risk_votes_test.go) covering set/replace/clear, no-op notification suppression, non-member/invalid-mode/finalized rejections, reopen, `RemoveMember` cleanup, and `ResolveRiskPosture` tie-breaking.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `slips.ErrInvalidRiskMode` should be added to `ruleErrors` in `internal/web/slips.go` so `h.respondError` maps invalid risk modes to HTTP 422.
- `slips.ResolveRiskPosture(votes)` returns `RiskPosture{Mode, Voted, Safe, Balanced, Longshot}`, which provides both the resolved `board.RiskMode` and the per-option counts for `RiskVoteView`.

## Commit

feat(slips): add risk-tolerance voting and posture resolution

Members need a server-enforced way to vote on a slip's risk posture while the slip is open, with deterministic tie-breaking so everyone sees the same active mode. Clearing risk votes on member removal keeps departed members from skewing the group's tally.
