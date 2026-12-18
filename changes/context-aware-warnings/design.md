# Design: Context-aware slip warnings

## Key decisions

- **Approach:** Keep `ReviewSlip(legs, games)` and `Lint(legs, games)` signatures unchanged and derive slip scope
  directly from the `games` map that live slip surfaces already filter with `slips.FilterGamesForSlip`. Recalibrate
  existing rules against the 2026 production archive and 14-week nflverse audit: downgrade `pass_vs_rush` from Red to
  Yellow, split dog-spread/favorite-ML middles at `+3.5` into separate Red and Yellow catalog codes, raise
  `blowout_passing` to `-9.5`, align `trailing_rb` ML to `+175`, require `clearFavorite` for `fav_rb_td`, and fold
  overlapping `fav_spread_under` and `total_contradiction` hits inside `lint.go` so `-8` per Red finding stays exact.
  Add six data-backed findings (`total_over_contradiction`, `receiver_cluster`, `quiet_game_stack`, `dog_passing_stack`,
  and `Game.Started`-gated `injured_player` and `weather_over`), update `board.OptimizeParlays` for the new Green stacks
  and single-leg Yellows, and fix `internal/eval` roster team backfill and marginal-adjusted correlation lift.
- **Touches:** `internal/analyzer` (`analyzer.go`, `rules.go`, `correlation.go`, `lint.go`, `pacing.go`, `catalog.go`,
  `signals.go`, and tests), `internal/board` (`optimizer.go`, `optimizer_test.go`, `highlights_test.go`),
  `internal/eval` (`loader.go`, `pairs.go`, `eval.go`, and tests), targeted test fixtures in `internal/web`
  (`analyzer_test.go`, `pick_test.go`), plus `GLOSSARY.md`, `docs/concepts/analyzer.md`, and
  `docs/reference/analyzer-rules.md`. Must not change: `ReviewSlip`/`Lint`/`ScoreParlay` signatures, `Price tag` or
  `Parlay grade` scoring math, web templates, database schema, or Record Book replay caching semantics.
- **Done when:** A 1-game slip shows zero `one_game_pile` noise and repeats the same-game payout note at most once per
  game; an Early-only slip hides the 1 PM pacing note; `pass_vs_rush`, pick'em moneylines, wide intentional middles, and
  single-TD pass-catch stacks no longer fire Red; a favorite spread + Under + two passing Overs emits one folded Red
  banner (`-8` once); `total_over_contradiction`, `receiver_cluster`, `quiet_game_stack`, `dog_passing_stack`,
  `injured_player`, and `weather_over` emit their intended findings (with weather/injury gated to scheduled games only);
  `cmd/eval` backfills missing prop teams and computes marginal-adjusted correlation lift without Over/Under skew;
  `/docs/grading` renders every code from `Catalog()`; and `go test -race ./...` and `golangci-lint run ./...` pass.

## Context

`internal/analyzer` is pure Go with no I/O or clock. All slip review surfaces already pass an eligible-game map:

- `internal/web/slips.go` (`buildSlipPage`, `slipHighlights`) and `internal/web/pick.go` (`pickDockData`, `pickDetail`
  with legs) filter the week's games via `slips.FilterGamesForSlip(allWeekGames, slip)` before calling
  `analyzer.LoadSlipSignals` or `analyzer.LoadBoardSignals`.
- `internal/analyzer/signals.go` (`loadSignals`) already populates `Game.Weather` (via `GameFromDB`) and `Game.Injuries`
  (via `MergeGameInjuries` using live `roster_players` + `game.InjuriesJSON`), even when `game.Status` is `FINAL` or
  `LIVE`.
- `internal/analyzer/catalog.go` is the single source of truth for `/docs/grading` (`internal/web/analyzer.go`),
  enforced by `TestCatalogCoversEveryCode` and `TestLintCopyNeverLectures`. Every `CatalogEntry` has one `Severity` per
  `Code`, and `assertValueCopy` blocks lecturing words (`+ev`, `edge`, `win probability`, `fewer legs`, etc.).
- `internal/analyzer/parlay.go` (`gradeParlay`, `ScoreParlay`) charges `-8` per `LintRed` finding (capped at `-20`).
- `internal/board/optimizer.go` precomputes pairwise Red/Green/Yellow counts via `analyzer.Lint(pairLegs[:], games)` for
  same-game pairs and `analyzer.Lint(buf, games)` against existing slip legs, hardcoding recognized Green stack codes in
  `countLintStacksAndYellows` and assuming Yellow findings only arise from multi-leg combinations.
