# Design: Measure ticket hit chance against the archive

## Key decisions

**Approach:** Clean the slate first, then measure two things on it with one interval method. Tickets get their own
sample, split by which way the legs lean, with cross-game tickets as the control. Pairs keep one estimate row per
archetype, and today's Red and Green candidate lists become views of that table. We ruled out adding a predicted chance
to the Parlay grade sample, because it mixes helping and hurting legs and has too few same-game wins.

**Touches:** `internal/eval`, `cmd/eval`, and the Market-wide eval page. The analyzer, the linter's rules, slip screens,
and the synthetic Parlay grade sampling rules stay the same.

**Done when:** a report built from the 2026-12-29 clone shows no player prop counted twice in a game, a two-leg
all-Under gap of roughly +7 points for both same-game and cross-game tickets with an excess near zero, and a lift of
roughly +15 points for receiving yards over with the same player's receptions over.

## Context

- `LoadMarketSlate` calls `evaluateFinalGame` per game. `buildCanonicalLegs` (`internal/eval/loader.go`) groups archived
  odds rows by `canonicalKey{market, team, playerKey, side, line}` and takes the median price across books.
- `backfillPropTeam` fills a blank team only from the archived pre-kickoff roster. When no roster was archived before
  kickoff, a row with no team and a row with one become two canonical legs. On the clone that is 41 games, about 2,400
  duplicate settled legs, and 2,591 primary-leg keys split across a blank and a real team.
- `primaryMarketLegs` keeps one line per market, team, player, and side. Its key includes the team, so duplicates
  survive into pairs and sampled tickets.
- `pairArchetype` returns relationship `game` when either leg has no team. That is right for a game `TOTAL` and wrong
  for a prop with an unknown team.
- `buildPairDiscoveryCtx` compares the joint hit rate with the product of the two *actual* hit rates, not of predicted
  chances. The context-aware-warnings ADR chose that so an Over or Under skew cannot fake a stack. Keep it.
- `wilsonCI95` treats pairs as independent. On the clone its error is about 2.5 times too wide for same-player pairs and
  too narrow for some cross-player ones.
- `Report` is published as `SnapshotPayload` JSON keyed by `SnapshotVersion` (`v2`). The deploy workflow computes a new
  version's report before draining the old revision. The backup workflow refreshes it nightly. The server never
  recomputes it outside the sandbox.
- `eval` may import `analyzer`, `db`, `parlay`, `grader`, and `replay`. None of them may import `eval`.

### Before

```mermaid
flowchart TD
  ROWS["Archived odds rows"] --> CANON["buildCanonicalLegs<br/>team from roster only"]
  CANON --> DUP["Same prop twice<br/>blank team and real team"]
  DUP --> PAIRS["buildPairDiscoveryCtx<br/>Wilson interval, drops rows that include zero"]
  DUP --> GRADES["buildParlayGradeSummaryCtx<br/>won or lost only"]
  DUP --> CAL["buildCalibrationSummary"]
```

## Approach

### After

```mermaid
flowchart TD
  ROWS["Archived odds rows"] --> ID["resolvePlayers (new)<br/>roster first, then the game's own rows"]
  ID --> CANON["buildCanonicalLegs<br/>one leg per prop and line"]
  CANON --> CAL["buildCalibrationSummary"]
  CANON --> GRADES["buildParlayGradeSummaryCtx (unchanged)"]
  CANON --> PAIRS["buildPairEstimatesCtx (changed)"]
  CANON --> TIX["buildTicketCalibrationCtx (new)"]
  JACK["clusteredError (new)<br/>leave one game out"] --> PAIRS
  JACK --> TIX
  PAIRS --> REPORT["Report v3"]
  TIX --> REPORT
  CAL --> REPORT
  GRADES --> REPORT
  REPORT --> CLI["cmd/eval text and JSON"]
  REPORT --> PAGE["GET /docs/market-eval"]
```

### One leg per player prop

Before grouping rows, build one identity per normalized player name for the game:

1. Start from the roster lookup, as today.
2. Collect every non-blank team on this game's rows for that name. Count only the home and away teams.
3. If exactly one team is seen, use it for that name's blank rows. If two are seen, two players share the name: leave
   the rows alone.

Use the same resolved identity for every row of that name so `playerKey` cannot be an athlete ID on one row and a name
on another. Merged rows then feed one median, which is why this belongs before grouping and not as a later dedupe. Props
whose team stays unknown remain in leg calibration but are skipped by pair estimates.

### One interval method

Add `internal/eval/clustered.go`. Every new interval in this change uses it:

```go
// sums holds additive totals, so dropping a game is subtraction.
type sums [6]float64

// clusteredError is the leave-one-game-out (jackknife) standard error of stat.
func clusteredError(total sums, byGame map[string]sums, stat func(sums) (float64, bool)) (se float64, games int, ok bool)
```

`se = sqrt((G-1)/G * Σ(stat_without_g - mean)²)`, and the 95% interval is `±1.96 * se`. A cross-game ticket adds its
sums to every game it touches, so dropping a game drops all of its tickets. Return `ok = false` below 20 games
(`DefaultMinPairGames`) or when any leave-one-out value is undefined.

