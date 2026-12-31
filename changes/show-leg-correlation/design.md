# Design: Show which legs move together, and by how much

## Key decisions

**Approach:** `internal/eval` reads a slip's pairs against the published pair estimates and returns one of three answers
per pair. The slip screen loads the result as a separate fragment after it renders. We ruled out reading the report
while building the slip page, because the first read after a cold start can wait up to five seconds per storage request.

**Touches:** `internal/eval` (a reader beside the estimator), `internal/web` (one route, one partial, one slot on the
slip screen), and the `correlation` term. The analyzer, linter, Parlay grade, combined chance, payout math, and picks
sheet do not change.

**Done when:** on a slip holding a player's receiving yards over and receptions over, a member sees that pairs like it
landed about 35% of the time against 20% from multiplying, and with no report available the slip screen looks the same
as it does today.

## Context

- `measure-ticket-chance` publishes `PairDiscoverySummary.Estimates`: one `PairEstimate` per archetype, with the
  expected joint rate, shrunk lift, interval, pair and game counts, and the chance range each side was measured over.
- `pairArchetype` and `gameFavDogTeams` (`internal/eval/pairs.go`) build archetype names. A second copy of that logic
  would drift without an error, so the reader must use the same functions.
- `eval.ReportCache.Get` serves from memory, shares one load between callers, and keeps the last good report on error.
  `web.Dependencies.EvalCache` already holds it.
- `slips.LoadView` returns only legs the viewer may see. After a Versus reveal, `Visible` holds everyone's legs, and a
  pair only makes sense inside one ticket, so Versus uses `Mine`.
- `analyzer.ReviewSlipFromStore` gives each leg's `Hit.Prob`, the same number the estimates' chance ranges come from.
- `analyzer.LegFromDB` drops `db.Leg.IsAlt`, so the caller has to pass it.
- `slip-builder-redesign` is rebuilding the picks sheet, so this change stays out of `pick-tray` and `pick-dock`.

### Before

```mermaid
flowchart LR
  PANEL["slip-panel"] --> REVIEW["slip-review-tags<br/>grade, pacing, linter findings"]
  PANEL --> COMBINED["Combined chance and price"]
  CACHE["eval.ReportCache"] --> PAGE["GET /docs/market-eval only"]
```

## Approach

### After

```mermaid
sequenceDiagram
  participant P as Phone
  participant W as web
  participant C as eval.ReportCache
  participant E as eval.ReadPairs
  P->>W: GET /slips/{id}
  W-->>P: Slip page with an empty slot when legs share a game
  P->>W: GET /slips/{id}/pairs
  W->>W: LoadView, pick one ticket's legs
  W->>C: Get
  alt no report, no estimates, or an error
    W-->>P: 200 with an empty body, slot disappears
  else report ready
    W->>E: legs, chances, estimates
    E-->>W: one read per same-game pair
    W-->>P: slip-pairs partial
  end
```

### Reading pairs

Add `internal/eval/pairread.go`. It is pure: no store, clock, or cache.

```go
type PairLeg struct {
	Leg    analyzer.Leg
	Chance float64 // analyzer Hit.Prob, 0 when unknown
	Alt    bool
}

type PairState string // PairLinked, PairNoLink, PairNotMeasured

type PairRead struct {
	A, B              int64 // leg IDs in slip order
	State             PairState
	ExpectedPct       float64
	LowPct, HighPct   float64 // expected plus the lift interval, clamped to 0-100
	ObservedPct       float64 // expected plus the shrunk lift
	Pairs, Games      int
}

func ReadPairs(legs []PairLeg, estimates []PairEstimate) []PairRead
```

Rules, in order, for each pair in one game:

1. Skip a pair `analyzer.Lint` flags as `book_refuses`. The linter already covers it.
2. **Not measured** when a market is `OTHER`, a non-total leg has no team, a leg has no chance, a spread is an alternate
   line (its sign no longer names the favorite), or no estimate exists for the archetype.
3. **Not measured** when either leg's chance falls outside the archetype's `ChanceRange` for its side. This is what
   keeps a far alternate line from borrowing the main line's numbers.
4. **Linked** when the interval clears zero, the shrunk lift is at least 2 points either way, and the rounded observed
   and expected percents differ.
5. **No clear link** otherwise.

Return linked pairs first, largest shrunk lift first, then the other two groups in slip order.

`gameFavDogTeams` changes to take legs plus home and away teams, so the estimator passes a game's board and the reader
passes the slip's own legs. With no spread on the slip, a moneyline's own sign names the favorite, which is the fallback
the estimator already has.

```mermaid
stateDiagram-v2
  [*] --> Skipped: book refuses the pair
  [*] --> NotMeasured: no estimate, or leg unlike the measured ones
  [*] --> Measured: estimate found and both chances in range
  Measured --> Linked: interval clears zero and gap is 2+ points
  Measured --> NoLink: anything else
```

### Route and slot

- `GET /slips/{id}/pairs` runs `loadSlip`, then answers 200 with an empty body unless the slip is `OPEN` or `LOCKED`,
  not live, and has two counting legs in one game. An empty body with `hx-swap="outerHTML"` removes the slot.
- A cache error logs a warning and answers empty. So does a report with no estimates, which is what the sandbox
  computes, because its history has fewer than 20 games per archetype.