- `internal/replay/record.go` runs `ReviewSlip` over `week.Games` and stores only `Parlay.Letter`, `Parlay.Score`,
  `TicketHoldPct`, `HasBloat`, `HighHoldLegs`, `RedCodes`, and `GreenCodes` (never Yellow findings or `SweatPacing`).
- `internal/eval/loader.go` (`buildCanonicalLegs`) looks up roster `athleteID` and `position` for archived props but
  leaves empty `row.Team` unfilled, splitting players across `team=""` and `team="NE"` canonical legs and dropping
  same-team/opponent classification in `pairs.go`. Meanwhile, `internal/eval/pairs.go` and `eval.go` compare joint hits
  against implied odds (`E[pA * pB]`) instead of empirical marginals (`HitA * HitB`), turning seasonal Over/Under skew
  into spurious discoveries, and `buildLinterCorrelations` skips `LintYellow`.

```mermaid
flowchart LR
  Web["web slips / pick / highlights"] -->|"FilterGamesForSlip"| Load["LoadSlipSignals / LoadBoardSignals"]
  Load -->|"games map (eligible games)"| Review["ReviewSlip(legs, games)"]
  Review --> Lint["Lint(legs, games)"]
  Review --> Pace["sweatPacing(legs, games)"]
  Review --> Grade["gradeParlay (-8 per Red)"]
  Lint --> Grade
  Lint --> Opt["board.OptimizeParlays"]
  Lint --> Eval["internal/eval (loader, pairs, eval)"]
  Catalog["analyzer.Catalog()"] --> Guide["/docs/grading"]
```

## Approach

### 1. Scope-aware linting, SGP note deduplication, and sweat pacing

No new parameters are added to `ReviewSlip`, `Lint`, or `sweatPacing`.

- **`one_game_pile` (`internal/analyzer/lint.go`):**
  - Return `nil` when `len(c.games) <= 1`. This suppresses the warning on 1-game Thursday night and custom 1-game slips,
    while still warning on multi-game slates such as a 3-game Thanksgiving Thursday.
  - When `len(group) >= 3` on a multi-game slate, set `Title` to `"Everything in one game"` if
    `len(group) == len(c.legs)`, else `"Heavy on one game"`. Keep the detail format unchanged.
- **Per-game same-game payout note (`internal/analyzer/lint.go`):**
  - Stop appending `lintSameGameNote` inside `c.finding(...)`.
  - Track `legGame map[int64]string` on `lintContext` (populated when indexing `legs`).
  - Inside `c.finish(findings)`, after deduplication and sorting (Red → Yellow → Green, by first leg position then
    code), walk the sorted findings with `notedGame := make(map[string]bool)`. For each `LintGreen` finding with
    `SameGame` and a non-empty `gameID := c.legGame[finding.LegIDs[0]]`, append `" " + lintSameGameNote` only when
    `!notedGame[gameID]`, then mark `notedGame[gameID] = true`.
- **`sweatPacing` (`internal/analyzer/pacing.go`):**
  - Add `hasEligibleWindowOutsideEarly(games map[string]Game) bool`, which scans `games`, skips zero kickoffs, and
    returns `true` if any game has `pacingLabel(g.Kickoff) != "Early"`.
  - Pass that boolean to `pacingNote(groups, hasNonEarlyEligible)`. Only emit
    `"All eggs in the 1 PM basket. Done by 4:30."` when `hasNonEarlyEligible` is `true`.

### 2. Recalibrated rules and folded Under conflicts

Update constants, severities, and predicates in `internal/analyzer/rules.go`, `internal/analyzer/correlation.go`,
`internal/analyzer/lint.go`, and `internal/analyzer/catalog.go`:

| Rule | Current | New | Severity & Code |
| ---- | ------- | --- | --------------- |
| Pass and run on one team | Red (`-8`) | Yellow (`0`), copy notes both need a big offensive day | Yellow `pass_vs_rush` |
| Trailing back | Spread `>= +4.5` or any `ML > 0` | Spread `>= +4.5` or `ML >= +175` | Red `trailing_rb` |
| Dog spread + fav ML | Any spread `> 0` + opp ML | Spread `<= +3.5` + opp ML | Red `dog_spread_fav_ml` |
| Dog spread + fav ML (wide) | (same Red rule) | Spread `> +3.5` + opp ML | Yellow `dog_spread_fav_ml_middle` (`"Threading the middle"`) |
| Blowout passing | Spread `<= -7.0` | Spread `<= -9.5` | Red `blowout_passing` |
| Favorite and his back | Any spread `< 0` or any `ML < 0` | Spread `<= -2.5` or `ML <= -140` (`clearFavorite`) | Green `fav_rb_td` |

