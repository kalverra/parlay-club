### Changes

- Updated `docs/concepts/slips.md` so the game-detail paragraph says the single-game Starter Bases shelf shows only when at least one base qualifies, and lists a game detail with no qualifying starter base among the legacy-strip cases.
- Updated `docs/reference/routes.md` in both the `GET /slips/{id}/highlights` row and the "Inside the open game" paragraph to document the no-qualifying-base game detail fallback.
- Updated `docs/concepts/analyzer.md` to list a game detail with no qualifying starter base among the cases that use the legacy `board.SelectHighlights` strip.
- Verified `good-vibes docs lint` (0 errors) and `good-vibes verify --exec -- go test -race ./...` pass.

### Commit

docs: document shelf-less game detail fallback

Game detail now shows the legacy Cleanest builds strip whenever no starter base qualifies, so the concept and route docs need to state that condition alongside the full-slate Boost fallback.
