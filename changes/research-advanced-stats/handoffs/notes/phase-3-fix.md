## Done

- Gated team style rows per team and metric: a side without data now shows `—` with no rank or bar, missing teams are excluded from league rankings, and a row is omitted when neither game team has that metric. Added a partial-data test covering both partial sides and an all-missing matchup.
- Added a `def-snap-share` glossary entry and pointed the defensive `Def Snap %` usage tile at it instead of the offensive `snap-share` entry.
- Gated `loadTeamStyleMatchup` behind a new `IncludeStyleMatchup` request flag (mirroring `IncludeFormChart`) in `BetRequest` and `LoadTeamContext`, passed only from the full bet research page so pick-time and slip-leg previews skip the query.
- Extracted the duplicated style row markup into a shared `team-style-row` partial in `partials.html` and used it for both pace and pass-rush groups.
- Shortened the pass-rush row labels and showed each side's metric label next to its value without clipping the row label.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

fix(research): tighten team style matchups

Partial team weeks and preview loads could show fake zeroes or pay for style rankings nobody renders. The team style block now blanks missing sides, gates its query to the full research page, and shares one row partial with shorter labels.