- **Why downgrade `pass_vs_rush` to Yellow:** Across 415 2026 nflverse team-games, QB passing yards and RB rushing show
  essentially zero negative correlation (`r = -0.019` yards, `-0.020` carries), and archived odds show `+4.8%` to
  `+5.3%` marginal-adjusted lift. Keeping it as Yellow gives a sharp heads-up
  (`"%s wants the ball in the air while %s wants carries. Both need a busy offense to get there."`) without docking `-8`
  off the Parlay grade or dropping valid fit highlights. Update `internal/board/highlights_test.go` (`fitFixture`) to
  use a true Red conflict (e.g., `blowout_passing` at `-10.5` or `book_refuses`) to test Red-filtering.
- **Why split `dog_spread_fav_ml` into two codes:** `CatalogEntry` and `/docs/grading` map one `Code` to one `Severity`,
  and `replay` / `eval` aggregate findings by `Code`. Two codes keep Red (`<= +3.5`) and Yellow (`> +3.5`) unambiguous
  on every surface.
- **Why keep `clock_drain_stack` on `favorite(spread)`:** `clockDrainMatches` already requires `marketSpread` (never
  moneyline), and `clearFavorite` only replaces `favorite` in `favRBTouchdown` (so `-105`/`-110` pick'em moneylines stop
  firing Green on both sides).
- **Folding stacked Under Reds (`fav_spread_under` + `total_contradiction`):**

```mermaid
flowchart TD
  U["Game TOTAL UNDER leg"] --> Q{"2+ same-game needsPoints legs?"}
  Q -- "No" --> F1{"Same-game spread <= -6.5?"}
  F1 -- "Yes" --> R1["Emit Red fav_spread_under (-8)"]
  F1 -- "No" --> NONE["No Under Red"]
  Q -- "Yes" --> F2{"Same-game spread <= -6.5?"}
  F2 -- "Yes" --> R2["Emit 1 Red total_contradiction (-8)<br/>include fav spreads · suppress fav_spread_under"]
  F2 -- "No" --> R3["Emit 1 Red total_contradiction (-8)"]
```

- Run `totalContradiction()` before `favSpreadUnder()` (or compute folded Under IDs in a helper on `lintContext`). When
  `totalContradictionMatches` matches an Under leg `u`, also collect any same-game `SPREAD` legs with
  `*Line <= -6.5 + lineMatchEpsilon`. Append them to `total_contradiction`'s matched legs, record `u.ID` in
  `c.foldedUnderIDs`, and skip `u.ID` in `favSpreadUnder()`.
- In `optimizer.go`, 2-leg pair masks test `{favSpread, under}` alone, so `fav_spread_under` still fires Red and prunes
  that pair. On a full slip with `{favSpread, under, passOver, recOver}`, `Lint` emits one Red finding and `gradeParlay`
  charges `-8` once with zero changes to `gradeParlay` or `ScoreParlay`.

### 3. Six new deterministic findings and pre-kickoff gating

Add six catalog-backed lint codes:

1. **Red `total_over_contradiction` (`"Over and the unders"`):**
   - Matches a game `TOTAL` `OVER` paired with 2 or more same-game legs matching `wantsQuietGame(leg)`:
     `Side == sideUnder` on `PASS_YDS`, `PASS_TDS`, `REC_YDS`, `RECEPTIONS`, or `TEAM_TOTAL` (excluding rushing Unders,
     since pass-heavy shootouts often hit Overs while rushing goes Under).
   - **No double-fire with `book_refuses`:** Check `teamTotalConflicts(c.legs)`. If every qualifying leg for a
     `TOTAL OVER` is a `TEAM_TOTAL UNDER` already covered by a `book_refuses` team-total conflict on that same
     `TOTAL OVER`, skip emitting `total_over_contradiction`.
   - Copy: `"%s needs a shootout, but %s want a quiet game. One side is going to lose."`

