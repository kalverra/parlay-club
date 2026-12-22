## Done

- Removed the `POST /slips/{id}/risk-vote` route, `voteSlipRisk` handler, `RiskVoteView`, `RiskVoteOption`, `loadRiskVoteView`, `buildRiskVoteView`, `riskModeLabel`, and `slips.ErrInvalidRiskMode` error registration from `internal/web/slips.go`, and removed the `data-risk-vote` blocks from both `OPEN` and `LOCKED` branches in `web/templates/partials.html`.
- Defaulted `riskMode` to `board.RiskBalanced` in `internal/web/slips.go` (slip highlights when `?risk=` is omitted) and `internal/web/pick.go` (game detail highlights), preserving explicit `?risk=` overrides.
- Deleted `SetRiskVote`, `ResolveRiskPosture`, `RiskPosture`, `ErrInvalidRiskMode`, and `DeleteUserRiskVotesForSlip` calls from `internal/slips/rules.go` and `internal/slips/manage.go`; deleted `internal/db/risk_votes.go`, `internal/db/risk_votes_test.go`, and `internal/slips/risk_votes_test.go` while leaving the SQLite `slip_risk_votes` table inert.
- Updated `internal/slips/manage_test.go`, `internal/web/slips_test.go` (`TestSlipRiskVoteRemovedAndHighlightsDefaultToBalanced`), and `internal/web/pick_test.go` (`TestPickBoardGameDetailDefaultsToBalancedRisk`).
- Updated `docs/concepts/slips.md` (including trimming redundant code spans to stay within the `budget-spans` lint cap) and `docs/reference/routes.md`.

## Deviations

- The design referenced `analyzer.RiskModeBalanced`, but the codebase defines `board.RiskBalanced` in `internal/board`; kept using `board.RiskBalanced`.

## Open issues

- `docs/concepts/analyzer.md:228` still states that omitted `risk` defaults to the slip's risk-vote posture; update it when Phase 2 edits `docs/concepts/analyzer.md`.

## Next-phase notes

- Phase 2 replaces `SlipQuadrantView` with `SlipCompoundingView` and can also fix the stale line at `docs/concepts/analyzer.md:228`.
