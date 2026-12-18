---
slug: context-aware-warnings
run: 20261218-185100-context-aware-warnings
outcome: done
generated: 2026-12-18T19:20:00Z
---

# Run summary: context-aware-warnings

## Outcome

- Status: done
- Branch: context-aware-warnings
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 8 of 8
- Phases: 4
- Checkpoints: 9
- Duration: 27m4s
- Cost: $—
- Fresh input tokens: 1678167
- Cache read tokens: 18790287
- Cache write tokens: 0
- Output tokens: 158326

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 14733053 | $— |
| gemini-4-neon-medium | 5893727 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 16m0s | 59% |
| Gate checks | 2m31s | 9% |
| Review | 3m18s | 12% |
| Other | 5m16s | 19% |

## Phases

### Phase 1: Scope-aware crowding, SGP note dedup, and sweat pacing

Tasks:

- [x] Make `one_game_pile` skip 1-game `games` maps and distinguish `"Everything in one game"` from `"Heavy on one game"` on multi-game slips, and deduplicate `lintSameGameNote` once per game in `lintContext.finish` in `internal/analyzer/lint.go`; update `internal/analyzer/catalog.go`, `internal/analyzer/lint_test.go`, `internal/analyzer/lint_copy_test.go`, `GLOSSARY.md` (`## Construction linter` same-game note wording), `docs/concepts/analyzer.md`, and `docs/reference/analyzer-rules.md`.
- [x] Suppress `"All eggs in the 1 PM basket. Done by 4:30."` in `internal/analyzer/pacing.go` when every game with a kickoff in `games` sits in the `Early` window; update `internal/analyzer/parlay_test.go`, `internal/analyzer/parlay_internal_test.go`, and `## Sweat pacing` in `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.

Phase totals: 2 checkpoints, 2m56s, $—, 2205978 input / 19371 output / 2013071 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Make `one_game_pile` skip 1-game `games` maps and distinguish…

- Updated `oneGamePile` in `internal/analyzer/lint.go` to return `nil` when `len(c.games) <= 1` and to title multi-game pile findings `"Everything in one game"` when `len(group) == len(c.legs)` or `"Heavy on one game"` otherwise.
- Added `legGame map[int64]string` on `lintContext` and moved `lintSameGameNote` out of `finding` into `finish`, appending the note once per game to the first sorted Green same-game finding.
- Updated `lintOneGamePile` in `internal/analyzer/catalog.go`, expanded `internal/analyzer/lint_test.go` for 1-game, all-in, and heavy pile titles plus per-game Green note deduplication, and checked both title variants in `internal/analyzer/lint_copy_test.go`.
- Added a second scheduled game to `TestHelpBubblesTargetExistingDocsAnchors` in `internal/web/help_bubble_test.go` so the three legs in game 1 still trigger `one_game_pile` on a multi-game slate and render a `#lint-` help bubble.
- Updated `GLOSSARY.md` (`## Construction linter`), `docs/concepts/analyzer.md`, and `docs/reference/analyzer-rules.md` to match the new `one_game_pile` scope and per-game same-game note behavior.

### Task 2: Suppress `"All eggs in the 1 PM basket. Done by 4:30."` in…

- Added `hasEligibleWindowOutsideEarly(games map[string]Game) bool` in `internal/analyzer/pacing.go` (skipping zero kickoffs) and passed it into `pacingNote(groups, hasNonEarlyEligible)`.
- Gated `"All eggs in the 1 PM basket. Done by 4:30."` on `hasNonEarlyEligible` so Early-only slips stay quiet while multi-window slates still show the note.
- Updated `TestPacingNotes` in `internal/analyzer/parlay_test.go` to cover both an Early-only slip (empty note) and a multi-window slate (note shown), and updated `TestPacingCopyNeverLectures` in `internal/analyzer/parlay_internal_test.go` for the new `pacingNote` signature.
- Updated `## Sweat pacing` in `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` to document the multi-window requirement.