2. **Yellow `receiver_cluster` (`"Same passing game"`):**
   - Groups `REC_YDS` and `RECEPTIONS` `OVER` legs by `(gameID, team)`.
   - Counts distinct players via `playerKey(leg)` (so two props on the same receiver do not trigger).
   - Fires when `distinctPlayers >= 2` and no same-game, same-team `PASS_YDS` or `PASS_TDS` `OVER` leg exists on the
     slip.
   - Framed around shared passing-game concentration (consistent with positive teammate correlation `r = +0.10..+0.14`,
     not target cannibalization).
   - Copy:
     `"%d receivers on one team (%s) with no quarterback passing over. One quiet day from the passing game sinks them all."`

3. **Green `quiet_game_stack` (`"Quiet-game stack"`):**
   - Mirrors `pass_catch_stack` + `shootout_stack` in one concise rule: matches a same-team passing `UNDER` (`PASS_YDS`
     or `PASS_TDS`) plus one or more same-team receiving `UNDER`s (`REC_YDS` or `RECEPTIONS`, different player), and
     automatically folds in any same-game `TOTAL` `UNDER` leg when present.
   - Copy (with `TOTAL UNDER`): `"%s, %s, and game %s all want a quiet passing day. One stalled offense wins them all."`
   - Copy (2-leg, without `TOTAL UNDER`): `"%s and %s move together. If the passing game stalls, both cash."`

4. **Green `dog_passing_stack` (`"Underdog air attack"`):**
   - Matches a big underdog spread (`SPREAD` with `*Line >= +6.5 - lineMatchEpsilon`) paired with one or more same-team
     passing or receiving yards `OVER`s (`PASS_YDS` or `REC_YDS`, `Side == sideOver`).
   - Backed by `+8.0%` marginal-adjusted lift in the 2026 archive: big underdogs typically cover by throwing.
   - Copy: `"%s usually stays inside the number through the air, right where %s wants to live."`

5. **Pre-kickoff gating via `Game.Started` (`internal/analyzer/analyzer.go`, `signals.go`):**
   - Add `Started bool` to `analyzer.Game` (zero value `false` = scheduled/pre-kickoff, so existing struct literals in
     unit tests stay pre-kickoff by default).
   - In `GameFromDB`, set `Started: game.Status != "" && game.Status != db.GameScheduled`.
   - In `loadSignals`, only call `MergeGameInjuries(game, rosters)` when `!converted.Started` (so live `roster_players`
     updates never attach to live or finished games on historical slips).

6. **Yellow `injured_player` (`"Injury check"`):**
   - Skips games where `game.Started` or `len(game.Injuries) == 0`.
   - Checks every player leg (`playerKey(leg) != ""`). Matches against `game.Injuries[leg.Team]` (or all teams in
     `game.Injuries` when `leg.Team == ""`) by `AthleteID` when both IDs are set, else case-insensitive `FullName`.
   - Fires only on severe statuses (`out`, `ir`, `injured reserve`, `doubtful` — case-insensitive trimmed);
     `Questionable` stays quiet.
   - Groups multiple props on the same player in the same game into one finding so a player with two props emits one
     banner.
   - Copy: `"%s — %s is listed %s. Worth a quick look before kickoff."`

7. **Yellow `weather_over` (`"Weather heads-up"`):**
   - Skips games where `game.Started`, `game.Indoor`, or `game.Weather == nil`.
   - Severe outdoor trigger (validated against `-25.7%` total Over drop in severe weather vs. `-1.6%` in moderate):
     `WindMPH >= 18.0`, or `GustMPH >= 28.0`, or `PrecipIn >= 0.15`, or freezing precipitation
     (`PrecipIn > 0 && TempF > 0 && TempF <= 32`).
   - Collects all affected same-game Overs (`TOTAL`, `TEAM_TOTAL`, `PASS_YDS`, `PASS_TDS`, `REC_YDS`, `RECEPTIONS`,
     `KICKER_PTS` with `Side == sideOver`) into **one** finding per game.
   - Copy: `"%s forecast works against %s."` where the weather phrase joins only the triggering conditions (e.g.,
     `"22 mph wind, 31 mph gusts"`, `"0.20 in rain"`, or `"snow and 28°F"`).

### 4. Optimizer Green-stack and single-leg Yellow parity (`internal/board/optimizer.go`)

