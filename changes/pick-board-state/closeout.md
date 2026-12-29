# Close-out

## Overview

### Before

```mermaid
flowchart LR
  REQ["request"] --> Q["board.Query"]
  REQ --> E["eligible bool"]
  Q --> B["4 URL builders"]
  E -.->|"patched onto URLs"| B
  Q --> T["16 hidden inputs, 11 include lists"]
```

### After

```mermaid
flowchart LR
  REQ["request"] --> S["pickState (pickFields table)"]
  S --> U["Results, Detail, Page, Swap URLs"]
  S --> F["#pick-state block (excludes q)"]
  F --> I["hx-include: #pick-state, #pick-q"]
  S --> N["With, OpenGame, Back, ForSlate"]
  N --> SL["board.BuildSlate (ForSlate only)"]
```

## Consequences

- Easier: Adding a pick board filter now means adding one row to `pickFields` instead of updating separate URL builders, hidden input sets, and `hx-include` lists.
- Easier: Named changes (`With`, `OpenGame`, `Back`, `ForSlate`) separate intentional clears from accidental drops, and "eligible only" now persists across Back navigation, opening another game, and leg mutations.
- Easier: Round-trip, slate-refresh, and template include tests catch missing fields or drifted forms on the server side.
- Harder: `q` has to stay outside `#pick-state` so `#pick-q` and `#pick-detail-q` never collide, and the swap sheet carries its own hidden `q` input alongside `pick-state-fields`.
- Revisit: If a slate refresh and a detail swap race under real traffic, existing `hx-sync` rules may not stop an older response from overwriting newer filter values in `#pick-state`.

## Alternatives considered

- Patching the missing fields into the existing hidden inputs and include lists was rejected because it fixes today's four resets while leaving four URL builders and eleven lists to drift again.
- Keeping filter state in the browser was rejected because shared links and page reloads must work on their own.

## Implementation notes

- Calling `ForSlate()` before building the slate view during a `board-updated` refresh stripped `tf` and `eligible` from `#pick-state` and slate links. `ForSlate()` is now scoped strictly to `board.BuildSlate`, while rendering and `Hx-Push-Url` (emitted via `PageURL` from the resolved state on `PickBodyView`) keep the full `pickState`.
- `HiddenFields()` skips `q`, so the swap sheet form renders a separate hidden `q` input alongside `pick-state-fields` to keep `q` when submitted standalone.
- Detail links and `pickResults` keep the requested `group` rather than writing the resolved default back into URLs, keeping `Hx-Push-Url` and links free of implicit parameters.
- All four original resets were reproduced with failing tests and fixed, and old URLs with any mix of parameters continue to work.

## Follow-ups

- Run the manual sandbox check at 375px phone width: filter a Versus game to eligible picks on one team, add, swap, and remove a leg, reload, and verify the mobile view where the slate is hidden.
- Add a browser test covering that same flow once the browser test suite lands.
