# Task 7 handoff

## Done

- Slip panel and tray leg pills now show the fit letter and role chip, and the drawer leads with **Why it fits this slip** reasons plus one **On its own** line before the ground-rule banner and standalone breakdown.
- `GradeView` carries a `FitView` and the slip `Reach` label, percentage, and key, so the slip glance card and tray breakdown render the Reach chip (`Lottery ticket · 1.5% to hit`).
- The tray keeps grading against every member's legs (the shared ticket), now with a comment and a render test that proves a viewer's leg fits against a friend's pick.
- Added `internal/web` render coverage for the fit pill, role chip, fit reasons, "On its own" line, Reach chip, drawer ordering, and the no-`1 in` rule.
- Updated `docs/concepts/analyzer.md` (layers 1 and 2, banner, tray) and `docs/concepts/slips.md` (leg rows and tray), and checked the slip, drawer, tray, and pick board at 375px in the sandbox with no horizontal overflow.

## Deviations

- The tray already passed every member's legs into `analyzerView`, so "compute against the whole slip" was an existing behavior. This task made it explicit with a comment and a whole-slip regression test instead of adding a second evaluation path.
- The Reach chip sits after the Build Grade pill. At 375px the chip itself stays on one line but wraps below the grade pill on the slip card.
- `newSlipFixtureWithEngine` lost its always-2 `legsPerMember` parameter so the new test does not trip `unparam`.

## Open issues

- The leg drawer's Reach bar still bands the leg's own calibrated chance, while the slip Reach chip bands the joint. That mismatch predates this task; Phase 5 or closeout can align or drop the per-leg bar.
- `GradeView` still exposes the older `RealismLabel`/`RealismPct` fields beside the new `ReachLabel`/`ReachPctText` pair. Both drive different UI, but they can be consolidated later.
- The role chip is neutral-toned for every role, including Odd one out, to avoid blaming a friend's pick. Revisit if the manual review wants more signal.

## Next-phase notes

- Phase 5 can rank highlights by reading the candidate's `Fit` from `SlipGrade.LegGrades`, the same data the pills render. Board rows stay standalone because their `GradeView` comes from `ScoreLeg` and has a nil `Fit`.
- `FitView.OnItsOwn` already formats the standalone grade for the drawer, so any new slip-leg surface can reuse it rather than rebuilding the label.
- `go generate` rewrote `web/static/app.css` for the new utility classes; keep the generated file with the templates.

## Commit

Show leg fit, roles, and reach on slips

The slip and tray now grade each leg against the ticket around it, so people can see why a pick helps or fights the build without losing its standalone grade. The Reach chip states the shot the ticket is taking at a glance.