```mermaid
flowchart LR
  Pool["Pool item i"] -->|"Lint([item_i], games)"| IY["itemYellow[i]"]
  Pair["Same-game pair (i, j)"] -->|"Lint([i, j], games) - itemYellow[i] - itemYellow[j]"| PY["pairYellow[i][j]"]
  Slip["slipLegs + item i"] -->|"Lint(buf, games) - baseY - itemYellow[i]"| SY["slipYellow[i]"]
  IY --> Leaf["leafPairCounts"]
  PY --> Leaf
  SY --> Leaf
```

- Add `quiet_game_stack` and `dog_passing_stack` to the recognized Green stack switch in `countLintStacksAndYellows`.
- Add `itemYellow []int` to `optSearchState`. Populate it once per pool item in `precomputeLintMasks` by calling
  `analyzer.Lint([]analyzer.Leg{item.leg}, games)` (at most 24 items).
- Store `max(0, yCount - s.itemYellow[i] - s.itemYellow[j])` in `s.pairYellow[i][j]` and
  `max(0, y - baseY - s.itemYellow[i])` in `s.slipYellow[i]`.
- Add `s.itemYellow[ia]` once per chosen leg in `leafPairCounts`.
- Result: single-leg Yellows (`injured_player`, `weather_over`) penalize DFS candidates accurately once per leg across
  both cross-game and same-game combos, matching `scoreOptimizerCombo`.

### 5. Offline eval team backfill and marginal correlation baseline (`internal/eval`)

```mermaid
flowchart LR
  Odds["Archived pre-kickoff odds"] --> Canon["buildCanonicalLegs<br/>backfill missing Team from roster"]
  Roster["Archived game roster"] --> Canon
  Canon --> Pairs["buildPairDiscovery<br/>baseline = HitA * HitB"]
  Canon --> LintCorr["buildLinterCorrelations<br/>Red, Yellow & Green · HitA * HitB"]
```

- **Roster team backfill (`internal/eval/loader.go`):**
  - Store `team string` on `rosterLookupEntry` (normalized uppercase from `p.Team`).
  - In `buildCanonicalLegs`, after `lookupRosterPlayer(rosterIdx, normPlayer, team)`, if `team == ""` and
    `market != "TOTAL"` and `entry.team` matches `game.HomeTeam` or `game.AwayTeam`, assign `team = entry.team`
    **before** building `canonicalKey`. That merges Parlay API (`team=""`) and Odds API (`team="NE"`) rows into one
    canonical leg and fixes `same_team`/`opp` pair classification.
  - In `lookupQuoteHold`, if lookup by `(market, team, player, side, line)` misses and `team != ""`, retry with
    `Team: ""` so market quotes built from raw `Team == ""` rows still resolve hold.
- **Marginal-adjusted correlation baseline (`internal/eval/pairs.go`, `internal/eval/eval.go`):**
  - In `pairAccum` (`pairs.go`), track `wonA` and `wonB` (aligned to canonicalized `da`/`db` order so `A` and `B` stay
    consistent across swaps). Compute `indep := (float64(acc.wonA) / n) * (float64(acc.wonB) / n)`. Use `indep` as the
    baseline `eBar` whenever `indep > 0 && indep < 1` (falling back to `acc.expectedSum / n` otherwise) for `LiftPct`,
    `LiftCILowPct`, `LiftCIHighPct`, and `ZScore`.
  - In `buildLinterCorrelations` (`eval.go`), include `LintYellow` alongside `LintRed` and `LintGreen`, track `wonA` and
    `wonB` per rule, and use `HitA * HitB` as the independence baseline when `0 < indep < 1` (falling back to
    `expectedSum / n` otherwise). Keep `LinterCorrelationRow` and `PairCorrelationRow` JSON schemas unchanged so
    `cmd/eval` and `/docs/eval` stay drop-in compatible.

### 6. Rejected alternatives

- **Adding an explicit `SlipContext` struct to `ReviewSlip` / `Lint`:** Rejected because all live callers already pass
  the exact eligible games via `games map[string]Game`. A second struct adds churn and drift risk.
- **Deduplicating Under penalties inside `gradeParlay`:** Rejected because it breaks `-8 per Red finding` across
  `ScoreParlay`, receipts, and `/docs/grading`.
- **Single `dog_spread_fav_ml` code with mixed Red/Yellow severities:** Rejected because `CatalogEntry`,
  `/docs/grading`, and replay/eval code summaries assume one severity per lint code.