### Phase 2: Recalibrate existing rules and fold stacked Under conflicts

Tasks:

- [x] Downgrade `pass_vs_rush` to Yellow, tighten `trailing_rb` (ML `>= +175`), split `dog_spread_fav_ml` at `+3.5` into Red `dog_spread_fav_ml` and Yellow `dog_spread_fav_ml_middle`, raise `blowout_passing` to `-9.5`, and require `clearFavorite` (`<= -2.5` spread or `<= -140` ML) in `fav_rb_td` across `internal/analyzer/rules.go`, `internal/analyzer/lint.go`, and `internal/analyzer/catalog.go`; update tests in `internal/analyzer`, Red-fit fixture in `internal/board/highlights_test.go`, and `-7.5` `blowout_passing` fixtures in `internal/web/analyzer_test.go` and `internal/web/pick_test.go`, plus `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.
- [x] Fold overlapping `fav_spread_under` spreads into `total_contradiction` on the same game-total `UNDER` leg in `internal/analyzer/lint.go` so one Red banner names all conflicting legs and `gradeParlay` charges `-8` once; add overlap and standalone tests in `internal/analyzer/lint_test.go` and `internal/analyzer/parlay_test.go`, keep `lintCopyFixture` exercising both codes, and update `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.

Phase totals: 2 checkpoints, 6m19s, $—, 4437864 input / 32326 output / 4110147 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Downgrade `pass_vs_rush` to Yellow, tighten `trailing_rb` (ML `>= +175`), split…

- Recalibrated linter thresholds in `internal/analyzer/rules.go`: raised `blowoutSpread` to `-9.5`, added `trailingML = 175`, `middleSpreadMax = 3.5`, `clearFavSpread = -2.5`, and `clearFavML = -140`, updated `trailingUnderdog` to require `+4.5` spread or `+175` ML, and added `clearFavorite`.
- Updated `internal/analyzer/lint.go` and `internal/analyzer/catalog.go`: downgraded `pass_vs_rush` from Red to Yellow with busy-offense copy, split `dog_spread_fav_ml` at `+3.5` into Red `dog_spread_fav_ml` and Yellow `dog_spread_fav_ml_middle` (`"Threading the middle"`), and switched `fav_rb_td` to `clearFavorite`.
- Updated tests across `internal/analyzer/lint_test.go`, `internal/analyzer/lint_copy_test.go`, `internal/board/highlights_test.go`, `internal/board/highlights_fit_internal_test.go`, `internal/web/analyzer_test.go`, `internal/web/pick_test.go`, and `internal/web/slips_test.go` (covering threshold boundaries, zero Parlay grade penalty for Yellow findings, Red `blowout_passing` fit-ranking fixtures, `-10.5` blowout fixtures, and `pass_vs_rush` no longer blocking highlights combos/fits).
- Updated the Construction linter tables and highlights note in `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.

### Task 4: Fold overlapping `fav_spread_under` spreads into `total_contradiction` on the same…

- Added `foldedUnderIDs` on `lintContext` and `isFavRunawaySpread` in `internal/analyzer/lint.go`, running `totalContradiction()` before `favSpreadUnder()` so any same-game favorite spread at `-6.5` or shorter folds into `total_contradiction` and suppresses the duplicate `fav_spread_under` banner on that `UNDER`.
- Updated `internal/analyzer/lint_copy_test.go` (`lintCopyFixture`) with a third game (`kc-lv`: `KC -7.5` + `Under 41.5`) so the fixture still exercises both `total_contradiction` and standalone `fav_spread_under`.
- Added overlap and separate-game standalone tests in `internal/analyzer/lint_test.go` and a `-8` single-charge Parlay grade test in `internal/analyzer/parlay_test.go`.
- Updated `fav_spread_under` and `total_contradiction` rows in `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.

### Phase 3: Add new findings, pre-kickoff gating, and optimizer parity

Tasks:

- [x] Add Red `total_over_contradiction` (suppressing double-fires with `book_refuses` mutually exclusive team totals), Yellow `receiver_cluster` (2+ distinct same-team receivers' Overs without a same-team QB passing Over, framed around shared passing-game exposure), Green `quiet_game_stack` (passing Under + same-team receiving Under, folding in `TOTAL UNDER` when present), and Green `dog_passing_stack` (`+6.5+` underdog spread + same-team passing/receiving yards Over) in `internal/analyzer/correlation.go`, `internal/analyzer/lint.go`, and `internal/analyzer/catalog.go` with unit/copy tests and updates to `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.
- [x] Add `Game.Started` pre-kickoff gating in `internal/analyzer/analyzer.go` and `internal/analyzer/signals.go` (skipping live-roster injury merges when started), add pre-kickoff Yellow `injured_player` (Out/IR/Doubtful, grouped per player) and `weather_over` (severe outdoor wind/gusts/precip/freezing precip on passing/receiving/kicking/total Overs, grouped per game) in `internal/analyzer/lint.go` and `internal/analyzer/catalog.go`, update `internal/board/optimizer.go` (`countLintStacksAndYellows`, `precomputeLintMasks`, `leafPairCounts`) for new Green stacks and single-leg Yellows, add unit/signal/optimizer tests, and update `GLOSSARY.md` (`## Construction linter`), `docs/concepts/analyzer.md`, and `docs/reference/analyzer-rules.md`.

Phase totals: 2 checkpoints, 3m34s, $—, 3588565 input / 39816 output / 3332221 cache read / 0 cache write tokens

Checkpoints: task-5, task-6 Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add Red `total_over_contradiction` (suppressing double-fires with `book_refuses`…

- Added `wantsQuietGame`, `totalOverContradictionMatches`, `quietGameStackMatches`, and `dogPassingMatches` in `internal/analyzer/correlation.go` and the `dogPassingSpread` constant in `internal/analyzer/rules.go`.
- Wired Red `total_over_contradiction` (suppressing double-fires when every qualifying leg is a `TEAM_TOTAL` `UNDER` already caught by `book_refuses`), Yellow `receiver_cluster` (2+ distinct same-team receivers' Overs without a same-team QB passing Over), Green `quiet_game_stack` (passing Under + different same-team receiver Under, folding in same-game `TOTAL` `UNDER` when present), and Green `dog_passing_stack` (`+6.5+` underdog spread + same-team passing/receiving yards Over) into `internal/analyzer/lint.go` and `internal/analyzer/catalog.go`.
- Updated `internal/analyzer/lint_copy_test.go` and added unit tests for all four rules in `internal/analyzer/lint_test.go`.
- Documented the four new codes in `docs/concepts/analyzer.md` (trimming redundant inline backticks and prose to stay within line and span budgets) and `docs/reference/analyzer-rules.md`.

### Task 6: Add `Game.Started` pre-kickoff gating in `internal/analyzer/analyzer.go` and…

- Added `Game.Started` in `internal/analyzer/analyzer.go`, set it in `GameFromDB` (`game.Status != "" && game.Status != db.GameScheduled`), and skipped `MergeGameInjuries` in `loadSignals` when `converted.Started` is true.
- Added pre-kickoff Yellow `injured_player` (Out, IR, Injured Reserve, Doubtful; grouped per player per game; matches by athlete ID or case-insensitive name across `leg.Team` or all teams when empty) and Yellow `weather_over` (outdoor games with 18+ mph wind, 28+ mph gusts, 0.15+ in rain, or freezing precip on passing, receiving, kicking, or total Overs; grouped per game) in `internal/analyzer/lint.go` and `internal/analyzer/catalog.go`.
- Updated `internal/board/optimizer.go` so `countLintStacksAndYellows` recognizes `quiet_game_stack` and `dog_passing_stack`, `precomputeLintMasks` tracks `itemYellow` per pool item and subtracts it from `pairYellow`/`slipYellow`, and `leafPairCounts` adds `itemYellow[ia]` once per chosen leg.
- Added unit, copy, signal, and optimizer tests in `internal/analyzer/lint_test.go`, `internal/analyzer/lint_copy_test.go`, `internal/analyzer/signals_test.go`, and `internal/board/optimizer_internal_test.go`.
- Updated `GLOSSARY.md` (`## Construction linter`), `docs/concepts/analyzer.md` (trimmed to stay within the 305-line budget), and `docs/reference/analyzer-rules.md`.

### Phase 4: Fix offline eval team backfill and marginal correlation lift

Tasks:

- [x] Backfill missing `Team` from `rosterLookupEntry` (scoped to the game's home/away teams) inside `buildCanonicalLegs` in `internal/eval/loader.go` with empty-team quote-hold fallback in `lookupQuoteHold`, and add regression tests in `internal/eval/eval_test.go` verifying Parlay/Odds API prop deduplication and `same_team`/`opp` classification.
- [x] Switch `buildPairDiscovery` (`internal/eval/pairs.go`) and `buildLinterCorrelations` (`internal/eval/eval.go`, including `LintYellow`) to measure correlation lift against empirical marginals `HitA * HitB` (falling back to `expectedSum / n` when `indep` is `0` or `1`), and add tests in `internal/eval/eval_test.go` verifying skewed marginal hit rates do not produce spurious discoveries while true correlations still surface.

Phase totals: 3 checkpoints, 13m48s, $—, 10049332 input / 62418 output / 9190235 cache read / 0 cache write tokens

Checkpoints: task-7, task-8, final Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Backfill missing `Team` from `rosterLookupEntry` (scoped to the game's home/away teams)…

- Added normalized `team` to `rosterLookupEntry` in `internal/eval/loader.go` and populated it in `indexRosterPlayers`.
- Updated `buildCanonicalLegs` in `internal/eval/loader.go` to backfill empty `team` from the matched roster entry when `market != "TOTAL"`, `entry.team != ""`, and `entry.team` matches the game's home or away team, before building `canonicalKey`.
- Added an empty-team fallback in `lookupQuoteHold` (`internal/eval/loader.go`) so backfilled legs still resolve quote hold from quotes keyed with `Team: ""`.
- Added regression tests in `internal/eval/loader_internal_test.go` covering Parlay/Odds API prop deduplication, non-game team exclusion, `TOTAL` empty-team preservation, `lookupQuoteHold` fallback and precedence, and `same_team`/`opp` pair classification in `buildPairDiscovery`.

### Task 8: Switch `buildPairDiscovery` (`internal/eval/pairs.go`) and `buildLinterCorrelations`…

- Returned `swapped bool` from `pairArchetype` and tracked canonicalized `wonA`/`wonB` counts on `pairAccum` in `internal/eval/pairs.go`, switching `buildPairDiscovery` to use empirical independence `HitA * HitB` as the baseline (falling back to `expectedSum / n` when `indep <= 0 || indep >= 1`).
- Updated `buildLinterCorrelations` in `internal/eval/eval.go` to include `LintYellow` findings alongside `LintRed` and `LintGreen`, align `wonA`/`wonB` via `pairArchetype`, and compute expected joint rate and lift against `HitA * HitB` with the same `0`/`1` fallback.
- Updated `TestEvaluateSlatePairDiscovery` in `internal/eval/eval_test.go` and `TestBuildCanonicalLegsPairClassificationSameTeamAndOpp` in `internal/eval/loader_internal_test.go` so their fixtures reflect true independence and balanced marginals under the marginal baseline.
- Added `TestPairDiscoveryMarginalBaselineFiltersSkewAndKeepsTrueCorrelation` and `TestEvaluateSlateLinterCorrelationsYellowAndMarginalBaseline` in `internal/eval/eval_test.go`.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Follow-ups:
  - [Docs] GLOSSARY.md terms Construction linter changed or removed; an accepted change must list glossary in amends

## Ship

- Sync: none
- Recipe: ask
