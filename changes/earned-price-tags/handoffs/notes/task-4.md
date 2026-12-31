## Done

- Changed the balanced and longshot highlight pools to prefer `Good Price`, widen to `Fair Price` to fill, and never emit `Rip Off`; the balanced fit path now filters to Good/Fair as well, and Safe keeps its existing Fair fallback.
- Verified the optimizer, Quick Picks, Signals `Good Price` tab, and explorer tag filter follow the Price tag instead of a score, and updated the highlights strip copy to say Good Price or Fair Price where pools now fall back.
- Removed the score from the glossary `Signal` definition and updated the analyzer docs for Fair fallback highlights; kept `docs/concepts/analyzer.md` within its 340-line concept budget.
- Added tests pinning Fair Price fills and no `Rip Off` output for every highlights risk mode and the fit path, every optimizer mode, Quick Picks, plus tests that the explorer and Signals filters read tags rather than high scores.
- `go test -short ./...` and `good-vibes docs lint` pass; no analyzer docs error remains.

## Deviations

None.

## Open issues

- None for this task. The remaining eval snapshot version bump, empty `Good Price` policy rows, and replay/record/web test updates belong to Task 5; the archive before/after measurement belongs to Task 6.

## Next-phase notes

- Task 5 still needs `eval.SnapshotVersion` bumped and pinned, policy rows kept when `Good Price` finds no legs, and replayed settled-slip tag assertions across record/replay/eval/web tests.
- Task 6 should run `go run ./cmd/eval --db <prod clone> --format text` before and after and report tag mix, ROI, Parlay letters, and `Good Price` policy counts, naming any shelf or letter-band follow-up without tuning constants.
- The existing Signals fixture carries three intended `Good Price` rows; the `Good Price` tab copy now stays score-free through the glossary entry.

## Commit

fix(board): fill highlight pools from Fair Price

The evidence rule makes Good Price rare, so highlight and optimizer pools now widen to Fair Price instead of leaving shelves empty while still refusing Rip Off.