- **Keeping `pass_vs_rush` as Red (`-8`):** Rejected after both the 2026 archive (`+4.8%` to `+5.3%` corr lift) and
  14-week nflverse (`r = -0.019`) showed no negative correlation; downgrading to Yellow avoids unfair grade penalties
  while keeping the heads-up.
- **Splitting `quiet_game_stack` into separate 2-leg and 3-leg Green codes:** Rejected to avoid redundant stacked Green
  banners on the same Under ticket (one rule cleanly handles both 2-leg and 3-leg forms).

## Verification

- Standard checks: `go test -race ./...`, `golangci-lint run ./...`, and `good-vibes docs lint` pass with zero errors.
- **Scope & pacing scenarios:**
  - 1-game `games` map with 3+ legs: `one_game_pile` stays quiet; 3-game map with 3 legs in 1 game emits
    `"Everything in one game"`; 3-game map with 3 legs in game A and 1 leg in game B emits `"Heavy on one game"`.
  - Multiple Green findings in the same game (e.g., `pass_catch_stack` + `shootout_stack`): only the first Green banner
    for that game appends `lintSameGameNote`; a Green finding in a second game still gets its own note.
  - 3 Early legs on an Early-only `games` map: `Pacing.Note` is empty; adding a Late/SNF/MNF game to `games` restores
    `"All eggs in the 1 PM basket. Done by 4:30."`.
- **Recalibrated rules & Under-folding scenarios:**
  - `pass_vs_rush`: fires Yellow (0 Parlay grade penalty), not Red; does not drop candidates in
    `board.SelectHighlights`.
  - `trailing_rb`: `+105` and `+165` ML stay quiet; `+175` ML and `+4.5` spread fire Red.
  - `dog_spread_fav_ml`: `+3.5` + opp ML fires Red `dog_spread_fav_ml`; `+4.0` and `+10.5` + opp ML fire Yellow
    `dog_spread_fav_ml_middle` with 0 Parlay grade penalty.
  - `blowout_passing`: `-7.0` and `-8.5` stay quiet; `-9.5` and `-10.5` fire Red.
  - `fav_rb_td`: `-110` and `-135` ML and `-1.5` spread stay quiet; `-140` ML and `-2.5` spread fire Green.
  - Under folding: `{fav -7.5, Under 44.5}` emits `fav_spread_under` (`-8`);
    `{fav -7.5, Under 44.5, Pass Over, Rec Over}` emits one `total_contradiction` naming all four legs and deducts `-8`
    once (not `-16`).
- **New rules, gating & optimizer scenarios:**
  - `total_over_contradiction`: fires Red on `TOTAL OVER` + 2 passing/receiving/team-total Unders; stays quiet on 2
    rushing Unders; does not double-fire Red alongside `book_refuses` on mutually exclusive team totals.
  - `receiver_cluster`: fires Yellow on 2 distinct same-team receivers' Overs without a QB passing Over; stays quiet
    when the same player has two receiving props or when a same-team QB passing Over is present.
  - `quiet_game_stack`: fires Green on Pass Under + same-team Rec Under, and folds in `TOTAL UNDER` when present into
    one Green banner.
  - `dog_passing_stack`: fires Green on `+6.5` or bigger underdog spread + same-team Pass/Rec yards Over; stays quiet on
    `+3.5` spreads.
  - `injured_player` & `weather_over`: fire Yellow on scheduled outdoor/injured games, group multiple legs per player /
    per game, stay quiet on `Questionable`, indoor games, mild wind (`14 mph`), and any game with `Started == true`.
  - `LoadSlipSignals` on a `FINAL` game sets `Started: true` and leaves live-roster injuries unmerged.
  - `OptimizeParlays`: recognizes `quiet_game_stack` and `dog_passing_stack` as Green stacks and penalizes single-leg
    Yellows once per leg across cross-game and same-game combos, matching `scoreOptimizerCombo`.
  - Catalog & copy: `TestLintCopyNeverLectures`, `TestCatalogCoversEveryCode`, and `TestDocsGrading` verify every new
    code renders on `/docs/grading` with non-lecturing copy.
