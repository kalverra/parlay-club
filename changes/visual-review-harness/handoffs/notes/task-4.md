## Done

- Added `internal/sandbox/showcase.go` with the `research-crowded` (`4362628`, Ja'Marr Chase) and `research-wide-markets` (`4239993`, Tee Higgins) fixtures, both derived with printed provenance notes.
- Added `SeedResearchShowcase` writing four Weeks 5–8 Bengals games with mixed indoor/outdoor weather, both roster players, five-entry game logs, five week-labeled `REC_YDS` historical lines with DK/FD values, and nflverse athlete and opponent receiver weeks, all through existing store methods.
- Called `SeedResearchShowcase` as the last data step of `rebuildMorning`, updated the reset game count from 27 to 31, and updated the sandbox info test to expect the populated fixtures map.
- Documented the showcase and its provenance in `docs/reference/sandbox-replay.md` and refreshed the `phone-review` fixture examples in `docs/guides/local-dev.md`.

## Deviations

- Seed nflverse athlete weeks for both fixture athletes rather than only one, so both named fixtures render the full correlated-row and usage-tile set. Both fixtures also share the comparison line `74.5` and the four past games.
- Updated `docs/guides/local-dev.md` in addition to the task's named reference doc because its text said named fixtures did not exist yet.

## Open issues

- None.

## Next-phase notes

- Both fixture paths carry `market=REC_YDS&line=74.5`; week 8 is a push (`74.5` equals both the comparison line and that week's own line), and week 7 and week 9 are indoor, so every bar has weather text with two `Indoor` values.
- `research-crowded` exposes 7 market chips; `research-wide-markets` exposes all 23 canonical player props and has a scrolling strip with an active `REC_YDS` chip.
- The opponent-defense chart has five bars for each fixture; its bars do not get `data-bar-weather` because those games are not resolved in the showcase games.
- `GET /dev/sandbox/info` now returns both fixture entries, and the existing info-route test asserts that map is non-empty.

## Commit

feat(sandbox): seed research showcase fixtures

Named phone-review research fixtures need deterministic five-bar pages with weather, own lines, defense ranks, correlated rows, and a wide market strip on every reset and stage. Seeding them through existing store methods keeps the replay registry, personas, stages, and asserted counts intact apart from the four added showcase games.
