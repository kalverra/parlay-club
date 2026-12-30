# Phase 2: Phase 2: Bounded conviction nudge in personal bankroll sizing

## Done

### Task 3: Extend `internal/bankroll` (`SuggestInput`, `SuggestKelly`, `SuggestHorizon`) with…

- Extended `internal/bankroll` with `ConvictionInput` on `KellyInput`, `HorizonInput`, and `Service.Suggest`: 75/25 shrinkage toward the market chance, a `[0.75, 1.25]` scale-ratio cap, and a `0.75x` pure-vibes trim with both-amount helpers.
- Wired counting legs' saved estimates and vibes tiers into `wagerView` and `pick-tray` suggestions in `internal/web`, adding conviction data attributes and suggestion notes to the wager and tray templates plus matching `app.js` live-preview math.
- Added bankroll unit tests and web handler tests for bounded high/low nudges, pure-vibes trims in Kelly-inspired and Horizon modes, and byte-identical unrated suggestions.
- Updated `docs/concepts/bankroll.md` and `docs/reference/odds-math.md`.

## Deviations

### Task 3

- The bankroll package has `KellyInput` and `HorizonInput` rather than a `SuggestInput`; extended both input structs and added a `ConvictionInput` parameter to `Service.Suggest`.
- Added `Suggestion.Note` and a dedicated helper-note element in the wager and tray templates for the pure-vibes copy, and mirrored the conviction math in `web/static/app.js` so live previews do not overwrite server-rendered nudges on load or input.

## Open issues

None.

## Next-phase notes

### Task 3

- `convictionInputFromLegs` in `internal/web/reasoning.go` filters to counting legs (`Result.Counts()`) and leaves `PlayerCombinedProb` at zero if any counting leg lacks a usable chance; future surfaces can reuse it.
- `Service.Suggest` now takes a `ConvictionInput` argument; its zero value preserves the old unrated dollars, labels, and horizon pacing exactly.
- Record Book can read saved `EstHitPct`/`VegasHitPct`/`ConvictionTier` directly from settled legs; bankroll sizing needs no further changes for that phase.

## Files touched

- `docs/concepts/bankroll.md`
- `docs/reference/odds-math.md`
- `internal/bankroll/bankroll_test.go`
- `internal/bankroll/service.go`
- `internal/bankroll/sizing.go`
- `internal/web/conviction_bankroll_test.go`
- `internal/web/pick.go`
- `internal/web/reasoning.go`
- `internal/web/slips.go`
- `web/static/app.js`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: gv-fix changed: docs/reference/odds-math.md, generate 500ms, mod 0s, lint 10.4s, test 6.6s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