- **Offline eval scenarios (`internal/eval`):**
  - `buildCanonicalLegs` merges `team=""` and `team="NE"` prop rows for the same roster player into one canonical leg
    with `Team == "NE"` and resolves `lookupQuoteHold`.
  - `buildPairDiscovery` emits zero false discoveries when two independent legs both have skewed 65% marginal hit rates
    (e.g., seasonal Under skew), while still flagging true positive/negative joint correlation.
  - `buildLinterCorrelations` audits `LintYellow` rules alongside Red and Green using marginal-adjusted lift; verify on
    today's prod snapshot via `cmd/eval` after implementation.

## Risks

- **Existing analyzer, board, and web test fixtures:** Raising `blowout_passing` to `-9.5`, moving `+6.5` middles to
  Yellow, and downgrading `pass_vs_rush` from Red to Yellow will fail tests written against old thresholds
  (`internal/analyzer/lint_test.go`, `lint_copy_test.go`, `internal/board/highlights_test.go`,
  `internal/web/analyzer_test.go`, `internal/web/pick_test.go`). Mitigated by updating those fixtures in Phase 2 and
  running full `go test -race ./...`.
- **Historical Record Book grade shifts:** Downgrading `pass_vs_rush`, tightening Red thresholds, and adding Red
  `total_over_contradiction` changes replayed Parlay grades on historical slips that hit those edges. This is
  intentional; verified by running `internal/replay` tests to confirm deterministic replay and summary parity.
- **Over-eager weather or injury false positives:** Too-low wind thresholds or un-gated live rosters would recreate the
  noise this change removes. Mitigated by archive-validated severe-weather thresholds (`>= 18 mph` wind / `>= 28 mph`
  gusts / `>= 0.15 in` precip / freezing precip), restricting injuries to Out/IR/Doubtful, and gating both on
  `!game.Started`.
- **Eval baseline change on degenerate synthetic fixtures:** Using `HitA * HitB` in `pairs.go` / `eval.go` can yield `0`
  or `1` if a synthetic test makes every leg win or lose. Mitigated by falling back to `expectedSum / n` when
  `indep <= 0 || indep >= 1` and verifying all `internal/eval` tests pass.

## TODO

### Phase 1: Scope-aware crowding, SGP note dedup, and sweat pacing

Complexity: low (local edits inside `internal/analyzer` reading the existing `games` map with no cross-package seams)

Risk: low (touches only Yellow crowding copy, Green note deduplication, and non-scoring pacing notes, all covered by
deterministic unit and copy tests)

- [x] Make `one_game_pile` skip 1-game `games` maps and distinguish `"Everything in one game"` from
      `"Heavy on one game"` on multi-game slips, and deduplicate `lintSameGameNote` once per game in
      `lintContext.finish` in `internal/analyzer/lint.go`; update `internal/analyzer/catalog.go`,
      `internal/analyzer/lint_test.go`, `internal/analyzer/lint_copy_test.go`, `GLOSSARY.md` (`## Construction linter`
      same-game note wording), `docs/concepts/analyzer.md`, and `docs/reference/analyzer-rules.md`.
- [x] Suppress `"All eggs in the 1 PM basket. Done by 4:30."` in `internal/analyzer/pacing.go` when every game with a
  kickoff in `games` sits in the `Early` window; update `internal/analyzer/parlay_test.go`,
  `internal/analyzer/parlay_internal_test.go`, and `## Sweat pacing` in `docs/concepts/analyzer.md` and
  `docs/reference/analyzer-rules.md`.

### Phase 2: Recalibrate existing rules and fold stacked Under conflicts

Complexity: medium (coordinates severity and threshold updates across `rules.go`, `correlation.go`, `lint.go`, and
`catalog.go`, adds Red-overlap folding, and updates dependent test fixtures across `internal/analyzer`,
`internal/board`, and `internal/web`)

Risk: medium (downgrading `pass_vs_rush` to Yellow, tightening Red thresholds, and folding stacked Under Reds shifts
Parlay grades, Record Book replays, and highlight Red-filtering; unit, copy, board, and web tests guard boundaries and
grade math)

- [x] Downgrade `pass_vs_rush` to Yellow, tighten `trailing_rb` (ML `>= +175`), split `dog_spread_fav_ml` at `+3.5` into
      Red `dog_spread_fav_ml` and Yellow `dog_spread_fav_ml_middle`, raise `blowout_passing` to `-9.5`, and require
      `clearFavorite` (`<= -2.5` spread or `<= -140` ML) in `fav_rb_td` across `internal/analyzer/rules.go`,
      `internal/analyzer/lint.go`, and `internal/analyzer/catalog.go`; update tests in `internal/analyzer`, Red-fit
      fixture in `internal/board/highlights_test.go`, and `-7.5` `blowout_passing` fixtures in
      `internal/web/analyzer_test.go` and `internal/web/pick_test.go`, plus `docs/concepts/analyzer.md` and
      `docs/reference/analyzer-rules.md`.
