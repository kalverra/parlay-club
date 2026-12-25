# Design: One slip, as this viewer may see it

## Key decisions

**Approach:** Add one read to `internal/slips` that loads a slip and returns only what one viewer may see. Raw opponent
legs stay inside that package; callers get counts. Ruled out: a new middle package (an earlier ADR rejected it), and a
privacy test per route (it only covers routes someone remembers).

**Touches:** `internal/slips`, the slip, pick, player, Live, home, export, and Research handlers in `internal/web`, and
the player lines request in `internal/research`. Reveal rules, next-step rules, writes, grading, push, and reminders
stay the same.

**Done when:** Before kickoff, a Versus member who tries every slip and leg route sees no trace of an opponent's pick,
and a new web handler that reads raw slip legs fails a test.

## Context

- The rules already live in `internal/slips` and are pure: `FilterGamesForSlip`, `IsVersusRevealed`,
  `VisibleLegsForViewer`, and `NextStep`. Handlers load the inputs and call them in order.
- `NextStep` needs every member's legs, for "Waiting on Sam" and to tell whether any Versus entry is valid. That is the
  main reason raw legs reach handlers.
- `IsVersusRevealed` returns false when it gets no games. An open Versus slip with no games loaded is therefore hidden,
  which is the safe default this design relies on.
- **Open leak:** `loadLeg` in `internal/web/slips.go` guards `/legs/{id}` routes by group only. `GET /legs/{id}/edit`
  then renders the leg, whoever owns it.
- The public share page calls the same slip page builder with no user, so viewer ID 0 must work.
- Some paths skip loads on purpose. The slate skips members. The detail skips games when a Co-Op slip has no legs. A
  pick's row refresh loads games only for Versus. `GamesForWeek` rows carry box score JSON, so they are not free.
- `push`, `reminders`, and `refresh` act for the server, not a viewer. They keep raw access.

## Approach

### Before

```mermaid
flowchart LR
  H["about ten web loaders"] -->|"SlipMembers, LegsForSlip, GamesForWeek"| DB[("SQLite")]
  H -->|"call in the right order"| R["slips rules"]
  L["/legs/{id} routes"] -->|"group check only"| DB
```

### After

```mermaid
flowchart LR
  H["web loaders"] --> P["LoadPicks"]
  H --> V["LoadView / LoadViews"]
  L["/legs/{id} routes"] --> C["LegVisible"]
  V --> P
  P --> R["reveal, scope"]
  V --> N["NextStep, member state"]
  P --> DB[("SQLite")]
  V --> DB
  C --> R
```

### The interface

```go
// Picks is what one viewer may see of a slip's legs at one moment.
type Picks struct {
    Slip             db.Slip
    WeekGames, Games []db.Game // Games is the slip's scope; both nil when not loaded
    Visible, Mine    []db.Leg
    LegCount         int       // every member's legs, as a number only
    Revealed         bool
}

// View adds member state and the next step.
type View struct {
    Picks
    Members  []MemberState // db.SlipMember plus LegCount and EntryValid
    Next     Next
    LiveMode bool
}

func LoadPicks(ctx context.Context, s ViewStore, slip db.Slip, viewerID int64, now time.Time, g GameLoad) (Picks, error)
func LoadView(ctx context.Context, s ViewStore, slip db.Slip, viewerID int64, now time.Time) (View, error)
func LoadViews(
    ctx context.Context, s ViewStore, all []db.Slip, viewerID int64, now time.Time,
    games map[int64][]db.Game, // by week; nil loads them
) ([]View, error)
func LegVisible(ctx context.Context, s ViewStore, slip db.Slip, leg db.Leg, viewerID int64, now time.Time) (bool, error)
```

- `GameLoad` is `GamesForReveal` (only an open Versus slip), `GamesWithLegs`, `GamesAlways`, or `GamesNever`.
  `GamesNever` leaves an open Versus slip hidden.
- `LoadViews` batches legs with `LegsForSlips`. A caller that already has week games passes them; nil loads them.
- `LiveMode` moves `slipLiveMode` and `hasActiveGames` out of the web layer unchanged, including the signed-out case
  that reads the first member's step.
- `ViewStore` is a small interface that `*db.Store` satisfies, so tests can count calls.

### Who uses what

