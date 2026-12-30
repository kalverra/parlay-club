# Phase 2: Phase 2: Market-tailored player tiles, overlays, and bar-tap details

## Done

### Task 3: Extend `UsageTile` with `TermSlug` and emit market-scoped…

- Added `TermSlug` to `UsageTile` and market-scoped advanced tiles in `internal/research/player.go` (Time to Throw, Tight-Window %, aDOT, Exp INTs, Separation, Air Yards, YAC, YAC+, 20+ Yd Plays/Runs, Stacked Box %, RYOE/Att, Def Snap %), averaging non-NULL values over the active L5/L10/season window, omitting metrics with fewer than two present weeks, and capping the Shape & Usage card at four tiles with base position tiles filling remaining slots.
- Added `Air Yards` and `Def Snap %` correlated overlays plus weekly `YAC`, `20+ Yd Plays`, and `20+ Yd Runs` correlated detail rows in `internal/research/correlated.go` so they appear in bar-tap inspection strips.
- Added neutral `PASS_INT` actual-vs-expected interception story context in `internal/research/story.go`, gated to at least three weeks with `exp_pass_ints`.
- Added position-group, NULL-NGS fallback, correlated-def, and PASS_INT story unit tests, and updated existing correlated/window expectations.

## Deviations

### Task 3

- Advanced tiles fill the four-tile card before base position tiles; receiving markets and `LONGEST_REC`, rushing markets and `LONGEST_RUSH` apply the stated priority and drop lower-priority tiles at the cap.
- Exp INTs uses an empty `TermSlug` and Def Snap % reuses the existing `snap-share` glossary slug because Phase 3's glossary list has no dedicated entry for those two.

## Open issues

### Task 3

- None.

## Next-phase notes

### Task 3

- Phase 3 should map `UsageTile.TermSlug` into `internal/web/research.go` and render `term-tip` on tiles. New slugs emitted are `time-to-throw`, `tight-window-pct`, `air-yards`, `separation`, `yac`, `explosive-plays`, `stacked-box`, `ryoe`, plus existing `snap-share` for Def Snap %; `Exp INTs` has no slug.
- Correlated stats for receiving markets now include `air_yards`, `yac`, and `explosive_plays`; rushing includes `explosive_plays`; passing includes `air_yards`; defensive markets include `def_snap_pct`.

## Files touched

- `internal/research/correlated.go`
- `internal/research/correlated_test.go`
- `internal/research/player.go`
- `internal/research/player_test.go`
- `internal/research/story.go`
- `internal/research/story_test.go`
- `internal/research/window_test.go`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: generate 400ms, mod 0s, lint reused, test reused, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