- [x] Fold overlapping `fav_spread_under` spreads into `total_contradiction` on the same game-total `UNDER` leg in
  `internal/analyzer/lint.go` so one Red banner names all conflicting legs and `gradeParlay` charges `-8` once; add
  overlap and standalone tests in `internal/analyzer/lint_test.go` and `internal/analyzer/parlay_test.go`, keep
  `lintCopyFixture` exercising both codes, and update `docs/concepts/analyzer.md` and
  `docs/reference/analyzer-rules.md`.

### Phase 3: Add new findings, pre-kickoff gating, and optimizer parity

Complexity: medium (spans `internal/analyzer` pre-kickoff signal gating and six new lint rules, `internal/board`
optimizer Green-stack and single-leg Yellow precomputation, and doc/glossary updates while guarding against
`book_refuses` and `pass_catch_stack` overlaps)

Risk: medium (adds a Red rule affecting Parlay grades and highlight filtering, introduces pre-kickoff gating to prevent
live-roster injury leakage on settled slips, and changes optimizer DFS Yellow and Green accounting; unit, optimizer, and
replay tests verify each seam)

- [x] Add Red `total_over_contradiction` (suppressing double-fires with `book_refuses` mutually exclusive team totals),
      Yellow `receiver_cluster` (2+ distinct same-team receivers' Overs without a same-team QB passing Over, framed
      around shared passing-game exposure), Green `quiet_game_stack` (passing Under + same-team receiving Under, folding
      in `TOTAL UNDER` when present), and Green `dog_passing_stack` (`+6.5+` underdog spread + same-team
      passing/receiving yards Over) in `internal/analyzer/correlation.go`, `internal/analyzer/lint.go`, and
      `internal/analyzer/catalog.go` with unit/copy tests and updates to `docs/concepts/analyzer.md` and
      `docs/reference/analyzer-rules.md`.
- [x] Add `Game.Started` pre-kickoff gating in `internal/analyzer/analyzer.go` and `internal/analyzer/signals.go`
      (skipping live-roster injury merges when started), add pre-kickoff Yellow `injured_player` (Out/IR/Doubtful,
      grouped per player) and `weather_over` (severe outdoor wind/gusts/precip/freezing precip on
      passing/receiving/kicking/total Overs, grouped per game) in `internal/analyzer/lint.go` and
      `internal/analyzer/catalog.go`, update `internal/board/optimizer.go` (`countLintStacksAndYellows`,
      `precomputeLintMasks`, `leafPairCounts`) for new Green stacks and single-leg Yellows, add unit/signal/optimizer
      tests, and update `GLOSSARY.md` (`## Construction linter`), `docs/concepts/analyzer.md`, and
      `docs/reference/analyzer-rules.md`.

### Phase 4: Fix offline eval team backfill and marginal correlation lift

Complexity: low (focused edits in `internal/eval/loader.go`, `internal/eval/pairs.go`, and `internal/eval/eval.go` with
clear inputs and no schema or API changes)

Risk: low (offline read-only CLI and report calculations with strong unit test coverage in `internal/eval/eval_test.go`,
preserving JSON shapes and falling back safely on degenerate synthetic marginals)

- [x] Backfill missing `Team` from `rosterLookupEntry` (scoped to the game's home/away teams) inside
      `buildCanonicalLegs` in `internal/eval/loader.go` with empty-team quote-hold fallback in `lookupQuoteHold`, and
      add regression tests in `internal/eval/eval_test.go` verifying Parlay/Odds API prop deduplication and
      `same_team`/`opp` classification.
- [x] Switch `buildPairDiscovery` (`internal/eval/pairs.go`) and `buildLinterCorrelations` (`internal/eval/eval.go`,
      including `LintYellow`) to measure correlation lift against empirical marginals `HitA * HitB` (falling back to
      `expectedSum / n` when `indep` is `0` or `1`), and add tests in `internal/eval/eval_test.go` verifying skewed
      marginal hit rates do not produce spurious discoveries while true correlations still surface.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
