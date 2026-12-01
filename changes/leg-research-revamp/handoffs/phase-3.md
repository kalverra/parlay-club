# Phase 3: Phase 3: Consolidate and enrich the detailed leg research view

## Done

### Task 6: Wire `GET /research/bet` (`internal/web/research.go` and `web/templates/research_bet.html`) to render the shared *"Why this line is here"* thesis and expanded driver details (usage and teammate-injury context for props; EPA and injury context for game lines) above the player/team visualizations, remove redundant *Full player sheet* and *Full game sheet* links while keeping standalone sheet routes working, and update bet research tests.

- Updated `web/templates/research_bet.html` to render the shared *"Why this line is here"* thesis (`Story.Thesis`) and driver rows (`Story.Drivers`) above the player/team visualizations.
- Removed the redundant `Full player sheet` and `Full game sheet` links from `web/templates/research_bet.html` and removed the unused `LineContext`, `PlayerSheetHref`, and `GameSheetHref` fields from `BetResearchView` in `internal/web/research.go`, while keeping standalone `/research/games/{id}` and `/research/players/{espnID}` routes working.
- Updated `internal/web/research_test.go` to assert the shared thesis, prop usage/teammate-injury drivers, game-line EPA/injury drivers, ordering above visualizations, and absence of the removed sheet links.

### Task 7: Docs: update `docs/concepts/slips.md` and `docs/reference/routes.md` to document `GET /research/bet/preview` and the consolidated two-tier Research flow.

- Updated `docs/concepts/slips.md` (`## Research`) to document the consolidated two-tier Research flow: Tier 1 explorer cards with `+ Add` and lazy-loaded `"Why this line?"` `<details>` previews (`GET /research/bet/preview`), and Tier 2 `GET /research/bet` with the shared *"Why this line is here"* thesis and expanded drivers above visualizations, without redundant *Full player sheet* / *Full game sheet* exit links.
- Updated `docs/reference/routes.md` (`### Research`) to add `GET /research/bet/preview` to the route table and contract prose, update explorer card disclosure behavior, and update `GET /research/bet` to reflect the shared thesis/drivers and removed sheet exit links while keeping standalone `/research/games/{id}` and `/research/players/{espnID}` documented.
- Verified `good-vibes docs lint` passes with 0 errors and zero warnings on the edited docs.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 6

- The remaining documentation task can update `docs/` to reflect the unified `GET /research/bet` layout and inline preview flow.

## Files touched

- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/web/research.go`
- `internal/web/research_test.go`
- `web/templates/research_bet.html`

## Run log

- Mode: 
- Checkpoints: task-6, task-7
- Verify: verify passed: test 13.6s; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
