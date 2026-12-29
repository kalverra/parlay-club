# Design: One source for live Hit chance

## Key decisions

**Approach:** Build one evaluator from a week's games and odds, and ask it about legs. It finds the fair reference
itself, so no caller passes one. Ruled out: making today's optional argument required, because callers could still pass
an empty map.

**Touches:** `internal/progress`, the fair reference resolver in `internal/analyzer`, the snapshot recorder in
`internal/refresh`, and the slip page, group overview, and Live page. The probability model, snapshot timing, play
notes, and stored snapshots stay the same.

**Done when:** One leg shows the same live Hit chance on its slip page, on This week, on Live, and in the newest chart
point, and a live Versus slip on This week shows only the viewer's own ticket.

## Context

- `progress.EvaluateSlipFromGames(legs, games, fairProbs)` treats a nil map as "use each leg's own price". Its three
  callers get the map three ways.
- `internal/refresh/live_snapshots.go` has its own copy of the evaluate loop and of `indexGamesAndBoxes`. It also loads
  week data in two near-identical paths.
- `analyzer.NewFairProbResolver` indexes every game's odds up front. A full week is about 10,500 rows.
- `OddsForWeek` is cached in memory per week, so a page that needs it pays little after the first read.
- `progress` does not import `analyzer`, and `analyzer` does not import `progress`, so adding the import makes no cycle.
- The group overview evaluates every member's legs as one slip. For Versus that multiplies opponents' tickets together.
  The snapshot recorder and the slip page already treat Versus tickets separately.

## Approach

### Before

```mermaid
flowchart LR
  SP["slip page"] -->|"map from the review"| E["EvaluateSlipFromGames"]
  GO["group overview"] -->|"map from a resolver"| E
  LV["Live"] -->|"map from a resolver"| E
  SN["snapshots, two load paths"] -->|"map from a resolver"| C["copied loop and index"]
```

### After

```mermaid
flowchart LR
  SP["slip page"] --> W["progress.Week"]
  GO["group overview"] --> W
  LV["Live"] --> W
  SN["snapshots, one load path"] --> W
  W --> F["fair reference, per game, on first use"]
  W --> B["games and box scores"]
```

```go
// Week evaluates live progress for legs in one week's games.
type Week struct { /* games, boxes, fair references */ }

func NewWeek(games []db.Game, odds []db.Odds) *Week
func (w *Week) Evaluate(legs []db.Leg) SlipEvaluation
```

- `SlipEvaluation` also returns the earliest live kickoff, which snapshots use as their anchor. `Week` exposes a game
  and its box score by ID for play notes.
- Nil odds are allowed and mean "no fair reference this week". Every leg then uses its implied chance. That choice now
  sits in one place.
- The resolver groups odds by game once and builds a game's fair references the first time a leg needs them. A slip page
  then pays for a few games, not sixteen. A `Week` belongs to one request or one refresh pass and is not safe to share
  between goroutines; its comment says so.
- `EvaluateSlipFromGames` and `FairProbsFromReview` go away. `EvaluateLegWithOptions` stays for tests of the math.

### Versus on This week

The spotlight card evaluates the viewer's own legs on a Versus slip and every leg on other slips. A viewer with no legs
on that slip gets no live bar, and the card keeps its status line. This matches how the Live page treats Versus.

### Snapshots

One function loads a week's slips' inputs and builds a `Week`. Both entry points, by week and by slip, call one record
step per slip. `requireLive`, the Versus reveal check, and the rule that Versus has no slip-wide series stay as they
are.

## Verification

- One parity test seeds a leg priced at -150 in a 50/50 market. It reads the chance from the slip page, This week, Live,
  and a recorded snapshot, and expects 50% before the game moves in all four. It repeats after a score change.
- The same test with no odds expects 60% in all four.
- Before deleting `FairProbsFromReview`, compare it with the evaluator for every leg on every sandbox stage. They must
  match.
- A live Versus slip with two opposite 50% picks shows 50% on This week, not 25%, and shows no bar to a group member who
  is not on it.
- Snapshot tests keep their expected samples. The test-only wrapper that passes no fair reference is gone.
- Add a benchmark for a slip page's `Week` at production size, then run the usual tests and lint.

## Risks

- **Slower slip pages** if the resolver still indexes all odds. The benchmark guards the per-game build.
- **A jump in live charts** at deploy if a chance changes mid-game. The comparison on sandbox stages should show none;
  deploy outside game windows anyway.
- **Overlap** with `slip-viewer-view` in the Live and home loaders. Whichever lands second rebases.

## TODO

### Phase 1: One evaluator for the pages

Complexity: medium (joins games, odds, and progress, and must match the review's numbers exactly)

Risk: medium (wrong live numbers would show on three pages, but the parity test covers them)

- [x] Add `progress.Week` with per-game fair references and a benchmark. Move the slip page, group overview, and Live to
      it with the page half of the parity test, then delete `EvaluateSlipFromGames` and `FairProbsFromReview`.
- [x] Show only the viewer's own ticket for a Versus slip on This week, with tests for a member, a member with no legs,
      and a non-member. Update the spotlight text in `docs/concepts/groups.md`.

### Phase 2: One evaluator for snapshots

Complexity: medium (two load paths with different skip rules become one)

Risk: medium (snapshots are stored, so a mistake stays in the charts)

- [x] Move the recorder to `progress.Week`, merge its two load paths, and add the snapshot half of the parity test.
      Update "Hit-chance charts and sparklines" and the `internal/progress` list in `docs/reference/odds-math.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
