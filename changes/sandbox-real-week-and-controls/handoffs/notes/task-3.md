## Done

- Updated [docs/reference/sandbox-replay.md](docs/reference/sandbox-replay.md) to document `DeriveScoreboard` in `internal/sandbox/derive.go`, the 15-game completed Week 9 slate, the five covered Week 9 games (prop boards, 10 team rosters, 5 summaries, and 16 player game logs), the 10 real Open-Meteo captures, and the updated empty fallback and test descriptions.
- Updated [internal/ingest/espn/testdata/README.md](internal/ingest/espn/testdata/README.md) so empty fallback descriptions (`roster_empty.json`, `summary_empty.json`, `gamelog_empty.json`) reflect the five covered Week 9 games and 16 captured prop-board athletes.
- Verified `internal/ingest/{odds,weather,nflverse}/testdata/README.md` already document all current fixtures and their provenance, and ran `good-vibes docs lint` with zero errors or warnings on `docs/reference/sandbox-replay.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 2 (`SeedHistory` in `internal/sandbox/history.go`) should document any newly seeded Record Book fixtures or archive behavior in `docs/reference/sandbox-replay.md` when implemented.

## Commit

Update sandbox replay and testdata docs for Week 9

Align reference documentation and ESPN testdata notes with the real completed-week Week 9 fixtures, multi-game research coverage, and in-memory `DeriveScoreboard` stage derivation. This ensures contributors and tests have an accurate map of fixture provenance and fallback boundaries.