### Pair estimates

Replace `PairCorrelationRow` with `PairEstimate`, and store one list on `PairDiscoverySummary`:

```go
type PairEstimate struct {
	Archetype, Relationship             string
	Pairs, Games, JointHits             int
	EmpiricalJointPct, ExpectedJointPct float64
	LiftPct                             float64 // raw, percentage points
	ShrunkLiftPct                       float64
	LiftCILowPct, LiftCIHighPct         float64 // around ShrunkLiftPct
	ChanceA, ChanceB                    ChanceRange // middle 90% of predicted leg chances
	CoveredCodes                        []string
}
```

Keep the existing JSON names for fields that carry over, and add `min_games`, `seen_archetypes`, and `estimates`.
`RedCandidates()` and `GreenCandidates()` become methods that return the estimates whose interval clears zero, strongest
first, so the CLI prints what it does today with no second copy in the JSON.

- **Eligible:** at least `MinPairSamples` pairs (30) and `MinPairGames` games (20), both hit rates strictly between 0
  and 1, and both teams known unless one leg is a game `TOTAL`. Add `MinPairGames` to `Options` so fixtures can lower
  it.
- **Raw lift:** `L = joint - hitA * hitB`, with standard error `s` from `clusteredError`.
- **Shrinkage:** `w = τ² / (τ² + s²)`, shrunk lift `w * L`, standard error `s * sqrt(w)`. `τ²` is one number per
  relationship (`same_player`, `same_team`, `opp`, `game`): `max(0, mean(L²) - mean(s²))` over that relationship's
  eligible archetypes. When `τ²` is 0, every lift in the group is 0 with a zero-width interval, so mark it as not
  clearing zero. The trial run gave `τ` of about 7.5 points for same-player, 2.6 for same-team, and 1.7 for opponents.
- **Chance range:** 5th to 95th percentile of each side's predicted chance. When both tokens match, such as two
  receiving overs, the sides are interchangeable, so pool them and store the same range twice. `show-leg-correlation`
  reads this to refuse a pair unlike the ones we measured.

Sort estimates by archetype so the JSON is stable.

### Ticket calibration

Add `internal/eval/tickets.go` with its own seeded generator, so the Parlay grade sample does not move.

| Choice | Value |
| ------ | ----- |
| Legs | `primaryMarketLegs`, chance strictly between 0 and 1 |
| Sizes | 2 to 6 |
| Lean | `over` (all Over or touchdown Yes), `under` (all Under), `mixed` (everything else, including any spread or moneyline) |
| Same-game | Up to 40 distinct tickets per game, size, and lean; no opposing or repeated legs, no pair `book_refuses` flags |
| Cross-game | Per week, size, and lean: 40 times that week's game count, each leg from a different game |
| Predicted | Product of the legs' `Report.Hit.Prob`, exactly what the app multiplies |

Forty per game gives each game the same weight. Skip a game or week that cannot fill a ticket.

```go
type TicketGap struct {
	Tickets, Games, Won            int
	ExpectedPct, ActualPct, GapPct float64
	LowPct, HighPct                float64
	Enough                         bool
}

type TicketCalibrationRow struct {
	Lean, Size          string // Size is "2-3" or "4-6"
	Same, Cross         TicketGap
	ExcessPct           float64 // Same.GapPct - Cross.GapPct
	ExcessLow, ExcessHigh float64
	Enough              bool
}
```

Compute the excess error on the difference itself: drop each game from both sides at once. `Enough` is false below 20
games or 10 wins, and then no interval is shown.

`TicketCalibration` holds the six rows, the weeks covered, and a second list of chance buckets (0–5%, 5–10%, 10–20%,
20–30%, 30%+) by lean and scope. A bucket carries a `TicketGap` and no excess.

```mermaid
flowchart LR
  SAME["Same-game gap<br/>leg bias + shared game"] --> SUB["Subtract"]
  CROSS["Cross-game gap, same lean and size<br/>leg bias"] --> SUB
  SUB --> EXCESS["Same-game excess<br/>what sharing a game explains"]
```

### Report, CLI, and page

- Bump `SnapshotVersion` to `v3` in phase 1. Later phases ship in the same release and keep `v3`.
- Text output gains `TICKET CALIBRATION` after `PARLAY GRADES`, and pair discovery prints games and the shrunk lift.
- The page gains one section after leg calibration, titled **Do whole tickets land as often as we say?** Show a chart
  first: six bars of same-game excess, drawn by `buildDivergingBarChart` with a new neutral color option, because
  positive is not good here. Then a table with columns Ticket, We said, Same game, Different games, and Same-game extra.
  Put the chance buckets in a `details` element.
- Intro copy: "We built practice tickets from past games and checked how often they landed. Tickets across different
  games are the control: if both miss the same way, the legs were off, not the combination."
- Note copy: "{N} weeks of one season. This checks our math. It is not a way to win." Use the real week count.
- A row without `Enough` says "Too few to say" instead of a number.

### Rejected

