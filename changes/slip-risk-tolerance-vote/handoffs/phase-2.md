# Phase 2: Phase 2: Wire risk-vote UI and highlights defaulting into web handlers

## Done

### Task 3: Add `POST /slips/{id}/risk-vote` (`h.voteSlipRisk`), `RiskVoteView` in `slipPageData`…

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

## Files touched

- `docs/concepts/analyzer.md`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `docs/reference/schema.md`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: gv-fix changed: docs/concepts/analyzer.md, docs/concepts/slips.md, generate 500ms, lint reused, changed: internal/web/slips.go, test 700ms; skipped: actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
