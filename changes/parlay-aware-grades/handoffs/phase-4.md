# Phase 4: Phase 4: Roast the roles

## Done

### Task 8: Rename the role labels (Saboteur, Dead weight, Hail Mary) and rewrite the fallback role reasons in `fitRoleReason`; add the banned-phrase test over every role reason, cap line, and on-pace line; update role label tests. Amend the **Leg role** entry in `GLOSSARY.md` with the new labels, and replace "never blames the picker" in `docs/reference/analyzer-rules.md` with the funny-not-preachy rule.

- Renamed the role labels to Saboteur, Dead weight, and Hail Mary; Stack piece, Anchor, and Lone wolf keep their names.
- Rewrote the `fitRoleReason` fallback lines so each role roasts the bet, and added the jokes to the no-lift Hail Mary branch.
- Added `TestRoastCopyNeverLectures`, which runs the banned-phrase list over every role label, role reason, reach cap line and descriptor, and on-pace line, plus `TestFitRoleReasonCopy` to pin the new copy.
- Updated the role label test and the web role regexp to the new tags.
- Amended the **Leg role** glossary entry and replaced "never blames the picker" in `docs/reference/analyzer-rules.md` with the funny-not-preachy rule.

## Deviations

### Task 8

- The task named only the reference doc, but `docs/concepts/analyzer.md` still listed the old tags, so I renamed them there too.
- The design gives one Hail Mary fallback line for the lift branch. The no-lift branch now reads `Adds a long price to the ticket. Somebody's feeling brave.` so both branches roast the same way.

## Open issues

None.

## Next-phase notes

### Task 8

- The banned list lives in `internal/analyzer/tone_guard_test.go` as `bannedRoastPhrases`; add new copy surfaces to that test rather than writing a second list.
- Role keys in `data-leg-role` are unchanged, so the DOM tests still find them.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/reference/analyzer-rules.md`
- `internal/analyzer/grade.go`
- `internal/analyzer/grade_v2_fit.go`
- `internal/analyzer/grade_v2_fit_test.go`
- `internal/analyzer/tone_guard_test.go`
- `internal/web/analyzer_test.go`

## Run log

- Mode: 
- Checkpoints: task-8
- Verify: verify passed: generate 500ms, lint 7.4s, test 10.2s; skipped: actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