- **Bootstrap intervals.** Same answer here, but slower and dependent on a seed.
- **Correcting leg chances before multiplying.** It would hide the leg bias we want to report, and needs its own model.
- **A minimum pair count alone.** Thirty pairs can come from two games.
- **Labeling tickets by measured pair lift.** It would test the lifts on the games they came from. Lean is known up
  front.

## Verification

- **Duplicate props:** a game with one player's row with a team and one without, and no roster, yields one leg with both
  books in its median. Two players with one name on different teams stay apart. A player seen only without a team keeps
  a blank team and joins no pair.
- **Clustered error:** match a hand-worked three-game case with the minimum lowered. Copying every pair inside each game
  must not shrink the error.
- **Pairs:** a fixture of independent legs with a strong Under skew yields no candidates. A fixture where two legs
  always land together yields a positive shrunk lift smaller than the raw one. An archetype with 30 pairs from 5 games
  is absent.
- **Tickets:** with skewed but independent legs, same-game and cross-game gaps match and the excess interval covers
  zero. With legs tied together inside a game, the excess clears zero and the cross-game gap does not move. Two runs
  give identical JSON.
- **Parlay grades:** on a fixture with no duplicate props, the Parlay grade summary is unchanged by this work.
- **Old report:** a `v2` payload is a clean miss for file and GCS sources, and the page shows its unavailable state.
- **Real archive:** run `go run ./cmd/eval --db data/prod-clone/prod-2026-12-29.db --format snapshot --out <tmp>`, check
  the Done when numbers, and record them in the handoff with run time and file size. Expect about 2,600 estimates and a
  file near 1 MB.
- **Page:** handler tests for a full report, a sparse one, and the note copy. Look at the section at 375px in a light
  and a dark theme with `EVAL_REPORT_FILE`.
- **Standard:** the `good-vibes.toml` verify checks.

## Risks

- **Existing numbers move.** Removing duplicates changes leg calibration, Price tag, and Parlay grade figures slightly.
  Put before and after figures in the handoff so nobody reads it as a grading change.
- **Deploy waits on the report.** The version bump makes the next deploy replay the archive, and a failure blocks the
  rollout. That happens before the live revision drains, so production keeps serving.
- **Bigger report.** It grows from about 0.2 MB to about 1 MB. The reader's cap is 32 MB and its timeout is 5 seconds.
  If the file passes 3 MB, drop `CoveredCodes` or shorten names before anything else.
- **Many comparisons.** With thousands of archetypes, some clear zero by luck. Shrinkage dampens that but does not end
  it. The lists stay candidates for a person to review and never feed the linter on their own.
- **One season, seven weeks.** Leave-one-game-out does not capture season-wide drift such as this year's low scoring.
  The page names the week count.
- **Local script.** `data/sgp-samples/pair_quotes.py` (gitignored) reads `red_candidates` and `green_candidates`, which
  leave the JSON. It should read `estimates` and `shrunk_lift_pct` instead.

## TODO

### Phase 1: Count each prop once

Complexity: medium (identity has to be settled before grouping, across roster, team, and name cases)

Risk: low (offline and read-only, and fixtures cover each identity case)

- [x] Resolve one team and athlete ID per player name per game before `buildCanonicalLegs` groups rows, using the roster
  first and the game's own rows second. Cover the duplicate, shared-name, and never-known cases in
  `loader_internal_test.go`.
- [x] Bump `SnapshotVersion` to `v3`, test that a `v2` payload reads as a clean miss, and update the loader description
      in `docs/concepts/analyzer.md`, trimming prose there to stay inside its line budget.

### Phase 2: Estimate every pair

Complexity: medium (a shared interval helper and per-relationship shrinkage must agree across the report and CLI)

Risk: low (pure math checked against hand-worked fixtures)

- [x] Add `clusteredError` with its hand-worked and copied-pairs tests.
- [x] Replace `PairCorrelationRow` and the Wilson interval with `PairEstimate`, `MinPairGames`, shrinkage, and chance
      ranges. Skip props with no team, turn the candidate lists into methods, and move the existing pair tests over with
      the new fixtures.
- [x] Print games and shrunk lift in the CLI's pair section, and rewrite the pair bullet in `docs/concepts/analyzer.md`.

### Phase 3: Calibrate tickets

Complexity: medium (two samplers must match in lean and size, and the excess needs one joint error)

Risk: low (deterministic, offline, and tested against skewed and tied fixtures)

- [x] Add the same-game and cross-game samplers, `TicketCalibration`, and its place on `Report`, with the skew, tied,
      and determinism tests and a check that Parlay grades do not move.
- [x] Add the CLI's `TICKET CALIBRATION` section with its test and a bullet in `docs/concepts/analyzer.md`. Run the
      report on the production clone and record the Done when numbers in the handoff.

### Phase 4: Show it on the eval page

Complexity: low (follows the page's existing view, chart, and table patterns)

Risk: medium (chart layout and phone width are only partly covered by handler tests)

- [x] Add the ticket section with the neutral bar option, table, bucket disclosure, "Too few to say" state, and handler
  tests. Check it at 375px, and update the Market-Wide Eval entry in `docs/concepts/docs-hub.md`.

## Reviews

- [x] Phase 1 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 4 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Final review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
