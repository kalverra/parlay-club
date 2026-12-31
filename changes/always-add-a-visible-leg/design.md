# Design: Always add a leg you can see

## Key decisions

**Approach:** one reader in `internal/slips` answers "where can this leg go?" and every surface either adds straight to
the current slip or opens the existing `Add to slip` chooser. The chooser and the bet research page always end in the
viewer's own draft, and the solo-only gate on drafts comes off. Adds keep posting to the routes that exist today
(`POST /slips/{id}/legs` and `POST /slips/draft/legs`); nothing new is stored and no add route is added.

**Touches:** `internal/slips` (the reader), `internal/web` (bet research page, chooser, the three draft routes, the
hub's draft entry, and slip-scoped rows that currently dead-end), the templates behind them, and the docs that describe
them. Kickoff, lock, and Versus rules, leg limits, price and chance copy, and draft privacy must not change.

**Done when:** a person in a shared group with no open slip opens a leg's research, adds it to their own draft in one
tap, and can find that draft again later. Every state on the pick board, Signals, and search either adds the leg, swaps
it in, or opens the chooser. The one remaining refusal, a game that has kicked off, says why.

## Context

Adds today run through four different decisions:

- **Slip-scoped rows** (`pick-ticket-cell`, `signal-row`, search rows) post straight to `POST /slips/{id}/legs` when the
  current slip can take the leg, and fall back to nothing, a disabled `Outside rules` button, or a `Swap` button when it
  cannot. Search rows already show the way out: without an eligible slip they render `AddSheetURL`, an `+ Add` that
  opens the chooser.
- **The bet research page** (`internal/web/research.go`, `buildBetResearch`) asks `betAddSlips`, which reads
  `Store.SlipsForWeek` (drafts excluded), keeps `OPEN` slips whose viewer step is `StepPick`, then narrows to the
  request's `slip_id` with `preferBetSlip`. Nothing rendered means no add and no reason.
- **The chooser** (`GET /bets/add-sheet`) lists the same `betAddSlips` set, plus a draft button behind
  `IsSolo && !KickedOff`, plus an empty state when nothing fits.
- **Drafts** are created by `Store.FindOrCreateDraftSlip` per `(group_id, week_id, user_id)` with the person as sole
  member, `slate_scope = full_week`, `legs_per_member = 1`, and a 20-leg cap in `slips.legLimit`. `slips.AddLeg` has no
  solo check. The gate lives only in three handlers (`startDraftSlip`, `addDraftLeg`, `addDraftLegsBatch`) and in the
  hub's draft entry. `/build` has no gate: `resolveBuildPickTarget` creates a draft for any group when the viewer has no
  open slip in the pick step, so a shared-group draft already exists in practice and group-facing reads already have to
  exclude it.

Rules that hold and must keep holding:

- **Versus privacy:** viewer legs go through `slips.LoadPicks` / `LoadView` / `LoadViews` only.
- **Kickoff and lock:** `slips.checkKickoff` and `checkLegEditable` refuse legs for started games and locked slips.
  `GET /build/bet` already answers 404 for a kicked-off game.
- **Draft privacy:** every group-facing read excludes `DRAFT` (`SlipsForWeek`, active and recent slip queries, share
  token).
- **Phone density:** a pick row stays at most 64px tall with one control per cell, so a fallback cannot add a second
  control to a cell.
- **Engagement allowlist:** every saving control carries a `data-track` name from the Go allowlist, which already has
  `add-to-slip` and `add-to-draft`.

```mermaid
flowchart LR
  ROWS["Slip-scoped rows<br/>cells, Signals, search"] -->|"slip can take it"| ADDLEG["POST /slips/{id}/legs"]
  ROWS -->|"it cannot"| DEAD["Nothing, disabled, or Swap"]
  SEARCH["Search rows, standalone player lines"] --> SHEET["GET /bets/add-sheet"]
  BET["GET /build/bet"] -->|"betAddSlips"| ADDLEG
  SHEET -->|"solo group only"| DRAFT["POST /slips/draft/legs"]
  SHEET --> ADDLEG
  SHEET --> EMPTY["Reason and a New slip link"]
```

## Approach

### Before

```mermaid
flowchart TD
  TAP["Person taps a leg"] --> WHERE{"Which surface?"}
  WHERE -->|"Row on a slip"| CELL{"Slip can take it?"}
  CELL -->|"yes"| ADD["Add to the slip"]
  CELL -->|"full"| SWAP["Swap, or nothing on Signals"]
  CELL -->|"outside rules"| OFF["Disabled button"]
  WHERE -->|"Bet research"| LOOK["betAddSlips:<br/>open slips in StepPick"]
  LOOK -->|"found"| ADD
  LOOK -->|"none"| SILENT["No control, no reason"]
  WHERE -->|"Chooser"| SHEET{"Solo group?"}
  SHEET -->|"yes"| DRAFT["Start or add to draft"]
  SHEET -->|"no, nothing open"| STOP["Reason and New slip"]
```

### After

```mermaid
flowchart TD
  TAP["Person taps a leg"] --> RULE["slips.LoadAddTargets<br/>one reader"]
  RULE --> ORDER["Ordered targets:<br/>named slip, other open slips,<br/>the viewer's own draft"] 
  ORDER -->|'slip target'| ADD["POST /slips/{id}/legs"]
  ORDER -->|"draft target"| DRAFT["POST /slips/draft/legs<br/>any group, created lazily"]
  ORDER -->|"game kicked off, or draft full"| WHY["One plain line, no control"]
  CELL["Cell or row the slip cannot take"] --> SHEET["Existing chooser sheet<br/>with the same ordered targets"]
  SHEET --> ADD
  SHEET --> DRAFT
```

### The reader

`slips.LoadAddTargets(ctx, store, AddTargetsRequest)` returns the ordered targets and a reason code when there are none.
It reads only; it never creates a draft, so looking at research leaves no trace.

```go
type AddTargetKind string

const (
    AddTargetSlip  AddTargetKind = "slip"
    AddTargetDraft AddTargetKind = "draft"
)

type AddTarget struct {
    Kind    AddTargetKind
    SlipID  int64  // 0 for a draft that does not exist yet
    Name    string // slip name; empty for a draft that does not exist yet
    Summary string // "2/4 picked", or "3 picks"
    PostURL string // "/slips/{id}/legs" or "/slips/draft/legs"
}

type AddTargets struct {
    Targets []AddTarget
    Reason  AddTargetsReason // "", KickedOff, DraftFull
}

type AddTargetsRequest struct {
    ViewerID, GroupID int64
    Game              db.Game
    RequestedSlipID   int64
    Now               time.Time
}
```

Rules it applies, in order:

1. **Kicked off.** When the game has started, return no targets and `KickedOff`.
2. **Requested slip first.** When `RequestedSlipID` is set, load it by ID, require that the viewer belongs to its group,
   and offer it when it is `OPEN` or the viewer's own `DRAFT`, the game passes `FilterGamesForSlip`, and
   `NextStep(...).Step` is `StepPick`. A requested slip that fails any test is skipped without leaking that it exists.
3. **Other open slips.** The current `betAddSlips` set: `SlipsForWeek` for the group and the game's week, `OPEN`, viewer
   is a member, game in scope, `StepPick`, loaded with `slips.LoadViews`.
4. **The draft.** The viewer's own draft for `(group, game.WeekID)` from `DraftSlipForWeek`. It is offered when it holds
   fewer than `MaxDraftLegs` legs: as `+ Add to draft (N picks)` when it exists, and as `+ Start a draft` when it does
   not. A draft at the cap is skipped, and if that leaves nothing, the reason is `DraftFull`.
5. **Dedup.** A requested draft appears once, as the draft target.

Versus rules are untouched: a leg outside a Versus slip's rules is never offered for that slip, and the draft is a
separate private ticket.

Reason codes stay in `internal/slips`; `internal/web` owns the sentences, such as "This game has kicked off, so its
lines are closed." and "Your draft already has 20 picks." A kicked-off game on the research page is already a 404 and
stays one.

### Drafts in every group

The three handlers drop their `len(members) != 1` checks. Everything else stays: lazy create through
`FindOrCreateDraftSlip`, the 20-leg cap, kickoff rules, and `return` / `open` redirect behavior. The hub's draft entry
and its "Draft in progress" card stop being solo-only, so a person in a shared group can reach a draft they started from
research. The lift aligns the draft routes, the hub, the chooser, and research with `/build`, which already creates a
draft in any group. Group-facing reads keep excluding `DRAFT`, which a test must prove for a shared-group draft.

### Surfaces

Each surface keeps its direct add, and gains the chooser trigger where it has none:

- **Bet research page.** Replace `preferBetSlip(betAddSlips(...), slip_id)` with the reader. Render one form per target,
  the slip targets as today and the draft target posting to `/slips/draft/legs` with `return` set to this page. When
  `Targets` is empty inside a rendered page, render the reason line.
- **Chooser.** Use the reader, drop the `IsSolo` branch in favor of the shared draft target, and keep the empty state,
  now built from the reason code. Every dead-end state on a slip-scoped row renders an `+ Add` that opens the sheet with
  the leg's fields: `Outside rules` cells (badge stays, cell stops being disabled), Signals rows with no slots left or
  outside rules (badge stays), and any other state that renders no control. A full slip's `Swap` stays as it is, since
  swapping is how a leg reaches a full slip.
- **Search rows and standalone player lines** already open the sheet and need no template change; their tests change
  because the sheet's contents do.

```mermaid
sequenceDiagram
  participant P as Person
  participant S as Surface
  participant R as slips.LoadAddTargets
  participant H as Draft or slip handler
  P->>S: tap + Add
  S->>R: viewer, group, game, requested slip, now
  R-->>S: ordered targets or a reason
  P->>H: post the leg to a target
  H->>H: slips.AddLeg: limit, kickoff, Versus rules
  H-->>P: back to where they were, with the pick added
```

### Rejected

- **New add routes or tables.** The two existing post routes already do the work and re-check every rule.
- **A second control inside a pick cell.** It breaks the one-control-per-cell budget; the chooser trigger replaces an
  inert cell instead.
- **Copying eligibility into each handler.** This is today's drift: the chooser and the research page disagree about
  drafts.
- **Creating the draft while rendering research.** A page view would leave a slip behind.
- **Letting a draft take a leg for a started game.** Kickoff rules stay; the reason line covers it.

## Verification

`go test -short ./...`, plus the repo's verify checks in `good-vibes.toml`.

- **Reader:** requested slip first when eligible; requested slip in another group or another person's draft is skipped
  and never named; requested draft is not duplicated; full draft yields `DraftFull`; started game yields `KickedOff`; no
  read creates a draft.
- **Draft routes in a shared group:** `POST /slips/draft/legs`, `POST /slips/draft/legs/batch`, and `GET /slips/draft`
  work for a two-member group; the 20-leg cap and kickoff rules still refuse.
- **Draft privacy:** a shared-group draft is absent from the group's slip lists, reminders, Live, the Record Book, and
  share links, and appears for its owner only.
- **Reported path:** Promising Picks row to research on a draft slip shows `+ Add to draft`, one tap stores the leg, and
  the person lands back on the research page with the pick added.
- **Research page:** open slip in the pick step still offers that slip; nothing eligible offers the draft; a game
  outside every slip's slate offers the draft; a kicked-off game stays a 404.
- **Chooser:** shared group with nothing open offers `+ Start a draft`, then `+ Add to draft (N picks)`; empty states
  keep their reason sentences.
- **Row states:** an outside-rules cell and a Signals row with no slots left open the sheet with the leg's fields and
  keep their badges; the chooser offers the draft.
- **Guards:** phone row height and first-item budgets still pass, prices still show their chance beside them, and every
  new control uses an allowlisted `data-track` name (`add-to-draft`, `add-to-slip`, `search-add-leg`).

## Risks

- **A draft leaks into a shared group.** Every add path can now create a shared-group draft, where only Build could
  before. The privacy test over group lists, reminders, Live, the Record Book, and share links is the guard.
- **An add lands on the wrong target.** Ordering puts the requested slip first and the draft last. The default form
  action is the first target, so a mis-ordered list sends a leg to the wrong slip. Reader tests pin the order.
- **Row density.** A chooser trigger must fit inside the existing control without growing a row. The phone audit catches
  a regression.
- **A refusal with no reason.** Every empty result now carries a reason code. A new empty path must map to one; a test
  asserts no surface renders an empty add block.
- **Copy drift.** One reader and one statement table keep the two surfaces saying the same thing.

## TODO

### Phase 1: Drafts work in every group

Complexity: medium (lifting a rule three handlers and the hub assume, while every group-facing read must keep excluding
drafts)

Risk: medium (the draft routes now write a shared-group draft that Build could already create, so draft privacy rests on
reads that exclude `DRAFT`, pinned by new tests rather than by the removed gate)

- [x] Drop the solo-member gate in `startDraftSlip`, `addDraftLeg`, and `addDraftLegsBatch`, and let the hub's draft
      entry and "Draft in progress" card serve anyone with a draft. Cover a two-member group end to end, keep the 20-leg
      cap and kickoff refusals, and prove a shared-group draft stays out of group slip lists, reminders, Live, the
      Record Book, and share links. Update the draft sections of `docs/concepts/slips.md`, `docs/reference/routes.md`,
      and the `Draft slip` entry in `GLOSSARY.md`, which currently says a draft is created in a solo group.

### Phase 2: One reader, the chooser, and bet research

Complexity: medium (one read has to serve two surfaces with an ordering rule and a viewer-scoped slip lookup)

Risk: medium (the bet research page posts legs; eligibility stays covered by server-rendered tests, and the wrong order
would add to the wrong slip)

- [x] Add `slips.LoadAddTargets` with its reason codes and tests, and switch `GET /bets/add-sheet` to it: drop the
      `IsSolo` branch for the shared draft target, keep the empty state built from the reason, and cover a shared group
      with nothing open and a solo group with an existing draft.
- [x] Switch `GET /build/bet` to the same reader, render one form per target with the draft posting to
      `/slips/draft/legs` and `return` set to the page, render the reason line when there are no targets, and cover the
      reported path (Promising Picks row to research on a draft slip, one tap stores the leg and returns). Update the
      `/build/bet` and `/bets/add-sheet` entries in `docs/reference/routes.md`.

### Phase 3: Every visible leg has a way in

Complexity: low (pattern-following work: the chooser trigger already exists on search rows and standalone player lines)

Risk: medium (many templates with dense phone rows and HTMX swaps that markup tests only partly exercise)

- [x] Give every slip-scoped state that renders no add the chooser trigger, keeping its badge or Swap: `Outside rules`
      cells stop being disabled, Signals rows with no slots left or outside rules open the sheet, and any other
      no-control state does the same. Cover each state, keep rows within the phone budgets, and use allowlisted
      `data-track` names.

## Reviews

- [x] Phase 1 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 2 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 3 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
