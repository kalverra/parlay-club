## Done

- Keyed `board.Loader` starter cache entries by normalized `LockedGameID` so two locked single-game shelves in the same week never share an entry.
- Covered two different locked-game loads and a repeated locked-game cache hit in `TestLoaderStarterBaseCache`.
- Carried the engine's ticket-wide `CombinedChance` on `board.StarterBase` and used it for shelf cards so Hit chance matches combined odds, grade, and SGP notes when visible teammate legs exist.
- Added explicit `StarterBaseOptions.LockedGameID`; game-detail shelves now receive the viewer's full visible legs and full games map while locking suggestions to the open game.
- Restored legacy game-detail highlights for full-slate Boost goals and moved `starter-base-add` into alphabetical order.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `board.StarterBase.CombinedChance` holds the ticket-wide Hit chance over existing `SlipLegs` plus new `Legs`; reuse it for Build-screen cards instead of recombining only new legs.
- When scoping a shelf to one game, pass the viewer's full visible legs and set `StarterBaseOptions.LockedGameID`; the loader cache key now includes the locked game too.
- Game-detail shelves intentionally defer to legacy `gameHighlightsView` when a Boost goal needs the full slate (`boostNeedsFullSlate`).

## Commit

fix(board): key starter shelves by locked game

Locked game-detail shelves reused a week-wide game-map cache entry, so opening one game could serve another game's bases. Include the locked game in the cache key and cover two locked-game loads in the cache test.
