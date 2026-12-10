# Task 3: Risk-vote UI, highlight defaults, tests, and docs

## Done

- Added `POST /slips/{id}/risk-vote` (`voteSlipRisk`), mapped `slips.ErrInvalidRiskMode` in `ruleErrors`, and added `RiskVoteView` / `RiskVoteOption` to `SlipPage` via `buildSlipPage` and `loadRiskVoteView` in `internal/web/slips.go`.
- Updated `h.highlights` in `internal/web/slips.go` and `buildPickDetail` in `internal/web/pick.go` to default to the slip's resolved risk posture (`slips.ResolveRiskPosture`) when `?risk=` is omitted while preserving explicit `?risk=` overrides.
- Added the phone-first **Slip risk vibe** vote bar (and read-only tally on locked/graded slips) above `#slip-highlights` in `web/templates/partials.html`.
- Added handler tests `TestSlipRiskVoteAndHighlightsDefault` in `internal/web/slips_test.go` and `TestPickBoardGameDetailInheritsSlipRiskVote` in `internal/web/pick_test.go`.
- Updated `docs/concepts/slips.md`, `docs/concepts/analyzer.md`, `docs/reference/routes.md`, and `docs/reference/schema.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

feat(web): add slip risk-tolerance vote UI and highlight defaults

Let group members vote on a slip's risk posture directly in the slip panel and default slip and game highlights to the group's resolved posture while keeping local risk toggles as non-destructive previews.
