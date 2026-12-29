# Close-out

## Overview

Cleanest builds are now a cached shelf of named starter parlay styles, surfaced at the top of every empty-slip entry point: the open slip hub, the empty pick-board slate, empty single-game detail, and the Build screen.

### Before

```mermaid
flowchart LR
  Build["Build screen (Slip Builder)"] -->|"no starter bases"| Browse["Cold board / filters"]
  Hub["Empty open slip"] --> Controls["Risk toggle + 2–6 leg bar"]
  PickSlate["Empty pick-board slate"] -->|"no starter bases"| Games["Game list"]
  Controls -->|"per-request search"| Combos["Generic 2–6 leg combos"]
  GameDetail["Game detail"] -->|"risk toggle"| GameCombos["Generic game combos"]
```

### After

```mermaid
flowchart LR
  Cache["board.Loader in-memory starter base cache<br/>(OddsVersion + earliest kickoff)"]
  Rules["Co-Op slots / Versus bounds / Boost goal"]
  Build["Build screen (empty target)"] --> Shelf["Starter Bases shelf (up to 4 styles)"]
  Hub["Empty open slip"] --> Shelf
  PickSlate["Empty pick-board slate"] --> Shelf
  GameDetail["Empty game detail"] --> GameShelf["Single-game styles (up to 2)"]
  Cache --> Shelf
  Cache --> GameShelf
  Rules -.->|"bypass cache, constrain on demand"| Engine["board.BuildStarterBases<br/>(single GradeLeg pass, 5 style builders, 50% overlap dedupe)"]
  Engine --> Shelf
  Engine --> GameShelf
  Shelf -->|"batch add"| Batch["POST /slips/{id}/legs/batch<br/>POST /slips/draft/legs/batch"]
  GameShelf -->|"batch add"| Batch
  Batch --> Tweak["Tray / pick board to swap or remove"]
```

## Consequences

- **Easier:** Starting an empty ticket now takes one tap to a named, well-priced parlay base with its own natural 2–3 leg size, on all four entry points including the Build screen and empty pick-board slate.
- **Easier:** Solo players with no slip yet can start from a base through `POST /slips/draft/legs/batch`, which lazily creates or reuses their Draft slip.
- **Easier:** Starter shelves respect Co-Op open slots, teammate visible legs, Versus per-leg and whole-ticket Hit chance rules, and Boost goals through one shared `starterOptionsForSlip` helper, so those constraints stay consistent across surfaces.
- **Harder:** Empty-slip behavior now has several branches (plain empty shelf, legacy risk/legs query path, one-slot single-leg fallback, full-slate Boost fallback, no-qualifying-base game-detail fallback, Build shelf gated on the Pick step) that future changes must keep in sync across templates, handlers, and docs.
- **Revisit:** Keeping the legacy `SelectHighlights`/Auto-Finish paths alongside Starter Bases leaves two suggestion systems to maintain; once risk/legs query links and Boost full-slate cases are migrated, the legacy paths may be removable.

## Alternatives considered

- **Keeping the Safe / Balanced / Longshot toggle and 2–6 leg bar as the only suggestion UI.** Rejected because generic risk toggles lack a football identity, invite bloated tickets, and never reached the Build screen or empty pick-board slate.
- **Running `OptimizeParlays` once per style.** Rejected because five branch-and-bound searches waste CPU and still produce undifferentiated combos; a single pre-scored pass feeding five small bounded template builders is cheaper and yields distinct, named styles.
- **Persisting suggested parlays in SQLite on a schedule.** Rejected because suggestions derive deterministically from cached odds in milliseconds; persistence would add schema, migration, and stale-line cleanup for no gain.
- **Allowing a shelf to widen to `Rip Off` legs to fill four slots.** Rejected because thin or single-game slates should omit a style rather than lower the pricing bar; surfaces hide cleanly when no base qualifies.

## Implementation notes

- `board.Loader.LoadStarterBases` takes already-loaded rows and games (`StarterRequest`) rather than reloading the week or game board, so callers avoid duplicate signal loading; constrained requests build directly instead of reading or writing the cache.
- The starter cache key includes normalized `LockedGameID`, `maxLegs`, and `maxBases` in addition to week, scope, home book, and same-game flag. Requests carrying viewer-picked rows bypass the cache, and `earliestKickoff` only considers future scoped games so already-started games do not force permanent misses.
- `board.StarterBase.CombinedChance` carries ticket-wide Hit chance over existing visible `SlipLegs` plus new legs; shelf cards use it so Hit chance matches combined odds, grade, and SGP notes when teammate legs exist.
- Explicit `risk` or `legs` query parameters on an empty slip hub, game detail, or Build slip still route to the legacy highlights or Auto-Finish path, keeping the slump-nudge link and existing risk-query behavior working.
- An empty slip with one open slot falls back to clean single-leg highlights rather than rendered parlay cards, and a game detail whose Boost goal needs the full slate defers to the legacy highlights strip. A game detail with no qualifying starter base also falls back to the legacy strip.
- The Build screen shelf is gated on `activeSlip.Next.Step == slips.StepPick`, so editable slips past pick never show "Load base" buttons that would fail.
- `TestBuildStarterBasesLatencyBudget` once exceeded its budget under a fully parallel `go test -short ./...` run while passing in isolation; treat it as sensitive to machine load.

## Follow-ups

- **Retire or narrow the legacy empty-slip Auto-Finish and Cleanest-builds paths.** Once the `risk`/`legs` query links and slump-nudge "Try Safe highlights" button can target Starter Bases, remove the duplicate suggestion surfaces on empty slips, game detail (including the full-slate Boost and no-qualifying-base fallbacks), and the Build screen.
- **Stabilize the starter-bases latency budget test.** `TestBuildStarterBasesLatencyBudget` once measured 16.8 ms under a full parallel test run while passing in isolation; either raise the budget, serialize the test, or measure the engine directly so CI load does not cause flakes.