| Caller | Load | Queries today | After |
| ------ | ---- | ------------- | ----- |
| Pick page, player page with dock, highlights, dock, export, slip page | `LoadView` | members, legs, games | same |
| Pick slate | `LoadPicks`, `GamesAlways` | legs, games | same |
| Pick detail | `LoadPicks`, `GamesWithLegs` | legs, games when needed | same |
| Row refresh after a pick | `LoadPicks`, `GamesForReveal` | legs, games on Versus | same |
| Player body | `LoadPicks`, `GamesAlways`, passed to research | legs, games | same |
| My wager | `LoadPicks`, `GamesNever`; Versus reads `Mine` | legs | same |
| Live, home, group overview, sibling slips, add sheet | `LoadViews` | members and legs per slip | fewer |
| Any `/legs/{id}` route | `LegVisible` | leg, slip | one more on open Versus |

The dock takes a `View` and stops loading members itself. `applyVersusMemberState` and the sibling summary read
`MemberState` and `LegCount`. The activity feed keeps its own Versus filter and switches on `Revealed`.

A hidden leg answers 404 on every `/legs/{id}` route, the same as a leg that does not exist, so the reply does not
confirm the ID.

### Keeping it that way

A test parses the non-test files in `internal/web` and fails on a call to `LegsForSlip`, `LegsForSlips`, or `LegByID`.
Its allowlist gives a reason per entry: `loadLeg` (checks `LegVisible`), slip settings (counts only), and recent graded
slips (already revealed). `VisibleLegsForViewer` becomes unexported once research takes `Picks`.

Rejected: hiding the methods behind a narrower store type in web. It is stronger, but it touches every handler's
dependencies for the same result.

## Verification

- One table over mode, status, before and after reveal, viewer (owner, opponent, group member not on the slip, signed
  out), and scope checks `Visible`, `Mine`, `Next`, and `Members`.
- One web test signs in as the opponent on an unrevealed Versus slip and requests every registered GET route with a slip
  or leg ID. No response may hold the hidden leg's text, player, or line. It reads the route list, so a new route is
  covered without editing the test.
- The same walk after the reveal shows the leg on the slip page, so the test proves it can see leaks.
- A counting `ViewStore` pins the calls in the table above.
- The share page for an unrevealed Versus slip stays unchanged.
- Run the usual tests and lint. Compare `mise run bench` for the pick and home benchmarks before and after.

## Risks

- **A missed path still leaks.** The route walk and the call guard cover different mistakes, so both must land.
- **A slower tap.** Pick row refresh is the hot path. The call-count test and benchmarks would show an added query.
- **Stale moment.** Each request must use one `now` for the load and the rules, or a page straddling kickoff could
  disagree with itself.
- **Overlap.** `live-chance-evaluator` edits the Live and home loaders too. Whichever lands second rebases.

## TODO

### Phase 1: Close the leak and add the view

Complexity: high (reveal, scope, and next-step rules must hold together for every kind of viewer)

Risk: high (a mistake exposes hidden picks, and today no test walks the leg routes)

- [x] Add `LegVisible` and use it in `loadLeg`, so a hidden Versus leg answers 404 on every `/legs/{id}` route. Test
      edit, update, vote, result, and delete as the opponent before and after the reveal.
- [x] Add `Picks`, `View`, and their loaders to `internal/slips` with the table test and the call-count test. Move
      `slipLiveMode` and `hasActiveGames` in as `LiveMode`.

### Phase 2: Move the pick screens

Complexity: medium (each screen needs a different slice, and skipped loads must stay skipped)

Risk: high (these screens compare new picks against other legs, where the first leak was)

- [x] Move the pick page, slate, detail, row refresh, dock, and highlights to the new loads, and drop their hand-written
      filtering.
- [x] Move the player page and body. Research takes `Picks` in its player lines request in place of the slip, raw legs,
      and viewer ID, and stops loading week games twice.

### Phase 3: Move the remaining screens

Complexity: medium (batch loads and the signed-out viewer add cases)

Risk: medium (wrong counts or steps would show on the busiest pages, though existing page tests cover them)

- [x] Move the slip page, share page, activity feed, export, and wager form.
- [x] Move Live, home, group overview, sibling slips, and the add sheet to `LoadViews`.

### Phase 4: Lock the door

Complexity: low (a source scan and a route walk over finished code)

Risk: medium (a guard that misses a case gives false comfort)

- [x] Add the route walk and the call guard, and unexport `VisibleLegsForViewer`. Update "Slip modes and Versus slips"
      in `docs/concepts/slips.md`, and add a short "Versus privacy" section with a diagram under Cross-cutting concerns
      in `ARCHITECTURE.md`.

## Reviews

- [x] Phase 1 review: claude@claude-sonnet-5-6
- [x] Phase 2 review: claude@claude-sonnet-5-6
- [x] Phase 3 review: claude@claude-sonnet-5-6
- [x] Phase 4 review: claude@claude-sonnet-5-6
