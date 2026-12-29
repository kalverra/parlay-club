# Close-out

## Overview

Screens now ask `internal/slips` what one viewer may see of a slip, instead of reading raw legs and applying the rules
themselves. This also closes a live leak: any group member could open an opponent's hidden Versus pick through the leg
edit form.

### Before

```mermaid
flowchart LR
  H["web loaders and research"] -->|"raw members, legs, games"| DB[("SQLite")]
  H -->|"each applies the rules by hand"| R["slip rules"]
  L["leg routes"] -->|"group check only"| DB
```

### After

```mermaid
flowchart LR
  H["web loaders"] --> V["LoadPicks / LoadView / LoadViews"]
  V --> R["reveal, scope, next step"]
  V --> DB[("SQLite")]
  H -->|"viewer-scoped picks"| RS["research"]
  L["leg routes and research leg override"] --> C["group check and LegVisible"]
  C --> R
  C --> DB
```

## Consequences

- Easier: a new screen gets reveal, scope, member state, and next step from one load. Opponents' legs arrive only as
  counts and entry validity until the reveal.
- Easier: the rules are tested as one table in `internal/slips`, without HTTP.
- Harder: a raw leg read in `internal/web` or `internal/research` fails a test unless it is added to an allowlist with a
  reason.
- Harder: a new GET route with a new kind of path placeholder fails the route walk until the test learns to fill it.
- Revisit: the boundary is held by tests, not types. Handlers still hold the full store.

## Alternatives considered

- **A privacy test per route.** It covers only the routes someone remembers, which is how the leak got through.
- **A new package between the web layer and the domain.** An earlier ADR rejected this, and `internal/slips` already
  owns the rules.
- **A narrower store type in `internal/web`.** It is stronger than a call guard, but it changes every handler's
  dependencies for the same result.
- **One load that reads everything.** The pick board skips work to keep taps fast, so callers choose when week games are
  read.
- **A distinct "forbidden" reply for a hidden leg.** It would confirm the leg exists, so it answers 404.

## Implementation notes

Where the plan was wrong:

- The design treated the leg routes as the only reads of a leg by ID. The research player page also takes a `leg_id`
  override. It now shares one group and reveal check with the leg routes.
- The design's call guard allowlist included recent graded slips. No raw read remained there, so the entry was never
  needed.
- The first route walk did not set every query value the handlers read, so some leak checks ran without reaching the
  code they were meant to test. A new query parameter that selects a slip, leg, game, or player must be added to the
  walk.

Limits:

- The route walk requests only GET routes registered with a literal pattern, and looks only for the hidden pick's
  selection, player, player ID, and line. The leg write routes have their own test. Nothing walks other non-GET routes.
- The call guard matches method names in `internal/web` and `internal/research` only. A new store method that returns
  legs under another name gets past it until it is added to the guard.
- The design asked for a before and after `mise run bench` comparison of the pick and home screens. None is recorded.
  Query counts for the viewer loads are pinned by tests; speed is not measured.
- `LoadViews` batches legs and games but still reads members once per slip.
- Refreshing props from the player page reads the week's games twice.

## Follow-ups

- Add a batch slip-member query to the store and use it in `LoadViews` and the Record Book member counts, so live, home,
  group overview, and the add sheet stop issuing one member query per slip.
- Run `mise run bench` on the pick and home benchmarks before and after this change, and fix any slowdown in pick row
  refresh or home.