- Add `ShowPairs` to `SlipView`. Render the slot after the review block in the open and pre-kickoff locked layouts only:
  `<div data-slip-pairs-slot hx-get="/slips/{id}/pairs" hx-trigger="load" hx-target="this" hx-swap="outerHTML"></div>`.
  `NewShareHandler` clears `ShowPairs`, because a signed-out page cannot call the route.
- The panel redraws on `slip-updated`, so the slot reloads and the read follows leg changes with no extra wiring.
- Register the route in `clientTimingRoutes`, its twin list in `web/static/app.js`, and `nonScreenRoutes`.

### Copy

Title: **How these legs mix**, with a `correlation` term tip and a new `pair-readout` context on that term.

| State | Copy |
| ----- | ---- |
| Linked, up | **Move together.** "Pairs like this landed together about 35% of the time. Multiplying says 20%." |
| Linked, down | **Pull apart.** "Pairs like this landed together about 7% of the time. Multiplying says 22%." |
| Wide interval | "...landed together 30% to 41% of the time..." |
| No clear link | "No clear link in past games: {leg} + {leg}." |
| Not measured | "Not enough past games like this to say: {leg} + {leg}." |

- Use "about" when half the interval is 3 points or less, and a range when it is more. Whole percents only.
- One tap under each linked pair: "From 1,268 pairs in 98 past games."
- One note closes the card: "These are averages from past games, not this pair's own chance. Your ticket's chance and
  price still just multiply the legs." Add "Books usually pay less when legs move together." when an upward pair shows,
  and "Legs that pull apart make a ticket a longer shot than its chance says." when a downward pair shows.
- Show the three strongest linked pairs. If both directions exist, those three include at least one of each. The rest,
  and the no-link and not-measured lists, sit in a `details` labeled "All {N} pairs".
- With no linked pair, show one quiet line, "No strong links between these legs in past games," above that `details`. If
  every pair is not measured, say "We haven't seen enough pairs like these to say."
- Both directions use the same neutral styling. No green or red, because neither is good news.

### Rejected

- **Loading estimates into the binary.** The numbers refresh nightly and would go stale between deploys.
- **Putting the reader in `analyzer`.** `analyzer` cannot import `eval`, so archetype names would need a second copy.
- **Showing the lift itself, such as "+15".** It is another number to explain. The two percents already show it.

## Verification

- **Name agreement:** for every primary pair in a fixture slate, the reader's archetype equals the estimator's,
  including spreads, moneylines, totals, same-player, same-team, and opponent pairs, with the legs in either order.
- **States:** table tests for each rule above, with chances just inside and just outside the range, a lift of 1.9 and
  2.1 points, an interval touching zero, and observed and expected that round to the same percent.
- **Route:** open and locked slips render. Live, graded, single-leg, and cross-game slips answer empty. An outsider gets
  the same answer `loadSlip` gives elsewhere.
- **Versus:** before and after the reveal, the body names only the viewer's legs. Extend the hidden-leg route-walk test.
- **No report:** a nil snapshot, a load error, and empty estimates each answer 200 with an empty body. The slip page's
  own handler never calls `EvalCache.Get`; prove it with a source that fails the test when loaded.
- **Nothing else moves:** combined chance, Parlay grade, Price tags, and findings are identical with and without a
  report.
- **Copy:** every percent is whole, no text says "x in y" or shows a factor, and every body with a linked pair has the
  closing note.
- **Phone:** with `EVAL_REPORT_FILE` from the production clone, check slips with 1, 3, and 15 pairs at 375px in a light
  and a dark theme.
- **Standard:** the `good-vibes.toml` verify checks.

## Risks

- **Read as good news.** A member may see "move together" as a tip. The closing note, neutral styling, and equal space
  for both directions push back. Check by asking two members what it told them.
- **Read as this pair's chance.** The copy says "pairs like this" every time, and a leg outside the measured range gets
  no number at all.
- **Names drift.** A new market or token changes archetypes on one side only. Shared functions and the agreement test
  guard it. The symptom would be a jump in "not measured".
- **Layout shift.** The card arrives after the page. It sits below the review block, so it moves only what follows.
- **Cold start.** The first fragment may take seconds while the report downloads. The slip works meanwhile, and a
  failure shows nothing.

## TODO

### Phase 1: Read a slip's pairs

Complexity: medium (the reader must name pairs exactly as the estimator does, from fewer legs)

Risk: low (pure functions covered by table and agreement tests)

- [x] Change `gameFavDogTeams` to take legs and the two teams, and prove the estimator's output does not change.
- [x] Add `ReadPairs` with its state rules, chance-range check, and ordering, plus the state table tests and the
      name-agreement test.

### Phase 2: Show the read on the slip screen

Complexity: medium (visibility, slip state, and a missing report each decide whether anything renders)

Risk: medium (misleading copy or a leaked Versus leg reaches a member, and layout is only partly covered by tests)

- [x] Add `GET /slips/{id}/pairs` and the `slip-pairs` partial with all copy states and the `pair-readout` term context.
  Register the route in the timing and non-screen lists, and cover route, Versus, no-report, and copy cases.
- [x] Add `ShowPairs` and the slot to the open and pre-kickoff locked layouts, clear it on share pages, and test that
      the slip page never loads the report. Update `docs/reference/routes.md`, the hub section of
      `docs/concepts/slips.md`, and the report's readers in `docs/concepts/docs-hub.md`, trimming where a line budget is
      tight. Do the phone check.

## Reviews

- [x] Phase 2 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Final review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
