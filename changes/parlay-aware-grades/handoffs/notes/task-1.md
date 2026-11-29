# Task 1 handoff

## Done

- Added `ReachCap`, `SlipGrade.Capped`, `ShownLetter()`, and `applyReachCap` with the linear squeeze, Wishful Build / Scratch-Off descriptors, and cap lines.
- Applied the cap on both graded `V2Engine.EvaluateSlip` return paths: the one-leg builder and the multi-leg builder. `Letter`, `Score`, and `Diagnostics` still carry the build grade.
- Covered the squeeze property over every score 0–100 for both bands, the band table, the Week 12 A 91 at 4.8% regression (B 80, Wishful Build, Long shot line, still Tough Beat), and engine-level six-chalk, five -110, six -110, one-leg long shot, and thin-slip cases.
- Proved evals unchanged: ran `go run ./cmd/eval --dataset internal/eval/testdata/benchmark_dataset.json --all --format markdown` before and after the change; `diff` was empty.
- Changed the `AGENTS.md` product rule to "Funny, never blocking", rewrote **Reach** and **Build grade**, and added **Reach cap** in `GLOSSARY.md`.

## Deviations

- The design's "one-leg +900 slip (~9%) with an A build shows B" cannot happen through the engine: at +900 and 9% the price build is a C, and the fair chance that builds an A at +900 is above the 10% Fun shot edge. The integration test uses +1200 at 9%, which keeps the build an A and the reach a Long shot; the direct `applyReachCap` table also covers an A 91 at 9%.
- `formatCapChance` duplicates the `web` percent formatter for now. Phase 2's planned move to `parlay.FormatChance` should replace it.

## Open issues

- The web, combo highlight, and docs still read the build letter. That is expected; the next Phase 1 task switches `SlipGradeView` and the highlight to `ShownLetter()` and adds `CapLine`.
- `Capped` is not a `GradeFactor`, so eval factor stats and price calibration never see it.

## Next-phase notes

- `SlipGrade.Capped` is nil when Reach did not move the score, so `ShownLetter()` is the safe display accessor.
- Cap copy and descriptors are constants in `internal/analyzer/reach_cap.go`; the Phase 4 banned-phrase test should include `Capped.Line`.
- The cap runs after every existing danger/warn cap, so a capped score can only come from `g.Score` above the band floor.

## Commit

Cap slip letters by Reach

A slip's shown letter now drops to B for a Long shot and C for a Lottery ticket while the build grade keeps pricing the ticket. Evals and Process vs. Outcome still read the unchanged build letter.
