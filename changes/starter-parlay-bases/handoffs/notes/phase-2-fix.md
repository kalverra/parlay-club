## Done

- Carried the engine's ticket-wide `CombinedChance` on `board.StarterBase` and used it for shelf cards so Hit chance matches combined odds, grade, and SGP notes when visible teammate legs exist.
- Added explicit `StarterBaseOptions.LockedGameID`; game-detail shelves now receive the viewer's full visible legs and the full games map while locking suggestions to the open game, keeping out-of-game legs in ticket grading, odds, lint checks, and chance.
- Kept the legacy `gameHighlightsView` path on the pick board and slip hub game detail when `boostNeedsFullSlate(boost)` is active, so SGP+, other-game, and 4+ leg Boost goals still render.
- Moved the `starter-base-add` engagement tap name into alphabetical order in `internal/web/engagement.go`.
- Added regression tests for ticketed chance with out-of-game slip legs, cross-game Co-Op game detail, locked-game building, and full-slate Boost game-detail fallback.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `board.StarterBase.CombinedChance` now holds the ticket-wide Hit chance over existing `SlipLegs` plus new `Legs`; reuse it for Build-screen cards instead of recombining only new legs.
- When scoping a shelf to one game, pass the viewer's full visible legs and set `StarterBaseOptions.LockedGameID` so other-game ticket legs stay in grade, odds, lint, and chance context.
- Game-detail shelves intentionally defer to legacy `gameHighlightsView` when a Boost goal needs the full slate (`boostNeedsFullSlate`).

## Commit

fix(web): make starter base cards ticket-accurate

Starter cards showed chances for only the new legs and dropped visible teammate legs on the single-game shelf, so their numbers diverged from the ticket they would create. Carry the engine's ticket-wide chance and leg context, and fall back to legacy combo highlights when an active Boost needs the full slate.
