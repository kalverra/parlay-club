# Task 8 notes

## Done

- Renamed the role labels to Saboteur, Dead weight, and Hail Mary; Stack piece, Anchor, and Lone wolf keep their names.
- Rewrote the `fitRoleReason` fallback lines so each role roasts the bet, and added the jokes to the no-lift Hail Mary branch.
- Added `TestRoastCopyNeverLectures`, which runs the banned-phrase list over every role label, role reason, reach cap line and descriptor, and on-pace line, plus `TestFitRoleReasonCopy` to pin the new copy.
- Updated the role label test and the web role regexp to the new tags.
- Amended the **Leg role** glossary entry and replaced "never blames the picker" in `docs/reference/analyzer-rules.md` with the funny-not-preachy rule.

## Deviations

- The task named only the reference doc, but `docs/concepts/analyzer.md` still listed the old tags, so I renamed them there too.
- The design gives one Hail Mary fallback line for the lift branch. The no-lift branch now reads `Adds a long price to the ticket. Somebody's feeling brave.` so both branches roast the same way.

## Open issues

None.

## Next-phase notes

- The banned list lives in `internal/analyzer/tone_guard_test.go` as `bannedRoastPhrases`; add new copy surfaces to that test rather than writing a second list.
- Role keys in `data-leg-role` are unchanged, so the DOM tests still find them.

## Commit

Roast the leg roles and pin the tone guard

Polite labels like "Passenger" read as neutral, which undersold the analyzer's voice. Renaming the roles and sharpening the fallback reasons lets the copy roast the bet, while the banned-phrase test keeps every line from turning into betting advice.
